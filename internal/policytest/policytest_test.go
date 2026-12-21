package policytest

import (
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
)

// Each suite runs against the fixture murklet also reads, so a passing suite
// means the same decisions as murklet test-policy.
func TestSharedSuites(t *testing.T) {
	cases := []struct{ suite, config string }{
		{"policy-suite.toml", "murklet-policy.toml"},
		{"presets-only-suite.toml", "murklet-presets-only.toml"},
		{"negotiation-suite.toml", "murklet-negotiation.toml"},
		{"http-suite.toml", "murklet-http.toml"},
		{"s3-suite.toml", "murklet-s3.toml"},
	}
	dir := filepath.Join("..", "plan", "testdata")
	for _, c := range cases {
		t.Run(c.suite, func(t *testing.T) {
			s, err := Load(filepath.Join(dir, c.suite))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(filepath.Join(dir, c.config))
			if err != nil {
				t.Fatal(err)
			}
			if r := Run(cfg, s); !r.AllPassed() {
				t.Fatalf("\n%s", r)
			}
		})
	}
}

func TestParseRejectsBadSuites(t *testing.T) {
	cases := map[string]string{
		"empty":        ``,
		"unknown key":  "[[case]]\nname=\"a\"\nrequest=\"/load?url=a\"\nexpect=\"allow\"\nbogus=1\n",
		"bad expect":   "[[case]]\nname=\"a\"\nrequest=\"/load?url=a\"\nexpect=\"maybe\"\n",
		"bad format":   "[[case]]\nname=\"a\"\nrequest=\"/load?url=a\"\nexpect=\"allow\"\nformat=\"tiff\"\n",
		"missing name": "[[case]]\nname=\" \"\nrequest=\"/load?url=a\"\nexpect=\"allow\"\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(src)); err == nil {
				t.Fatal("want error, got nil")
			}
		})
	}
}
