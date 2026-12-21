package plan

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// presetSpec turns a [presets.<name>] table into a base spec and its dpr
// (hundredths). The preset goes through the same parser as request
// parameters, so a preset and the equivalent query validate identically.
// dpr is returned apart so the query can override it, as murklet does.
func presetSpec(cfg config.Config, pr config.Preset, maxDim int) (spec.Spec, int, error) {
	v := presetValues(pr)
	if name := v.Get("wm"); name != "" {
		if _, ok := cfg.Watermarks[name]; !ok {
			return spec.Default(), 100, fmt.Errorf("%w: preset references undeclared watermark %q", spec.ErrInvalid, name)
		}
	}
	dpr := 100
	if pr.DPR != nil {
		var err error
		if dpr, err = spec.ParseDPR(*pr.DPR); err != nil {
			return spec.Default(), 100, err
		}
	}
	s, err := spec.Parse(v, spec.Default(), maxDim, 100)
	return s, dpr, err
}

// ValidatePresets checks every preset at startup, so a bad preset stops the
// server instead of failing at request time.
func ValidatePresets(cfg config.Config) error {
	for name, pr := range cfg.Presets {
		if _, _, err := presetSpec(cfg, pr, cfg.Limits.MaxTargetDimension); err != nil {
			return fmt.Errorf("preset %q: %w", name, err)
		}
	}
	return nil
}

// presetValues maps preset keys to the request parameter names they stand for.
// dpr is excluded: it is applied separately (see presetSpec).
func presetValues(pr config.Preset) url.Values {
	v := url.Values{}
	str := func(key string, p *string) {
		if p != nil {
			v.Set(key, *p)
		}
	}
	num := func(key string, p *int) {
		if p != nil {
			v.Set(key, strconv.Itoa(*p))
		}
	}
	boolean := func(key string, p *bool) {
		if p != nil {
			v.Set(key, strconv.FormatBool(*p))
		}
	}
	num("w", pr.Width)
	num("h", pr.Height)
	num("q", pr.Quality)
	str("f", pr.Format)
	str("filter", pr.Filter)
	str("fit", pr.Fit)
	str("gravity", pr.Gravity)
	num("rotate", pr.Rotate)
	str("bg", pr.BG)
	str("flip", pr.Flip)
	boolean("grayscale", pr.Grayscale)
	boolean("invert", pr.Invert)
	str("blur", pr.Blur)
	str("sharpen", pr.Sharpen)
	num("brightness", pr.Brightness)
	num("contrast", pr.Contrast)
	num("saturation", pr.Saturation)
	num("hue", pr.Hue)
	str("gamma", pr.Gamma)
	num("sepia", pr.Sepia)
	for _, t := range []*string{pr.Tint, pr.Mono, pr.Monochrome} {
		str("tint", t)
	}
	str("duotone", pr.Duotone)
	num("posterize", pr.Posterize)
	num("threshold", pr.Threshold)
	num("pixelate", pr.Pixelate)
	num("vignette", pr.Vignette)
	for _, w := range []*string{pr.Watermark, pr.WM} {
		str("wm", w)
	}
	str("wm_pos", pr.WMPos)
	num("wm_opacity", pr.WMOpacity)
	num("wm_scale", pr.WMScale)
	return v
}
