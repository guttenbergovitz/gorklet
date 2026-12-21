package transform

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func decodeGIFNRGBA(t *testing.T, b []byte) *image.NRGBA {
	t.Helper()
	img, err := gif.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return toNRGBA(img)
}

// Up to 256 colours: the palette is exact, so opaque pixels decode unchanged,
// and alpha-0 pixels stay transparent.
func TestEncodeGIFExactPalette(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	colours := []color.NRGBA{{200, 30, 30, 255}, {30, 160, 60, 255}, {0, 0, 0, 0}}
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			src.SetNRGBA(x, y, colours[(x/4+y/4)%3])
		}
	}
	var buf bytes.Buffer
	if err := encodeGIF(&buf, src); err != nil {
		t.Fatal(err)
	}
	got := decodeGIFNRGBA(t, buf.Bytes())
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			want := colours[(x/4+y/4)%3]
			g := got.NRGBAAt(x, y)
			if want.A == 0 {
				if g.A != 0 {
					t.Fatalf("(%d,%d) alpha %d, want transparent", x, y, g.A)
				}
				continue
			}
			if g != want {
				t.Fatalf("(%d,%d) = %v, want %v", x, y, g, want)
			}
		}
	}
}

// More than 256 colours: NeuQuant maps every pixel to one of 256 palette entries,
// so the decoded image has at most 256 colours and no transparency it did not have.
func TestEncodeGIFNeuQuantPalette(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			src.SetNRGBA(x, y, color.NRGBA{uint8(x * 4), uint8(y * 4), uint8((x * y) & 0xff), 0xFF})
		}
	}
	var buf bytes.Buffer
	if err := encodeGIF(&buf, src); err != nil {
		t.Fatal(err)
	}
	got := decodeGIFNRGBA(t, buf.Bytes())
	colours := map[color.NRGBA]struct{}{}
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			colours[got.NRGBAAt(x, y)] = struct{}{}
			if got.NRGBAAt(x, y).A != 0xFF {
				t.Fatalf("(%d,%d) lost opacity", x, y)
			}
		}
	}
	if len(colours) > 256 || len(colours) < 2 {
		t.Fatalf("%d distinct colours", len(colours))
	}
}

// Alpha-0 pixels share one colour, as murklet's pass does.
func TestQuantizeGIFSharesTransparentColour(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{9, 9, 9, 0})
	src.SetNRGBA(1, 0, color.NRGBA{200, 1, 1, 0})
	src.SetNRGBA(2, 0, color.NRGBA{9, 9, 9, 0})
	// The second pixel's colour is replaced by the first one's, so one entry remains.
	pal, idx := quantizeGIF(src)
	if len(pal) != 1 {
		t.Fatalf("palette %d entries, want 1", len(pal))
	}
	if idx[0] != 0 || idx[1] != 0 || idx[2] != 0 {
		t.Fatalf("transparent pixels got indexes %v", idx)
	}
}
