// Package spec parses /load query parameters into a canonical transform
// specification and derives the cache identity from it.
package spec

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/zeebo/blake3"
)

// Format is an output encoding.
type Format string

const (
	// JPEG is the JPEG output format.
	JPEG Format = "jpeg"
	// PNG is the PNG output format.
	PNG Format = "png"
	// GIF is the GIF output format.
	GIF Format = "gif"
	// WebP is the WebP output format.
	WebP Format = "webp"
	// AVIF is the AVIF output format.
	AVIF Format = "avif"
)

// ErrInvalid marks a parameter that failed validation (HTTP 400).
var ErrInvalid = errors.New("invalid parameter")

// Spec is a validated transform request. Zero W or H means unset.
type Spec struct {
	W, H      int // already multiplied by dpr
	Q         int
	Format    Format // empty means "not given": the server decides (default or Accept)
	Filter    string // empty means auto
	Fit       Fit
	Gravity   Gravity
	Rotate    int    // 0, 90, 180, 270
	Flip      Flip   // "", h, v, hv
	BG        string // 6 lowercase hex, or "" for none
	Filters   Filters
	Watermark *WatermarkSpec // nil when no watermark is requested
}

var filters = map[string]bool{
	"nearest": true, "box": true, "linear": true, "hermite": true,
	"catmullrom": true, "bspline": true, "gaussian": true, "lanczos": true,
}

// Default is the spec used when nothing else is given.
func Default() Spec {
	return Spec{Q: 75, Fit: FitFill, Gravity: DefaultGravity()}
}

// Parse validates the transform parameters of a /load query on top of base
// (typically a preset). Parameters present in q override base; the rest keep
// base values. maxDim bounds w and h after dpr scaling; dpr is in hundredths.
func Parse(q url.Values, base Spec, maxDim, dpr int) (Spec, error) {
	s := base
	var err error
	if q, err = canonicalAliases(q); err != nil {
		return s, err
	}
	// An empty value counts as absent, as in murklet: it keeps the base (preset) value.
	if v, ok := q["w"]; ok && v[0] != "" {
		if s.W, err = dim(v[0], "w", maxDim); err != nil {
			return s, err
		}
	}
	if v, ok := q["h"]; ok && v[0] != "" {
		if s.H, err = dim(v[0], "h", maxDim); err != nil {
			return s, err
		}
	}
	if v := q.Get("q"); v != "" {
		n, qerr := parseRange("q", "quality", v, 1, 100)
		if qerr != nil {
			return s, qerr
		}
		s.Q = n
	}
	if v := q.Get("f"); v != "" {
		if s.Format, err = ParseFormat(v); err != nil {
			return s, err
		}
	}
	if v := q.Get("filter"); v != "" {
		if s.Filter, err = ParseFilter(v); err != nil {
			return s, err
		}
	}
	if v := q.Get("fit"); v != "" {
		if s.Fit, err = ParseFit(v); err != nil {
			return s, err
		}
	}
	if v := q.Get("gravity"); v != "" {
		if s.Gravity, err = ParseGravity(v); err != nil {
			return s, err
		}
	}
	if v := q.Get("rotate"); v != "" {
		if s.Rotate, err = ParseRotate(v); err != nil {
			return s, err
		}
	}
	if v := q.Get("flip"); v != "" {
		if s.Flip, err = ParseFlip(v); err != nil {
			return s, err
		}
	}
	if v := q.Get("bg"); v != "" {
		if s.BG, err = ParseColour("background", v); err != nil {
			return s, err
		}
	}
	if s.Filters, err = parseFilters(q, base.Filters); err != nil {
		return s, err
	}
	if s.Watermark, err = parseWatermark(q, base.Watermark); err != nil {
		return s, err
	}
	if dpr != 100 {
		if s.W, err = applyDPR(s.W, dpr, maxDim); err != nil {
			return s, err
		}
		if s.H, err = applyDPR(s.H, dpr, maxDim); err != nil {
			return s, err
		}
	}
	return s, nil
}

func applyDPR(px, hundredths, maxDim int) (int, error) {
	if px == 0 {
		return 0, nil
	}
	n := ScaleDPR(px, hundredths)
	if n > maxDim {
		return 0, fmt.Errorf("%w: scaled dimension exceeds %d", ErrInvalid, maxDim)
	}
	return n, nil
}

// ParseFormat maps a user-supplied format name (case-insensitive, jpg alias) to a Format.
// queryAliases maps murklet's query-string aliases to their canonical keys. The
// same aliases exist in murklet's serde definitions.
var queryAliases = map[string][]string{
	"tint":      {"mono", "monochrome"},
	"wm":        {"watermark"},
	"grayscale": {"greyscale"},
	"invert":    {"negative"},
}

// canonicalAliases returns q with aliases rewritten to canonical keys. Giving a
// parameter and one of its aliases together is refused, as serde refuses a
// duplicate field.
func canonicalAliases(q url.Values) (url.Values, error) {
	var out url.Values
	for canon, aliases := range queryAliases {
		forms := append([]string{canon}, aliases...)
		var present []string
		for _, f := range forms {
			if q.Get(f) != "" {
				present = append(present, f)
			}
		}
		switch {
		case len(present) == 0:
			continue
		case len(present) > 1:
			return q, fmt.Errorf("%w: %q given more than once (%s)", ErrInvalid, canon, strings.Join(present, ", "))
		}
		if present[0] == canon {
			continue
		}
		if out == nil {
			out = clone(q)
		}
		out.Set(canon, q.Get(present[0]))
		out.Del(present[0])
	}
	if out == nil {
		return q, nil
	}
	return out, nil
}

