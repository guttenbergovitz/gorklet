// Package transform decodes a source, applies geometry and pixel filters, and
// encodes the variant. Order matches murklet's pipeline: EXIF orientation,
// rotation, flip, crop and resize, pixel filters, watermark, encode.
// CPU-bound: callers bound concurrency.
package transform

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/guttenbergovitz/gorklet/internal/jpegenc"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"time"

	"github.com/disintegration/imaging"
	"github.com/gen2brain/gav1d/avif"
	"github.com/kolesa-team/go-webp/v2/encoder"
	"github.com/kolesa-team/go-webp/v2/webp"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

var (
	// ErrUnsupportedMedia reports a source that cannot be decoded or is of an unsupported type.
	ErrUnsupportedMedia = errors.New("unsupported or corrupt source image")
	// ErrTooManyPixels reports a source or output over the pixel limit.
	ErrTooManyPixels = errors.New("source has too many pixels")
	// ErrDeadline reports a transform that reached a stage after its deadline.
	ErrDeadline = errors.New("transform exceeded its deadline")
)

// webpMaxDimension is the largest axis libwebp can encode.
const webpMaxDimension = 16383

// Limits bounds what a source may be and what a transform may produce.
type Limits struct {
	MaxSourceDimension int   // per axis, as murklet's max_source_dimension
	MaxPixels          int64 // source pixels (decompression-bomb guard) and output pixels
	// MaxTargetDimension caps each output axis of a request that resizes, including
	// an axis that follows the aspect ratio. Zero means no cap. Unresized originals
	// are not capped.
	MaxTargetDimension int
	// Deadline, when set, refuses any render that starts after it. Animations
	// render once per frame, so they stop between frames. Zero means no deadline.
	Deadline time.Time
}

// Decode reads the header first, so an oversized image is refused before its pixels
// are allocated. The result is upright: EXIF orientation is applied for JPEG, PNG and
// WebP sources, as murklet does.
func Decode(src []byte, lim Limits) (*image.NRGBA, error) {
	if !lim.Deadline.IsZero() && time.Now().After(lim.Deadline) {
		return nil, ErrDeadline
	}
	if err := GuardHeader(src, lim); err != nil {
		return nil, err
	}
	if isAnimatedWebP(src) {
		return animatedFirstFrame(src)
	}
	if isGIFHeader(src) {
		return gifFirstFrame(src)
	}
	img, format, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, ErrUnsupportedMedia
	}
	n := toNRGBA(img)
	return applyOrientation(n, orientationOf(src, format)), nil
}

// Result is an encoded variant plus the facts the diagnostic headers report.
type Result struct {
	Bytes      []byte
	Width      int    // output width after crop and resize
	Height     int    // output height
	Filter     string // resampling filter name, as murklet reports it
	AutoFilter bool   // the filter was chosen by default, not requested
}

// GuardHeader reads only the header and refuses images whose axes exceed
// MaxSourceDimension or whose pixel count exceeds MaxPixels, before any pixel memory
// is allocated.
func GuardHeader(src []byte, lim Limits) error {
	w, h, err := Dimensions(src)
	if err != nil {
		return err
	}
	if w > lim.MaxSourceDimension || h > lim.MaxSourceDimension {
		return ErrTooManyPixels
	}
	if int64(w)*int64(h) > lim.MaxPixels {
		return ErrTooManyPixels
	}
	return nil
}

// Process applies the spec to a decoded (upright) image in murklet's order and
// encodes the result. wm is the decoded watermark named by s.Watermark, nil when
// none is requested.
func Process(src *image.NRGBA, s spec.Spec, wm *image.NRGBA, lim Limits) (Result, error) {
	img, filter, err := render(src, s, wm, lim)
	if err != nil {
		return Result{}, err
	}
	var buf bytes.Buffer
	if err := encode(&buf, img, s); err != nil {
		return Result{}, err
	}
	return Result{
		Bytes:      buf.Bytes(),
		Width:      img.Bounds().Dx(),
		Height:     img.Bounds().Dy(),
		Filter:     filter,
		AutoFilter: s.Filter == "",
	}, nil
}

