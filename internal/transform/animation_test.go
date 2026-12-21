package transform

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

func animatedGIF(t *testing.T, frames int) []byte {
	t.Helper()
	var g gif.GIF
	for i := 0; i < frames; i++ {
		p := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Black, color.White})
		for j := range p.Pix {
			p.Pix[j] = uint8(i % 2)
		}
		g.Image = append(g.Image, p)
		g.Delay = append(g.Delay, 10)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAnimatedFormatGIF(t *testing.T) {
	if f, ok := AnimatedFormat(animatedGIF(t, 3)); !ok || f != spec.GIF {
		t.Fatalf("3-frame GIF: got %v %v, want gif true", f, ok)
	}
	if _, ok := AnimatedFormat(animatedGIF(t, 1)); ok {
		t.Fatal("single-frame GIF must not count as animated")
	}
}

func TestAnimatedFormatWebPFlag(t *testing.T) {
	mk := func(flags byte) []byte {
		b := []byte("RIFF\x00\x00\x00\x00WEBPVP8X")
		b = binary.LittleEndian.AppendUint32(b, 10)
		b = append(b, flags, 0, 0, 0, 0, 0, 0, 0, 0, 0)
		return b
	}
	if f, ok := AnimatedFormat(mk(0x02)); !ok || f != spec.WebP {
		t.Fatalf("animation flag set: got %v %v", f, ok)
	}
	if _, ok := AnimatedFormat(mk(0x00)); ok {
		t.Fatal("animation flag clear must not count as animated")
	}
}

func TestFirstFrameDecodesAnimatedGIF(t *testing.T) {
	img, err := Decode(animatedGIF(t, 3), Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 8 || b.Dy() != 8 {
		t.Fatalf("first frame size %dx%d", b.Dx(), b.Dy())
	}
}

func TestGuardHeaderRefusesOversize(t *testing.T) {
	if err := GuardHeader(animatedGIF(t, 1), Limits{MaxSourceDimension: 1 << 16, MaxPixels: 10}); !errors.Is(err, ErrTooManyPixels) {
		t.Fatalf("64 px image over a 10 px limit: got %v", err)
	}
}

func TestFirstFrameDecodesAnimatedWebP(t *testing.T) {
	// testdata/anim.webp is gif2webp output: four 160x120 frames, the first covering the canvas.
	src, err := os.ReadFile("testdata/anim.webp")
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := AnimatedFormat(src); !ok || f != spec.WebP {
		t.Fatalf("fixture not detected as animated WebP: %v %v", f, ok)
	}
	w, h, err := Dimensions(src)
	if err != nil || w != 160 || h != 120 {
		t.Fatalf("canvas dims %dx%d, %v", w, h, err)
	}
	img, err := Decode(src, Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 160 || b.Dy() != 120 {
		t.Fatalf("first frame %dx%d", b.Dx(), b.Dy())
	}
}

func TestFirstFramePlacedAtOffset(t *testing.T) {
	// Frame at (20,10) with blending off: the canvas holds the frame's pixels
	// there and transparent black everywhere else, as image-webp composes it.
	canvasSrc, err := os.ReadFile("testdata/offset_noblend_alpha.webp")
	if err != nil {
		t.Fatal(err)
	}
	frameSrc, err := os.ReadFile("testdata/frame_alpha.webp")
	if err != nil {
		t.Fatal(err)
	}
	frame, err := Decode(frameSrc, Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	canvas, err := Decode(canvasSrc, Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if b := canvas.Bounds(); b.Dx() != 120 || b.Dy() != 80 {
		t.Fatalf("canvas %dx%d, want 120x80", b.Dx(), b.Dy())
	}
	for y := 0; y < 80; y++ {
		for x := 0; x < 120; x++ {
			got := canvas.NRGBAAt(x, y)
			var want color.NRGBA
			if x >= 20 && x < 80 && y >= 10 && y < 50 {
				want = frame.NRGBAAt(x-20, y-10)
			}
			if got != want {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestFirstFrameBlendsFrameWithAlpha(t *testing.T) {
	// Same frame with blending on: each pixel goes through blendOverTransparent.
	canvasSrc, err := os.ReadFile("testdata/offset_blend_alpha.webp")
	if err != nil {
		t.Fatal(err)
	}
	frameSrc, err := os.ReadFile("testdata/frame_alpha.webp")
	if err != nil {
		t.Fatal(err)
	}
	frame, err := Decode(frameSrc, Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	canvas, err := Decode(canvasSrc, Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	for y := 10; y < 50; y++ {
		for x := 20; x < 80; x++ {
			f := frame.NRGBAAt(x-20, y-10)
			want := blendOverTransparent([]byte{f.R, f.G, f.B, f.A})
			if got := canvas.NRGBAAt(x, y); got != (color.NRGBA{want[0], want[1], want[2], want[3]}) {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestFirstFrameRefusesFrameOutsideCanvas(t *testing.T) {
	src, err := os.ReadFile("testdata/offset_noblend_alpha.webp")
	if err != nil {
		t.Fatal(err)
	}
	// ANMF x offset is stored halved: 50 means x=100, so 100+60 exceeds the 120 canvas.
	i := bytes.Index(src, []byte("ANMF"))
	if i < 0 {
		t.Fatal("no ANMF chunk in fixture")
	}
	mod := append([]byte{}, src...)
	mod[i+8] = 50
	if _, err := Decode(mod, Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20}); !errors.Is(err, ErrUnsupportedMedia) {
		t.Fatalf("frame outside canvas: got %v, want ErrUnsupportedMedia", err)
	}
}

func TestBlendOverTransparent(t *testing.T) {
	// image-webp 0.2.4 has no opaque shortcut: 2^24/255 truncates, so channels drop by one.
	if got := blendOverTransparent([]byte{200, 10, 30, 255}); got != [4]byte{199, 9, 29, 255} {
		t.Fatalf("opaque: %v", got)
	}
	if got := blendOverTransparent([]byte{200, 10, 30, 0}); got != [4]byte{} {
		t.Fatalf("transparent: %v", got)
	}
	// Half alpha keeps the colour exactly: 200*128*2^24/128 >> 24 = 200.
	if got := blendOverTransparent([]byte{200, 10, 30, 128}); got != [4]byte{200, 10, 30, 128} {
		t.Fatalf("half alpha: %v", got)
	}
}
