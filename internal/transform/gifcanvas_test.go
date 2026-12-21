package transform

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

// offsetGIF is a 10x10 logical screen whose two frames are both drawn at (2,3),
// 4x4 in size. The first frame is therefore not at the origin of the screen.
func offsetGIF(t *testing.T) []byte {
	t.Helper()
	pal := color.Palette{color.NRGBA{0, 0, 0, 255}, color.NRGBA{255, 0, 0, 255}}
	mk := func() *image.Paletted {
		return image.NewPaletted(image.Rect(2, 3, 6, 7), pal)
	}
	g := &gif.GIF{
		Image:  []*image.Paletted{mk(), mk()},
		Delay:  []int{10, 10},
		Config: image.Config{ColorModel: pal, Width: 10, Height: 10},
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The first frame must be the logical screen: 10x10 from the origin, with the
// frame's content placed at its offset. Returning the frame's own bounds would
// leave Min at (2,3) and the size at 4x4.
func TestFirstFrameKeepsLogicalScreenBounds(t *testing.T) {
	img, err := Decode(offsetGIF(t), Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Min != (image.Point{}) || b.Dx() != 10 || b.Dy() != 10 {
		t.Fatalf("bounds %v, want (0,0)-(10,10)", b)
	}
}
