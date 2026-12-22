package server

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/transform"
)

// An expired transform deadline is a gateway timeout, like an origin timeout.
func TestDeadlineMapsToGatewayTimeout(t *testing.T) {
	if got := transformStatus(fmt.Errorf("render: %w", transform.ErrDeadline)); got != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", got)
	}
}
