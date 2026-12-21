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
		"bad log format":                     "[server]\nlog_format = \"xml\"\n",
		"zero limit":                         "[limits]\nmax_decoded_pixels = 0\n",
		"bad preset name":                    "[presets.\"a b\"]\nwidth = 10\n",
		"preset too wide":                    "[presets.big]\nwidth = 99999\n",
		"preset bad q":                       "[presets.q]\nquality = 101\n",
		"budget below entry size":            "[cache]\nmax_entry_bytes = 1000\nmax_total_bytes = 500\n",
		"zero ttl":                           "[cache]\nttl_secs = 0\n",
		"zero sweep interval":                "[cache]\nsweep_interval_secs = 0\n",
		"unknown animation policy":           "[limits]\nanimation_policy = \"loop\"\n",
		"decoded budget below one max image": "[limits]\nmax_decoded_pixels = 1000\nmax_in_flight_decoded_bytes = 4000\n",
	}
	for name, doc := range cases {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestAnimationPolicyDefaultAndValues(t *testing.T) {
	cfg, err := Parse([]byte(""))
	if err != nil || cfg.Limits.AnimationPolicy != AnimationFirstFrame {
		t.Fatalf("default: %q, %v", cfg.Limits.AnimationPolicy, err)
	}
	for _, v := range []string{AnimationFirstFrame, AnimationPassthrough} {
		if _, err := Parse([]byte("[limits]\nanimation_policy = \"" + v + "\"\n")); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
}

func TestRetentionDefaultsAndValid(t *testing.T) {
	cfg, err := Parse([]byte("[cache]\nttl_secs = 3600\nmax_total_bytes = 1073741824\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Cache.SweepIntervalSecs != 300 || *cfg.Cache.TTLSecs != 3600 {
		t.Fatalf("cache retention: %+v", cfg.Cache)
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
