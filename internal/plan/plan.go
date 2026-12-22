// Package plan turns a /load request into a resolved transform plan without
// any I/O. The server and the `explain` command share it, so what explain
// reports is exactly what /load would do.
package plan

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/origin"
	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Origin identities used in cache keys and metrics.
const (
	OriginLocal = "local"
	// OriginHTTP selects the HTTP origin.
	OriginHTTP = "http"
	// OriginS3 selects the S3 origin.
	OriginS3 = "s3"
)

// ErrRemoteDisabled is returned for http(s) sources when [origins.http] is off (HTTP 403).
var ErrRemoteDisabled = errors.New("remote HTTP(S) origins are disabled")

// ErrS3Disabled is returned for s3:// sources when [origins.s3] is off (HTTP 403).
var ErrS3Disabled = errors.New("S3 origin is disabled")

// ErrLocalDisabled is returned for local sources when [origins.local] is off (HTTP 403).
var ErrLocalDisabled = errors.New("local filesystem origin is disabled")

// ErrForbidden is returned when the origin policy refuses the request (HTTP 403).
var ErrForbidden = errors.New("forbidden by origin policy")

// Plan is a fully resolved request.
type Plan struct {
	Source     string
	Preset     string // name of the preset applied, if any
	Spec       spec.Spec
	Negotiated bool // format came from the Accept header
	// Transformed reports whether the request changes the image: a preset, a transform
	// parameter other than f, or a watermark (including the origin's default).
	Transformed bool
	// MaxTarget is the largest output axis this origin allows: the global cap, or the
	// origin's max_target_dimension when that is lower. Transforms check derived axes against it.
	MaxTarget int
	// FormatRequested reports whether f was given. Under passthrough the server
	// compares it with the source's animated format.
	FormatRequested bool
	Origin          string // OriginLocal or OriginHTTP
	Key             spec.CacheKey
	CacheControl    string // response header: the origin policy's override, else the server default

	allowed []spec.Format // the origin's allowed_formats, empty when all are allowed
}

// FormatPermitted reports whether the origin policy allows output format f. The
// passthrough path uses it, because it returns the source's animated format.
func (p Plan) FormatPermitted(f spec.Format) bool {
	return formatAllowed(p.allowed, f)
}

// Resolve validates the /load query q and builds the plan. accept is the
// request's Accept header, used only when negotiation is enabled and f is absent.
// Errors wrap spec.ErrInvalid (400), origin.ErrInvalidPath (400), ErrForbidden
// (403, origin policy) or ErrRemoteDisabled (403). Policy checks run before
// parsing, and the format check before the watermark check, in murklet's order.
func Resolve(cfg config.Config, q url.Values, accept string) (Plan, error) {
	var p Plan
	p.Source = q.Get("url")
	if p.Source == "" {
		return p, fmt.Errorf("%w: query parameter 'url' is required", spec.ErrInvalid)
	}
	// The origin is picked from the source, as in murklet: http(s) URLs go to the
	// HTTP origin, everything else to the local one. Each origin has its own policy.
	var pol config.OriginPolicy
	switch {
	case isS3(p.Source):
		if !cfg.Origins.S3.Enabled {
			return p, ErrS3Disabled
		}
		if _, err := origin.ValidateS3Key(p.Source); err != nil {
			return p, err
		}
		p.Origin, pol = OriginS3, cfg.Origins.S3.Policy
	case isRemote(p.Source):
		if !cfg.Origins.HTTP.Enabled {
			return p, ErrRemoteDisabled
		}
		allow := origin.NewHostAllowlist(cfg.Origins.HTTP.AllowedHosts)
		if _, err := origin.ValidateRemoteURL(p.Source, allow, true); err != nil {
			return p, originErr(err)
		}
		p.Origin, pol = OriginHTTP, cfg.Origins.HTTP.Policy
	default:
		if !cfg.Origins.Local.Enabled {
			return p, ErrLocalDisabled
		}
		if err := origin.ValidatePath(p.Source); err != nil {
			return p, err
		}
		p.Origin, pol = OriginLocal, cfg.Origins.Local.Policy
	}
	preset := q.Get("preset")
	if pol.PresetsOnly && preset == "" {
		return p, fmt.Errorf("%w: origin '%s' policy requires a named 'preset' parameter (presets_only)", ErrForbidden, p.Origin)
	}
	if pol.PresetsOnly && hasTransformOverrides(q) {
		return p, fmt.Errorf("%w: ad-hoc transformation parameters are forbidden by origin '%s' policy (presets_only)", ErrForbidden, p.Origin)
	}
	if preset != "" && !presetAllowed(pol, preset) {
		return p, fmt.Errorf("%w: preset %q is not permitted for origin '%s'", ErrForbidden, preset, p.Origin)
	}

	maxDim := effectiveMaxDimension(cfg, pol)
	p.MaxTarget = maxDim
	base := spec.Default()
	presetDPR := 100
	if preset != "" {
		pr, ok := cfg.Presets[preset]
		if !ok {
			return p, fmt.Errorf("%w: unknown preset '%s'", spec.ErrInvalid, preset)
		}
		var err error
		if base, presetDPR, err = presetSpec(cfg, pr, maxDim); err != nil {
			return p, err
		}
		p.Preset = preset
	}

	dpr := presetDPR
	if v := q.Get("dpr"); v != "" {
		var err error
		if dpr, err = spec.ParseDPR(v); err != nil {
			return p, err
		}
	}
	sp, err := spec.Parse(q, base, maxDim, dpr)
	if err != nil {
		return p, err
	}

	// A preset or an explicit f fixes the format. Otherwise the Accept header
	// (when negotiation is on) or JPEG decides, restricted to allowed_formats.
	allowed := allowedFormats(pol)
	if sp.Format == "" {
		if cfg.Server.AcceptNegotiation {
			sp.Format = Negotiate(accept, allowed)
			p.Negotiated = true
		} else {
			sp.Format = spec.JPEG
		}
	}
	if !formatAllowed(allowed, sp.Format) {
		return p, fmt.Errorf("%w: output format %q is not permitted for origin '%s'", ErrForbidden, sp.Format, p.Origin)
	}

	if sp.Watermark == nil && pol.DefaultWatermark != "" {
		sp.Watermark = defaultWatermark(pol.DefaultWatermark)
	}
	if sp.Watermark != nil {
		if _, ok := cfg.Watermarks[sp.Watermark.Name]; !ok {
			return p, fmt.Errorf("%w: unknown watermark '%s'", spec.ErrInvalid, sp.Watermark.Name)
		}
	}

	p.Spec = sp
	p.FormatRequested = q.Get("f") != ""
	p.Transformed = p.Preset != "" || hasTransformOverridesExceptFormat(q) || sp.Watermark != nil
	p.Key = spec.Key(p.Origin, p.Source, sp)
	p.CacheControl = cfg.Server.CacheControl
	if pol.CacheControl != "" {
		p.CacheControl = pol.CacheControl
	}
	p.allowed = allowed
	return p, nil
}

