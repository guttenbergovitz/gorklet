// Package config loads and validates gorklet.toml. Unknown keys are errors, so
// a typo fails at startup instead of being silently ignored.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/guttenbergovitz/gorklet/internal/origin"
	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Server configures the listener, the signing secret and the cleanup token.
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
	// MetricsToken, when set, is required as a Bearer token on GET /metrics. Empty
	// leaves the endpoint open. GORKLET_METRICS_TOKEN takes precedence.
	MetricsToken string `toml:"metrics_token"`
}

// Cache configures the on-disk variant cache.
type Cache struct {
	Dir           string `toml:"dir"`
	MaxEntryBytes int64  `toml:"max_entry_bytes"`
	// MaxTotalBytes is an optional disk budget; the oldest entries are evicted above it.
	MaxTotalBytes *int64 `toml:"max_total_bytes"`
	// TTLSecs is an optional entry lifetime, enforced on reads and by sweeps.
	TTLSecs *int64 `toml:"ttl_secs"`
	// SweepIntervalSecs is the period between eviction sweeps when a budget or TTL is set.
	SweepIntervalSecs int64 `toml:"sweep_interval_secs"`
}

// Limits bounds sources, outputs, concurrency and time.
type Limits struct {
	MaxInputBytes      int64 `toml:"max_input_bytes"`
	MaxSourceDimension int   `toml:"max_source_dimension"`
	MaxTargetDimension int   `toml:"max_target_dimension"`
	MaxDecodedPixels   int64 `toml:"max_decoded_pixels"`
	// Concurrency and memory gates (see internal/limits). A full gate sheds the request with 503.
	MaxConcurrentTransforms int   `toml:"max_concurrent_transforms"`
	MaxConcurrentFetches    int   `toml:"max_concurrent_fetches"`
	MaxPendingTransforms    int   `toml:"max_pending_transforms"`
	MaxInFlightSourceBytes  int64 `toml:"max_in_flight_source_bytes"`
	// MaxInFlightDecodedBytes bounds the decoded pixel memory held across requests.
	// A request reserves 2 x width x height x 4 bytes (decoded copy and working copy).
	MaxInFlightDecodedBytes int64 `toml:"max_in_flight_decoded_bytes"`
	// TransformQueueTimeoutSecs bounds how long a request waits for a CPU slot
	// (503 when it expires).
	TransformQueueTimeoutSecs int `toml:"transform_queue_timeout_secs"`
	// TransformDeadlineSecs bounds how long one transform may run once it holds a
	// slot (504 when it expires). It is checked between stages and frames; a single
	// decode, resize or encode in progress is not interrupted.
	TransformDeadlineSecs int `toml:"transform_deadline_secs"`
	// AnimationPolicy is what happens to multi-frame GIF and animated WebP sources:
	// "first_frame" (decode the first frame, the default), "passthrough" (serve the
	// original bytes unchanged, as murklet does) or "resize" (gorklet only: resize
	// every frame of an animated GIF when the output format is GIF; other formats
	// keep the first frame).
	AnimationPolicy string `toml:"animation_policy"`
	// MaxAnimationFrames refuses an animated GIF with more frames (413). Applies
	// to "resize" only. Decoded frame memory is charged against the decoded budget.
	// Each frame is decoded and re-encoded, so the cost grows with frames. See docs/configuration.md.
	MaxAnimationFrames int `toml:"max_animation_frames"`
}

// Animation policies accepted in limits.animation_policy.
const (
	AnimationFirstFrame = "first_frame"
	// AnimationPassthrough serves an animated source byte for byte, unresized.
	AnimationPassthrough = "passthrough"
	// AnimationResize resizes every frame of an animated GIF (gorklet extension, ADR 0007).
	AnimationResize = "resize"
)

// Local configures the local-directory origin.
type Local struct {
	Enabled bool         `toml:"enabled"`
	Root    string       `toml:"root"`
	Policy  OriginPolicy `toml:"policy"`
}

// HTTP configures the allowlisted remote origin (`[origins.http]`), off by default.
type HTTP struct {
	Enabled            bool         `toml:"enabled"`
	AllowedHosts       []string     `toml:"allowed_hosts"`
	TimeoutSecs        int          `toml:"timeout_secs"`
	ConnectTimeoutSecs int          `toml:"connect_timeout_secs"`
	MaxRedirects       int          `toml:"max_redirects"`
	Policy             OriginPolicy `toml:"policy"`
}

