package transform

import (
	"image"
	"math"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Pixel filters port murklet src/engine/pipeline.rs and the image crate 0.25.9
// functions it calls (brighten, adjust_contrast, huerotate, grayscale, invert,
// fast_blur, unsharpen). Float math stays in float32 where Rust uses f32, and
// explicit float32() conversions stop the compiler fusing multiply-adds, so
// rounding follows the same steps as the Rust code.

// applyPixelFilters runs the active filters in murklet's fixed order.
func applyPixelFilters(img *image.NRGBA, f spec.Filters) *image.NRGBA {
	if f.IsZero() {
		return img
	}
	if f.Brightness != 0 {
		img = mapPixels(img, brightnessFn(f.Brightness))
	}
	if f.Contrast != 0 {
		img = mapPixels(img, contrastFn(f.Contrast))
	}
	if f.Saturation != 0 {
		img = mapPixels(img, saturationFn(f.Saturation))
	}
	if f.Hue != 0 {
		img = mapPixels(img, hueFn(f.Hue))
	}
	if f.Gamma != 0 {
		img = mapPixels(img, lutFn(gammaLUT(float32(f.Gamma)/10)))
	}
	if f.Grayscale {
		img = mapPixels(img, grayscaleFn)
	}
	if f.Sepia != 0 {
		img = mapPixels(img, sepiaFn(f.Sepia))
	}
	if f.Tint != "" {
		img = mapPixels(img, tintFn(hexRGB(f.Tint)))
	}
	if f.DuoDark != "" {
		img = mapPixels(img, duotoneFn(hexRGB(f.DuoDark), hexRGB(f.DuoLight)))
	}
	if f.Posterize != 0 {
		img = mapPixels(img, lutFn(posterizeLUT(f.Posterize)))
	}
	if f.HasThreshold {
		img = mapPixels(img, thresholdFn(f.Threshold))
	}
	if f.Invert {
		img = mapPixels(img, invertFn)
	}
	if f.Pixelate != 0 {
		img = pixelate(img, f.Pixelate)
	}
	if f.Blur != 0 {
		img = boxBlur(img, float32(f.Blur)/10)
	}
	if f.Sharpen != 0 {
		img = unsharpen(img, float32(f.Sharpen)/10, 1)
	}
	if f.Vignette != 0 {
		img = vignette(img, f.Vignette)
	}
	return img
}

type rgb struct{ r, g, b uint8 }

type pixelFn func(r, g, b uint8) (uint8, uint8, uint8)

// mapPixels applies fn to RGB and leaves alpha untouched, on a copy.
func mapPixels(src *image.NRGBA, fn pixelFn) *image.NRGBA {
	out := image.NewNRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2] = fn(out.Pix[i], out.Pix[i+1], out.Pix[i+2])
	}
	return out
}

func lutFn(lut [256]uint8) pixelFn {
	return func(r, g, b uint8) (uint8, uint8, uint8) {
		return lut[r], lut[g], lut[b]
	}
}

// luma709 is murklet's integer Rec.709 luminance used by tint, duotone and threshold.
func luma709(r, g, b uint8) uint32 {
	return (54*uint32(r) + 183*uint32(g) + 19*uint32(b) + 128) >> 8
}

// clampRound maps a float to u8 the way murklet clamp_f32_to_u8 does.
func clampRound(v float32) uint8 {
	return uint8(math.Max(0, math.Min(255, math.Round(float64(v)))))
}

// clampTrunc maps a float to u8 the way image::NumCast does (truncation).
func clampTrunc(v float32) uint8 {
	return uint8(math.Max(0, math.Min(255, float64(v))))
}

// brighten: image::brighten, per channel clamp(c + value, 0, 255).
func brightnessFn(amt int) pixelFn {
	clampI := func(v int) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	return func(r, g, b uint8) (uint8, uint8, uint8) {
		return clampI(int(r) + amt), clampI(int(g) + amt), clampI(int(b) + amt)
	}
}

// adjust_contrast: image::contrast, percent = ((100 + c) / 100)^2 in f32.
func contrastFn(amt int) pixelFn {
	base := float32(100+amt) / 100
	percent := base * base
	one := func(c uint8) uint8 {
		t := float32((float32(c)/255 - 0.5) * percent)
		d := float32(t+0.5) * 255
		return clampTrunc(d)
	}
	return func(r, g, b uint8) (uint8, uint8, uint8) {
		return one(r), one(g), one(b)
	}
}

