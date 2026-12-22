package server

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/sign"
)

func newTestServer(t *testing.T, secret, token string, negotiate bool) (*Server, string) {
	t.Helper()
	root := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for x := range 40 {
		for y := range 20 {
			img.Set(x, y, color.NRGBA{R: uint8(x * 6), G: uint8(y * 12), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sample.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Origins.Local.Root = root
	cfg.Cache.Dir = t.TempDir()
	cfg.Limits.MaxInputBytes = 1 << 20
	cfg.Cache.MaxEntryBytes = 1 << 20
	cfg.Server.SigningSecret = secret
	cfg.Server.CleanupToken = token
	cfg.Server.AcceptNegotiation = negotiate
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s, root
}

func get(t *testing.T, h http.Handler, target string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestLoadResizesAndCaches(t *testing.T) {
	s, _ := newTestServer(t, "", "", false)
	h := s.Handler()

	rec := get(t, h, "/load?url=sample.png&w=20&f=png", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Cache") != "MISS" || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("headers: %v", rec.Header())
	}
	cfg, err := png.DecodeConfig(rec.Body)
	if err != nil || cfg.Width != 20 || cfg.Height != 10 {
		t.Fatalf("want 20x10 (aspect kept), got %+v err %v", cfg, err)
	}

	rec2 := get(t, h, "/load?url=sample.png&w=20&f=png", nil)
	if rec2.Header().Get("X-Cache") != "HIT" {
		t.Fatalf("second request should be HIT")
	}
	etag := rec2.Header().Get("ETag")
	rec3 := get(t, h, "/load?url=sample.png&w=20&f=png", map[string]string{"If-None-Match": etag})
	if rec3.Code != http.StatusNotModified {
		t.Fatalf("want 304, got %d", rec3.Code)
	}
}

func TestLoadEncodesAllFormats(t *testing.T) {
	s, _ := newTestServer(t, "", "", false)
	h := s.Handler()
	for _, f := range []string{"jpg", "png", "gif", "webp", "avif"} {
		rec := get(t, h, "/load?url=sample.png&w=16&f="+f, nil)
		if rec.Code != http.StatusOK {
			t.Errorf("f=%s: status %d: %s", f, rec.Code, rec.Body.String())
		}
	}
}

func TestLoadErrors(t *testing.T) {
	s, root := newTestServer(t, "", "", false)
	h := s.Handler()
	if err := os.WriteFile(filepath.Join(root, "bad.png"), []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := map[string]int{
		"/load":                               400,
		"/load?url=sample.png&w=9000":         400,
		"/load?url=sample.png&q=0":            400,
		"/load?url=sample.png&f=bmp":          400,
		"/load?url=sample.png&filter=bogus":   400,
		"/load?url=../etc/passwd":             400,
		"/load?url=%2Fetc%2Fpasswd":           400,
		"/load?url=missing.png":               404,
		"/load?url=bad.png":                   415,
		"/load?url=https://example.com/a.png": 403,
	}
	for target, want := range cases {
		if got := get(t, h, target, nil).Code; got != want {
			t.Errorf("%s: want %d got %d", target, want, got)
		}
	}
}

func TestSymlinkEscapeRejected(t *testing.T) {
	s, root := newTestServer(t, "", "", false)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(root, "link.png")); err != nil {
		t.Skip("symlinks unsupported:", err)
	}
	if code := get(t, s.Handler(), "/load?url=link.png", nil).Code; code != http.StatusForbidden {
		t.Fatalf("symlink escape: want 403 got %d", code)
	}
}

func TestSigning(t *testing.T) {
	s, _ := newTestServer(t, "topsecret", "", false)
	h := s.Handler()
	q := "url=sample.png&w=10&f=png"
	if code := get(t, h, "/load?"+q, nil).Code; code != http.StatusUnauthorized {
		t.Fatalf("unsigned: want 401 got %d", code)
	}
	sig, err := sign.Sign([]byte("topsecret"), q)
	if err != nil {
		t.Fatal(err)
	}
	if code := get(t, h, "/load?"+q+"&sig="+sig, nil).Code; code != http.StatusOK {
		t.Fatalf("signed: want 200 got %d", code)
	}
	if code := get(t, h, "/load?"+q+"&sig="+strings.Repeat("0", 64), nil).Code; code != http.StatusUnauthorized {
		t.Fatalf("bad sig: want 401 got %d", code)
	}
}

func TestCleanup(t *testing.T) {
	s, _ := newTestServer(t, "", "tok", false)
	h := s.Handler()
	get(t, h, "/load?url=sample.png&w=10&f=png", nil)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/cache/cleanup", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: want 401 got %d", rec.Code)
	}
	req = httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/cache/cleanup", nil)
	req.Header.Set("X-Cache-Cleanup-Token", "tok")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "Cache cleaned successfully" {
		t.Fatalf("cleanup: %d %q", rec.Code, rec.Body.String())
	}
	if get(t, h, "/load?url=sample.png&w=10&f=png", nil).Header().Get("X-Cache") != "MISS" {
		t.Fatal("entry should be gone after cleanup")
	}
}

func TestPurgeSourceRemovesOnlyThatSource(t *testing.T) {
	s, root := newTestServer(t, "", "tok", false)
	h := s.Handler()
	if err := os.WriteFile(filepath.Join(root, "other.png"), mustPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	get(t, h, "/load?url=sample.png&w=10&f=png", nil)
	get(t, h, "/load?url=sample.png&w=20&f=png", nil)
	get(t, h, "/load?url=other.png&w=10&f=png", nil)

	post := func(target, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, target, nil)
		if token != "" {
			req.Header.Set("X-Cache-Cleanup-Token", token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := post("/cache/purge?url=sample.png", ""); rec.Code != http.StatusUnauthorized || rec.Body.String() != "unauthorised" {
		t.Fatalf("no token: %d %q", rec.Code, rec.Body.String())
	}
	if rec := post("/cache/purge", "tok"); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing url: want 400 got %d", rec.Code)
	}
	rec := post("/cache/purge?url=sample.png", "tok")
	if rec.Code != http.StatusOK || rec.Body.String() != "Purged 2 cached entries for source" {
		t.Fatalf("purge: %d %q", rec.Code, rec.Body.String())
	}
	if get(t, h, "/load?url=other.png&w=10&f=png", nil).Header().Get("X-Cache") != "HIT" {
		t.Fatal("other source must stay cached")
	}
	if get(t, h, "/load?url=sample.png&w=10&f=png", nil).Header().Get("X-Cache") != "MISS" {
		t.Fatal("purged source must miss")
	}
	if rec := post("/cache/cleanup?url=other.png", "tok"); rec.Body.String() != "Purged 1 cached entries for source" {
		t.Fatalf("cleanup with url: %q", rec.Body.String())
	}
}

func mustPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDiagnosticHeadersOnMissOnly(t *testing.T) {
	s, _ := newTestServer(t, "", "", false)
	s.cfg.Server.DiagnosticHeaders = true
	h := s.Handler()

	miss := get(t, h, "/load?url=sample.png&w=20&f=png", nil)
	if miss.Header().Get("X-Cache") != "MISS" {
		t.Fatalf("first request: %s", miss.Header().Get("X-Cache"))
	}
	if miss.Header().Get("X-Original-Width") != "40" || miss.Header().Get("X-Processed-Width") != "20" {
		t.Fatalf("dimensions: %v", miss.Header())
	}
	if miss.Header().Get("X-Format") != "png" || miss.Header().Get("X-Resize-Filter") != "lanczos (auto-selected)" {
		t.Fatalf("format or filter: %v", miss.Header())
	}
	if miss.Header().Get("X-Quality") != "75" {
		t.Fatalf("quality: %s", miss.Header().Get("X-Quality"))
	}

	hit := get(t, h, "/load?url=sample.png&w=20&f=png", nil)
	if hit.Header().Get("X-Cache") != "HIT" || hit.Header().Get("X-Original-Width") != "" {
		t.Fatalf("hit must carry no diagnostics: %v", hit.Header())
	}
}

func TestSizeReduction(t *testing.T) {
	cases := map[[2]int]string{{0, 0}: "0.00%", {1000, 250}: "75.00%", {100, 150}: "-50.00%"}
	for in, want := range cases {
		if got := sizeReduction(in[0], in[1]); got != want {
			t.Errorf("sizeReduction(%d,%d) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestAcceptNegotiation(t *testing.T) {
	s, _ := newTestServer(t, "", "", true)
	h := s.Handler()
	rec := get(t, h, "/load?url=sample.png&w=10", map[string]string{"Accept": "image/webp,image/*;q=0.8"})
	if rec.Header().Get("Content-Type") != "image/webp" || rec.Header().Get("Vary") != "Accept" {
		t.Fatalf("want webp + Vary, got %v", rec.Header())
	}
	rec = get(t, h, "/load?url=sample.png&w=10&f=png", map[string]string{"Accept": "image/webp"})
	if rec.Header().Get("Vary") != "" {
		t.Fatal("explicit f must not emit Vary")
	}
}

func TestAnimationPassthroughServesOriginal(t *testing.T) {
	s, root := newTestServer(t, "", "", false)
	gifBytes := animatedGIF(t, 3)
	if err := os.WriteFile(filepath.Join(root, "anim.gif"), gifBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	s.cfg.Limits.AnimationPolicy = config.AnimationPassthrough
	h := s.Handler()

	// A bare request returns the animation unchanged and caches it under its own key.
	miss := get(t, h, "/load?url=anim.gif&f=gif", nil)
	if miss.Code != http.StatusOK || miss.Header().Get("Content-Type") != "image/gif" {
		t.Fatalf("passthrough: status %d type %q", miss.Code, miss.Header().Get("Content-Type"))
	}
	if !bytes.Equal(miss.Body.Bytes(), gifBytes) {
		t.Fatal("passthrough must return the original bytes")
	}
	if miss.Header().Get("X-Cache") != "MISS" {
		t.Fatalf("first request: %s", miss.Header().Get("X-Cache"))
	}
	hit := get(t, h, "/load?url=anim.gif&f=gif", nil)
	if hit.Header().Get("X-Cache") != "HIT" || !bytes.Equal(hit.Body.Bytes(), gifBytes) {
		t.Fatalf("bare request after passthrough: %s", hit.Header().Get("X-Cache"))
	}
	// A transforming request is honoured: it must not receive the original bytes, and it
	// must not reuse the bare request's cache entry (the cache-poisoning case).
	resized := get(t, h, "/load?url=anim.gif&w=4&f=png", nil)
	if resized.Header().Get("Content-Type") != "image/png" || bytes.Equal(resized.Body.Bytes(), gifBytes) {
		t.Fatalf("transforming request was passed through: type %q", resized.Header().Get("Content-Type"))
	}
	again := get(t, h, "/load?url=anim.gif&w=4&f=gif", nil)
	if bytes.Equal(again.Body.Bytes(), gifBytes) {
		t.Fatal("w=4 request was answered with the bare passthrough entry")
	}
}

func TestAnimationFirstFrameIsDefault(t *testing.T) {
	s, root := newTestServer(t, "", "", false)
	if err := os.WriteFile(filepath.Join(root, "anim.gif"), animatedGIF(t, 3), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := get(t, s.Handler(), "/load?url=anim.gif&f=png", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("first_frame: status %d type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}
