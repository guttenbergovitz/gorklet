package origin

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// ErrHostNotAllowed is returned when a remote host is not in the allowlist.
var ErrHostNotAllowed = errors.New("remote host is not permitted by origin allowlist")

// ErrForbiddenIP is returned when a remote host is, or resolves to, an address
// in a private, loopback, link-local, metadata or reserved range.
var ErrForbiddenIP = errors.New("remote host resolved to a forbidden IP address")

// HostAllowlist is the explicit set of hosts an HTTP origin may fetch from.
// The zero value denies every host.
type HostAllowlist struct {
	exact    []hostRule
	suffixes []hostRule // "*.example.com" is stored as "example.com"
}

// hostRule is one allowlist entry. port "" means the default ports only (80 and 443);
// otherwise the entry admits only that port.
type hostRule struct {
	name string
	port string
}

// splitEntry separates "host" or "host:port". The port must be 1 to 65535; a malformed
// port makes the whole entry invalid, so it is dropped with the other bad entries.
func splitEntry(t string) (name, port string, ok bool) {
	name, port = t, ""
	if i := strings.LastIndexByte(t, ':'); i >= 0 {
		name, port = t[:i], t[i+1:]
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strings.Contains(port, "+") {
			return "", "", false
		}
		port = strconv.Itoa(n)
	}
	return name, port, name != ""
}

// NewHostAllowlist builds an allowlist from exact hosts ("cdn.example.com") and
// wildcard subdomains ("*.example.com"). Entries are lowercased, trailing dots
// are dropped, and blank or malformed entries are ignored.
func NewHostAllowlist(entries []string) HostAllowlist {
	var a HostAllowlist
	for _, e := range entries {
		t := strings.TrimRight(strings.TrimSpace(e), ".")
		if t == "" {
			continue
		}
		name, port, ok := splitEntry(t)
		if !ok {
			continue
		}
		if suffix, isWild := strings.CutPrefix(name, "*."); isWild {
			s := strings.ToLower(suffix)
			// "*.com" would admit every .com host. Require at least two labels.
			if strings.Contains(s, ".") && !strings.Contains(s, "*") && !strings.HasPrefix(s, ".") && !strings.HasSuffix(s, ".") {
				a.suffixes = append(a.suffixes, hostRule{name: s, port: port})
			}
		} else if !strings.Contains(name, "*") {
			a.exact = append(a.exact, hostRule{name: strings.ToLower(name), port: port})
		}
	}
	return a
}

// Len reports how many valid patterns the allowlist holds.
func (a HostAllowlist) Len() int { return len(a.exact) + len(a.suffixes) }

// Allowed reports whether host matches an entry's name, whatever its port. A wildcard
// needs a dot boundary, so "evilexample.com" never matches "*.example.com". Requests
// use AllowedURL, which also checks the port.
func (a HostAllowlist) Allowed(host string) bool {
	return a.match(host, "", false)
}

// AllowedURL reports whether a request to host on port is permitted. port is the
// number from the URL, or the scheme's default when the URL names none.
func (a HostAllowlist) AllowedURL(host, port string) bool {
	return a.match(host, port, true)
}

func (a HostAllowlist) match(host, port string, checkPort bool) bool {
	h := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	if h == "" {
		return false
	}
	ok := func(r hostRule) bool {
		if !checkPort {
			return true
		}
		if r.port == "" {
			return port == "80" || port == "443"
		}
		return port == r.port
	}
	for _, r := range a.exact {
		if r.name == h && ok(r) {
			return true
		}
	}
	for _, r := range a.suffixes {
		if len(h) > len(r.name) && strings.HasSuffix(h, r.name) && h[len(h)-len(r.name)-1] == '.' && ok(r) {
			return true
		}
	}
	return false
}

// ValidateRemoteURL checks scheme, credentials, host presence, IP literals and
// the allowlist, in murklet's order. It does no DNS lookup, so it is safe to
// call offline (explain, test-policy). The dialer repeats the IP check on
// every resolved address when enforceIP is set.
func ValidateRemoteURL(raw string, allow HostAllowlist, enforceIP bool) (*url.URL, error) {
	return validateRemoteURL(raw, allow, enforceIP, false)
}

