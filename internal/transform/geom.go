package transform

import (
	"image"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Rect is a crop window in source pixels.
type Rect struct{ X, Y, W, H int }

// Plan is the crop (nil for none) and the output size for a source.
type Plan struct {
	Crop       *Rect
	OutW, OutH int
}

// OutputSize returns the pixels a source of srcW x srcH produces for s: rotation
// first, then the fit. It is the size the encoder and the output buffers see.
func OutputSize(srcW, srcH int, s spec.Spec) (int, int) {
	if s.Rotate == 90 || s.Rotate == 270 {
		srcW, srcH = srcH, srcW
	}
	p := PlanResize(srcW, srcH, s)
	return p.OutW, p.OutH
}

// PlanResize ports murklet's plan_resize: how to fit a source of srcW x srcH into s.W x s.H.
func PlanResize(srcW, srcH int, s spec.Spec) Plan {
	switch s.Fit {
	case spec.FitContain:
		w, h := resolveContain(srcW, srcH, s.W, s.H, false)
		return Plan{OutW: w, OutH: h}
	case spec.FitScaleDown:
		w, h := resolveContain(srcW, srcH, s.W, s.H, true)
		return Plan{OutW: w, OutH: h}
	case spec.FitCover:
		return resolveCover(srcW, srcH, s)
	}
	w, h := resolveTarget(srcW, srcH, s.W, s.H)
	return Plan{OutW: w, OutH: h}
}

// resolveTarget is murklet's TargetDimensions::resolve, used by fill and by
// single-axis targets: one axis keeps the aspect ratio (floor, at least 1).
func resolveTarget(srcW, srcH, w, h int) (int, int) {
	switch {
	case w == 0 && h == 0:
		return srcW, srcH
	case w == 0:
		return max(1, srcW*h/srcH), h
	case h == 0:
		return w, max(1, srcH*w/srcW)
	}
	return w, h
}

func resolveContain(srcW, srcH, tw, th int, preventUpscale bool) (int, int) {
	var w, h int
	switch {
	case tw == 0 && th == 0:
		w, h = srcW, srcH
	case tw == 0 || th == 0:
		w, h = resolveTarget(srcW, srcH, tw, th)
	case srcW*th >= tw*srcH:
		// Source is wider than the box: width constrains.
		w, h = tw, max(1, srcH*tw/srcW)
	default:
		w, h = max(1, srcW*th/srcH), th
	}
	if preventUpscale && (w > srcW || h > srcH) {
		return srcW, srcH
	}
	return w, h
}

func resolveCover(srcW, srcH int, s spec.Spec) Plan {
	if s.W == 0 || s.H == 0 {
		w, h := resolveTarget(srcW, srcH, s.W, s.H)
		return Plan{OutW: w, OutH: h}
	}
	tw, th := s.W, s.H
	plan := Plan{OutW: tw, OutH: th}
	var cropW, cropH int
	switch {
	case srcW*th > tw*srcH:
		// Source is wider than the target ratio: crop horizontally.
		cropW, cropH = min(max(1, srcH*tw/th), srcW), srcH
	case srcW*th < tw*srcH:
		// Source is taller: crop vertically.
		cropW, cropH = srcW, min(max(1, srcW*th/tw), srcH)
	default:
		return plan
	}
	x, y := cropOrigin(srcW, srcH, cropW, cropH, s.Gravity)
	if cropW != srcW || cropH != srcH {
		plan.Crop = &Rect{X: x, Y: y, W: cropW, H: cropH}
	}
	return plan
}

// cropOrigin places the crop window by anchor, or centres it on a focal point, clamped inside the source.
func cropOrigin(srcW, srcH, cropW, cropH int, g spec.Gravity) (int, int) {
	maxX, maxY := srcW-cropW, srcH-cropH
	if g.Focal {
		fx := srcW * g.XM / 1000
		fy := srcH * g.YM / 1000
		return clamp(fx-cropW/2, 0, maxX), clamp(fy-cropH/2, 0, maxY)
	}
	return maxX * g.XM / 1000, maxY * g.YM / 1000
}

func clamp(v, lo, hi int) int {
	return max(lo, min(v, hi))
}

// rotateCW rotates an image 90 degrees clockwise.
func rotateCW(src *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.SetNRGBA(h-1-y, x, src.NRGBAAt(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

// rotate applies a clockwise rotation of 0, 90, 180 or 270 degrees.
func rotate(src *image.NRGBA, deg int) *image.NRGBA {
	switch deg {
	case 90:
		return rotateCW(src)
	case 180:
		return rotateCW(rotateCW(src))
	case 270:
		return rotateCW(rotateCW(rotateCW(src)))
	}
	return src
}

// flip mirrors horizontally ("h"), vertically ("v") or both ("hv").
func flip(src *image.NRGBA, mode spec.Flip) *image.NRGBA {
	if mode == "" {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx, sy := x, y
			if mode == "h" || mode == "hv" {
				sx = w - 1 - x
			}
			if mode == "v" || mode == "hv" {
				sy = h - 1 - y
			}
			dst.SetNRGBA(x, y, src.NRGBAAt(b.Min.X+sx, b.Min.Y+sy))
		}
	}
	return dst
}

// applyOrientation maps an EXIF orientation value (1..8) to the upright image.
func applyOrientation(src *image.NRGBA, o int) *image.NRGBA {
	switch o {
	case 2:
		return flip(src, "h")
	case 3:
		return rotate(src, 180)
	case 4:
		return flip(src, "v")
	case 5:
		return rotate(flip(src, "h"), 270)
	case 6:
		return rotate(src, 90)
	case 7:
		return rotate(flip(src, "h"), 90)
	case 8:
		return rotate(src, 270)
	}
	return src
}
