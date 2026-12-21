package plan

import (
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// The cases mirror murklet's negotiate.rs unit tests, so the port is checked
// against the same expectations.
func TestNegotiateMatchesMurklet(t *testing.T) {
	chrome := "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8"
	cases := []struct {
		name    string
		accept  string
		allowed []spec.Format
		want    spec.Format
	}{
		{"browser prefers avif", chrome, nil, spec.AVIF},
		{"webp, png tie goes to webp", "image/webp,image/png,image/svg+xml,image/*;q=0.8,*/*;q=0.5", nil, spec.WebP},
		{"higher q wins", "image/webp;q=0.5, image/jpeg;q=0.9", nil, spec.JPEG},
		{"avif and webp excluded by q=0", "image/avif;q=0, image/webp;q=0, image/png;q=0.8", nil, spec.PNG},
		{"all zero falls back to jpeg", "image/webp;q=0, image/jpeg;q=0, image/png;q=0", nil, spec.JPEG},
		{"no header", "", nil, spec.JPEG},
		{"wildcard only", "*/*", nil, spec.JPEG},
		{"unknown type", "image/heic", nil, spec.JPEG},
		{"malformed q ignores the entry", "image/webp;q=invalid, image/png", nil, spec.PNG},
		{"allowlist constrains", "image/avif,image/webp,image/jpeg", []spec.Format{spec.WebP, spec.JPEG}, spec.WebP},
		{"no header, first allowed", "", []spec.Format{spec.WebP, spec.AVIF}, spec.WebP},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Negotiate(c.accept, c.allowed); got != c.want {
				t.Errorf("Negotiate(%q, %v) = %s, want %s", c.accept, c.allowed, got, c.want)
			}
		})
	}
}