// saturation: murklet apply_saturation, Rec.709 luma around each channel.
func saturationFn(amt int) pixelFn {
	factor := float32(1.0 + float32(amt)/100.0)
	return func(r, g, b uint8) (uint8, uint8, uint8) {
		rf, gf, bf := float32(r), float32(g), float32(b)
		luma := float32(float32(float32(0.2126*rf)+float32(0.7152*gf)) + float32(0.0722*bf))
		return clampRound(luma + float32((rf-luma)*factor)),
			clampRound(luma + float32((gf-luma)*factor)),
			clampRound(luma + float32((bf-luma)*factor))
	}
}

// huerotate: image::huerotate, f64 matrix, results truncated to u8.
func hueFn(degrees int) pixelFn {
	angle := float64(degrees) * (math.Pi / 180)
	c, s := math.Cos(angle), math.Sin(angle)
	m := [9]float64{
		0.213 + c*0.787 - s*0.213, 0.715 - c*0.715 - s*0.715, 0.072 - c*0.072 + s*0.928,
		0.213 - c*0.213 + s*0.143, 0.715 + c*0.285 + s*0.140, 0.072 - c*0.072 - s*0.283,
		0.213 - c*0.213 - s*0.787, 0.715 - c*0.715 + s*0.715, 0.072 + c*0.928 + s*0.072,
	}
	clamp := func(v float64) uint8 {
		return uint8(math.Max(0, math.Min(255, v)))
	}
	return func(r, g, b uint8) (uint8, uint8, uint8) {
		rf, gf, bf := float64(r), float64(g), float64(b)
		nr := float64(m[0]*rf) + float64(m[1]*gf) + float64(m[2]*bf)
		ng := float64(m[3]*rf) + float64(m[4]*gf) + float64(m[5]*bf)
		nb := float64(m[6]*rf) + float64(m[7]*gf) + float64(m[8]*bf)
		return clamp(nr), clamp(ng), clamp(nb)
	}
}

// gammaLUT: murklet apply_gamma, inverse power curve on normalised values.
func gammaLUT(gamma float32) [256]uint8 {
	var lut [256]uint8
	inv := 1 / gamma
	for i := range lut {
		norm := float32(i) / 255
		p := float32(math.Pow(float64(norm), float64(inv)))
		lut[i] = clampRound(float32(p * 255))
	}
	return lut
}

// posterizeLUT: murklet apply_posterize, quantise to levels-1 steps.
func posterizeLUT(levels int) [256]uint8 {
	steps := float32(max(levels-1, 1))
	var lut [256]uint8
	for i := range lut {
		norm := float32(i) / 255
		q := float32(math.Round(float64(float32(norm*steps)))) / steps
		lut[i] = clampRound(float32(q * 255))
	}
	return lut
}

// grayscale: image::grayscale, Luma = (2126 R + 7152 G + 722 B) / 10000.
func grayscaleFn(r, g, b uint8) (uint8, uint8, uint8) {
	l := uint8((2126*uint32(r) + 7152*uint32(g) + 722*uint32(b)) / 10000)
	return l, l, l
}

// sepia: murklet apply_sepia, matrix blended by strength.
func sepiaFn(amt int) pixelFn {
	strength := float32(amt) / 100
	return func(r, g, b uint8) (uint8, uint8, uint8) {
		rf, gf, bf := float32(r), float32(g), float32(b)
		sr := minF32(float32(float32(float32(0.393*rf)+float32(0.769*gf))+float32(0.189*bf)), 255)
		sg := minF32(float32(float32(float32(0.349*rf)+float32(0.686*gf))+float32(0.168*bf)), 255)
		sb := minF32(float32(float32(float32(0.272*rf)+float32(0.534*gf))+float32(0.131*bf)), 255)
		return clampRound(rf + float32((sr-rf)*strength)),
			clampRound(gf + float32((sg-gf)*strength)),
			clampRound(bf + float32((sb-bf)*strength))
	}
}

func minF32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

// tint: murklet apply_monochrome_tint, exact integer black -> tint -> white ramp.
func tintFn(t rgb) pixelFn {
	ramp := func(base uint8, luma uint32) uint8 {
		b := uint32(base)
		var out uint32
		if luma <= 128 {
			out = (b*luma + 64) / 128
		} else {
			out = b + ((255-b)*(luma-128)+63)/127
		}
		return uint8(out)
	}
	return func(r, g, b uint8) (uint8, uint8, uint8) {
		l := luma709(r, g, b)
		return ramp(t.r, l), ramp(t.g, l), ramp(t.b, l)
	}
}

