package spec

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Filters are post-resize pixel filters. The zero value means "no filter".
// Ranges and canonical names mirror murklet domain/filters.rs.
type Filters struct {
	Grayscale    bool
	Invert       bool
	Blur         int    // sigma in tenths, 0 = off (5..=200)
	Sharpen      int    // sigma in tenths, 0 = off (5..=100)
	Brightness   int    // -100..=100, 0 = off
	Contrast     int    // -100..=100, 0 = off
	Saturation   int    // -100..=100, 0 = off
	Hue          int    // degrees 0..=359, 0 = off
	Gamma        int    // tenths 2..=50, 0 = off (10 is identity and is stored as 0)
	Sepia        int    // 0..=100, 0 = off
	Tint         string // 6 lowercase hex, "" = off
	DuoDark      string // 6 lowercase hex, "" = off
	DuoLight     string // 6 lowercase hex, "" = off
	Posterize    int    // 2..=16, 0 = off
	Threshold    int    // 0..=255, valid only when HasThreshold
	HasThreshold bool
	Pixelate     int // 2..=64, 0 = off
	Vignette     int // 0..=100, 0 = off
}

// IsZero reports whether no pixel filter is active.
func (f Filters) IsZero() bool {
	return f == Filters{}
}

// appendCanonical writes filter segments in murklet's fixed order. Flip is
// emitted by Spec.Canonical before these segments, as murklet does.
func (f Filters) appendCanonical(b *strings.Builder) {
	if f.Grayscale {
		b.WriteString("|gs=1")
	}
	if f.Invert {
		b.WriteString("|inv=1")
	}
	if f.Blur != 0 {
		fmt.Fprintf(b, "|blur=%d", f.Blur)
	}
	if f.Sharpen != 0 {
		fmt.Fprintf(b, "|sharp=%d", f.Sharpen)
	}
	if f.Brightness != 0 {
		fmt.Fprintf(b, "|bri=%d", f.Brightness)
	}
	if f.Contrast != 0 {
		fmt.Fprintf(b, "|con=%d", f.Contrast)
	}
	if f.Saturation != 0 {
		fmt.Fprintf(b, "|sat=%d", f.Saturation)
	}
	if f.Hue != 0 {
		fmt.Fprintf(b, "|hue=%d", f.Hue)
	}
	if f.Gamma != 0 {
		fmt.Fprintf(b, "|gam=%d", f.Gamma)
	}
	if f.Sepia != 0 {
		fmt.Fprintf(b, "|sep=%d", f.Sepia)
	}
	if f.Tint != "" {
		fmt.Fprintf(b, "|tint=%s", f.Tint)
	}
	if f.DuoDark != "" {
		fmt.Fprintf(b, "|duo=%s:%s", f.DuoDark, f.DuoLight)
	}
	if f.Posterize != 0 {
		fmt.Fprintf(b, "|post=%d", f.Posterize)
	}
	if f.HasThreshold {
		fmt.Fprintf(b, "|thr=%d", f.Threshold)
	}
	if f.Pixelate != 0 {
		fmt.Fprintf(b, "|pix=%d", f.Pixelate)
	}
	if f.Vignette != 0 {
		fmt.Fprintf(b, "|vig=%d", f.Vignette)
	}
}

