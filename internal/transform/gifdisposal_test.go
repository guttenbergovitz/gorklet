package transform

import (
	"bytes"
	"image"
	"image/gif"
	"testing"
)

// disposalGIF builds a 8x8 animation: a full red frame, then a blue 4x4 square at
// (2,2) with the given disposal, then a green pixel at (0,0). The square's disposal
// decides what the third canvas shows at (3,3), where the square was.
func disposalGIF(t *testing.T, disposal byte) []byte {
	t.Helper()
	fill := func(r image.Rectangle, idx uint8) *image.Paletted {
		p := image.NewPaletted(r, animPal)
		for i := range p.Pix {
			p.Pix[i] = idx
		}
		return p
	}
	g := &gif.GIF{
		Image:     []*image.Paletted{fill(image.Rect(0, 0, 8, 8), 0), fill(image.Rect(2, 2, 6, 6), 1), fill(image.Rect(0, 0, 1, 1), 2)},
		Delay:     []int{10, 10, 10},
		Disposal:  []byte{gif.DisposalNone, disposal, gif.DisposalNone},
		LoopCount: 0,
		Config:    image.Config{ColorModel: animPal, Width: 8, Height: 8},
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Disposal 3 (previous) restores the canvas as it was before the square was drawn, so
// the red underneath comes back at (3,3).
func TestDisposalPreviousRestoresCanvas(t *testing.T) {
	var canvases []*image.NRGBA
	if _, err := ForEachGIFFrame(disposalGIF(t, gif.DisposalPrevious), 10, func(_ int, c *image.NRGBA, _ int) error {
		canvases = append(canvases, c)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := rgba(canvases[1], 3, 3); got != [4]uint8{0, 0, 255, 255} {
		t.Fatalf("square frame (3,3) = %v, want blue", got)
	}
	if got := rgba(canvases[2], 3, 3); got != [4]uint8{255, 0, 0, 255} {
		t.Fatalf("after disposal previous (3,3) = %v, want the restored red", got)
	}
}

// Disposal values 4 to 7 are reserved by the format. They are treated as "do not
// dispose", so the square stays. This pins that choice: a change would alter output.
func TestReservedDisposalKeepsFrame(t *testing.T) {
	for _, d := range []byte{4, 5, 6, 7} {
		var canvases []*image.NRGBA
		if _, err := ForEachGIFFrame(disposalGIF(t, d), 10, func(_ int, c *image.NRGBA, _ int) error {
			canvases = append(canvases, c)
			return nil
		}); err != nil {
			t.Fatalf("disposal %d: %v", d, err)
		}
		if got := rgba(canvases[2], 3, 3); got != [4]uint8{0, 0, 255, 255} {
			t.Fatalf("disposal %d: (3,3) = %v, want the square kept (blue)", d, got)
		}
	}
}
