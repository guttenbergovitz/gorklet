package transform

import (
	"image"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Watermark placement and blending port murklet src/engine/watermark.rs.
// The watermark is resized with the same auto filter rule as murklet's
// fast_image_resize call, then composited with straight-alpha source-over.

const watermarkMarginPercent = 2

// applyWatermark places wm on img using w. The watermark is always resized with
// the automatic filter, as murklet does (select_for with no request).
func applyWatermark(img, wm *image.NRGBA, w spec.WatermarkSpec) *image.NRGBA {
	tw, th := img.Bounds().Dx(), img.Bounds().Dy()
	ww, wh := wm.Bounds().Dx(), wm.Bounds().Dy()
	if tw == 0 || th == 0 || ww == 0 || wh == 0 {
		return img
	}
	dw, dh := watermarkDims(tw, th, ww, wh, w.Scale)
	if dw != ww || dh != wh {
		filter := spec.Spec{}.ResolvedFilter(ww, wh, dw, dh)
		wm = firResizeNRGBA(wm, dw, dh, filter)
	}
	ox, oy := watermarkOrigin(tw, th, dw, dh, w.Pos)

	out := image.NewNRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			si := wm.PixOffset(x, y)
			effA := (int(wm.Pix[si+3])*w.Opacity + 50) / 100
			if effA == 0 {
				continue
			}
			di := out.PixOffset(ox+x, oy+y)
			compositeOver(out.Pix[di:di+4], wm.Pix[si:si+3], effA)
		}
	}
	return out
}

// compositeOver blends src (RGB) with effA (0..=255) over dst (RGBA), in place.
// Opaque destinations use exact integer blending; partially transparent ones
// use the float source-over formula from murklet.
func compositeOver(dst []uint8, src []uint8, effA int) {
	da := int(dst[3])
	if da == 255 {
		inv := 255 - effA
		for c := 0; c < 3; c++ {
			dst[c] = uint8((int(src[c])*effA + int(dst[c])*inv + 127) / 255)
		}
		return
	}
	saF := float32(effA) / 255
	daF := float32(da) / 255
	invSa := 1 - saF
	outA := saF + float32(daF*invSa)
	if outA <= 0 {
		return
	}
	for c := 0; c < 3; c++ {
		num := float32(float32(float32(src[c])*saF) + float32(float32(float32(dst[c])*daF)*invSa))
		dst[c] = clampRound(num / outA)
	}
	dst[3] = clampRound(float32(outA * 255))
}

// watermarkDims scales the watermark to scale percent of the target width,
// keeps its aspect ratio, and clamps to the target height.
func watermarkDims(tw, th, ww, wh, scale int) (int, int) {
	outW := max(min((tw*scale+50)/100, tw), 1)
	outH := max((outW*wh+ww/2)/ww, 1)
	if outH > th {
		outH = th
		outW = min(max((outH*ww+wh/2)/wh, 1), tw)
	}
	return outW, outH
}

// watermarkOrigin returns the top-left corner for a watermark of size ww x wh.
// Named anchors keep a 2% margin from the edge. A focal point centres the
// watermark on fp:x:y.
func watermarkOrigin(tw, th, ww, wh int, pos spec.Gravity) (int, int) {
	maxX, maxY := tw-ww, th-wh
	if pos.Focal {
		fx := tw * pos.XM / 1000
		fy := th * pos.YM / 1000
		return clampInt(fx-ww/2, 0, maxX), clampInt(fy-wh/2, 0, maxY)
	}
	marginX := min(tw*watermarkMarginPercent/100, maxX)
	marginY := min(th*watermarkMarginPercent/100, maxY)

	name := pos.Canonical()
	var x, y int
	switch name {
	case "west", "nw", "sw":
		x = marginX
	case "east", "ne", "se":
		x = maxX - marginX
	default:
		x = maxX / 2
	}
	switch name {
	case "north", "nw", "ne":
		y = marginY
	case "south", "sw", "se":
		y = maxY - marginY
	default:
		y = maxY / 2
	}
	return x, y
}

func clampInt(v, lo, hi int) int {
	return max(lo, min(hi, v))
}
