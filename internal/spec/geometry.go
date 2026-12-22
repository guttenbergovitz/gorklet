package spec

import (
	"fmt"
	"strconv"
	"strings"
)

// Fit is how a source is fitted into the target box (murklet FitMode).
type Fit string

const (
	// FitFill is the default fit, used when the request gives none.
	FitFill Fit = "fill"
	// FitContain fits the whole source inside the box, keeping its aspect ratio.
	FitContain Fit = "contain"
	// FitCover fills the box and crops the overflow, keeping the aspect ratio.
	FitCover Fit = "cover"
	// FitScaleDown fits like contain, but never enlarges the source.
	FitScaleDown Fit = "scale-down"
)

// ParseFit accepts fill, contain, cover, scale-down (and scale_down), case-insensitively.
func ParseFit(v string) (Fit, error) {
	switch strings.ToLower(v) {
	case "fill":
		return FitFill, nil
	case "contain":
		return FitContain, nil
	case "cover":
		return FitCover, nil
	case "scale-down", "scale_down":
		return FitScaleDown, nil
	}
	return "", fmt.Errorf("%w: unsupported fit mode: '%s'", ErrInvalid, v)
}

// Gravity is a crop anchor or a focal point, stored in milli-units (0..=1000).
type Gravity struct {
	Name     string // canonical anchor name, or "fp" for a focal point
	XM, YM   int    // anchor position in milli-units (0..=1000)
	Focal    bool
	Original string
}

var anchors = map[string][2]int{
	"center": {500, 500}, "north": {500, 0}, "south": {500, 1000}, "east": {1000, 500}, "west": {0, 500},
	"nw": {0, 0}, "ne": {1000, 0}, "sw": {0, 1000}, "se": {1000, 1000},
}

var anchorAliases = map[string]string{
	"center": "center", "centre": "center", "ce": "center",
	"north": "north", "no": "north", "top": "north",
	"south": "south", "so": "south", "bottom": "south",
	"east": "east", "ea": "east", "right": "east",
	"west": "west", "we": "west", "left": "west",
	"nw": "nw", "northwest": "nw", "north-west": "nw", "north_west": "nw",
	"ne": "ne", "northeast": "ne", "north-east": "ne", "north_east": "ne",
	"sw": "sw", "southwest": "sw", "south-west": "sw", "south_west": "sw",
	"se": "se", "southeast": "se", "south-east": "se", "south_east": "se",
}

// DefaultGravity is centre.
func DefaultGravity() Gravity { return Gravity{Name: "center", XM: 500, YM: 500} }

// ParseGravity accepts the anchor names, their short forms, and fp:<x>:<y> with 0..=1.
func ParseGravity(v string) (Gravity, error) {
	lower := strings.ToLower(v)
	if name, ok := anchorAliases[lower]; ok {
		a := anchors[name]
		return Gravity{Name: name, XM: a[0], YM: a[1], Original: v}, nil
	}
	if rest, ok := strings.CutPrefix(lower, "fp:"); ok {
		xs, ys, ok := strings.Cut(rest, ":")
		if ok {
			x, okx := parseUnitMillis(xs)
			y, oky := parseUnitMillis(ys)
			if okx && oky {
				return Gravity{Name: "fp", XM: x, YM: y, Focal: true, Original: v}, nil
			}
		}
	}
	return Gravity{}, fmt.Errorf("%w: unsupported gravity: '%s'", ErrInvalid, v)
}

// Canonical is murklet's form: anchor name or fp:<x>:<y>.
func (g Gravity) Canonical() string {
	if g.Focal {
		return fmt.Sprintf("fp:%d:%d", g.XM, g.YM)
	}
	return map[string]string{
		"center": "center", "north": "north", "south": "south", "east": "east", "west": "west",
		"nw": "nw", "ne": "ne", "sw": "sw", "se": "se",
	}[g.Name]
}

// parseUnitMillis parses a decimal in 0.0..=1.0 with at most 3 decimal places.
func parseUnitMillis(raw string) (int, bool) {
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
	for _, c := range frac {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, _ := strconv.Atoi(frac)
	for i := len(frac); i < 3; i++ {
		n *= 10
	}
	return n, true
}

// ParseRotate accepts 0, 90, 180, 270.
func ParseRotate(v string) (int, error) {
	switch v {
	case "0", "90", "180", "270":
		n, _ := strconv.Atoi(v)
		return n, nil
	}
	return 0, fmt.Errorf("%w: rotation must be 0, 90, 180, or 270, got %s", ErrInvalid, v)
}

// ParseDPR accepts 1.00..=3.00 (up to two decimals) and returns hundredths.
func ParseDPR(v string) (int, error) {
	bad := fmt.Errorf("%w: dpr must be between 1.0 and 3.0, got '%s'", ErrInvalid, v)
	whole, frac, hasDot := strings.Cut(v, ".")
	if whole == "" || !allDigits(whole) || len(whole) > 2 {
		return 0, bad
	}
	w, _ := strconv.Atoi(whole)
	f := 0
	if hasDot {
		if frac == "" || len(frac) > 2 || !allDigits(frac) {
			return 0, bad
		}
		f, _ = strconv.Atoi(frac)
		if len(frac) == 1 {
			f *= 10
		}
	}
	h := w*100 + f
	if h < 100 || h > 300 {
		return 0, bad
	}
	return h, nil
}

// ScaleDPR scales a pixel dimension by dpr hundredths, rounding half up.
func ScaleDPR(px, hundredths int) int {
	return (px*hundredths + 50) / 100
}

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// Flip is a mirror operation.
type Flip string

// ParseFlip accepts h, v, hv (aliases vh, both). Empty means none.
func ParseFlip(v string) (Flip, error) {
	switch strings.ToLower(v) {
	case "h":
		return "h", nil
	case "v":
		return "v", nil
	case "hv", "vh", "both":
		return "hv", nil
	}
	return "", fmt.Errorf("%w: unsupported flip mode: '%s' (use h, v, or hv)", ErrInvalid, v)
}

// ParseColour accepts 3 or 6 hex digits, optionally with a leading '#'.
// Returns lowercase 6-digit hex, the form murklet uses. name labels the error.
func ParseColour(name, v string) (string, error) {
	h := strings.TrimPrefix(v, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return "", fmt.Errorf("%w: %s must be 3- or 6-digit RGB hex, got '%s'", ErrInvalid, name, v)
	}
	if _, err := strconv.ParseUint(h, 16, 32); err != nil {
		return "", fmt.Errorf("%w: %s must be 3- or 6-digit RGB hex, got '%s'", ErrInvalid, name, v)
	}
	return strings.ToLower(h), nil
}
