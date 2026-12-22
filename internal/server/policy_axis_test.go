package server

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
)

// The origin's max_target_dimension applies to every output axis, including the one
// the aspect ratio derives. A 100x10000 source at w=50 gives 50x5000: under the global
// cap, over the policy cap of 1000, so it must be refused.
func TestPolicyCapAppliesToDerivedAxis(t *testing.T) {
	s, root := newTestServer(t, "", "", false)
	img := image.NewNRGBA(image.Rect(0, 0, 100, 10000))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tall.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	capped := 1000
	s.cfg.Origins.Local.Policy.MaxTargetDimension = &capped
	s.cfg.Limits.MaxTargetDimension = 16384
	h := s.Handler()

	rec := get(t, h, "/load?url=tall.png&w=50&f=png", nil)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("derived axis 5000 under policy cap 1000: status %d, want 413", rec.Code)
	}
	ok := get(t, h, "/load?url=tall.png&w=50&h=500&f=png", nil)
	if ok.Code != http.StatusOK {
		t.Fatalf("within cap: status %d", ok.Code)
	}
}

// libwebp cannot encode an axis above 16383. A WebP request whose derived axis is
// larger must be refused as too large (413) before encoding, not fail inside the
// encoder as a 500. PNG takes the same geometry.
func TestWebPAxisLimitIsRefusedBeforeEncoding(t *testing.T) {
	root := t.TempDir()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "thin.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Origins.Local.Root = root
	cfg.Cache.Dir = t.TempDir()
	cfg.Limits.MaxTargetDimension = 16384
	cfg.Limits.MaxDecodedPixels = 200_000_000
	cfg.Limits.MaxInFlightDecodedBytes = 4 << 30
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	if rec := get(t, h, "/load?url=thin.png&h=16384&f=webp", nil); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("webp axis 16384: status %d, want 413", rec.Code)
	}
	if rec := get(t, h, "/load?url=thin.png&h=16384&f=png", nil); rec.Code != http.StatusOK {
		t.Fatalf("png axis 16384: status %d, want 200", rec.Code)
	}
}
