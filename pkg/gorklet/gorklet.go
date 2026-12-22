// Package gorklet transforms images with gorklet's query syntax, without the HTTP
// server, the cache or origin fetching. It is a v1.x addition: the exported
// identifiers here are the only public API. Types from internal packages do not
// appear in it.
package gorklet

import (
	"bytes"
	"errors"
	"net/url"

	"github.com/guttenbergovitz/gorklet/internal/spec"
	"github.com/guttenbergovitz/gorklet/internal/transform"
)

var (
	// ErrInvalidQuery is returned for a malformed query, an unknown format or a
	// value outside its range.
	ErrInvalidQuery = errors.New("gorklet: invalid query")
	// ErrUnsupportedMedia is returned when the source is not a decodable image.
	ErrUnsupportedMedia = errors.New("gorklet: unsupported or corrupt source image")
	// ErrTooLarge is returned when the source or the output exceeds a limit.
	ErrTooLarge = errors.New("gorklet: image or animation exceeds a limit")
	// ErrWatermarkUnsupported is returned for queries that name a watermark. The
	// library does not load watermark files; use the server for those.
	ErrWatermarkUnsupported = errors.New("gorklet: watermarks are not supported by the library")
)

// Limits bounds what a source may be and what a transform may produce. Zero
// values are refused; start from DefaultLimits.
type Limits struct {
	// MaxTargetDimension caps the requested width and height (after dpr scaling).
	MaxTargetDimension int
	// MaxSourceDimension caps each axis of the source.
	MaxSourceDimension int
	// MaxPixels caps source and output pixels (decompression-bomb guard).
	MaxPixels int64
	// MaxAnimationFrames caps the frames of an animated GIF that is resized to GIF.
	MaxAnimationFrames int
	// MaxDecodedBytes caps the estimated memory of an animation: frames times
	// (source + output) pixels, plus the canvas. Zero means DefaultMaxDecodedBytes.
	MaxDecodedBytes int64
}

// DefaultMaxDecodedBytes is the server's default decoded budget (1 GiB).
const DefaultMaxDecodedBytes = 1 << 30

// DefaultLimits returns the server's default limits (see docs/configuration.md).
func DefaultLimits() Limits {
	return Limits{
		MaxTargetDimension: 8192,
		MaxSourceDimension: 16384,
		MaxPixels:          50_000_000,
		MaxAnimationFrames: 100,
		MaxDecodedBytes:    DefaultMaxDecodedBytes,
	}
}

// Result is an encoded image.
type Result struct {
	Bytes  []byte
	Format string // "jpeg", "png", "webp", "gif" or "avif"
	Width  int
	Height int
}

// Transform decodes src, applies the transform described by query and encodes the
// result. The query uses the same parameters as the server's /load: at least f
// (output format) is required, and w, h, fit, gravity, q, rotate, flip, filter and
// the pixel filters are accepted. An animated GIF with f=gif is resized frame by
// frame; with any other format only its first frame is used.
func Transform(src []byte, query string, lim Limits) (Result, error) {
	if lim.MaxTargetDimension <= 0 || lim.MaxSourceDimension <= 0 || lim.MaxPixels <= 0 || lim.MaxAnimationFrames < 2 {
		return Result{}, errors.New("gorklet: limits must be set; start from DefaultLimits")
	}
	q, err := url.ParseQuery(query)
	if err != nil {
		return Result{}, ErrInvalidQuery
	}
	s, err := spec.Parse(q, spec.Default(), lim.MaxTargetDimension, 100)
	if err != nil {
		return Result{}, mapErr(err)
	}
	if s.Format == "" {
		return Result{}, ErrInvalidQuery
	}
	if s.Watermark != nil {
		return Result{}, ErrWatermarkUnsupported
	}
	tl := transform.Limits{MaxSourceDimension: lim.MaxSourceDimension, MaxPixels: lim.MaxPixels, MaxTargetDimension: lim.MaxTargetDimension}

	var res transform.Result
	// Guard the header before anything allocates from it, animations included:
	// a GIF's logical screen sets the canvas size.
	if err = transform.GuardHeader(src, tl); err != nil {
		return Result{}, mapErr(err)
	}
	if s.Format == spec.GIF && transform.IsGIF(src) && transform.GIFFrameCount(src, 2) > 1 {
		if err = checkAnimationCost(src, s, lim); err != nil {
			return Result{}, err
		}
		res, err = transform.ProcessAnimatedGIF(src, s, nil, tl, lim.MaxAnimationFrames)
	} else {
		decoded, derr := transform.Decode(src, tl)
		if derr != nil {
			return Result{}, mapErr(derr)
		}
		res, err = transform.Process(decoded, s, nil, tl)
	}
	if err != nil {
		return Result{}, mapErr(err)
	}
	return Result{Bytes: bytes.Clone(res.Bytes), Format: string(s.Format), Width: res.Width, Height: res.Height}, nil
}

// checkAnimationCost applies the server's cost model to an animation before any
// frame is decoded: frames times (source + output) pixels, plus the canvas.
func checkAnimationCost(src []byte, s spec.Spec, lim Limits) error {
	dw, dh, err := transform.Dimensions(src)
	if err != nil {
		return mapErr(err)
	}
	frames := transform.GIFFrameCount(src, lim.MaxAnimationFrames)
	srcPx := int64(dw) * int64(dh)
	ow, oh := transform.OutputSize(dw, dh, s)
	outPx := int64(ow) * int64(oh)
	charge := int64(frames)*(srcPx+outPx)*2 + 3*max(srcPx, outPx)*4
	budget := lim.MaxDecodedBytes
	if budget == 0 {
		budget = DefaultMaxDecodedBytes
	}
	if charge > budget {
		return ErrTooLarge
	}
	return nil
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, spec.ErrInvalid):
		return ErrInvalidQuery
	case errors.Is(err, transform.ErrUnsupportedMedia):
		return ErrUnsupportedMedia
	case errors.Is(err, transform.ErrTooManyPixels), errors.Is(err, transform.ErrTooManyFrames):
		return ErrTooLarge
	}
	return err
}