// parseFilters applies the filter parameters present in q on top of base.
// Absent or empty parameters keep the base value, as murklet does for presets.
func parseFilters(q url.Values, base Filters) (Filters, error) {
	f := base
	var err error
	get := func(k string) (string, bool) {
		v := q.Get(k)
		return v, v != ""
	}

	if v, ok := get("grayscale"); ok {
		if f.Grayscale, err = parseBool("grayscale", v); err != nil {
			return f, err
		}
	}
	if v, ok := get("invert"); ok {
		if f.Invert, err = parseBool("invert", v); err != nil {
			return f, err
		}
	}
	if v, ok := get("blur"); ok {
		if f.Blur, err = parseSigma("blur", v, 5, 200, "0.5 and 20.0"); err != nil {
			return f, err
		}
	}
	if v, ok := get("sharpen"); ok {
		if f.Sharpen, err = parseSigma("sharpen", v, 5, 100, "0.5 and 10.0"); err != nil {
			return f, err
		}
	}
	if v, ok := get("brightness"); ok {
		if f.Brightness, err = parseRange("brightness", "brightness", v, -100, 100); err != nil {
			return f, err
		}
	}
	if v, ok := get("contrast"); ok {
		if f.Contrast, err = parseRange("contrast", "contrast", v, -100, 100); err != nil {
			return f, err
		}
	}
	if v, ok := get("saturation"); ok {
		if f.Saturation, err = parseRange("saturation", "saturation", v, -100, 100); err != nil {
			return f, err
		}
	}
	if v, ok := get("hue"); ok {
		n, herr := parseRange("hue", "hue rotation", v, -360, 360)
		if herr != nil {
			return f, herr
		}
		f.Hue = ((n % 360) + 360) % 360
	}
	if v, ok := get("gamma"); ok {
		t, gerr := parseTenths(v)
		if gerr != nil || t < 2 || t > 50 {
			return f, fmt.Errorf("%w: gamma must be between 0.2 and 5.0, got '%s'", ErrInvalid, v)
		}
		if t == 10 {
			t = 0
		}
		f.Gamma = t
	}
	if v, ok := get("sepia"); ok {
		switch strings.ToLower(v) {
		case "true":
			f.Sepia = 100
		case "false":
			f.Sepia = 0
		default:
			if n, serr := strconv.Atoi(v); serr != nil || n < 0 || n > 100 {
				return f, fmt.Errorf("%w: sepia must be between 0 and 100 (or true/false), got '%s'", ErrInvalid, v)
			}
			if f.Sepia, err = parseRange("sepia", "sepia", v, 0, 100); err != nil {
				return f, err
			}
		}
	}
	if v, ok := get("tint"); ok {
		c, cerr := ParseColour("tint", v)
		if cerr != nil {
			return f, cerr
		}
		f.Tint = c
	}
	if v, ok := get("duotone"); ok {
		dark, light, found := strings.Cut(v, ":")
		if !found {
			return f, fmt.Errorf("%w: duotone must be '<dark_hex>:<light_hex>' RGB hex pair, got '%s'", ErrInvalid, v)
		}
		d, derr := ParseColour("duotone", dark)
		l, lerr := ParseColour("duotone", light)
		if derr != nil || lerr != nil {
			return f, fmt.Errorf("%w: duotone must be '<dark_hex>:<light_hex>' RGB hex pair, got '%s'", ErrInvalid, v)
		}
		f.DuoDark, f.DuoLight = d, l
	}
	if v, ok := get("posterize"); ok {
		if f.Posterize, err = parseRange("posterize", "posterize levels", v, 2, 16); err != nil {
			return f, err
		}
	}
	if v, ok := get("threshold"); ok {
		if f.Threshold, err = parseRangeQuery("threshold", v, 0, 255); err != nil {
			return f, err
		}
		f.HasThreshold = true
	}
	if v, ok := get("pixelate"); ok {
		if f.Pixelate, err = parseRange("pixelate", "pixelate block size", v, 2, 64); err != nil {
			return f, err
		}
	}
	if v, ok := get("vignette"); ok {
		if f.Vignette, err = parseRange("vignette", "vignette strength", v, 0, 100); err != nil {
			return f, err
		}
	}
	return f, nil
}

func parseBool(name, v string) (bool, error) {
	switch strings.ToLower(v) {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	}
	return false, fmt.Errorf("%w: query parameter '%s' must be true, false, 1, or 0, got '%s'", ErrInvalid, name, v)
}

// parseRange reads an integer in [lo, hi], with murklet's two wordings. A value
// that is not an integer is a query-parameter error that names the key. An
// integer out of range is reported against the parameter's label.
func parseRange(key, label, v string, lo, hi int) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%w: query parameter '%s' must be an integer between %d and %d, got '%s'", ErrInvalid, key, lo, hi, v)
	}
	if n < lo || n > hi {
		return 0, fmt.Errorf("%w: %s must be between %d and %d, got %s", ErrInvalid, label, lo, hi, v)
	}
	return n, nil
}

// parseRangeQuery reads an integer in [lo, hi] reported entirely as a query
// parameter error, which is how murklet reports threshold.
func parseRangeQuery(key, v string, lo, hi int) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%w: query parameter '%s' must be an integer between %d and %d, got '%s'", ErrInvalid, key, lo, hi, v)
	}
	return n, nil
}

// parseSigma parses a decimal with at most one fractional digit into tenths
// and checks it against [lo, hi] tenths.
func parseSigma(name, v string, lo, hi int, bounds string) (int, error) {
	t, err := parseTenths(v)
	if err != nil || t < lo || t > hi {
		return 0, fmt.Errorf("%w: %s sigma must be between %s, got '%s'", ErrInvalid, name, bounds, v)
	}
	return t, nil
}

// parseTenths accepts "N" or "N.D" (one digit after the point) and returns
// tenths, matching murklet parse_tenths.
func parseTenths(v string) (int, error) {
	whole, frac, hasFrac := strings.Cut(v, ".")
	if whole == "" || !allDigits(whole) {
		return 0, errors.New("not a decimal")
	}
	if hasFrac && (len(frac) != 1 || !allDigits(frac)) {
		return 0, errors.New("not a decimal")
	}
	w, err := strconv.Atoi(whole)
	if err != nil || w > 6553 {
		return 0, errors.New("too large")
	}
	t := w * 10
	if hasFrac {
		t += int(frac[0] - '0')
	}
	return t, nil
}
