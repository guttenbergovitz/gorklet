package transform

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// A tall source with a large width request has an aspect-ratio output height that
// the request never bounds. The output guard must refuse it before any output pixels
// are allocated.
func TestProcessRefusesOutputAboveMaxPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 100, 10000))
	s := spec.Default()
	s.W = 8192
	_, err := Process(src, s, nil, Limits{MaxSourceDimension: 16384, MaxPixels: 50_000_000})
	if !errors.Is(err, ErrTooManyPixels) {
		t.Fatalf("want ErrTooManyPixels, got %v", err)
	}
}

// The same request is accepted when the output fits the budget.
func TestProcessAcceptsOutputWithinMaxPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 100, 10000))
	s := spec.Default()
	s.W = 8
	s.Format = spec.PNG
	res, err := Process(src, s, nil, Limits{MaxSourceDimension: 16384, MaxPixels: 50_000_000})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Width != 8 || res.Height != 800 {
		t.Fatalf("got %dx%d, want 8x800", res.Width, res.Height)
	}
}

// A source axis above MaxSourceDimension is refused even when its pixel count fits.
func TestGuardHeaderRefusesAxisAboveMaxSourceDimension(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 5000))); err != nil {
		t.Fatal(err)
	}
	err := GuardHeader(buf.Bytes(), Limits{MaxSourceDimension: 4096, MaxPixels: 1 << 30})
	if !errors.Is(err, ErrTooManyPixels) {
		t.Fatalf("want ErrTooManyPixels for 1x5000 with max 4096, got %v", err)
	}
	if err := GuardHeader(buf.Bytes(), Limits{MaxSourceDimension: 5000, MaxPixels: 1 << 30}); err != nil {
		t.Fatalf("1x5000 with max 5000 should pass, got %v", err)
	}
}
