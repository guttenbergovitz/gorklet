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
	img, err := Decode(animatedGIF(t, 3), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 8 || b.Dy() != 8 {
		t.Fatalf("first frame size %dx%d", b.Dx(), b.Dy())
	}
}

func TestGuardHeaderRefusesOversize(t *testing.T) {
	if err := GuardHeader(animatedGIF(t, 1), 10); !errors.Is(err, ErrTooManyPixels) {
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
	img, err := Decode(src, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 160 || b.Dy() != 120 {
		t.Fatalf("first frame %dx%d", b.Dx(), b.Dy())
	}
}

func TestFirstFrameRejectsPartialFrame(t *testing.T) {
	src, err := os.ReadFile("testdata/anim.webp")
	if err != nil {
		t.Fatal(err)
	}
	// Move the first ANMF frame's offset off zero: the frame no longer covers the canvas.
	i := bytes.Index(src, []byte("ANMF"))
	if i < 0 {
		t.Fatal("no ANMF chunk in fixture")
	}
	mod := append([]byte{}, src...)
	mod[i+8] = 2
	if _, err := firstFrameWebP(mod); !errors.Is(err, ErrUnsupportedMedia) {
		t.Fatalf("offset frame: got %v, want ErrUnsupportedMedia", err)
	}
}
