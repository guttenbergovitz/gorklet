package gorklet

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

// animatedGIF returns an n-frame GIF of w x h, each frame a flat colour.
func animatedGIF(t *testing.T, n, w, h int) []byte {
	t.Helper()
	g := &gif.GIF{}
	for i := 0; i < n; i++ {
		img := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.RGBA{uint8(i * 8), 40, 90, 255}})
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 5)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Frames times (source + output) pixels is the server's cost model. A library
// caller must not be able to exceed the decoded budget through animation.
func TestAnimationOverDecodedBudgetIsRefused(t *testing.T) {
	src := animatedGIF(t, 30, 200, 100)
	lim := DefaultLimits()
	lim.MaxDecodedBytes = 1 << 20
	if _, err := Transform(src, "f=gif&w=100", lim); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	if _, err := Transform(src, "f=gif&w=100", DefaultLimits()); err != nil {
		t.Fatalf("default budget refused a small animation: %v", err)
	}
}
