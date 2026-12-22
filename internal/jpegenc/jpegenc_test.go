package jpegenc

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"testing"
)

func TestZigzagIsPermutation(t *testing.T) {
	seen := [64]bool{}
	for _, n := range zigzag {
		if seen[n] {
			t.Fatalf("index %d repeated", n)
		}
		seen[n] = true
	}
}

// psnr between two RGBA images over RGB channels.
func psnr(a, b *image.RGBA) float64 {
	var se float64
	n := 0
	for i := 0; i < len(a.Pix); i += 4 {
		for c := 0; c < 3; c++ {
			d := float64(a.Pix[i+c]) - float64(b.Pix[i+c])
			se += d * d
			n++
		}
	}
	mse := se / float64(n)
	if mse == 0 {
		return math.Inf(1)
	}
	return 10 * math.Log10(255*255/mse)
}

func gradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// smooth colour fields: photo-like, so the round trip is meaningful
			img.SetRGBA(x, y, color.RGBA{uint8(x * 255 / (w - 1)), uint8(y * 255 / (h - 1)), uint8(128 + 60*math.Sin(float64(x+y)/9)), 255})
		}
	}
	return img
}

// The output must be a valid JPEG that Go's decoder reads, with 1x1 sampling for
// all three components (4:4:4).
func TestOutputDecodesAndIs444(t *testing.T) {
	src := gradient(37, 21) // not a multiple of 8, to exercise edge padding
	var buf bytes.Buffer
	if err := Encode(&buf, src, 90); err != nil {
		t.Fatal(err)
	}
	dec, err := jpeg.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dec.Bounds() != src.Bounds() {
		t.Fatalf("bounds %v, want %v", dec.Bounds(), src.Bounds())
	}
	if !sof0Is444(buf.Bytes()) {
		t.Fatal("SOF0 does not declare 1x1 sampling for every component")
	}
}

func sof0Is444(d []byte) bool {
	for i := 0; i+1 < len(d); i++ {
		if d[i] == 0xFF && d[i+1] == 0xC0 {
			nc := int(d[i+9])
			for k := 0; k < nc; k++ {
				if d[i+11+3*k] != 0x11 {
					return false
				}
			}
			return true
		}
	}
	return false
}

// At quality 90 the round trip must be close to the source, which shows the
// DCT, quantisation and Huffman coding are consistent.
func TestRoundTripQuality(t *testing.T) {
	src := gradient(64, 48)
	var buf bytes.Buffer
	if err := Encode(&buf, src, 90); err != nil {
		t.Fatal(err)
	}
	dec, err := jpeg.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	got := image.NewRGBA(dec.Bounds())
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			r, g, b, _ := dec.At(x, y).RGBA()
			got.SetRGBA(x, y, color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255})
		}
	}
	if p := psnr(src, got); p < 40 {
		t.Fatalf("PSNR %.2f dB at quality 90, want >= 40", p)
	}
}
