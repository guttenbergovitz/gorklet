package config

import (
	"strings"
	"testing"
)

func TestUnknownKeyRejected(t *testing.T) {
	_, err := Parse([]byte("[server]\nbnd = \"x\"\n"))
	if err == nil || !strings.Contains(err.Error(), "bnd") {
		t.Fatalf("typo in key must fail and name the key, got %v", err)
	}
}

func TestValidation(t *testing.T) {
	cases := map[string]string{
		"bad log format":  "[server]\nlog_format = \"xml\"\n",
		"zero limit":      "[limits]\nmax_decoded_pixels = 0\n",
		"bad preset name": "[presets.\"a b\"]\nwidth = 10\n",
		"preset too wide": "[presets.big]\nwidth = 99999\n",
		"preset bad q":    "[presets.q]\nquality = 101\n",
	}
	for name, doc := range cases {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestDefaultsAndPreset(t *testing.T) {
	cfg, err := Parse([]byte("[presets.thumb]\nwidth = 200\nformat = \"webp\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Bind != "127.0.0.1:9876" || cfg.Presets["thumb"].Width == nil || *cfg.Presets["thumb"].Width != 200 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
