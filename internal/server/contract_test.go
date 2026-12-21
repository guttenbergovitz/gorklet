package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// contract is the subset of contracts/openapi.yaml the test reads.
type contract struct {
	Paths map[string]map[string]struct {
		Responses map[string]response `yaml:"responses"`
	} `yaml:"paths"`
	Components struct {
		Responses map[string]response `yaml:"responses"`
	} `yaml:"components"`
}

type response struct {
	Ref     string         `yaml:"$ref"`
	Headers map[string]any `yaml:"headers"`
	Content map[string]any `yaml:"content"`
}

func loadContract(t *testing.T) contract {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "contracts", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var c contract
	if err := yaml.Unmarshal(data, &c); err != nil {
		t.Fatalf("openapi.yaml: %v", err)
	}
	return c
}

// resolve follows a $ref to components/responses, which is the only kind used.
func (c contract) resolve(r response) response {
	if name, ok := strings.CutPrefix(r.Ref, "#/components/responses/"); ok {
		return c.Components.Responses[name]
	}
	return r
}

// mediaMatches reports whether the response Content-Type satisfies a documented
// key: same media type, and every parameter the key names is present.
func mediaMatches(key, got string) bool {
	keyParts := strings.Split(key, ";")
	if !strings.EqualFold(strings.TrimSpace(keyParts[0]), strings.TrimSpace(strings.Split(got, ";")[0])) {
		return false
	}
	for _, p := range keyParts[1:] {
		if !strings.Contains(strings.ReplaceAll(got, " ", ""), strings.ReplaceAll(strings.TrimSpace(p), " ", "")) {
			return false
		}
	}
	return true
}

// checkResponse fails the test when the status, content type or a required
// header is not documented for this operation.
func checkResponse(t *testing.T, c contract, method, path string, rec *httptest.ResponseRecorder) {
	t.Helper()
	op, ok := c.Paths[path][strings.ToLower(method)]
	if !ok {
		t.Fatalf("%s %s is not in the contract", method, path)
	}
	code := strconv.Itoa(rec.Code)
	r, ok := op.Responses[code]
	if !ok {
		t.Fatalf("%s %s: status %s is not documented (body %q)", method, path, code, rec.Body.String())
	}
	r = c.resolve(r)

	if len(r.Content) > 0 {
		got := rec.Header().Get("Content-Type")
		matched := false
		for key := range r.Content {
			if mediaMatches(key, got) {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("%s %s %s: Content-Type %q not in %v", method, path, code, got, keysOf(r.Content))
		}
	}

	// Headers the contract marks as always present. Diagnostic headers are
	// optional (server.diagnostic_headers), so they are not required here.
	var required []string
	switch {
	case path == "/load" && (code == "200" || code == "304"):
		required = []string{"ETag", "Cache-Control", "X-Cache"}
	case code == "400" || code == "401" || code == "403" || code == "404" || code == "415":
		required = []string{"X-Content-Type-Options"}
	}
	for _, h := range required {
		if _, documented := r.Headers[h]; !documented {
			t.Errorf("%s %s %s: contract has no header %s, test expects it", method, path, code, h)
		}
		if rec.Header().Get(h) == "" {
			t.Errorf("%s %s %s: header %s missing", method, path, code, h)
		}
	}
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func do(t *testing.T, h http.Handler, method, target string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, target, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestResponsesMatchContract drives the real handlers through every documented
// status the test can reach, and checks status, content type and headers
// against contracts/openapi.yaml. Codes that need a fault injection (413, 500,
// 502, 503 under load, 504) are covered by their own tests.
func TestResponsesMatchContract(t *testing.T) {
	c := loadContract(t)

	plain, root := newTestServer(t, "", "tok", false)
	if err := os.WriteFile(filepath.Join(root, "bad.png"), []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := plain.Handler()

	ok := do(t, h, http.MethodGet, "/load?url=sample.png&w=20&f=png", nil)
	checkResponse(t, c, http.MethodGet, "/load", ok)
	if ok.Code != http.StatusOK {
		t.Fatalf("setup request: %d", ok.Code)
	}
	checkResponse(t, c, http.MethodGet, "/load", do(t, h, http.MethodGet, "/load?url=sample.png&w=20&f=png",
		map[string]string{"If-None-Match": ok.Header().Get("ETag")}))

	checkResponse(t, c, http.MethodGet, "/healthz", do(t, h, http.MethodGet, "/healthz", nil))
	checkResponse(t, c, http.MethodGet, "/metrics", do(t, h, http.MethodGet, "/metrics", nil))

	for _, target := range []string{
		"/load",                               // 400
		"/load?url=sample.png&w=9000",         // 400
		"/load?url=../x",                      // 400
		"/load?url=missing.png",               // 404
		"/load?url=bad.png",                   // 415
		"/load?url=https://example.com/a.png", // 403
	} {
		checkResponse(t, c, http.MethodGet, "/load", do(t, h, http.MethodGet, target, nil))
	}

	cleanupAuth := map[string]string{"X-Cache-Cleanup-Token": "tok"}
	checkResponse(t, c, http.MethodPost, "/cache/cleanup", do(t, h, http.MethodPost, "/cache/cleanup", nil))
	checkResponse(t, c, http.MethodPost, "/cache/purge", do(t, h, http.MethodPost, "/cache/purge?url=sample.png", nil))
	checkResponse(t, c, http.MethodPost, "/cache/purge", do(t, h, http.MethodPost, "/cache/purge?url=sample.png", cleanupAuth))
	checkResponse(t, c, http.MethodPost, "/cache/purge", do(t, h, http.MethodPost, "/cache/purge", cleanupAuth))
	checkResponse(t, c, http.MethodPost, "/cache/cleanup", do(t, h, http.MethodPost, "/cache/cleanup", cleanupAuth))

	signed, _ := newTestServer(t, "secret", "", false)
	checkResponse(t, c, http.MethodGet, "/load", do(t, signed.Handler(), http.MethodGet, "/load?url=sample.png&w=20", nil))
}
