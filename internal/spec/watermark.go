package spec

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// WatermarkSpec places a named watermark (declared in config) over the output.
// Ranges and defaults mirror murklet domain/watermark.rs.
type WatermarkSpec struct {
	Name    string  // logical name from [watermarks]
	Pos     Gravity // anchor or focal point, default south-east
	Opacity int     // 1..=100, default 50
	Scale   int     // width percent of the target, 5..=100, default 20
}

var watermarkName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// IsWatermarkName reports whether name is a valid logical watermark identifier.
func IsWatermarkName(name string) bool { return watermarkName.MatchString(name) }

// parseWatermark applies wm, wm_pos, wm_opacity and wm_scale on top of base.
// Like murklet, the position, opacity and scale are validated even when no
// watermark name is given; only a non-empty name yields a WatermarkSpec.
func parseWatermark(q url.Values, base *WatermarkSpec) (*WatermarkSpec, error) {
	w := WatermarkSpec{Pos: mustGravity("se"), Opacity: 50, Scale: 20}
	name := ""
	if base != nil {
		w = *base
		name = base.Name
	}
	if v := q.Get("wm_pos"); v != "" {
		g, err := ParseGravity(v)
		if err != nil {
			return nil, err
		}
		w.Pos = g
	}
	if v := q.Get("wm_opacity"); v != "" {
		n, err := parseRange("wm_opacity", "watermark opacity", v, 1, 100)
		if err != nil {
			return nil, err
		}
		w.Opacity = n
	}
	if v := q.Get("wm_scale"); v != "" {
		n, err := parseRange("wm_scale", "watermark scale", v, 5, 100)
		if err != nil {
			return nil, err
		}
		w.Scale = n
	}
	if v := q.Get("wm"); v != "" {
		name = v
	}
	if name == "" {
		return nil, nil
	}
	if !IsWatermarkName(name) {
		return nil, fmt.Errorf("%w: watermark name %q must be ASCII letters, digits, '-' or '_'", ErrInvalid, name)
	}
	w.Name = name
	return &w, nil
}

func mustGravity(v string) Gravity {
	g, err := ParseGravity(v)
	if err != nil {
		panic(err)
	}
	return g
}

// appendCanonical writes |wm=name:pos:opacity:scale, as murklet does.
func (w WatermarkSpec) appendCanonical(b *strings.Builder) {
	fmt.Fprintf(b, "|wm=%s:%s:%s:%s", w.Name, w.Pos.Canonical(), strconv.Itoa(w.Opacity), strconv.Itoa(w.Scale))
}
