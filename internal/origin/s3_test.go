package origin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The AWS documentation reference vector, also used by murklet's s3.rs test.
func TestSigV4MatchesAWSReferenceVector(t *testing.T) {
	c := S3Credentials{AccessKeyID: "AKIAIOSFODNN7EXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	got := sigV4Authorization(c, "us-east-1", "examplebucket.s3.amazonaws.com", "/test.txt", "20130524T000000Z", "20130524")
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=df548e2ce037944d03f3e68682813b093763996d597cf890ca3d9037fd231eb4"
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
}

func TestValidateS3Key(t *testing.T) {
	ok := map[string]string{"s3://products/2026/hero.jpg": "products/2026/hero.jpg", "S3://a/b.jpg": "a/b.jpg", "x.jpg": "x.jpg"}
	for in, want := range ok {
		got, err := ValidateS3Key(in)
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"s3://", "s3:///leading.jpg", "s3://../escape.jpg", "a\\b", "a//b", "a/./b", ""} {
		if _, err := ValidateS3Key(bad); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("%q: got %v, want ErrInvalidPath", bad, err)
		}
	}
}

func TestCredentialsAreRedactedInStringAndFormat(t *testing.T) {
	c := S3Credentials{AccessKeyID: "AKIA_TEST", SecretAccessKey: "super-secret-value"}
	for _, s := range []string{c.String(), fmt.Sprintf("%v", c)} {
		if strings.Contains(s, "super-secret-value") || !strings.Contains(s, "[REDACTED]") {
			t.Fatalf("secret leaked or not redacted: %s", s)
		}
	}
}

func TestRequestTargetStyles(t *testing.T) {
	cases := []struct {
		name     string
		cfg      S3Config
		wantURL  string
		wantHost string
	}{
		{"aws virtual host", S3Config{Bucket: "b", Region: "eu-central-1"},
			"https://b.s3.eu-central-1.amazonaws.com/a%20b/c.jpg", "b.s3.eu-central-1.amazonaws.com"},
		{"aws path style", S3Config{Bucket: "b", Region: "us-east-1", PathStyle: true},
			"https://s3.us-east-1.amazonaws.com/b/a%20b/c.jpg", "s3.us-east-1.amazonaws.com"},
		{"endpoint path style with port and base path", S3Config{Bucket: "b", Region: "auto", Endpoint: "http://minio.local:9000/base/", PathStyle: true},
			"http://minio.local:9000/base/b/a%20b/c.jpg", "minio.local:9000"},
		{"endpoint virtual host", S3Config{Bucket: "b", Region: "auto", Endpoint: "https://r2.example.com"},
			"https://b.r2.example.com/a%20b/c.jpg", "b.r2.example.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, err := NewS3(c.cfg)
			if err != nil {
				t.Fatal(err)
			}
			got, host, _, err := s.requestTarget("a b/c.jpg")
			if err != nil {
				t.Fatal(err)
			}
			if got != c.wantURL || host != c.wantHost {
				t.Fatalf("got %s host=%s\nwant %s host=%s", got, host, c.wantURL, c.wantHost)
			}
		})
	}
}

func TestNewS3RejectsBadConfig(t *testing.T) {
	for name, cfg := range map[string]S3Config{
		"no bucket":         {Region: "us-east-1"},
		"no region":         {Bucket: "b"},
		"bad endpoint":      {Bucket: "b", Region: "us-east-1", Endpoint: "ftp://x"},
		"endpoint userinfo": {Bucket: "b", Region: "us-east-1", Endpoint: "https://u:p@x.example"},
	} {
		if _, err := NewS3(cfg); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

// The server recomputes the signature from what it received. A mismatch
// between the signed canonical URI and the sent path fails here.
func TestFetchSendsVerifiableSigV4Request(t *testing.T) {
	creds := S3Credentials{AccessKeyID: "AKIDTEST", SecretAccessKey: "secret-test"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		date := r.Header.Get("x-amz-date")
		if r.URL.EscapedPath() != "/bkt/prefix/a%20b/c.jpg" {
			http.Error(w, "unexpected path "+r.URL.EscapedPath(), http.StatusBadRequest)
			return
		}
		host := r.Host
		wantAuth := sigV4Authorization(creds, "us-east-1", host, r.URL.EscapedPath(), date, date[:8])
		if auth != wantAuth {
			http.Error(w, "signature mismatch", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte("signed-ok"))
	}))
	t.Cleanup(srv.Close)

	s, err := NewS3(S3Config{
		Bucket: "bkt", Region: "us-east-1", Endpoint: srv.URL, PathStyle: true, Prefix: "prefix/",
		Credentials: &creds, MaxBytes: 1024, Timeout: 2 * time.Second, ConnectTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Fetch(context.Background(), "s3://a b/c.jpg", nil)
	if err != nil || string(got) != "signed-ok" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestS3StatusMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bkt/missing.jpg":
			http.NotFound(w, r)
		case "/bkt/redirect.jpg":
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		case "/bkt/big.jpg":
			_, _ = w.Write(make([]byte, 5000))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(srv.Close)
	s, err := NewS3(S3Config{Bucket: "bkt", Region: "us-east-1", Endpoint: srv.URL, PathStyle: true, MaxBytes: 1024, Timeout: 2 * time.Second, ConnectTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.Fetch(ctx, "missing.jpg", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("404: got %v", err)
	}
	if _, err := s.Fetch(ctx, "redirect.jpg", nil); !errors.Is(err, ErrUpstream) {
		t.Errorf("redirect is an upstream error: got %v", err)
	}
	if _, err := s.Fetch(ctx, "denied.jpg", nil); !errors.Is(err, ErrUpstream) {
		t.Errorf("403: got %v", err)
	}
	if _, err := s.Fetch(ctx, "big.jpg", nil); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too large: got %v", err)
	}
}
