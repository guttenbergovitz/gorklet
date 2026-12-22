package plan

import (
	"strings"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Negotiate picks the output format for an Accept header, constrained to
// allowed when it is non-empty. It ports murklet's negotiate_format_allowed:
// q values are read in thousandths, a media range with a malformed q is
// ignored, duplicates keep the highest q, and ties go AVIF > WebP > JPEG > PNG.
// With no positive match the fallback is JPEG, or the first allowed format
// when JPEG is not allowed.
func Negotiate(accept string, allowed []spec.Format) spec.Format {
	fallback := spec.JPEG
	if len(allowed) > 0 && !formatAllowed(allowed, spec.JPEG) {
		fallback = allowed[0]
	}
	if accept == "" {
		return fallback
	}

	var avifQ, webpQ, jpegQ, pngQ int
	for item := range strings.SplitSeq(accept, ",") {
		parts := strings.Split(item, ";")
		media := strings.TrimSpace(parts[0])
		if media == "" {
			continue
		}
		q, ok := parseQualityParams(parts[1:])
		if !ok {
			continue
		}
		switch strings.ToLower(media) {
		case "image/avif":
			avifQ = max(avifQ, q)
		case "image/webp":
			webpQ = max(webpQ, q)
		case "image/jpeg":
			jpegQ = max(jpegQ, q)
		case "image/png":
			pngQ = max(pngQ, q)
		}
	}

	candidates := []struct {
		format spec.Format
		q      int
	}{
		{spec.AVIF, avifQ},
		{spec.WebP, webpQ},
		{spec.JPEG, jpegQ},
		{spec.PNG, pngQ},
	}
	best, bestQ := fallback, 0
	for _, c := range candidates {
		if len(allowed) > 0 && !formatAllowed(allowed, c.format) {
			continue
		}
		if c.q > bestQ {
			best, bestQ = c.format, c.q
		}
	}
	return best
}

// parseQualityParams reads an optional q= parameter in milli-units (0..=1000).
// It reports false when the parameter is malformed.
func parseQualityParams(params []string) (int, bool) {
	q := 1000
	for _, p := range params {
		key, val, found := strings.Cut(strings.TrimSpace(p), "=")
		if !found || !strings.EqualFold(strings.TrimSpace(key), "q") {
			continue
		}
		v, ok := parseQMillis(strings.TrimSpace(val))
		if !ok {
			return 0, false
		}
		q = v
	}
	return q, true
}

// parseQMillis parses an RFC 9110 qvalue (0, 1, 0.xxx, 1.000) without floats.
func parseQMillis(raw string) (int, bool) {
	switch raw {
	case "1", "1.0", "1.00", "1.000":
		return 1000, true
	case "0":
		return 0, true
	}
	frac, ok := strings.CutPrefix(raw, "0.")
	if !ok || frac == "" || len(frac) > 3 {
		return 0, false
	}
	millis, place := 0, 100
	for i := 0; i < len(frac); i++ {
		c := frac[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		millis += int(c-'0') * place
		place /= 10
	}
	return millis, true
}
