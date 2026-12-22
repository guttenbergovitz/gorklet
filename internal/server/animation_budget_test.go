package server

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
)

func TestAnimationResizeOutputOverBudgetIs413(t *testing.T) {
	s, root := newTestServer(t, "", "", false)
	if err := os.WriteFile(filepath.Join(root, "anim.gif"), animatedGIF(t, 10), 0o644); err != nil {
		t.Fatal(err)
	}
	s.cfg.Limits.AnimationPolicy = config.AnimationResize
	// A tiny source upscaled to 8192 wide: ten frames of output exceed the
	// decoded budget, so the request is refused as too large, not as busy.
	rec := get(t, s.Handler(), "/load?url=anim.gif&w=8192&f=gif", nil)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d, want 413", rec.Code)
	}
}
