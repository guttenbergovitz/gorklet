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
			if frames >= 2 {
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

// firstFrameWebP turns the first frame of an animated WebP into a still WebP.
// go-webp has no animation decoder, so the frame's VP8/VP8L (and ALPH) chunks
// are wrapped in a plain container. Only frames that cover the whole canvas at
// offset 0 are supported; other layouts return ErrUnsupportedMedia.
func firstFrameWebP(src []byte) ([]byte, error) {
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
	if x != 0 || y != 0 || w != canvasW || h != canvasH {
		return nil, ErrUnsupportedMedia
	}
	var alph, bitstream []byte
	for i := 16; i+8 <= len(anmf); {
		n := int(binaryLE32(anmf[i+4 : i+8]))
		if n < 0 || i+8+n > len(anmf) {
			return nil, ErrUnsupportedMedia
		}
		id := string(anmf[i : i+4])
		payload := anmf[i+8 : i+8+n]
		switch id {
		case "ALPH":
			alph = chunkBytes("ALPH", payload)
		case "VP8 ", "VP8L":
			bitstream = chunkBytes(id, payload)
		}
		i += 8 + n + n%2
	}
	if bitstream == nil {
		return nil, ErrUnsupportedMedia
	}
	var flags byte
	if alph != nil {
		flags |= 0x10 // alpha
	}
	vp8x := chunkBytes("VP8X", append([]byte{flags, 0, 0, 0}, append(le24Bytes(canvasW-1), le24Bytes(canvasH-1)...)...))
	body := append([]byte("WEBP"), vp8x...)
	body = append(body, alph...)
	body = append(body, bitstream...)
	out := append([]byte("RIFF"), binaryLEBytes(uint32(len(body)))...)
	return append(out, body...), nil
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
