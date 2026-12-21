package transform

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/kolesa-team/go-webp/v2/webp"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Under fully transparent pixels the lossless WebP output must keep the RGB that
// was passed in. Without the exact option libwebp rewrites those colours, and the
// decoded bytes stop matching murklet.
func TestWebPKeepsRGBUnderTransparentPixels(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = 0
	}
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 40, B: 90, A: 0})
		}
	}
	var buf bytes.Buffer
	if err := encode(&buf, img, spec.Spec{Format: spec.WebP}); err != nil {
		t.Fatal(err)
	}
	out, err := webp.Decode(bytes.NewReader(buf.Bytes()), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := toNRGBA(out)
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			c := got.NRGBAAt(x, y)
			if c.A != 0 {
				t.Fatalf("alpha at (%d,%d) = %d, want 0", x, y, c.A)
			}
			if c.R != 200 || c.G != 40 || c.B != 90 {
				t.Fatalf("RGB at (%d,%d) = %v, want 200,40,90 preserved", x, y, c)
			}
		}
	}
}
