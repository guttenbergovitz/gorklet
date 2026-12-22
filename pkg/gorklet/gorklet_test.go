package gorklet

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"
)

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testGIF(t *testing.T, frames int) []byte {
	t.Helper()
	var g gif.GIF
	for i := range frames {
		p := image.NewPaletted(image.Rect(0, 0, 40, 20), color.Palette{color.Black, color.White})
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

func TestTransformResizesStill(t *testing.T) {
	res, err := Transform(testPNG(t, 40, 20), "w=10&f=png", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != "png" || res.Width != 10 || res.Height != 5 {
		t.Fatalf("got %s %dx%d, want png 10x5", res.Format, res.Width, res.Height)
	}
}

func TestTransformRequiresFormat(t *testing.T) {
	if _, err := Transform(testPNG(t, 4, 4), "w=2", DefaultLimits()); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("err = %v, want ErrInvalidQuery", err)
	}
}

func TestTransformRefusesWatermark(t *testing.T) {
	_, err := Transform(testPNG(t, 4, 4), "f=png&wm=logo", DefaultLimits())
	if !errors.Is(err, ErrWatermarkUnsupported) {
		t.Fatalf("err = %v, want ErrWatermarkUnsupported", err)
	}
}

func TestTransformRejectsCorruptSource(t *testing.T) {
	if _, err := Transform([]byte("nope"), "f=png", DefaultLimits()); !errors.Is(err, ErrUnsupportedMedia) {
		t.Fatalf("err = %v, want ErrUnsupportedMedia", err)
	}
}

func TestTransformEnforcesSourceLimit(t *testing.T) {
	lim := DefaultLimits()
	lim.MaxSourceDimension = 10
	if _, err := Transform(testPNG(t, 40, 20), "f=png", lim); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestTransformAnimatedGIFKeepsFrames(t *testing.T) {
	res, err := Transform(testGIF(t, 3), "w=10&f=gif", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(res.Bytes))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3 {
		t.Fatalf("frames = %d, want 3", len(g.Image))
	}
	// Source frames are solid black, white, black at 40x20; w=10 gives 10x5 frames whose
	// centre keeps the frame's colour exactly (the palette is black and white only).
	wantCentre := []color.Color{color.Black, color.White, color.Black}
	for i, f := range g.Image {
		if b := f.Bounds(); b.Dx() != 10 || b.Dy() != 5 {
			t.Fatalf("frame %d is %dx%d, want 10x5", i, b.Dx(), b.Dy())
		}
		gr, gg, gb, ga := f.At(f.Bounds().Dx()/2, f.Bounds().Dy()/2).RGBA()
		wr, wg, wb, wa := wantCentre[i].RGBA()
		if gr != wr || gg != wg || gb != wb || ga != wa {
			t.Fatalf("frame %d centre RGBA = (%d,%d,%d,%d), want (%d,%d,%d,%d)", i, gr, gg, gb, ga, wr, wg, wb, wa)
		}
	}
}

func TestTransformAnimatedGIFFrameLimit(t *testing.T) {
	lim := DefaultLimits()
	lim.MaxAnimationFrames = 2
	if _, err := Transform(testGIF(t, 3), "w=10&f=gif", lim); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestTransformZeroLimitsRefused(t *testing.T) {
	if _, err := Transform(testPNG(t, 4, 4), "f=png", Limits{}); err == nil {
		t.Fatal("zero limits must be refused")
	}
}

func TestTransformAnimatedGIFRefusesHugeLogicalScreen(t *testing.T) {
	src := testGIF(t, 2)
	// Logical screen width and height, little-endian, at bytes 6..9: 65535 x 65535.
	src[6], src[7], src[8], src[9] = 0xff, 0xff, 0xff, 0xff
	if _, err := Transform(src, "w=10&f=gif", DefaultLimits()); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}
