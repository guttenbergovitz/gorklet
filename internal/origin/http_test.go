package origin

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// testOrigin serves from an httptest server on 127.0.0.1. The IP checks are off
// for these tests only; the allowlist and every other rule still apply.
func testOrigin(t *testing.T, hosts []string, maxBytes int64, maxRedirects int) *HTTP {
	t.Helper()
	return NewHTTP(HTTPConfig{
		Allowlist:           NewHostAllowlist(hosts),
		MaxBytes:            maxBytes,
		Timeout:             2 * time.Second,
		ConnectTimeout:      time.Second,
		MaxRedirects:        maxRedirects,
		allowPrivateForTest: true,
		allowAnyPortForTest: true,
	})
}

func newServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s
}

func TestFetchReturnsBody(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != userAgent {
			t.Errorf("user agent = %q", r.Header.Get("User-Agent"))
		}
		_, _ = w.Write([]byte("image-bytes"))
	})
	o := testOrigin(t, []string{"127.0.0.1"}, 1024, 5)
	got, err := o.Fetch(context.Background(), s.URL+"/a.jpg", nil)
	if err != nil || !bytes.Equal(got, []byte("image-bytes")) {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestFetchEnforcesAllowlistAndIPBlockWithoutTestHook(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) })
	// Production settings: loopback is forbidden even when allowlisted.
	o := NewHTTP(HTTPConfig{Allowlist: NewHostAllowlist([]string{"127.0.0.1"}), MaxBytes: 1024, Timeout: time.Second, ConnectTimeout: time.Second, MaxRedirects: 5})
	if _, err := o.Fetch(context.Background(), s.URL+"/a.jpg", nil); !errors.Is(err, ErrForbiddenIP) {
		t.Fatalf("loopback literal: got %v, want ErrForbiddenIP", err)
	}
	// Host not in the allowlist.
	if _, err := o.Fetch(context.Background(), "https://other.example.com/a.jpg", nil); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("unlisted host: got %v, want ErrHostNotAllowed", err)
	}
}

// DNS pinning: "localhost" is allowlisted, but it resolves to 127.0.0.1, so the
// dialer must refuse it even though the URL passes the offline checks.
func TestDNSResolutionToForbiddenAddressIsRefused(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) })
	port := strings.TrimPrefix(s.URL, "http://127.0.0.1:")
	o := NewHTTP(HTTPConfig{Allowlist: NewHostAllowlist([]string{"localhost:" + port}), MaxBytes: 1024, Timeout: time.Second, ConnectTimeout: time.Second, MaxRedirects: 5})
	if _, err := o.Fetch(context.Background(), "http://localhost:"+port+"/a.jpg", nil); !errors.Is(err, ErrForbiddenIP) {
		t.Fatalf("got %v, want ErrForbiddenIP", err)
	}
}

func TestRedirectsAreFollowedAndEveryHopIsChecked(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hop1":
			http.Redirect(w, r, "/hop2", http.StatusFound)
		case "/hop2":
			http.Redirect(w, r, "/final", http.StatusPermanentRedirect)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/evil":
			http.Redirect(w, r, "http://10.0.0.1/secret", http.StatusFound)
		case "/nolocation":
			w.WriteHeader(http.StatusFound)
		default:
			_, _ = w.Write([]byte("final-bytes"))
		}
	})
	o := testOrigin(t, []string{"127.0.0.1"}, 1024, 5)
	if got, err := o.Fetch(context.Background(), s.URL+"/hop1", nil); err != nil || string(got) != "final-bytes" {
		t.Fatalf("chain: got %q, %v", got, err)
	}
	if _, err := o.Fetch(context.Background(), s.URL+"/loop", nil); !errors.Is(err, ErrTooManyRedirects) {
		t.Fatalf("loop: got %v, want ErrTooManyRedirects", err)
	}
	// This origin has the IP checks off for the test server, so the redirect target
	// is refused by the allowlist. IP-range rejection of a redirect hop is covered in
	// ssrf_test.go, since a strict origin cannot reach a 127.0.0.1 test server.
	if _, err := o.Fetch(context.Background(), s.URL+"/evil", nil); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("redirect to unlisted host: got %v, want ErrHostNotAllowed", err)
	}
	if _, err := o.Fetch(context.Background(), s.URL+"/nolocation", nil); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("missing Location: got %v, want ErrInvalidPath", err)
	}
}

func TestStatusAndSizeMapping(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/404":
			http.NotFound(w, r)
		case "/500":
			w.WriteHeader(http.StatusInternalServerError)
		case "/big-declared":
			w.Header().Set("Content-Length", "5000")
			_, _ = w.Write(make([]byte, 5000))
		case "/big-streamed":
			w.(http.Flusher).Flush()
			_, _ = w.Write(make([]byte, 5000))
		}
	})
	o := testOrigin(t, []string{"127.0.0.1"}, 1024, 5)
	if _, err := o.Fetch(context.Background(), s.URL+"/404", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("404: got %v", err)
	}
	if _, err := o.Fetch(context.Background(), s.URL+"/500", nil); !errors.Is(err, ErrUpstream) {
		t.Errorf("500: got %v", err)
	}
	if _, err := o.Fetch(context.Background(), s.URL+"/big-declared", nil); !errors.Is(err, ErrTooLarge) {
		t.Errorf("declared too large: got %v", err)
	}
	if _, err := o.Fetch(context.Background(), s.URL+"/big-streamed", nil); !errors.Is(err, ErrTooLarge) {
		t.Errorf("streamed too large: got %v", err)
	}
}

func TestSlowUpstreamTimesOut(t *testing.T) {
	s := newServer(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	})
	port := strings.TrimPrefix(s.URL, "http://127.0.0.1:")
	o := NewHTTP(HTTPConfig{Allowlist: NewHostAllowlist([]string{"127.0.0.1:" + port}), MaxBytes: 1024, Timeout: 200 * time.Millisecond, ConnectTimeout: time.Second, MaxRedirects: 5, allowPrivateForTest: true})
	if _, err := o.Fetch(context.Background(), s.URL+"/slow", nil); !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v, want ErrTimeout", err)
	}
}