// duotone: murklet apply_duotone, linear dark -> light by luma.
func duotoneFn(dark, light rgb) pixelFn {
	lerp := func(d, l uint8, luma, inv uint32) uint8 {
		return uint8((uint32(d)*inv + uint32(l)*luma + 127) / 255)
	}
	return func(r, g, b uint8) (uint8, uint8, uint8) {
		luma := luma709(r, g, b)
		inv := 255 - luma
		return lerp(dark.r, light.r, luma, inv),
			lerp(dark.g, light.g, luma, inv),
			lerp(dark.b, light.b, luma, inv)
	}
}

// threshold: murklet apply_threshold, binary by luma >= limit.
func thresholdFn(limit int) pixelFn {
	return func(r, g, b uint8) (uint8, uint8, uint8) {
		var v uint8
		if luma709(r, g, b) >= uint32(limit) {
			v = 255
		}
		return v, v, v
	}
}

func invertFn(r, g, b uint8) (uint8, uint8, uint8) {
	return 255 - r, 255 - g, 255 - b
}

// pixelate: murklet apply_pixelate, average RGB per block, alpha kept.
func pixelate(src *image.NRGBA, block int) *image.NRGBA {
	out := image.NewNRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	for by := 0; by < h; by += block {
		yEnd := min(by+block, h)
		for bx := 0; bx < w; bx += block {
			xEnd := min(bx+block, w)
			var sr, sg, sb, n uint64
			for y := by; y < yEnd; y++ {
				for x := bx; x < xEnd; x++ {
					i := src.PixOffset(x, y)
					sr += uint64(src.Pix[i])
					sg += uint64(src.Pix[i+1])
					sb += uint64(src.Pix[i+2])
					n++
				}
			}
			ar, ag, ab := uint8(sr/n), uint8(sg/n), uint8(sb/n)
			for y := by; y < yEnd; y++ {
				for x := bx; x < xEnd; x++ {
					i := out.PixOffset(x, y)
					out.Pix[i], out.Pix[i+1], out.Pix[i+2] = ar, ag, ab
				}
			}
		}
	}
	return out
}

// vignette: murklet apply_vignette, radial darkening on normalised distance.
func vignette(src *image.NRGBA, strength int) *image.NRGBA {
	out := image.NewNRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	cx := float32(w) * 0.5
	cy := float32(h) * 0.5
	if cx <= 0 || cy <= 0 {
		return out
	}
	intensity := float32(strength) / 100
	for y := 0; y < h; y++ {
		dy := (float32(y) + 0.5 - cy) / cy
		for x := 0; x < w; x++ {
			dx := (float32(x) + 0.5 - cx) / cx
			d2 := float32(float32(dx*dx)+float32(dy*dy)) * 0.5
			factor := float32(1 - float32(intensity*d2))
			factor = minF32(maxF32(factor, 0), 1)
			i := out.PixOffset(x, y)
			out.Pix[i] = clampRound(float32(float32(src.Pix[i]) * factor))
			out.Pix[i+1] = clampRound(float32(float32(src.Pix[i+1]) * factor))
			out.Pix[i+2] = clampRound(float32(float32(src.Pix[i+2]) * factor))
		}
	}
	return out
}

func maxF32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// boxRadii: image::fast_blur boxes_for_gauss with three passes.
func boxRadii(sigma float32) [3]int {
	const n = 3
	wIdeal := float32(math.Sqrt(float64(float32(12*sigma*sigma)/n + 1)))
	wL := float32(math.Floor(float64(wIdeal)))
	if int(wL)%2 == 0 {
		wL--
	}
	wU := wL + 2
	mIdeal := float32(0.25*n*(wL+3)) - float32(3*sigma*sigma)*(1/(wL+1))
	m := int(math.Round(float64(mIdeal)))
	if m < 0 {
		m = 0
	}
	var radii [3]int
	for i := 0; i < n; i++ {
		w := int(wU)
		if i < m {
			w = int(wL)
		}
		r := max(w-1, 0) / 2
		if r%2 == 0 {
			r++
		}
		radii[i] = r
	}
	return radii
}

// boxBlur runs three horizontal+vertical box passes; every pass rounds to u8
// and clamps at the edges, as fast_blur does.
func boxBlur(src *image.NRGBA, sigma float32) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w == 0 || h == 0 {
		return src
	}
	cur := append([]uint8(nil), src.Pix...)
	for _, r := range boxRadii(sigma) {
		tmp := boxPass(cur, w, h, r, true)
		cur = boxPass(tmp, w, h, r, false)
	}
	return &image.NRGBA{Pix: cur, Stride: src.Stride, Rect: src.Rect}
}

