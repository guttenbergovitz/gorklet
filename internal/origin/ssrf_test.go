package origin

import (
	"errors"
	"net"
	"testing"
)

func TestAllowlistIsDenyByDefaultAndMatchesWildcardsAtDotBoundary(t *testing.T) {
	if NewHostAllowlist(nil).Allowed("example.com") {
		t.Fatal("empty allowlist must deny")
	}
	al := NewHostAllowlist([]string{"CDN.Example.COM", "*.assets.example.org."})
	for host, want := range map[string]bool{
		"cdn.example.com":        true,
		"cdn.example.com.":       true,
		"example.com":            false,
		"img.assets.example.org": true,
		"a.b.assets.example.org": true,
		"assets.example.org":     false,
		"evilassets.example.org": false,
	} {
		if got := al.Allowed(host); got != want {
			t.Errorf("Allowed(%q) = %v, want %v", host, got, want)
		}
	}
	if NewHostAllowlist([]string{"", "  ", "*", "a*b.com"}).Len() != 0 {
		t.Error("blank and malformed entries must be ignored")
	}
}

func TestIsForbiddenIP(t *testing.T) {
	forbidden := []string{
		"0.0.0.0", "10.0.0.1", "100.64.0.1", "100.127.255.254", "127.0.0.1",
		"169.254.169.254", "172.16.0.1", "172.31.255.254", "192.168.1.1", "224.0.0.1",
		"255.255.255.255", "::", "::1", "fc00::1", "fe80::1", "ff02::1",
		"::ffff:127.0.0.1", "::ffff:169.254.169.254", "64:ff9b::1", "2001:db8::1",
	}
	for _, s := range forbidden {
		if !IsForbiddenIP(net.ParseIP(s)) {
			t.Errorf("%s: want forbidden", s)
		}
	}
	allowed := []string{
		"93.184.216.34", "1.1.1.1", "2606:2800:220:1:248:1893:25c8:1946", "::ffff:93.184.216.34",
	}
	for _, s := range allowed {
		if IsForbiddenIP(net.ParseIP(s)) {
			t.Errorf("%s: want allowed", s)
		}
	}
}

func TestValidateRemoteURL(t *testing.T) {
	al := NewHostAllowlist([]string{"cdn.example.com", "cdn.example.com:8080", "127.0.0.1"})
	ok := []string{"https://cdn.example.com/a.jpg", "http://cdn.example.com:8080/a.jpg"}
	for _, u := range ok {
		if _, err := ValidateRemoteURL(u, al, true); err != nil {
			t.Errorf("%s: unexpected error %v", u, err)
		}
	}
	cases := map[string]error{
		"file:///etc/passwd":                        ErrInvalidPath,
		"https://user:pass@cdn.example.com/a.jpg":   ErrInvalidPath,
		"https://cdn.example.com\\@127.0.0.1/a.jpg": ErrInvalidPath,
		"https://cdn.example.com/a\tb.jpg":          ErrInvalidPath,
		"https://other.example.com/a.jpg":           ErrHostNotAllowed,
		"http://127.0.0.1/secret":                   ErrForbiddenIP, // allowlisted but still blocked
		"http://[::ffff:127.0.0.1]/secret":          ErrForbiddenIP,
	}
	for u, want := range cases {
		if _, err := ValidateRemoteURL(u, al, true); !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", u, err, want)
		}
	}
}
