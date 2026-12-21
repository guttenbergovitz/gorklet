package transform

import (
	"image"
	"math"
)

// Port of fast_image_resize 5.1.4 as murklet uses it (Resizer::resize with
// default options on U8x4): premultiply alpha, a vertical-then-horizontal
// convolution with normalised i16 weights and i32 accumulation, and un-premultiply.
// The integer steps are exact. Filter kernels use Go's math, which can differ from
// the platform libm by one ulp; that only matters when a weight rounds across an
// i16 boundary.

type firBound struct{ start, size uint32 }

type firCoeffs struct {
	values     []float64
	windowSize int
	bounds     []firBound
}

// firChunk holds one output position's integer weights.
type firChunk struct {
	start  uint32
	values []int16
}

type firNorm struct {
	precision uint8
	chunks    []firChunk
}

// firImg is a 4-channel, 8-bit image, row-major, straight alpha.
type firImg struct {
	w, h int
	pix  []byte
}

// firKernel returns the kernel function and its support, as get_filter_func does.
func firKernel(name string) (func(float64) float64, float64) {
	switch name {
	case "box":
		return firBox, 0.5
	case "linear":
		return firBilinear, 1.0
	case "hermite":
		return firHamming, 1.0
	case "catmullrom":
		return firCatmullRom, 2.0
	case "bspline":
		return firMitchell, 2.0
	case "gaussian":
		return firGaussian, 3.0
	default:
		return firLanczos3, 3.0
	}
}

func firBox(x float64) float64 {
	if x > -0.5 && x <= 0.5 {
		return 1.0
	}
	return 0.0
}

func firBilinear(x float64) float64 {
	x = math.Abs(x)
	if x < 1.0 {
		return 1.0 - x
	}
	return 0.0
}

func firHamming(x float64) float64 {
	x = math.Abs(x)
	if x == 0.0 {
		return 1.0
	}
	if x >= 1.0 {
		return 0.0
	}
	x *= math.Pi
	return float64((0.54+float64(0.46*math.Cos(x)))*math.Sin(x)) / x
}

func firCatmullRom(x float64) float64 {
	const a = -0.5
	x = math.Abs(x)
	if x < 1.0 {
		return float64(float64(float64(float64((a+2.0)*x)-(a+3.0))*x)*x) + 1.0
	}
	if x < 2.0 {
		return float64(float64(float64(float64(float64(float64(x-5.0)*x)+8.0)*x)-4.0) * a)
	}
	return 0.0
}

func firMitchell(x float64) float64 {
	x = math.Abs(x)
	if x < 1.0 {
		return float64(float64(float64(7.0*x/6.0-2.0)*x)*x) + 16.0/18.0
	}
	if x < 2.0 {
		return float64(float64(float64(float64(2.0-7.0*x/18.0)*x)-10.0/3.0)*x) + 16.0/9.0
	}
	return 0.0
}

func firGaussian(x float64) float64 {
	if x >= -3.0 && x < 3.0 {
		r := 0.5
		return (1.0 / (math.Sqrt(2.0*math.Pi) * r)) * math.Exp(-float64(x*x)/float64(2.0*float64(r*r)))
	}
	return 0.0
}

func firSinc(x float64) float64 {
	if x == 0.0 {
		return 1.0
	}
	x *= math.Pi
	return math.Sin(x) / x
}

func firLanczos3(x float64) float64 {
	if x >= -3.0 && x < 3.0 {
		return float64(firSinc(x) * firSinc(x/3.0))
	}
	return 0.0
}

