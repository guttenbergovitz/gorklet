package origin

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// A failed upstream request must not carry the signed query into the error text,
// because that text is logged. The token sits in the query of a signed CDN URL.
func TestTransportErrDoesNotLeakQuery(t *testing.T) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		"http://127.0.0.1:1/img.jpg?X-Amz-Signature=SECRET-TOKEN-VALUE", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, doErr := http.DefaultClient.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if doErr == nil {
		t.Fatal("expected a connection error from port 1")
	}
	got := transportErr(doErr).Error()
	if strings.Contains(got, "SECRET-TOKEN-VALUE") || strings.Contains(got, "127.0.0.1:1/img") {
		t.Fatalf("upstream error leaks the URL: %q", got)
	}
	if !strings.HasPrefix(got, "upstream request failed: ") {
		t.Fatalf("unexpected prefix: %q", got)
	}
}
