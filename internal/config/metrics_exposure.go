package config

import (
	"net"
	"net/netip"
	"strings"
)

// MetricsExposed reports whether /metrics is served without a token on an address
// other than loopback, so the operator can be warned at startup.
func (c Config) MetricsExposed() bool {
	if !c.Server.MetricsEnabled || c.Server.MetricsToken != "" {
		return false
	}
	host, _, err := net.SplitHostPort(c.Server.Bind)
	if err != nil {
		return true // unparseable: assume exposed
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return true // all interfaces
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host != "localhost"
	}
	return !addr.IsLoopback()
}
