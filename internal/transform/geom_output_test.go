package transform

import (
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

func TestOutputSizeFollowsRotation(t *testing.T) {
	s := spec.Spec{W: 100}
	if w, h := OutputSize(100, 50, s); w != 100 || h != 50 {
		t.Fatalf("unrotated = %dx%d, want 100x50", w, h)
	}
	s.Rotate = 90
	if w, h := OutputSize(100, 50, s); w != 100 || h != 200 {
		t.Fatalf("rotated 90 = %dx%d, want 100x200", w, h)
	}
}