// hasTransformOverrides reports whether any transform parameter is set, as
// murklet's has_transform_overrides does. url and preset do not count.
// hasTransformOverridesExceptFormat is hasTransformOverrides without f.
func hasTransformOverridesExceptFormat(q url.Values) bool {
	for _, k := range transformKeys {
		if k != "f" && q.Get(k) != "" {
			return true
		}
	}
	return false
}

func hasTransformOverrides(q url.Values) bool {
	for _, k := range transformKeys {
		if q.Get(k) != "" {
			return true
		}
	}
	return false
}

var transformKeys = []string{
	"w", "h", "q", "f", "filter", "fit", "gravity", "rotate", "dpr", "bg", "flip",
	"grayscale", "invert", "blur", "sharpen", "brightness", "contrast", "saturation",
	"hue", "gamma", "sepia", "tint", "duotone", "posterize", "threshold", "pixelate",
	"vignette", "wm", "wm_pos", "wm_opacity", "wm_scale",
	// Aliases feed the same fields in murklet, so they count as overrides too.
	"mono", "monochrome", "watermark", "greyscale", "negative",
}

// presetAllowed is true when allowed_presets is empty or lists name.
func presetAllowed(pol config.OriginPolicy, name string) bool {
	if len(pol.AllowedPresets) == 0 {
		return true
	}
	return slices.Contains(pol.AllowedPresets, name)
}

// allowedFormats parses allowed_formats (validated at startup). Empty means all.
func allowedFormats(pol config.OriginPolicy) []spec.Format {
	out := make([]spec.Format, 0, len(pol.AllowedFormats))
	for _, raw := range pol.AllowedFormats {
		if f, err := spec.ParseFormat(raw); err == nil {
			out = append(out, f)
		}
	}
	return out
}

func formatAllowed(allowed []spec.Format, f spec.Format) bool {
	if len(allowed) == 0 {
		return true
	}
	return slices.Contains(allowed, f)
}

// effectiveMaxDimension is the origin's max_target_dimension when it is tighter
// than the global limit, otherwise the global limit.
func effectiveMaxDimension(cfg config.Config, pol config.OriginPolicy) int {
	g := cfg.Limits.MaxTargetDimension
	if m := pol.MaxTargetDimension; m != nil && *m < g {
		return *m
	}
	return g
}

// defaultWatermark is applied when a policy names one and the request does not:
// south-east, 50% opacity, 20% width, as murklet's default_watermark_spec.
func defaultWatermark(name string) *spec.WatermarkSpec {
	pos, _ := spec.ParseGravity("se")
	return &spec.WatermarkSpec{Name: name, Pos: pos, Opacity: 50, Scale: 20}
}

// OriginID names the origin a source string routes to. It is part of the cache
// identity, so purge must use the same rule as /load.
func OriginID(src string) string {
	switch {
	case isRemote(src):
		return OriginHTTP
	case isS3(src):
		return OriginS3
	}
	return OriginLocal
}

func isS3(src string) bool {
	return len(src) >= 5 && strings.EqualFold(src[:5], "s3://")
}

func isRemote(src string) bool {
	return strings.HasPrefix(strings.ToLower(src), "http://") || strings.HasPrefix(strings.ToLower(src), "https://")
}

// originErr maps origin validation failures: refused hosts and addresses are
// policy denials (403), malformed URLs are bad requests (400).
func originErr(err error) error {
	if errors.Is(err, origin.ErrHostNotAllowed) || errors.Is(err, origin.ErrForbiddenIP) {
		return fmt.Errorf("%w: %w", ErrForbidden, err)
	}
	return err
}
