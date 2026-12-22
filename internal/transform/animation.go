package transform

import (
	"bytes"
	"image"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// AnimatedFormat reports the source format when src is an animated image that
// murklet passes through under animation_policy = "passthrough": a GIF with at
// least two frames, or a WebP with the animation flag set. Detection stops
// after the second frame, as murklet's does.
func AnimatedFormat(src []byte) (spec.Format, bool) {
	if isAnimatedWebP(src) {
		return spec.WebP, true
	}
	if gifFrames(src) >= 2 {
		return spec.GIF, true
	}
	return "", false
}

// isAnimatedWebP checks the animation bit (0x02) of the VP8X flags byte.
func isAnimatedWebP(b []byte) bool {
	return len(b) >= 21 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" &&
		string(b[12:16]) == "VP8X" && b[20]&0x02 != 0
}

// gifFrames counts image descriptors, stopping at two. It walks the block
// structure only; pixel data is not decoded.
func gifFrames(b []byte) int {
	return GIFFrameCount(b, 2)
}

// GIFFrameCount counts the image descriptors of a GIF without decoding pixels. It
// stops once the count reaches stop, so a caller that only needs to know whether
// a limit is exceeded never walks a long animation to the end. It returns 0 for
// anything that is not a GIF.
func GIFFrameCount(b []byte, stop int) int {
	if len(b) < 13 || (string(b[:6]) != "GIF87a" && string(b[:6]) != "GIF89a") {
		return 0
	}
	i := 13
	if flags := b[10]; flags&0x80 != 0 { // global colour table
		i += 3 << ((flags & 7) + 1)
	}
	frames := 0
	for i < len(b) {
		switch b[i] {
		case 0x21: // extension: introducer and label, then sub-blocks
			i = skipSubBlocks(b, i+2)
		case 0x2C: // image descriptor, optional local table, LZW size, sub-blocks
			if i+10 > len(b) {
				return frames
			}
			i += 10
			if flags := b[i-1]; flags&0x80 != 0 {
				i += 3 << ((flags & 7) + 1)
			}
			i = skipSubBlocks(b, i+1)
			frames++
			if frames >= stop {
				return frames
			}
		default: // trailer or garbage
			return frames
		}
	}
	return frames
}

// skipSubBlocks returns the index just after a run of data sub-blocks that
// starts at i and ends with a zero-length block.
func skipSubBlocks(b []byte, i int) int {
	for i < len(b) {
		n := int(b[i])
		if n == 0 {
			return i + 1
		}
		i += 1 + n
	}
	return len(b)
}

// Dimensions reads the header only and returns the image size. For an animated
// WebP that is the canvas, as murklet reports it.
func Dimensions(src []byte) (int, int, error) {
	if isAnimatedWebP(src) {
		return webpCanvas(src)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return 0, 0, ErrUnsupportedMedia
	}
	return cfg.Width, cfg.Height, nil
}

// animatedFirstFrame decodes the first frame of an animated WebP onto the
// canvas the way murklet's image-webp decoder does. The canvas starts as
// transparent black (no background colour is set), the frame is placed at its
// offset, and a frame with blending on is blended over transparent black with
// libwebp's non-premultiplied formula. Without the alpha flag the canvas is
// returned fully opaque, as murklet's RGB output is.
func animatedFirstFrame(src []byte) (*image.NRGBA, error) {
	canvasW, canvasH, err := webpCanvas(src)
	if err != nil {
		return nil, err
	}
	anmf, ok := riffChunk(src, "ANMF")
	if !ok || len(anmf) < 16 {
		return nil, ErrUnsupportedMedia
	}
	x, y := le24(anmf[0:3])*2, le24(anmf[3:6])*2
	w, h := le24(anmf[6:9])+1, le24(anmf[9:12])+1
	if x+w > canvasW || y+h > canvasH {
		return nil, ErrUnsupportedMedia
	}
	// image-webp blends only frames that carry alpha: VP8L, or VP8 with ALPH.
	// Other frames are copied, which is the same as blending them when opaque
	// except for the -1 channel drift of the blend formula.
	wantBlend := anmf[15]&0x02 == 0
	still, frameAlpha, err := frameStill(anmf[16:], w, h)
	if err != nil {
		return nil, err
	}
	fimg, _, err := image.Decode(bytes.NewReader(still))
	if err != nil {
		return nil, ErrUnsupportedMedia
	}
	frame := toNRGBA(fimg)

	canvas := image.NewNRGBA(image.Rect(0, 0, canvasW, canvasH))
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			si := frame.PixOffset(frame.Rect.Min.X+px, frame.Rect.Min.Y+py)
			var out [4]byte
			if wantBlend && frameAlpha {
				out = blendOverTransparent(frame.Pix[si : si+4])
			} else {
				copy(out[:], frame.Pix[si:si+4])
			}
			di := canvas.PixOffset(x+px, y+py)
			copy(canvas.Pix[di:di+4], out[:])
		}
	}
	if src[20]&0x10 == 0 { // no alpha flag: murklet drops the alpha channel
		for i := 3; i < len(canvas.Pix); i += 4 {
			canvas.Pix[i] = 255
		}
	}
	// murklet applies the EXIF orientation of the first frame's canvas too.
	return applyOrientation(canvas, orientationOf(src, "webp")), nil
}

