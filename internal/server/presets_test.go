package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
)

func presetServer(t *testing.T) *Server {
	t.Helper()
	s, _ := newTestServer(t, "", "", false)
	cfg := s.cfg
	w, f := 20, "png"
	cfg.Presets = map[string]config.Preset{"thumb": {Width: &w, Format: &f}}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPresetAppliesAndQueryOverrides(t *testing.T) {
	h := presetServer(t).Handler()

	// Preset alone: width 20, format png.
	rec := get(t, h, "/load?url=sample.png&preset=thumb", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("preset: %d %v", rec.Code, rec.Header())
	}
	// Explicit f overrides the preset format.
	rec = get(t, h, "/load?url=sample.png&preset=thumb&f=webp", nil)
	if rec.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("override f: got %s", rec.Header().Get("Content-Type"))
	}
	// Explicit w overrides the preset width; the preset height is kept (0 = unset).
	rec = get(t, h, "/load?url=sample.png&preset=thumb&w=8&f=png", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("override w: %d", rec.Code)
	}
}

func TestUnknownPresetIs400(t *testing.T) {
	if code := get(t, presetServer(t).Handler(), "/load?url=sample.png&preset=nope", nil).Code; code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", code)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	h := presetServer(t).Handler()
	get(t, h, "/load?url=sample.png&w=10&f=png", nil)
	get(t, h, "/load?url=missing.png", nil)

	body := get(t, h, "/metrics", nil).Body.String()
	for _, want := range []string{
		`gorklet_load_requests_total{cache="miss",status="200"} 1`,
		`gorklet_load_requests_total{cache="none",status="4xx"} 1`,
		`gorklet_transforms_total{origin="local",format="png"} 1`,
		`gorklet_transform_duration_seconds_count 1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics missing %q\n%s", want, body)
		}
	}
}