// OriginPolicy restricts what requests to one origin may do
// (`[origins.<name>.policy]`). Zero values mean "no restriction", as in murklet.
type OriginPolicy struct {
	PresetsOnly        bool     `toml:"presets_only"`
	AllowedPresets     []string `toml:"allowed_presets"`
	AllowedFormats     []string `toml:"allowed_formats"`
	MaxTargetDimension *int     `toml:"max_target_dimension"`
	DefaultWatermark   string   `toml:"default_watermark"`
	CacheControl       string   `toml:"cache_control"`
}

// S3 configures the S3-compatible origin (`[origins.s3]`), off by default.
type S3 struct {
	Enabled            bool         `toml:"enabled"`
	Bucket             string       `toml:"bucket"`
	Region             string       `toml:"region"`
	Endpoint           string       `toml:"endpoint"`
	PathStyle          *bool        `toml:"path_style"`
	Prefix             string       `toml:"prefix"`
	AccessKeyID        string       `toml:"access_key_id"`
	SecretAccessKey    string       `toml:"secret_access_key"`
	TimeoutSecs        int          `toml:"timeout_secs"`
	ConnectTimeoutSecs int          `toml:"connect_timeout_secs"`
	Policy             OriginPolicy `toml:"policy"`
}

// Origins groups the source origins: local directory, HTTP and S3.
type Origins struct {
	Local Local `toml:"local"`
	HTTP  HTTP  `toml:"http"`
	S3    S3    `toml:"s3"`
}

// Preset is a named transform (`[presets.<name>]`), with the same keys as murklet.
// Nil fields mean "not set in the preset". Values are validated at startup by
// running them through the request parser, so presets and queries agree.
type Preset struct {
	Width      *int    `toml:"width"`
	Height     *int    `toml:"height"`
	Quality    *int    `toml:"quality"`
	Format     *string `toml:"format"`
	Filter     *string `toml:"filter"`
	Fit        *string `toml:"fit"`
	Gravity    *string `toml:"gravity"`
	Rotate     *int    `toml:"rotate"`
	DPR        *string `toml:"dpr"`
	BG         *string `toml:"bg"`
	Flip       *string `toml:"flip"`
	Grayscale  *bool   `toml:"grayscale"`
	Invert     *bool   `toml:"invert"`
	Blur       *string `toml:"blur"`
	Sharpen    *string `toml:"sharpen"`
	Brightness *int    `toml:"brightness"`
	Contrast   *int    `toml:"contrast"`
	Saturation *int    `toml:"saturation"`
	Hue        *int    `toml:"hue"`
	Gamma      *string `toml:"gamma"`
	Sepia      *int    `toml:"sepia"`
	Tint       *string `toml:"tint"`
	Mono       *string `toml:"mono"`       // alias of tint, as in murklet
	Monochrome *string `toml:"monochrome"` // alias of tint, as in murklet
	Duotone    *string `toml:"duotone"`
	Posterize  *int    `toml:"posterize"`
	Threshold  *int    `toml:"threshold"`
	Pixelate   *int    `toml:"pixelate"`
	Vignette   *int    `toml:"vignette"`
	Watermark  *string `toml:"watermark"`
	WM         *string `toml:"wm"` // alias of watermark, as in murklet
	WMPos      *string `toml:"wm_pos"`
	WMOpacity  *int    `toml:"wm_opacity"`
	WMScale    *int    `toml:"wm_scale"`
}

