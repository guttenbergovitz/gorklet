// Package config loads and validates gorklet.toml. Unknown keys are errors, so
// a typo fails at startup instead of being silently ignored.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"

	"github.com/pelletier/go-toml/v2"
)

type Server struct {
	Bind              string `toml:"bind"`
	CacheControl      string `toml:"cache_control"`
	DiagnosticHeaders bool   `toml:"diagnostic_headers"`
	AcceptNegotiation bool   `toml:"accept_negotiation"`
	MetricsEnabled    bool   `toml:"metrics_enabled"`
	LogFormat         string `toml:"log_format"`
	// Secrets may also come from GORKLET_SIGNING_SECRET / GORKLET_CLEANUP_TOKEN,
	// which take precedence, so they need not sit in the file.
	SigningSecret string `toml:"signing_secret"`
	CleanupToken  string `toml:"cleanup_token"`
}

type Cache struct {
	Dir           string `toml:"dir"`
	MaxEntryBytes int64  `toml:"max_entry_bytes"`
}

type Limits struct {
	MaxInputBytes      int64 `toml:"max_input_bytes"`
	MaxSourceDimension int   `toml:"max_source_dimension"`
	MaxTargetDimension int   `toml:"max_target_dimension"`
	MaxDecodedPixels   int64 `toml:"max_decoded_pixels"`
}

type Local struct {
	Enabled bool   `toml:"enabled"`
	Root    string `toml:"root"`
}

type Origins struct {
	Local Local `toml:"local"`
}

// Preset is a named transform. Zero fields mean "not set in the preset".
type Preset struct {
	Width   int    `toml:"width"`
	Height  int    `toml:"height"`
	Quality int    `toml:"quality"`
	Format  string `toml:"format"`
	Filter  string `toml:"filter"`
}

type Config struct {
	Server  Server            `toml:"server"`
	Cache   Cache             `toml:"cache"`
	Limits  Limits            `toml:"limits"`
	Origins Origins           `toml:"origins"`
	Presets map[string]Preset `toml:"presets"`
	// Watermarks maps logical names to local image paths, loaded once at startup.
	Watermarks map[string]string `toml:"watermarks"`
}

var presetName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// Default returns the defaults; the file overrides them field by field.
func Default() Config {
	return Config{
		Server: Server{
			Bind:           "127.0.0.1:9876",
			CacheControl:   "public, max-age=31536000, immutable",
			MetricsEnabled: true,
			LogFormat:      "pretty",
		},
		Cache:   Cache{Dir: "./cache", MaxEntryBytes: 50 << 20},
		Limits:  Limits{MaxInputBytes: 50 << 20, MaxSourceDimension: 16384, MaxTargetDimension: 8192, MaxDecodedPixels: 50_000_000},
		Origins: Origins{Local: Local{Enabled: true, Root: "./assets"}},
	}
}

// Load reads and validates a configuration file.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	return Parse(data)
}

// Parse decodes TOML bytes over the defaults and validates the result.
func Parse(data []byte) (Config, error) {
	cfg := Default()
	dec := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		var missing *toml.StrictMissingError
		if errors.As(err, &missing) {
			return Config{}, fmt.Errorf("config: unknown key(s):\n%s", missing.String())
		}
		return Config{}, fmt.Errorf("config: %w", err)
	}
	if s := os.Getenv("GORKLET_SIGNING_SECRET"); s != "" {
		cfg.Server.SigningSecret = s
	}
	if s := os.Getenv("GORKLET_CLEANUP_TOKEN"); s != "" {
		cfg.Server.CleanupToken = s
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate reports the first problem with the configuration.
func (c Config) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if c.Server.Bind == "" {
		add("server.bind must not be empty")
	}
	switch c.Server.LogFormat {
	case "pretty", "json":
	default:
		add("server.log_format must be \"pretty\" or \"json\"")
	}
	if c.Cache.Dir == "" {
		add("cache.dir must not be empty")
	}
	if c.Cache.MaxEntryBytes <= 0 {
		add("cache.max_entry_bytes must be > 0")
	}
	if c.Limits.MaxInputBytes <= 0 || c.Limits.MaxSourceDimension <= 0 ||
		c.Limits.MaxTargetDimension <= 0 || c.Limits.MaxDecodedPixels <= 0 {
		add("limits.* must all be > 0")
	}
	if !c.Origins.Local.Enabled {
		add("origins.local is the only origin and must be enabled")
	}
	if c.Origins.Local.Enabled && c.Origins.Local.Root == "" {
		add("origins.local.root must not be empty")
	}
	for name, p := range c.Presets {
		if !presetName.MatchString(name) {
			add("preset %q: name must match [a-zA-Z0-9_-]+", name)
		}
		if p.Width < 0 || p.Width > c.Limits.MaxTargetDimension || p.Height < 0 || p.Height > c.Limits.MaxTargetDimension {
			add("preset %q: width/height must be 0..=%d", name, c.Limits.MaxTargetDimension)
		}
		if p.Quality != 0 && (p.Quality < 1 || p.Quality > 100) {
			add("preset %q: quality must be 1..=100", name)
		}
	}
	for name, path := range c.Watermarks {
		if !presetName.MatchString(name) {
			add("watermark %q: name must match [a-zA-Z0-9_-]+", name)
		}
		if path == "" {
			add("watermark %q: path must not be empty", name)
		}
	}
	return errors.Join(errs...)
}
