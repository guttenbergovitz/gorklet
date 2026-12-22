package origin

import (
	"net"
	"testing"
)

// Deprecated ranges that still route on some networks must be refused: the 6to4
// anycast relay (192.88.99.0/24, RFC 7526) and IPv6 site-local (fec0::/10, RFC 3879).
// A public address is the control.
func TestDeprecatedReservedRangesAreForbidden(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"192.88.99.1", true},
		{"192.88.99.255", true},
		{"fec0::1", true},
		{"feff::1", true},
		{"8.8.8.8", false},
		{"2606:4700:4700::1111", false},
	}
	for _, tc := range cases {
		if got := IsForbiddenIP(net.ParseIP(tc.ip)); got != tc.want {
			t.Errorf("IsForbiddenIP(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}
}