// firPrecompute mirrors convolution::precompute_coefficients with the adaptive
// kernel size used by Resizer (filter scale is at least 1).
func firPrecompute(inSize, outSize int, fn func(float64) float64, support float64) firCoeffs {
	if inSize == 0 || outSize == 0 {
		return firCoeffs{}
	}
	scale := float64(inSize) / float64(outSize)
	if scale <= 0 {
		return firCoeffs{}
	}
	filterScale := math.Max(scale, 1.0)
	filterRadius := support * filterScale
	windowSize := int(math.Ceil(filterRadius))*2 + 1
	recip := 1.0 / filterScale

	values := make([]float64, 0, windowSize*outSize)
	bounds := make([]firBound, 0, outSize)
	for outX := 0; outX < outSize; outX++ {
		inCenter := (float64(outX) + 0.5) * scale
		xMin := uint32(math.Max(math.Floor(inCenter-filterRadius), 0))
		xMax := uint32(math.Min(math.Ceil(inCenter+filterRadius), float64(inSize)))
		cur := len(values)
		ww := 0.0
		center := inCenter - 0.5
		boundStart := xMin
		boundEnd := xMax
		for x := xMin; x < xMax; x++ {
			w := fn((float64(x) - center) * recip)
			if x == boundStart && w == 0 {
				boundStart++
			} else {
				values = append(values, w)
				ww += w
			}
		}
		for k := len(values) - 1; k >= 0; k-- {
			if boundEnd <= boundStart || values[k] != 0 {
				break
			}
			boundEnd--
		}
		if ww != 0.0 {
			for k := cur; k < len(values); k++ {
				values[k] /= ww
			}
		}
		for len(values) < cur+windowSize {
			values = append(values, 0)
		}
		bounds = append(bounds, firBound{start: boundStart, size: boundEnd - boundStart})
	}
	return firCoeffs{values: values, windowSize: windowSize, bounds: bounds}
}

// firNormalize mirrors Normalizer16::new: the largest precision whose scaled
// maximum weight still fits in 15 bits, then round each weight to i16.
func firNormalize(c firCoeffs) firNorm {
	maxWeight := 0.0
	for i, v := range c.values {
		if i == 0 || v > maxWeight {
			maxWeight = v
		}
	}
	var precision uint8
	for cur := uint8(0); cur < 22; cur++ {
		precision = cur
		next := int32(math.Round(maxWeight * float64(uint32(1)<<(cur+1))))
		if next >= 1<<15 {
			break
		}
	}
	chunks := make([]firChunk, 0, len(c.bounds))
	if c.windowSize > 0 {
		scale := float64(uint32(1) << precision)
		for i, b := range c.bounds {
			src := c.values[i*c.windowSize:]
			vals := make([]int16, b.size)
			for k := range vals {
				vals[k] = firRoundI16(src[k] * scale)
			}
			chunks = append(chunks, firChunk{start: b.start, values: vals})
		}
	}
	return firNorm{precision: precision, chunks: chunks}
}

// firRoundI16 is Rust's `(v).round() as i16`: round half away from zero, then
// saturate.
func firRoundI16(v float64) int16 {
	r := math.Round(v)
	if r > math.MaxInt16 {
		return math.MaxInt16
	}
	if r < math.MinInt16 {
		return math.MinInt16
	}
	return int16(r)
}

// firClip is the CLIP8 lookup: clamp(v >> precision) to 0..255.
func firClip(v int32, precision uint8) byte {
	x := v >> precision
	if x < 0 {
		return 0
	}
	if x > 255 {
		return 255
	}
	return byte(x)
}

// firVertical convolves columns xOff..xOff+dst.w of src into dst, one output row
// per chunk. dst.h must equal len(n.chunks).
func firVertical(src firImg, xOff int, dst firImg, n firNorm) {
	initial := int32(1) << (n.precision - 1)
	for oy, ch := range n.chunks {
		for x := 0; x < dst.w; x++ {
			for c := 0; c < 4; c++ {
				ss := initial
				for k, kv := range ch.values {
					sy := int(ch.start) + k
					ss += int32(src.pix[(sy*src.w+xOff+x)*4+c]) * int32(kv)
				}
				dst.pix[(oy*dst.w+x)*4+c] = firClip(ss, n.precision)
			}
		}
	}
}

// firHorizontal convolves each row of src (starting at yOff) into dst.
func firHorizontal(src firImg, yOff int, dst firImg, n firNorm) {
	initial := int32(1) << (n.precision - 1)
	for y := 0; y < dst.h; y++ {
		sy := yOff + y
		for ox, ch := range n.chunks {
			for c := 0; c < 4; c++ {
				ss := initial
				for k, kv := range ch.values {
					sx := int(ch.start) + k
					ss += int32(src.pix[(sy*src.w+sx)*4+c]) * int32(kv)
				}
				dst.pix[(y*dst.w+ox)*4+c] = firClip(ss, n.precision)
			}
		}
	}
}

// firMulAlpha is mul_div_255 on the colour channels.
func firMulAlpha(img firImg) {
	for i := 0; i < len(img.pix); i += 4 {
		a := uint32(img.pix[i+3])
		for c := 0; c < 3; c++ {
			t := uint32(img.pix[i+c])*a + 128
			img.pix[i+c] = byte(((t >> 8) + t) >> 8)
		}
	}
}

