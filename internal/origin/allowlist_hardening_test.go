package origin

import (
	"net"
	"testing"
)

func TestSingleLabelWildcardIsRejected(t *testing.T) {
	a := NewHostAllowlist([]string{"*.com", "*.example.com"})
	if a.Allowed("evil.com") {
		t.Error("*.com must not admit every .com host")
	}
	if !a.Allowed("cdn.example.com") {
		t.Error("*.example.com must still match subdomains")
	}
	if a.Len() != 1 {
		t.Errorf("Len = %d, want 1 (the single-label wildcard is dropped)", a.Len())
	}
}

func TestTeredoAndSixToFourAreClassified(t *testing.T) {
	cases := map[string]bool{
		"2001:0:4136:e378:8000:63bf:3fff:fdd2": true,  // Teredo
		"2002:7f00:0001::1":                    true,  // 6to4 embedding 127.0.0.1
		"2002:0a00:0001::1":                    true,  // 6to4 embedding 10.0.0.1
		"2002:0808:0808::1":                    false, // 6to4 embedding 8.8.8.8
		"2606:4700:4700::1111":                 false, // ordinary global IPv6
	}
	for s, want := range cases {
		ip := net.ParseIP(s)
		if ip == nil {
			t.Fatalf("bad test address %s", s)
		}
		if got := IsForbiddenIP(ip); got != want {
			t.Errorf("IsForbiddenIP(%s) = %v, want %v", s, got, want)
		}
	}
}
