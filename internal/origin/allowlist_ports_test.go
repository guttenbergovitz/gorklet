package origin

import (
	"testing"
)

// An entry without a port admits only the default ports 80 and 443. An entry with a port
// admits only that port. A URL with another port is refused even when its host is listed.
func TestAllowlistPortRules(t *testing.T) {
	cases := []struct {
		name    string
		entries []string
		url     string
		want    bool
	}{
		{"bare host, https default", []string{"cdn.example.com"}, "https://cdn.example.com/a.jpg", true},
		{"bare host, http default", []string{"cdn.example.com"}, "http://cdn.example.com/a.jpg", true},
		{"bare host, explicit 443", []string{"cdn.example.com"}, "https://cdn.example.com:443/a.jpg", true},
		{"bare host, other port refused", []string{"cdn.example.com"}, "https://cdn.example.com:8443/a.jpg", false},
		{"bare host, port 22 refused", []string{"cdn.example.com"}, "http://cdn.example.com:22/", false},
		{"port entry matches", []string{"cdn.example.com:8443"}, "https://cdn.example.com:8443/a.jpg", true},
		{"port entry, default port refused", []string{"cdn.example.com:8443"}, "https://cdn.example.com/a.jpg", false},
		{"wildcard with port", []string{"*.example.com:8080"}, "http://img.example.com:8080/a", true},
		{"wildcard with port, default refused", []string{"*.example.com:8080"}, "http://img.example.com/a", false},
		{"wildcard bare, other port refused", []string{"*.example.com"}, "http://img.example.com:8080/a", false},
		{"unlisted host", []string{"cdn.example.com"}, "https://evil.com/a.jpg", false},
	}
	for _, tc := range cases {
		allow := NewHostAllowlist(tc.entries)
		_, err := ValidateRemoteURL(tc.url, allow, false)
		got := err == nil
		if got != tc.want {
			t.Errorf("%s: %s allowed = %v (err %v), want %v", tc.name, tc.url, got, err, tc.want)
		}
	}
}

// A malformed port entry is ignored, like a malformed host entry.
func TestAllowlistIgnoresBadPortEntries(t *testing.T) {
	a := NewHostAllowlist([]string{"cdn.example.com:notaport", "cdn.example.com:0", "cdn.example.com:70000"})
	if a.Len() != 0 {
		t.Fatalf("Len = %d, want 0: every entry has an invalid port", a.Len())
	}
}
