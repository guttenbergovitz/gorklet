package transform

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

var animPal = color.Palette{
	color.RGBA{255, 0, 0, 255}, // 0 red
	color.RGBA{0, 0, 255, 255}, // 1 blue
	color.RGBA{0, 255, 0, 255}, // 2 green
	color.RGBA{0, 0, 0, 0},     // 3 transparent
}

// threeFrameGIF: red 8x8 (no disposal), blue 4x4 at (2,2) with background
// disposal, green 2x2 at (0,0). Delays 10, 20, 30; loop count 2.
func threeFrameGIF(t *testing.T) []byte {
	t.Helper()
	fill := func(r image.Rectangle, idx uint8) *image.Paletted {
		p := image.NewPaletted(r, animPal)
		for i := range p.Pix {
			p.Pix[i] = idx
		}
		return p
	}
	g := &gif.GIF{
		Image:     []*image.Paletted{fill(image.Rect(0, 0, 8, 8), 0), fill(image.Rect(2, 2, 6, 6), 1), fill(image.Rect(0, 0, 2, 2), 2)},
		Delay:     []int{10, 20, 30},
		Disposal:  []byte{gif.DisposalNone, gif.DisposalBackground, gif.DisposalNone},
		LoopCount: 2,
		Config:    image.Config{ColorModel: animPal, Width: 8, Height: 8},
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func rgba(c *image.NRGBA, x, y int) [4]uint8 {
	o := c.PixOffset(x, y)
	return [4]uint8{c.Pix[o], c.Pix[o+1], c.Pix[o+2], c.Pix[o+3]}
}

func TestForEachGIFFrameComposesAndDisposes(t *testing.T) {
	var canvases []*image.NRGBA
	meta, err := ForEachGIFFrame(threeFrameGIF(t), 10, func(_ int, c *image.NRGBA, _ int) error {
		canvases = append(canvases, c)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(canvases) != 3 || meta.LoopCount != 2 {
		t.Fatalf("frames=%d loop=%d, want 3 and 2", len(canvases), meta.LoopCount)
	}
	// Frame 1: blue square drawn over red, no disposal yet.
	if got := rgba(canvases[1], 3, 3); got != [4]uint8{0, 0, 255, 255} {
		t.Errorf("frame 1 (3,3) = %v, want blue", got)
	}
	// Frame 2: frame 1 was disposed to background, so (3,3) is cleared; the red
	// outside frame 1 survives; the green square is drawn at the top-left corner.
	if got := rgba(canvases[2], 3, 3); got[3] != 0 {
		t.Errorf("frame 2 (3,3) alpha = %d, want 0 after background disposal", got[3])
	}
	if got := rgba(canvases[2], 7, 7); got != [4]uint8{255, 0, 0, 255} {
		t.Errorf("frame 2 (7,7) = %v, want red", got)
	}
	if got := rgba(canvases[2], 0, 0); got != [4]uint8{0, 255, 0, 255} {
		t.Errorf("frame 2 (0,0) = %v, want green", got)
	}
}

func TestProcessAnimatedGIFKeepsTimingAndLoop(t *testing.T) {
	res, err := ProcessAnimatedGIF(threeFrameGIF(t), spec.Spec{Format: spec.GIF, W: 4}, nil, corpusLimits, 10)
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 4 || res.Height != 4 {
		t.Fatalf("size %dx%d, want 4x4", res.Width, res.Height)
	}
	g, err := gif.DecodeAll(bytes.NewReader(res.Bytes))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3 {
		t.Fatalf("output frames = %d, want 3", len(g.Image))
	}
	for i, want := range []int{10, 20, 30} {
		if g.Delay[i] != want {
			t.Errorf("delay[%d] = %d, want %d", i, g.Delay[i], want)
		}
		if b := g.Image[i].Bounds(); b.Dx() != 4 || b.Dy() != 4 {
			t.Errorf("frame %d bounds %v, want 4x4", i, b)
		}
	}
	if g.LoopCount != 2 {
		t.Errorf("loop count = %d, want 2", g.LoopCount)
	}
}

func TestForEachGIFFrameRefusesTooManyFrames(t *testing.T) {
	_, err := ForEachGIFFrame(threeFrameGIF(t), 2, func(int, *image.NRGBA, int) error { return nil })
	if !errors.Is(err, ErrTooManyFrames) {
		t.Fatalf("err = %v, want ErrTooManyFrames", err)
	}
}

func TestGIFFrameCountStopsEarly(t *testing.T) {
	b := threeFrameGIF(t)
	if n := GIFFrameCount(b, 100); n != 3 {
		t.Errorf("count = %d, want 3", n)
	}
	if n := GIFFrameCount(b, 2); n != 2 {
		t.Errorf("count with stop 2 = %d, want 2", n)
	}
	if n := GIFFrameCount([]byte("not a gif at all"), 5); n != 0 {
		t.Errorf("non-GIF count = %d, want 0", n)
	}
}
