package plan

import (
	"net/url"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
)

// A bare request is the only one that passthrough may return unchanged. Anything
// that transforms the image, including a preset or a watermark, must be honoured.
func TestTransformedFlag(t *testing.T) {
	cfg := config.Default()
	w := 300
	cfg.Presets = map[string]config.Preset{"thumb": {Width: &w}}
	cfg.Watermarks = map[string]string{"brand": "brand.png"}
	cases := []struct {
		name string
		q    string
		want bool
	}{
		{"bare", "url=a.gif", false},
		{"width", "url=a.gif&w=100", true},
		{"format only", "url=a.gif&f=png", false},
		{"filter", "url=a.gif&grayscale=true", true},
		{"preset", "url=a.gif&preset=thumb", true},
		{"watermark", "url=a.gif&watermark=brand", true},
	}
	for _, tc := range cases {
		p, err := Resolve(cfg, mustQuery(t, tc.q), "")
		if err != nil {
			t.Fatalf("%s: Resolve: %v", tc.name, err)
		}
		if p.Transformed != tc.want {
			t.Errorf("%s: Transformed = %v, want %v", tc.name, p.Transformed, tc.want)
		}
	}
}

func mustQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	q, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	return q
}
