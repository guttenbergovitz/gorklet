// Package plan turns a /load request into a resolved transform plan without
// any I/O. The server and the `explain` command share it, so what explain
// reports is exactly what /load would do.
package plan

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/origin"
	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// OriginID is the identity of the local origin in cache keys.
const OriginID = "local"

// ErrRemoteDisabled is returned for http(s) sources; only the local origin exists.
var ErrRemoteDisabled = errors.New("remote origin is disabled")

// Plan is a fully resolved request.
type Plan struct {
	Source     string
	Preset     string // name of the preset applied, if any
	Spec       spec.Spec
	Negotiated bool   // format came from the Accept header
	Origin     string // always OriginID for now
	Key        spec.CacheKey
}

// Resolve validates the /load query q and builds the plan. accept is the
// request's Accept header, used only when negotiation is enabled and f is absent.
// Errors wrap spec.ErrInvalid (400), origin.ErrInvalidPath (400), or ErrRemoteDisabled (403).
func Resolve(cfg config.Config, q url.Values, accept string) (Plan, error) {
	var p Plan
	p.Source = q.Get("url")
	if p.Source == "" {
		return p, fmt.Errorf("%w: url is required", spec.ErrInvalid)
	}
	if strings.HasPrefix(p.Source, "http://") || strings.HasPrefix(p.Source, "https://") {
		return p, ErrRemoteDisabled
	}
	if err := origin.ValidatePath(p.Source); err != nil {
		return p, err
	}

	base := spec.Default()
	presetDPR := 100
	if name := q.Get("preset"); name != "" {
		preset, ok := cfg.Presets[name]
		if !ok {
			return p, fmt.Errorf("%w: unknown preset %q", spec.ErrInvalid, name)
		}
		var err error
		if base, presetDPR, err = presetSpec(cfg, preset); err != nil {
			return p, err
		}
		p.Preset = name
	}

	dpr := presetDPR
	if v := q.Get("dpr"); v != "" {
		var err error
		if dpr, err = spec.ParseDPR(v); err != nil {
			return p, err
		}
	}
	sp, err := spec.Parse(q, base, cfg.Limits.MaxTargetDimension, dpr)
	if err != nil {
		return p, err
	}
	if sp.Watermark != nil {
		if _, ok := cfg.Watermarks[sp.Watermark.Name]; !ok {
			return p, fmt.Errorf("%w: unknown watermark %q", spec.ErrInvalid, sp.Watermark.Name)
		}
	}
	if sp.Format == "" {
		if cfg.Server.AcceptNegotiation {
			sp.Format = Negotiate(accept)
			p.Negotiated = true
		} else {
			sp.Format = spec.JPEG
		}
	}
	p.Spec = sp
	p.Origin = OriginID
	p.Key = spec.Key(OriginID, p.Source, sp)
	return p, nil
}

// fromPreset converts a preset into a base spec. ValidatePresets runs at startup,
// so errors here do not happen for a loaded configuration.

// ValidatePresets checks every preset so a bad one fails at startup, not per request.

// Negotiate picks the best output for an Accept header (spec 10). Among equal
// weights the order AVIF > WebP > JPEG > PNG decides; wildcards and no match give JPEG.
func Negotiate(accept string) spec.Format {
	prefs := []struct {
		mime   string
		format spec.Format
	}{
		{"image/avif", spec.AVIF},
		{"image/webp", spec.WebP},
		{"image/jpeg", spec.JPEG},
		{"image/png", spec.PNG},
	}
	weights := map[string]float64{}
	for _, part := range strings.Split(accept, ",") {
		fields := strings.Split(strings.TrimSpace(part), ";")
		mime := strings.TrimSpace(fields[0])
		qv := 1.0
		for _, p := range fields[1:] {
			if p = strings.TrimSpace(p); strings.HasPrefix(p, "q=") {
				var v float64
				if _, err := fmt.Sscanf(p[2:], "%g", &v); err == nil {
					qv = v
				}
			}
		}
		weights[mime] = qv
	}
	best, bestQ := spec.JPEG, 0.0
	for _, pref := range prefs {
		if q := weights[pref.mime]; q > bestQ {
			best, bestQ = pref.format, q
		}
	}
	return best
}