// validateRemoteURL is ValidateRemoteURL; anyPort skips the port rule, for tests only.
func validateRemoteURL(raw string, allow HostAllowlist, enforceIP, anyPort bool) (*url.URL, error) {
	// Reject backslashes and control characters before parsing, so a parser
	// difference cannot smuggle a host past the checks (e.g. `host\@127.0.0.1`).
	if strings.ContainsRune(raw, '\\') || strings.IndexFunc(raw, isControl) >= 0 {
		return nil, fmt.Errorf("%w: remote URL contains disallowed backslash or control characters", ErrInvalidPath)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid remote URL", ErrInvalidPath)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%w: remote URL must use http or https scheme", ErrInvalidPath)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: remote URL must not contain embedded credentials", ErrInvalidPath)
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("%w: remote URL must contain a host", ErrInvalidPath)
	}
	if enforceIP {
		if ip := net.ParseIP(host); ip != nil && IsForbiddenIP(ip) {
			return nil, ErrForbiddenIP
		}
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	if !anyPort && !allow.AllowedURL(host, port) {
		return nil, ErrHostNotAllowed
	}
	if anyPort && !allow.Allowed(host) {
		return nil, ErrHostNotAllowed
	}
	return u, nil
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f }

// IsForbiddenIP reports whether ip is in a range an image proxy must not reach.
// IPv4-mapped IPv6 addresses are classified by their IPv4 part.
func IsForbiddenIP(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		return isForbiddenIPv4(v4)
	}
	return isForbiddenIPv6(ip)
}

func isForbiddenIPv4(ip net.IP) bool {
	a, b, c := ip[0], ip[1], ip[2]
	switch {
	case a == 0: // 0.0.0.0/8
		return true
	case a == 10: // 10.0.0.0/8
		return true
	case a == 100 && b&0xc0 == 64: // 100.64.0.0/10 CGNAT
		return true
	case a == 127: // loopback
		return true
	case a == 169 && b == 254: // link-local and cloud metadata
		return true
	case a == 172 && b&0xf0 == 16: // 172.16.0.0/12
		return true
	case a == 192 && b == 0 && (c == 0 || c == 2): // 192.0.0.0/24, 192.0.2.0/24
		return true
	case a == 192 && b == 168: // 192.168.0.0/16
		return true
	case a == 192 && b == 88 && c == 99: // 192.88.99.0/24 deprecated 6to4 relay anycast
		return true
	case a == 198 && (b == 18 || b == 19): // 198.18.0.0/15 benchmarking
		return true
	case a == 198 && b == 51 && c == 100: // TEST-NET-2
		return true
	case a == 203 && b == 0 && c == 113: // TEST-NET-3
		return true
	}
	return a >= 224 // multicast, reserved, broadcast
}

func isForbiddenIPv6(ip net.IP) bool {
	if ip.IsUnspecified() || ip.IsLoopback() || ip.IsMulticast() {
		return true
	}
	s0 := uint16(ip[0])<<8 | uint16(ip[1])
	s1 := uint16(ip[2])<<8 | uint16(ip[3])
	switch {
	case s0&0xfe00 == 0xfc00: // fc00::/7 unique local
		return true
	case s0&0xffc0 == 0xfe80: // fe80::/10 link-local
		return true
	case s0&0xffc0 == 0xfec0: // fec0::/10 deprecated site-local
		return true
	case s0 == 0x0100 && s1 == 0 && ip[4] == 0 && ip[5] == 0 && ip[6] == 0 && ip[7] == 0: // 100::/64 discard
		return true
	case s0 == 0x2001 && s1 == 0x0db8: // 2001:db8::/32 documentation
		return true
	case s0 == 0x0064 && s1 == 0xff9b: // 64:ff9b::/32 NAT64
		return true
	case s0 == 0x2001 && s1 == 0x0000: // 2001::/32 Teredo: no legitimate origin uses it
		return true
	case s0 == 0x2002: // 2002::/16 6to4: the IPv4 is embedded in bytes 2-5
		return isForbiddenIPv4(net.IP{ip[2], ip[3], ip[4], ip[5]}) // 4-byte form, not net.IPv4 (16 bytes)
	}
	return false
}