// render runs geometry, resize, pixel filters and watermark, without encoding. It
// returns the resampling filter name used for the output.
func render(src *image.NRGBA, s spec.Spec, wm *image.NRGBA, lim Limits) (*image.NRGBA, string, error) {
	if !lim.Deadline.IsZero() && time.Now().After(lim.Deadline) {
		return nil, "", ErrDeadline
	}
	img := rotate(src, s.Rotate)
	img = flip(img, s.Flip)

	p := PlanResize(img.Bounds().Dx(), img.Bounds().Dy(), s)
	// The aspect-ratio side is not bounded by the request, so the output size is
	// checked before any output pixel memory is allocated.
	if int64(p.OutW)*int64(p.OutH) > lim.MaxPixels {
		return nil, "", ErrTooManyPixels
	}
	if resizes := s.W > 0 || s.H > 0; resizes && lim.MaxTargetDimension > 0 &&
		(p.OutW > lim.MaxTargetDimension || p.OutH > lim.MaxTargetDimension) {
		return nil, "", ErrTooManyPixels
	}
	// libwebp cannot encode an axis above 16383; refuse it here, not inside the encoder.
	if s.Format == spec.WebP && (p.OutW > webpMaxDimension || p.OutH > webpMaxDimension) {
		return nil, "", ErrTooManyPixels
	}
	if p.Crop != nil {
		img = crop(img, *p.Crop)
	}
	filter := s.ResolvedFilter(img.Bounds().Dx(), img.Bounds().Dy(), p.OutW, p.OutH)
	if p.OutW != img.Bounds().Dx() || p.OutH != img.Bounds().Dy() {
		img = firResizeNRGBA(img, p.OutW, p.OutH, filter)
	}
	img = applyPixelFilters(img, s.Filters)
	if s.Watermark != nil {
		if wm == nil {
			return nil, "", fmt.Errorf("%w: watermark %q is not loaded", spec.ErrInvalid, s.Watermark.Name)
		}
		img = applyWatermark(img, wm, *s.Watermark)
	}
	return img, filter, nil
}

func crop(src *image.NRGBA, r Rect) *image.NRGBA {
	return imaging.Crop(src, image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H))
}

func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Bounds().Min == (image.Point{}) {
		return n
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

// encode writes the image. Only JPEG uses the background colour: with bg set
// alpha is flattened over it, without bg alpha is dropped (murklet's behaviour).
func encode(w *bytes.Buffer, img *image.NRGBA, s spec.Spec) error {
	switch s.Format {
	case spec.JPEG:
		rgb := image.NewRGBA(img.Bounds())
		if s.BG != "" {
			bg := colourOf(s.BG)
			draw.Draw(rgb, rgb.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
			draw.Draw(rgb, rgb.Bounds(), img, img.Bounds().Min, draw.Over)
		} else {
			// Drop alpha, keeping the stored RGB as is (murklet's into_rgb8).
			// draw.Src would premultiply, which darkens semi-transparent pixels.
			copyRGBDropAlpha(rgb, img)
		}
		// 4:4:4 chroma, as murklet's encoder writes it (Go's image/jpeg is 4:2:0 only).
		return jpegenc.Encode(w, rgb, s.Q)
	case spec.PNG:
		return png.Encode(w, img)
	case spec.GIF:
		return encodeGIF(w, img)
	case spec.WebP:
		// Lossless, as murklet writes it: its WebP encoder ignores quality.
		opts, err := encoder.NewLosslessEncoderOptions(encoder.PresetDefault, 2) // effort 2: 2-5% larger than 6 on the corpus, ~2x faster, below murklet's size on all five files (docs/benchmarks.md)
		if err != nil {
			return fmt.Errorf("webp options: %w", err)
		}
		// Exact keeps the RGB under fully transparent pixels, as image-webp does.
		// Without it libwebp rewrites them, which changes the decoded bytes.
		opts.Exact = 1
		return webp.Encode(w, img, opts)
	case spec.AVIF:
		return avif.Encode(w, img, avif.EncodeOptions{Quality: s.Q, Speed: 6})
	}
	return fmt.Errorf("unknown output format %q", s.Format)
}

func copyRGBDropAlpha(dst *image.RGBA, src *image.NRGBA) {
	b := src.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			si := src.PixOffset(x, y)
			di := dst.PixOffset(x, y)
			dst.Pix[di+0] = src.Pix[si+0]
			dst.Pix[di+1] = src.Pix[si+1]
			dst.Pix[di+2] = src.Pix[si+2]
			dst.Pix[di+3] = 255
		}
	}
}

// colourOf parses 6 lowercase hex digits (already validated by spec).
func colourOf(hex6 string) color.Color {
	var c [3]uint8
	for i := range 3 {
		c[i] = hexByte(hex6[2*i])<<4 | hexByte(hex6[2*i+1])
	}
	return color.RGBA{R: c[0], G: c[1], B: c[2], A: 255}
}

func hexByte(b byte) uint8 {
	switch {
	case b >= '0' && b <= '9':
		return b - '0'
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10
	}
	return 0
}
