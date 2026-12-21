package transform

import (
	"bytes"
	"testing"
)

// A uniform image must stay uniform under any filter: the coefficients are
// normalised, so every output pixel recovers the input exactly.
func TestFirResizeUniformIsExact(t *testing.T) {
	for _, name := range []string{"lanczos", "catmullrom", "box", "linear", "gaussian", "nearest"} {
		src := firImg{w: 13, h: 9, pix: make([]byte, 13*9*4)}
		for i := 0; i < len(src.pix); i += 4 {
			copy(src.pix[i:i+4], []byte{40, 200, 90, 255})
		}
		out := firResize(src, 5, 4, name)
		for i := 0; i < len(out.pix); i += 4 {
			if !bytes.Equal(out.pix[i:i+4], []byte{40, 200, 90, 255}) {
				t.Fatalf("%s: pixel %d = %v", name, i/4, out.pix[i:i+4])
			}
		}
	}
}

// Alpha-zero pixels must not bleed colour into opaque neighbours: premultiplied
// resampling keeps the opaque colour where its alpha is 255.
func TestFirResizeKeepsOpaqueColourBesideTransparent(t *testing.T) {
	src := firImg{w: 4, h: 1, pix: []byte{
		10, 20, 30, 255,
		255, 255, 255, 0,
		10, 20, 30, 255,
		10, 20, 30, 255,
	}}
	out := firResize(src, 4, 1, "box")
	if !bytes.Equal(out.pix[0:4], []byte{10, 20, 30, 255}) {
		t.Fatalf("opaque pixel changed: %v", out.pix[0:4])
	}
}

// Nearest keeps source pixels as they are, including alpha (no premultiply step).
func TestFirNearestCopiesPixels(t *testing.T) {
	src := firImg{w: 2, h: 1, pix: []byte{1, 2, 3, 0, 9, 8, 7, 128}}
	out := firResize(src, 4, 1, "nearest")
	want := []byte{1, 2, 3, 0, 1, 2, 3, 0, 9, 8, 7, 128, 9, 8, 7, 128}
	if !bytes.Equal(out.pix, want) {
		t.Fatalf("got %v want %v", out.pix, want)
	}
}
