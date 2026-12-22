package main

import (
	"image"
	"image/color"
	"testing"
)

// An alpha-only difference must show up in the score. Before alpha was
// compared, two images that differed only in transparency scored as identical.
func TestPSNRSeesAlphaDifference(t *testing.T) {
	a := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	b := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range a.Pix {
		a.Pix[i] = 200
		b.Pix[i] = 200
	}
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			a.SetNRGBA(x, y, color.NRGBA{200, 200, 200, 255})
			b.SetNRGBA(x, y, color.NRGBA{200, 200, 200, 0})
		}
	}
	if p := psnr(a, b); p >= 40 {
		t.Fatalf("PSNR = %.2f for an alpha-only difference, want it below the 40 dB bar", p)
	}
}
