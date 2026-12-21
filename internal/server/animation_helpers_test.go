package server

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func animatedGIF(t *testing.T, frames int) []byte {
	t.Helper()
	var g gif.GIF
	for i := 0; i < frames; i++ {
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
