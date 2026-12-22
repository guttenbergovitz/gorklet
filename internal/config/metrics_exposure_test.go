package config

import "testing"

func TestMetricsExposed(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		token   string
		bind    string
		want    bool
	}{
		{"disabled", false, "", "0.0.0.0:9876", false},
		{"token set", true, "t", "0.0.0.0:9876", false},
		{"loopback v4", true, "", "127.0.0.1:9876", false},
		{"loopback v6", true, "", "[::1]:9876", false},
		{"localhost", true, "", "localhost:9876", false},
		{"all interfaces", true, "", "0.0.0.0:9876", true},
		{"empty host", true, "", ":9876", true},
		{"public address", true, "", "10.0.0.5:9876", true},
	}
	for _, tc := range cases {
		c := Default()
		c.Server.MetricsEnabled = tc.enabled
		c.Server.MetricsToken = tc.token
		c.Server.Bind = tc.bind
		if got := c.MetricsExposed(); got != tc.want {
			t.Errorf("%s: MetricsExposed() = %v, want %v", tc.name, got, tc.want)
		}
	}
}
