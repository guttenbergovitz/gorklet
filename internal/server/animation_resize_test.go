package server

import (
	"bytes"
	"image/gif"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
)

func TestAnimationResizeKeepsEveryFrame(t *testing.T) {
	s, root := newTestServer(t, "", "", false)
	if err := os.WriteFile(filepath.Join(root, "anim.gif"), animatedGIF(t, 3), 0o644); err != nil {
		t.Fatal(err)
	}
	s.cfg.Limits.AnimationPolicy = config.AnimationResize
	rec := get(t, s.Handler(), "/load?url=anim.gif&w=10&f=gif", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/gif" {
		t.Fatalf("status %d type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	g, err := gif.DecodeAll(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3 {
		t.Fatalf("frames = %d, want 3", len(g.Image))
	}
	if b := g.Image[0].Bounds(); b.Dx() != 10 {
		t.Fatalf("frame width = %d, want 10", b.Dx())
	}
}

func TestAnimationResizeOtherFormatKeepsFirstFrame(t *testing.T) {
	s, root := newTestServer(t, "", "", false)
	if err := os.WriteFile(filepath.Join(root, "anim.gif"), animatedGIF(t, 3), 0o644); err != nil {
		t.Fatal(err)
	}
	s.cfg.Limits.AnimationPolicy = config.AnimationResize
	rec := get(t, s.Handler(), "/load?url=anim.gif&f=png", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("status %d type %q, want first frame as PNG", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestAnimationResizeRefusesTooManyFrames(t *testing.T) {
	s, root := newTestServer(t, "", "", false)
	if err := os.WriteFile(filepath.Join(root, "anim.gif"), animatedGIF(t, 4), 0o644); err != nil {
		t.Fatal(err)
	}
	s.cfg.Limits.AnimationPolicy = config.AnimationResize
	s.cfg.Limits.MaxAnimationFrames = 3
	rec := get(t, s.Handler(), "/load?url=anim.gif&w=10&f=gif", nil)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d, want 413", rec.Code)
	}
}