// firDivAlpha is the inverse, with RECIP_ALPHA table and clipping.
func firDivAlpha(img firImg) {
	for i := 0; i < len(img.pix); i += 4 {
		a := img.pix[i+3]
		recip := firRecipAlpha[a]
		for c := 0; c < 3; c++ {
			v := (uint32(img.pix[i+c])*recip + 128) >> 8
			if v > 0xff {
				v = 0xff
			}
			img.pix[i+c] = byte(v)
		}
	}
}

// firRecipAlpha[a] = ((255 << 9) / a + 1) >> 1, as alpha/common.rs builds it.
var firRecipAlpha = func() [256]uint32 {
	var t [256]uint32
	const scaledMax = 255 << 9
	for i := 1; i < 256; i++ {
		t[i] = (uint32(scaledMax/i) + 1) >> 1
	}
	return t
}()

// firResize resamples a straight-alpha RGBA image to dw x dh with the named filter.
func firResize(src firImg, dw, dh int, name string) firImg {
	if dw == src.w && dh == src.h {
		return src
	}
	// Nearest copies pixels and skips the alpha step, as resample_nearest does.
	if name == "nearest" {
		return firNearest(src, dw, dh)
	}

	work := firImg{w: src.w, h: src.h, pix: append([]byte(nil), src.pix...)}
	firMulAlpha(work)

	fn, support := firKernel(name)
	dst := firImg{w: dw, h: dh, pix: make([]byte, dw*dh*4)}
	needH := dw != work.w
	needV := dh != work.h
	switch {
	case needH && needV:
		horiz := firPrecompute(work.w, dw, fn, support)
		vert := firPrecompute(work.h, dh, fn, support)
		hn := firNormalize(horiz)
		vn := firNormalize(vert)
		// Vertical first, on the columns the horizontal pass reads.
		xFirst := int(hn.chunks[0].start)
		last := hn.chunks[len(hn.chunks)-1]
		xLast := int(last.start) + len(last.values)
		temp := firImg{w: xLast - xFirst, h: dh, pix: make([]byte, (xLast-xFirst)*dh*4)}
		firVertical(work, xFirst, temp, vn)
		for i := range hn.chunks {
			hn.chunks[i].start -= uint32(xFirst)
		}
		firHorizontal(temp, 0, dst, hn)
	case needH:
		hn := firNormalize(firPrecompute(work.w, dw, fn, support))
		firHorizontal(work, 0, dst, hn)
	case needV:
		vn := firNormalize(firPrecompute(work.h, dh, fn, support))
		firVertical(work, 0, dst, vn)
	}
	firDivAlpha(dst)
	return dst
}

// firNearest picks source pixels at floor(0.5*scale + i*scale), as
// fast_image_resize's resample_nearest does.
func firNearest(src firImg, dw, dh int) firImg {
	xScale := float64(src.w) / float64(dw)
	yScale := float64(src.h) / float64(dh)
	dst := firImg{w: dw, h: dh, pix: make([]byte, dw*dh*4)}
	// Rows accumulate the step in floating point (iter_rows_with_step), so they
	// are not computed as y*scale.
	yPos := 0.5 * yScale
	for y := 0; y < dh; y++ {
		sy := min(int(yPos), src.h-1)
		yPos += yScale
		for x := 0; x < dw; x++ {
			sx := min(int(float64(0.5*xScale)+float64(float64(x)*xScale)), src.w-1)
			copy(dst.pix[(y*dw+x)*4:(y*dw+x)*4+4], src.pix[(sy*src.w+sx)*4:(sy*src.w+sx)*4+4])
		}
	}
	return dst
}

// firResizeNRGBA resizes a decoded image with the fast_image_resize port.
func firResizeNRGBA(src *image.NRGBA, dw, dh int, name string) *image.NRGBA {
	b := src.Bounds()
	in := firImg{w: b.Dx(), h: b.Dy(), pix: make([]byte, b.Dx()*b.Dy()*4)}
	for y := 0; y < in.h; y++ {
		so := src.PixOffset(b.Min.X, b.Min.Y+y)
		copy(in.pix[y*in.w*4:(y+1)*in.w*4], src.Pix[so:so+in.w*4])
	}
	out := firResize(in, dw, dh, name)
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	copy(dst.Pix, out.pix)
	return dst
}
