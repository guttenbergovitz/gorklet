package plan

import (
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

func TestFormatPermittedFollowsAllowedFormats(t *testing.T) {
	open := Plan{}
	if !open.FormatPermitted(spec.GIF) {
		t.Error("no allowed_formats: every format is permitted")
	}
	restricted := Plan{allowed: []spec.Format{spec.WebP}}
	if !restricted.FormatPermitted(spec.WebP) {
		t.Error("webp is listed and must be permitted")
	}
	if restricted.FormatPermitted(spec.GIF) {
		t.Error("gif is not listed and must be refused")
	}
}
