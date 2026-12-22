package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
)

// With metrics_token set, /metrics needs the matching Bearer token. Without a token the
// endpoint stays open, as before, so existing scrapers keep working.
func TestMetricsRequireTokenWhenConfigured(t *testing.T) {
	cfg := config.Default()
	cfg.Origins.Local.Root = t.TempDir()
	cfg.Cache.Dir = t.TempDir()
	cfg.Server.MetricsEnabled = true
	cfg.Server.MetricsToken = "s3cret-metrics"
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()

	do := func(auth string) int {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/metrics", nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := do(""); got != http.StatusUnauthorized {
		t.Fatalf("no token: status %d, want 401", got)
	}
	if got := do("Bearer wrong"); got != http.StatusUnauthorized {
		t.Fatalf("wrong token: status %d, want 401", got)
	}
	if got := do("Bearer s3cret-metrics"); got != http.StatusOK {
		t.Fatalf("right token: status %d, want 200", got)
	}
}

func TestMetricsOpenWithoutToken(t *testing.T) {
	cfg := config.Default()
	cfg.Origins.Local.Root = t.TempDir()
	cfg.Cache.Dir = t.TempDir()
	cfg.Server.MetricsEnabled = true
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("no token configured: status %d, want 200", rec.Code)
	}
}
