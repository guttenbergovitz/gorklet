package transform

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// benchSource builds the 1600x900 JPEG that murklet's engine_resize benchmark
// uses, from the same pixel formula, so the two runs resample the same content.
// Encoders differ, so the decode cost is not identical; see PLAN.md.
func benchSource(b *testing.B) []byte {
	b.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 1600, 900))
	for y := 0; y < 900; y++ {
		for x := 0; x < 1600; x++ {
			img.Set(x, y, color.NRGBA{
				R: uint8((x*7 + y*3) % 256),
				G: uint8((x*5 + y*11) % 256),
				B: uint8((x*13 + y*17) % 256),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		b.Fatal(err)
	}
	return buf.Bytes()
}

// BenchmarkTransform1600x900To800w mirrors murklet's engine_1600x900_to_800w
// group: decode, resize to 800 wide and encode, per filter and output format.
func BenchmarkTransform1600x900To800w(b *testing.B) {
	src := benchSource(b)
	cases := []struct {
		name string
		s    spec.Spec
	}{
		{"jpeg_lanczos", spec.Spec{W: 800, Q: 80, Format: spec.JPEG, Filter: "lanczos"}},
		{"jpeg_linear", spec.Spec{W: 800, Q: 80, Format: spec.JPEG, Filter: "linear"}},
		{"webp_lanczos", spec.Spec{W: 800, Q: 80, Format: spec.WebP, Filter: "lanczos"}},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				img, err := Decode(src, Limits{MaxSourceDimension: 16384, MaxPixels: 50_000_000})
				if err != nil {
					b.Fatal(err)
				}
				if _, err := Process(img, c.s, nil, Limits{MaxSourceDimension: 16384, MaxPixels: 50_000_000}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
