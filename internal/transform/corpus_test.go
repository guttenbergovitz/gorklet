package transform

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// update rewrites testdata/golden_pixels.txt. Run `go test -run Corpus -update`
// only after a change that is meant to alter output, and say so in the commit.
var update = flag.Bool("update", false, "rewrite the golden pixel digests")

var corpusLimits = Limits{MaxSourceDimension: 4096, MaxPixels: 1 << 24}

// alphaSource is a 96x64 gradient whose alpha runs from fully transparent to opaque.
func alphaSource() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 96, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 96; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 2), uint8(y * 4), uint8((x + y) * 2), uint8(x * 255 / 95)})
		}
	}
	return img
}

// blockSource is an 80x60 image of four flat colour blocks (a few distinct colours).
func blockSource() *image.NRGBA {
	cols := []color.NRGBA{{200, 30, 30, 255}, {30, 200, 30, 255}, {30, 30, 200, 255}, {240, 240, 60, 255}}
	img := image.NewNRGBA(image.Rect(0, 0, 80, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 80; x++ {
			img.SetNRGBA(x, y, cols[(x/40)+2*(y/30)])
		}
	}
	return img
}

// noiseSource is a 64x48 opaque image from a fixed linear congruential generator.
func noiseSource() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	seed := uint32(12345)
	next := func() uint8 {
		seed = seed*1664525 + 1013904223
		return uint8(seed >> 24)
	}
	for i := range img.Pix {
		if i%4 == 3 {
			img.Pix[i] = 255
		} else {
			img.Pix[i] = next()
		}
	}
	return img
}

// checkerWatermark is a 16x16 semi-transparent checker used as a watermark.
func checkerWatermark() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if (x/4+y/4)%2 == 0 {
				img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 230})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 0})
			}
		}
	}
	return img
}

type corpusCase struct {
	name string
	src  *image.NRGBA
	spec spec.Spec
	wm   *image.NRGBA
}

func corpusCases() []corpusCase {
	base := func(s spec.Spec) spec.Spec {
		s.Format = spec.PNG
		return s
	}
	return []corpusCase{
		{"alpha_lanczos_w40", alphaSource(), base(spec.Spec{W: 40, Filter: "lanczos"}), nil},
		{"alpha_box_w50", alphaSource(), base(spec.Spec{W: 50, Filter: "box"}), nil},
		{"alpha_catmullrom_up_w150", alphaSource(), base(spec.Spec{W: 150, Filter: "catmullrom"}), nil},
		{"alpha_nearest_33x20", alphaSource(), base(spec.Spec{W: 33, H: 20, Filter: "nearest"}), nil},
		{"alpha_gaussian_h30", alphaSource(), base(spec.Spec{H: 30, Filter: "gaussian"}), nil},
		{"noise_linear_w20", noiseSource(), base(spec.Spec{W: 20, Filter: "linear"}), nil},
		{"noise_rot90_fliph", noiseSource(), base(spec.Spec{Rotate: 90, Flip: spec.Flip("h")}), nil},
		{"block_grayscale_invert", blockSource(), base(spec.Spec{Filters: spec.Filters{Grayscale: true, Invert: true}}), nil},
		{"block_blur_sharpen_w40", blockSource(), base(spec.Spec{W: 40, Filters: spec.Filters{Blur: 10, Sharpen: 10}}), nil},
		{"noise_sepia_vignette", noiseSource(), base(spec.Spec{Filters: spec.Filters{Sepia: 60, Vignette: 40}}), nil},
		{"noise_duotone", noiseSource(), base(spec.Spec{Filters: spec.Filters{DuoDark: "112233", DuoLight: "ffaa00"}}), nil},
		{"alpha_watermark_w64", alphaSource(), base(spec.Spec{W: 64, Filter: "lanczos", Watermark: &spec.WatermarkSpec{Name: "checker", Pos: spec.Gravity{}, Opacity: 70, Scale: 30}}), checkerWatermark()},
	}
}

// pixelDigest decodes a PNG result and hashes its straight-alpha RGBA pixels.
func pixelDigest(t *testing.T, b []byte) string {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	n := toNRGBA(img)
	sum := sha256.Sum256(n.Pix)
	return fmt.Sprintf("%dx%d %s", n.Bounds().Dx(), n.Bounds().Dy(), hex.EncodeToString(sum[:]))
}

func TestCorpusPixelsMatchGolden(t *testing.T) {
	cases := corpusCases()
	got := make(map[string]string, len(cases))
	for _, c := range cases {
		res, err := Process(c.src, c.spec, c.wm, corpusLimits)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got[c.name] = pixelDigest(t, res.Bytes)
	}

	path := filepath.Join("testdata", "golden_pixels.txt")
	if *update {
		names := make([]string, 0, len(got))
		for n := range got {
			names = append(names, n)
		}
		sort.Strings(names)
		var b strings.Builder
		for _, n := range names {
			fmt.Fprintf(&b, "%s %s\n", n, got[n])
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden (run with -update to create): %v", err)
	}
	want := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		name, digest, ok := strings.Cut(line, " ")
		if !ok {
			t.Fatalf("bad golden line %q", line)
		}
		want[name] = digest
	}
	if len(want) != len(got) {
		t.Fatalf("golden has %d cases, test has %d", len(want), len(got))
	}
	for _, c := range cases {
		if want[c.name] != got[c.name] {
			t.Errorf("%s: pixels changed\n  want %s\n  got  %s", c.name, want[c.name], got[c.name])
		}
	}
}

// Geometry and inverting are exact involutions, independent of any golden file.
func TestCorpusInvariants(t *testing.T) {
	src := noiseSource()
	r4 := src
	for i := 0; i < 4; i++ {
		r4 = rotateCW(r4)
	}
	if !bytes.Equal(r4.Pix, src.Pix) {
		t.Error("four quarter turns are not the identity")
	}
	if !bytes.Equal(flip(flip(src, spec.Flip("h")), spec.Flip("h")).Pix, src.Pix) {
		t.Error("horizontal flip twice is not the identity")
	}
	inv := applyPixelFilters(applyPixelFilters(src, spec.Filters{Invert: true}), spec.Filters{Invert: true})
	if !bytes.Equal(inv.Pix, src.Pix) {
		t.Error("invert twice is not the identity")
	}
}
