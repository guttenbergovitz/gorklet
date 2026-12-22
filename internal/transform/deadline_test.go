package transform

import (
	"errors"
	"image"
	"testing"
	"time"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// A transform that starts after its deadline is refused before resizing or
// encoding, so a slow request releases its gate slot instead of running on.
func TestProcessRefusesAfterDeadline(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	lim := Limits{MaxSourceDimension: 1000, MaxPixels: 1 << 20, MaxTargetDimension: 1000,
		Deadline: time.Now().Add(-time.Second)}
	_, err := Process(src, spec.Spec{Format: spec.PNG, W: 10}, nil, lim)
	if !errors.Is(err, ErrDeadline) {
		t.Fatalf("err = %v, want ErrDeadline", err)
	}
}