// blendOverTransparent is libwebp's non-premultiplied blend of a pixel over
// transparent black, as image-webp 0.2.4 (the version murklet pins) computes it.
// That version has no shortcut for opaque pixels and uses scale = 2^24 / a, so
// an opaque channel c comes out as c-1 (for example 10 becomes 9). Only the first
// frame is composed, so the destination is always zero and the general case
// reduces to this.
func blendOverTransparent(p []byte) [4]byte {
	a := uint32(p[3])
	if a == 0 {
		return [4]byte{}
	}
	scale := (uint32(1) << 24) / a
	var out [4]byte
	for i := 0; i < 3; i++ {
		out[i] = byte(((uint32(p[i]) * a) * scale) >> 24)
	}
	out[3] = byte(a)
	return out
}

// frameStill wraps an ANMF frame's bitstream chunks (ALPH, then VP8 or VP8L)
// in a plain still WebP of the frame's own size, so go-webp can decode it.
func frameStill(children []byte, w, h int) (still []byte, hasAlpha bool, err error) {
	var alph, bitstream []byte
	for i := 0; i+8 <= len(children); {
		n := int(binaryLE32(children[i+4 : i+8]))
		if n < 0 || i+8+n > len(children) {
			return nil, false, ErrUnsupportedMedia
		}
		id := string(children[i : i+4])
		payload := children[i+8 : i+8+n]
		switch id {
		case "ALPH":
			alph = chunkBytes("ALPH", payload)
		case "VP8 ", "VP8L":
			bitstream = chunkBytes(id, payload)
			hasAlpha = hasAlpha || id == "VP8L"
		}
		i += 8 + n + n%2
	}
	if bitstream == nil {
		return nil, false, ErrUnsupportedMedia
	}
	hasAlpha = hasAlpha || alph != nil
	var flags byte
	if alph != nil {
		flags |= 0x10 // alpha
	}
	vp8x := chunkBytes("VP8X", append([]byte{flags, 0, 0, 0}, append(le24Bytes(w-1), le24Bytes(h-1)...)...))
	body := append([]byte("WEBP"), vp8x...)
	body = append(body, alph...)
	body = append(body, bitstream...)
	out := append([]byte("RIFF"), binaryLEBytes(uint32(len(body)))...)
	return append(out, body...), hasAlpha, nil
}

// webpCanvas reads the canvas size from the VP8X chunk.
func webpCanvas(b []byte) (int, int, error) {
	if !isAnimatedWebP(b) || len(b) < 30 {
		return 0, 0, ErrUnsupportedMedia
	}
	return le24(b[24:27]) + 1, le24(b[27:30]) + 1, nil
}

// riffChunk returns the payload of the first chunk with the given id.
func riffChunk(b []byte, id string) ([]byte, bool) {
	for i := 12; i+8 <= len(b); {
		n := int(binaryLE32(b[i+4 : i+8]))
		if n < 0 || i+8+n > len(b) {
			return nil, false
		}
		if string(b[i:i+4]) == id {
			return b[i+8 : i+8+n], true
		}
		i += 8 + n + n%2
	}
	return nil, false
}

func chunkBytes(id string, payload []byte) []byte {
	c := append([]byte(id), binaryLEBytes(uint32(len(payload)))...)
	c = append(c, payload...)
	if len(payload)%2 == 1 {
		c = append(c, 0)
	}
	return c
}

func le24(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }

func le24Bytes(v int) []byte { return []byte{byte(v), byte(v >> 8), byte(v >> 16)} }

func binaryLE32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

func binaryLEBytes(v uint32) []byte {
	return []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)}
}