// Config is the complete gorklet configuration, loaded from TOML.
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
		Cache: Cache{Dir: "./cache", MaxEntryBytes: 50 << 20, SweepIntervalSecs: 300},
		Limits: Limits{
			MaxInputBytes: 50 << 20, MaxSourceDimension: 16384, MaxTargetDimension: 8192, MaxDecodedPixels: 50_000_000,
			MaxConcurrentTransforms: 8, MaxConcurrentFetches: 32, MaxPendingTransforms: 64,
			MaxInFlightSourceBytes: 256 << 20, MaxInFlightDecodedBytes: 1 << 30, TransformQueueTimeoutSecs: 10, TransformDeadlineSecs: 30,
			AnimationPolicy: AnimationFirstFrame, MaxAnimationFrames: 100,
		},
		Origins: Origins{Local: Local{Enabled: true, Root: "./assets"}, HTTP: HTTP{TimeoutSecs: 15, ConnectTimeoutSecs: 5, MaxRedirects: 5}, S3: S3{Region: "us-east-1", TimeoutSecs: 15, ConnectTimeoutSecs: 5}},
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
		if missing, ok := errors.AsType[*toml.StrictMissingError](err); ok {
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
	if s := os.Getenv("GORKLET_METRICS_TOKEN"); s != "" {
		cfg.Server.MetricsToken = s
	}
	// AWS-standard variables fill in S3 credentials when the file leaves them empty, as in murklet.
	if cfg.Origins.S3.AccessKeyID == "" {
		cfg.Origins.S3.AccessKeyID = os.Getenv("AWS_ACCESS_KEY_ID")
	}
	if cfg.Origins.S3.SecretAccessKey == "" {
		cfg.Origins.S3.SecretAccessKey = os.Getenv("AWS_SECRET_ACCESS_KEY")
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
	if c.Cache.MaxTotalBytes != nil && *c.Cache.MaxTotalBytes < c.Cache.MaxEntryBytes {
		add("cache.max_total_bytes must be at least cache.max_entry_bytes")
	}
	if c.Cache.TTLSecs != nil && *c.Cache.TTLSecs <= 0 {
		add("cache.ttl_secs must be greater than zero when set")
	}
	if c.Cache.SweepIntervalSecs <= 0 {
		add("cache.sweep_interval_secs must be greater than zero")
	}
	if c.Limits.MaxInputBytes <= 0 || c.Limits.MaxSourceDimension <= 0 ||
		c.Limits.MaxTargetDimension <= 0 || c.Limits.MaxDecodedPixels <= 0 {
		add("limits.* must all be > 0")
	}
	if c.Limits.MaxConcurrentTransforms <= 0 {
		add("limits.max_concurrent_transforms must be greater than zero")
	}
	if c.Limits.MaxConcurrentFetches <= 0 {
		add("limits.max_concurrent_fetches must be greater than zero")
	}
	if c.Limits.MaxPendingTransforms < c.Limits.MaxConcurrentTransforms {
		add("limits.max_pending_transforms must be at least limits.max_concurrent_transforms")
	}
	if c.Limits.MaxInFlightSourceBytes < c.Limits.MaxInputBytes {
		add("limits.max_in_flight_source_bytes must be at least limits.max_input_bytes")
	}
	// One request at the pixel limit must fit the decoded budget alone:
	// 2 x pixels x 4 bytes, as the server reserves it.
	if c.Limits.MaxInFlightDecodedBytes < 8*c.Limits.MaxDecodedPixels {
		add("limits.max_in_flight_decoded_bytes must be at least 8 x limits.max_decoded_pixels")
	}
	if c.Limits.TransformQueueTimeoutSecs <= 0 {
		add("limits.transform_queue_timeout_secs must be greater than zero")
	}
	if c.Limits.TransformDeadlineSecs <= 0 || c.Limits.TransformDeadlineSecs > 86400 {
		add("limits.transform_deadline_secs must be between 1 and 86400")
	}
	if p := c.Limits.AnimationPolicy; p != AnimationFirstFrame && p != AnimationPassthrough && p != AnimationResize {
		add("limits.animation_policy must be %q, %q or %q, got %q", AnimationFirstFrame, AnimationPassthrough, AnimationResize, p)
	}
	if n := c.Limits.MaxAnimationFrames; n < 2 || n > 1000 {
		add("limits.max_animation_frames must be between 2 and 1000, got %d", n)
	}
	if !c.Origins.Local.Enabled && !c.Origins.HTTP.Enabled && !c.Origins.S3.Enabled {
		add("at least one origin (origins.local, origins.http or origins.s3) must be enabled")
	}
	if c.Origins.Local.Enabled && c.Origins.Local.Root == "" {
		add("origins.local.root must not be empty")
	}
	c.validateHTTP(add)
	c.validateS3(add)
	if c.Origins.Local.Enabled {
		c.validatePolicy("origins.local", c.Origins.Local.Policy, add)
	}
	if c.Origins.HTTP.Enabled {
		c.validatePolicy("origins.http", c.Origins.HTTP.Policy, add)
	}
	if c.Origins.S3.Enabled {
		c.validatePolicy("origins.s3", c.Origins.S3.Policy, add)
	}
	for name, p := range c.Presets {
		if !presetName.MatchString(name) {
			add("preset %q: name must match [a-zA-Z0-9_-]+", name)
		}
		for _, d := range []*int{p.Width, p.Height} {
			if d != nil && (*d < 0 || *d > c.Limits.MaxTargetDimension) {
				add("preset %q: width/height must be 0..=%d", name, c.Limits.MaxTargetDimension)
			}
		}
		if p.Quality != nil && (*p.Quality < 1 || *p.Quality > 100) {
			add("preset %q: quality must be 1..=100", name)
		}
		if p.Tint != nil && p.Mono != nil || p.Tint != nil && p.Monochrome != nil || p.Mono != nil && p.Monochrome != nil {
			add("preset %q: set only one of tint, mono, monochrome", name)
		}
		if p.Watermark != nil && p.WM != nil {
			add("preset %q: set only one of watermark or wm", name)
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

func (c Config) validateHTTP(add func(string, ...any)) {
	h := c.Origins.HTTP
	if !h.Enabled {
		return
	}
	if origin.NewHostAllowlist(h.AllowedHosts).Len() == 0 {
		add("origins.http.allowed_hosts must contain at least one valid host when origins.http is enabled")
	}
	if h.TimeoutSecs <= 0 || h.ConnectTimeoutSecs <= 0 {
		add("origins.http timeouts must be greater than zero")
	}
	if h.ConnectTimeoutSecs > h.TimeoutSecs {
		add("origins.http.connect_timeout_secs must not exceed timeout_secs")
	}
	if h.MaxRedirects < 0 || h.MaxRedirects > 255 {
		add("origins.http.max_redirects must be 0..=255")
	}
}

func (c Config) validateS3(add func(string, ...any)) {
	s := c.Origins.S3
	if !s.Enabled {
		return
	}
	if strings.TrimSpace(s.Bucket) == "" {
		add("origins.s3.bucket must not be empty when origins.s3 is enabled")
	}
	if strings.TrimSpace(s.Region) == "" {
		add("origins.s3.region must not be empty when origins.s3 is enabled")
	}
	if s.Endpoint != "" {
		u, err := url.Parse(s.Endpoint)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			add("origins.s3.endpoint must be an http or https URL with a host")
		} else if u.User != nil {
			add("origins.s3.endpoint must not contain embedded credentials")
		}
	}
	if (s.AccessKeyID == "") != (s.SecretAccessKey == "") {
		add("origins.s3 requires both access_key_id and secret_access_key when signing is configured")
	}
	if s.TimeoutSecs <= 0 || s.ConnectTimeoutSecs <= 0 {
		add("origins.s3 timeouts must be greater than zero")
	}
	if s.ConnectTimeoutSecs > s.TimeoutSecs {
		add("origins.s3.connect_timeout_secs must not exceed timeout_secs")
	}
}

// validatePolicy checks one origin's policy. label is the TOML path used in messages.
func (c Config) validatePolicy(label string, pol OriginPolicy, add func(string, ...any)) {
	for _, name := range pol.AllowedPresets {
		if _, ok := c.Presets[name]; !ok {
			add("%s.policy.allowed_presets references unknown preset %q", label, name)
		}
	}
	if pol.PresetsOnly && len(c.Presets) == 0 {
		add("%s.policy.presets_only is true, but no [presets.*] are configured", label)
	}
	for _, f := range pol.AllowedFormats {
		if _, err := spec.ParseFormat(f); err != nil {
			add("%s.policy.allowed_formats: %v", label, err)
		}
	}
	if m := pol.MaxTargetDimension; m != nil && (*m < 1 || *m > c.Limits.MaxTargetDimension) {
		add("%s.policy.max_target_dimension must be 1..=%d", label, c.Limits.MaxTargetDimension)
	}
	if pol.DefaultWatermark != "" {
		if _, ok := c.Watermarks[pol.DefaultWatermark]; !ok {
			add("%s.policy.default_watermark references undeclared watermark %q", label, pol.DefaultWatermark)
		}
	}
	if cc := pol.CacheControl; cc != "" && (strings.TrimSpace(cc) == "" || !isASCIIOneLine(cc)) {
		add("%s.policy.cache_control must be a non-empty single-line ASCII value", label)
	}
}

func isASCIIOneLine(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 || s[i] == '\r' || s[i] == '\n' {
			return false
		}
	}
	return true
}