func clone(q url.Values) url.Values {
	c := make(url.Values, len(q))
	for k, v := range q {
		c[k] = append([]string(nil), v...)
	}
	return c
}

// ParseFormat converts a format name to a Format, rejecting unknown names.
func ParseFormat(v string) (Format, error) {
	switch strings.ToLower(v) {
	case "jpg", "jpeg":
		return JPEG, nil
	case "png":
		return PNG, nil
	case "gif":
		return GIF, nil
	case "webp":
		return WebP, nil
	case "avif":
		return AVIF, nil
	}
	return "", fmt.Errorf("%w: unsupported output format: '%s'", ErrInvalid, v)
}

// ParseFilter validates a resampling filter name (case-insensitive).
func ParseFilter(v string) (string, error) {
	v = strings.ToLower(v)
	if !filters[v] {
		return "", fmt.Errorf("%w: unsupported resize filter: '%s'", ErrInvalid, v)
	}
	return v, nil
}

// dim parses a width or height with murklet's wording: a syntax error names the
// accepted range, and a number above maxDim reports the axis and the value.
func dim(v, name string, maxDim int) (int, error) {
	if v == "" {
		return 0, nil
	}
	axis := map[string]string{"w": "width", "h": "height"}[name]
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%w: %s must be an integer between 0 and %d, got '%s'", ErrInvalid, axis, maxDim, v)
	}
	if n > maxDim {
		return 0, fmt.Errorf("%w: %s must be between 1 and %d, got %d", ErrInvalid, axis, maxDim, n)
	}
	return n, nil
}

// Lossy reports whether q affects the output of this format.
func (f Format) Lossy() bool {
	return f == JPEG || f == WebP || f == AVIF
}

// Target computes output dimensions from the source size (spec 01, dimension rules).
func (s Spec) Target(origW, origH int) (int, int) {
	switch {
	case s.W == 0 && s.H == 0:
		return origW, origH
	case s.W == 0:
		return max(1, origW*s.H/origH), s.H
	case s.H == 0:
		return s.W, max(1, origH*s.W/origW)
	default:
		return s.W, s.H
	}
}

// ResolvedFilter returns the kernel name used for resampling. Auto follows
// murklet: catmullrom when the output has more pixels than the (cropped)
// source, lanczos otherwise.
func (s Spec) ResolvedFilter(srcW, srcH, outW, outH int) string {
	if s.Filter != "" {
		return s.Filter
	}
	if outW*outH > srcW*srcH {
		return "catmullrom"
	}
	return "lanczos"
}

// Canonical is murklet's canonical_representation for the implemented fields.
func (s Spec) Canonical() string {
	q := "-"
	if s.Format.Lossy() {
		q = strconv.Itoa(s.Q)
	}
	flt := s.Filter
	if flt == "" {
		flt = "auto"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "v1|f=%s|q=%s|w=%s|h=%s|flt=%s", s.Format, q, dimOr(s.W), dimOr(s.H), flt)
	if s.Fit != "" && s.Fit != FitFill {
		fmt.Fprintf(&b, "|fit=%s", s.Fit)
	}
	if s.Fit == FitCover && s.Gravity.Canonical() != "center" {
		fmt.Fprintf(&b, "|g=%s", s.Gravity.Canonical())
	}
	if s.Rotate != 0 {
		fmt.Fprintf(&b, "|rot=%d", s.Rotate)
	}
	if s.BG != "" {
		fmt.Fprintf(&b, "|bg=%s", s.BG)
	}
	if s.Flip != "" {
		fmt.Fprintf(&b, "|flip=%s", s.Flip)
	}
	s.Filters.appendCanonical(&b)
	if s.Watermark != nil {
		s.Watermark.appendCanonical(&b)
	}
	return b.String()
}

func dimOr(n int) string {
	if n == 0 {
		return "-"
	}
	return strconv.Itoa(n)
}

// CacheKey is the identity of one variant.
type CacheKey struct {
	SourceDigest string // 64 hex: BLAKE3("src:v1", origin, source)
	Digest       string // 64 hex: BLAKE3(origin, source, canonical), length-prefixed
	Format       Format
}

// ShardDir is the first two hex characters of the source digest, so all
// variants of one source share a directory bucket.
func (k CacheKey) ShardDir() string { return k.SourceDigest[:2] }

// FileName is "<digest>.<ext>".
func (k CacheKey) FileName() string { return k.Digest + "." + k.Format.Ext() }

// Ext is the file extension used for this format on disk (jpeg is stored as jpg).
func (f Format) Ext() string {
	if f == JPEG {
		return "jpg"
	}
	return string(f)
}

// Key derives the cache identity: BLAKE3 over length-prefixed fields.
// Matches murklet's CacheKey::from_parts so that identical requests get identical keys.
func Key(originID, source string, s Spec) CacheKey {
	srcDigest := SourceDigest(originID, source)

	h := blake3.New()
	writeLP(h, []byte(originID))
	writeLP(h, []byte(source))
	writeLP(h, []byte(s.Canonical()))
	return CacheKey{SourceDigest: srcDigest, Digest: hex.EncodeToString(h.Sum(nil)), Format: s.Format}
}

// SourceDigest identifies one upstream source; all variants of it share this
// directory, so purging a URL needs only this value.
func SourceDigest(originID, source string) string {
	h := blake3.New()
	writeLP(h, []byte("src:v1"))
	writeLP(h, []byte(originID))
	writeLP(h, []byte(source))
	return hex.EncodeToString(h.Sum(nil))
}

func writeLP(h *blake3.Hasher, b []byte) {
	var n [8]byte
	binary.LittleEndian.PutUint64(n[:], uint64(len(b)))
	_, _ = h.Write(n[:])
	_, _ = h.Write(b)
}
