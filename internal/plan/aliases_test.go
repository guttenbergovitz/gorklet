package plan

import (
	"errors"
	"net/url"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
)

// murklet's serde aliases feed the same fields as the canonical names, so an
// alias is an ad-hoc override too: presets_only must refuse it.
func TestPresetsOnlyRefusesOverrideAliases(t *testing.T) {
	cfg := config.Default()
	cfg.Origins.Local.Policy.PresetsOnly = true
	w := 300
	cfg.Presets = map[string]config.Preset{"thumb": {Width: &w}}
	values := map[string]string{
		"mono": "ff0000", "monochrome": "ff0000", "watermark": "brand",
		"greyscale": "1", "negative": "1",
	}
	for key, val := range values {
		q := url.Values{"url": {"photo.jpg"}, "preset": {"thumb"}, key: {val}}
		if _, err := Resolve(cfg, q, ""); !errors.Is(err, ErrForbidden) {
			t.Errorf("%s: err = %v, want ErrForbidden", key, err)
		}
	}
}

// greyscale and negative are murklet's aliases of grayscale and invert.
func TestFilterAliasesApplyToCanonicalFields(t *testing.T) {
	cfg := config.Default()
	p, err := Resolve(cfg, url.Values{"url": {"photo.jpg"}, "f": {"png"}, "greyscale": {"1"}, "negative": {"1"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Spec.Filters.Grayscale || !p.Spec.Filters.Invert {
		t.Fatalf("grayscale=%v invert=%v, want both true", p.Spec.Filters.Grayscale, p.Spec.Filters.Invert)
	}
}
