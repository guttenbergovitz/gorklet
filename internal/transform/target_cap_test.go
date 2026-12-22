package transform

import (
	"errors"
	"image"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// A request that resizes must not produce an axis above max_target_dimension,
// even when only one axis is given and the other follows the aspect ratio.
func TestResizeRefusesDerivedAxisOverTargetCap(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 100, 10000))
	lim := Limits{MaxSourceDimension: 16384, MaxPixels: 50_000_000, MaxTargetDimension: 8192}
	if _, err := Process(src, spec.Spec{W: 500, Format: spec.PNG}, nil, lim); !errors.Is(err, ErrTooManyPixels) {
		t.Fatalf("err = %v, want ErrTooManyPixels", err)
	}
}

// Without a resize request the output is the source, and the cap does not apply.
func TestUnresizedOriginalIsNotCapped(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 100, 10000))
	lim := Limits{MaxSourceDimension: 16384, MaxPixels: 50_000_000, MaxTargetDimension: 8192}
	if _, err := Process(src, spec.Spec{Format: spec.PNG}, nil, lim); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
}