// boxPass averages a window of 2r+1 samples per pixel along one axis, with
// clamped edges. Sums are exact integers, so the f32 result matches fast_blur.
func boxPass(pix []uint8, w, h, r int, horizontal bool) []uint8 {
	out := make([]uint8, len(pix))
	weight := float32(1) / float32(2*r+1)
	lines, length := h, w
	if !horizontal {
		lines, length = w, h
	}
	idx := func(line, pos int) int {
		if horizontal {
			return (line*w + pos) * 4
		}
		return (pos*w + line) * 4
	}
	clampPos := func(p int) int {
		if p < 0 {
			return 0
		}
		if p >= length {
			return length - 1
		}
		return p
	}
	for line := 0; line < lines; line++ {
		for ch := 0; ch < 4; ch++ {
			sum := 0
			for k := -r; k <= r; k++ {
				sum += int(pix[idx(line, clampPos(k))+ch])
			}
			for pos := 0; pos < length; pos++ {
				out[idx(line, pos)+ch] = clampRound(float32(float32(sum) * weight))
				sum += int(pix[idx(line, clampPos(pos+r+1))+ch])
				sum -= int(pix[idx(line, clampPos(pos-r))+ch])
			}
		}
	}
	return out
}

// unsharpen: image::unsharpen, gaussian blur then add back differences
// above the threshold.
func unsharpen(src *image.NRGBA, sigma float32, threshold int) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w == 0 || h == 0 {
		return src
	}
	kernel := gaussianKernel(gaussianKernelSize(sigma), sigma)
	blurred := gaussianBlur(src.Pix, w, h, kernel)

	out := image.NewNRGBA(src.Bounds())
	for i := range src.Pix {
		orig := int(src.Pix[i])
		diff := orig - int(blurred[i])
		v := orig
		if diff < -threshold || diff > threshold {
			v = max(0, min(255, orig+diff))
		}
		out.Pix[i] = uint8(v)
	}
	return out
}

// gaussianKernelSize: image::sample kernel_size_from_sigma (always odd, >= 3).
func gaussianKernelSize(sigma float32) int {
	possible := int(float32((float32(sigma)-0.8)/0.3+1)*2 + 1)
	if possible < 3 {
		possible = 3
	}
	if possible%2 == 0 {
		possible++
	}
	return possible
}

// gaussianKernel: image::sample get_gaussian_kernel_1d, normalised in f32.
func gaussianKernel(width int, sigma float32) []float32 {
	kernel := make([]float32, width)
	scale := 1 / (float32(math.Sqrt(2*math.Pi)) * sigma)
	mean := float32(width / 2)
	var sum float32
	for x := range kernel {
		d := (float32(x) - mean) / sigma
		kernel[x] = float32(math.Exp(float64(-0.5*d*d))) * scale
		sum += kernel[x]
	}
	if sum != 0 {
		inv := 1 / sum
		for x := range kernel {
			kernel[x] *= inv
		}
	}
	return kernel
}

// gaussianBlur runs a separable f32 convolution with clamped edges and rounds
// each channel to u8 (FloatNearest). Alpha is blurred like colour, as in Rust.
func gaussianBlur(pix []uint8, w, h int, kernel []float32) []uint8 {
	half := len(kernel) / 2
	tmp := make([]float32, len(pix))
	at := func(x, y, ch int) float32 {
		x = max(0, min(w-1, x))
		return float32(pix[(y*w+x)*4+ch])
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			for ch := 0; ch < 4; ch++ {
				var acc float32
				for k, wt := range kernel {
					acc += float32(at(x+k-half, y, ch) * wt)
				}
				tmp[(y*w+x)*4+ch] = acc
			}
		}
	}
	out := make([]uint8, len(pix))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			for ch := 0; ch < 4; ch++ {
				var acc float32
				for k, wt := range kernel {
					yy := max(0, min(h-1, y+k-half))
					acc += float32(tmp[(yy*w+x)*4+ch] * wt)
				}
				out[(y*w+x)*4+ch] = clampRound(acc)
			}
		}
	}
	return out
}

// hexRGB decodes 6 lowercase hex digits that spec already validated.
func hexRGB(hex6 string) rgb {
	return rgb{r: hexByte(hex6[0])<<4 | hexByte(hex6[1]), g: hexByte(hex6[2])<<4 | hexByte(hex6[3]), b: hexByte(hex6[4])<<4 | hexByte(hex6[5])}
}
