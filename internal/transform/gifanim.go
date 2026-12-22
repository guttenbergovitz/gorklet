package transform

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/gif"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// ErrTooManyFrames is returned for an animation with more frames than
// limits.max_animation_frames allows.
var ErrTooManyFrames = errors.New("animation has too many frames")

// IsGIF reports whether b starts with a GIF signature.
func IsGIF(b []byte) bool { return isGIFHeader(b) }

// ForEachGIFFrame decodes an animated GIF, composes each frame onto the logical
// screen as the disposal method of the previous frame requires, and calls fn with
// a private copy of the canvas, the frame index and its delay in 1/100 s. It
// returns the decoded metadata (loop count and frame timing), not the pixels.
//
// An animation above maxFrames is refused before any frame is decoded.
func ForEachGIFFrame(src []byte, maxFrames int, fn func(i int, canvas *image.NRGBA, delay int) error) (*gif.GIF, error) {
	if GIFFrameCount(src, maxFrames+1) > maxFrames {
		return nil, ErrTooManyFrames
	}
	g, err := gif.DecodeAll(bytes.NewReader(src))
	if err != nil || len(g.Image) == 0 {
		return nil, ErrUnsupportedMedia
	}
	screen := image.Rect(0, 0, g.Config.Width, g.Config.Height)
	if screen.Dx() <= 0 || screen.Dy() <= 0 {
		return nil, errors.New("gif: empty logical screen")
	}

	canvas := image.NewNRGBA(screen)
	var saved *image.NRGBA // canvas before the previous frame, for disposal 3
	for i, frame := range g.Image {
		fb := frame.Bounds()
		if i > 0 {
			switch g.Disposal[i-1] {
			case gif.DisposalBackground:
				prev := g.Image[i-1].Bounds()
				draw.Draw(canvas, prev, image.Transparent, prev.Min, draw.Src)
			case gif.DisposalPrevious:
				if saved != nil {
					draw.Draw(canvas, screen, saved, screen.Min, draw.Src)
				}
			}
		}
		if i < len(g.Disposal) && g.Disposal[i] == gif.DisposalPrevious {
			saved = image.NewNRGBA(screen)
			copy(saved.Pix, canvas.Pix)
		}
		draw.Draw(canvas, fb, frame, fb.Min, draw.Over)

		out := image.NewNRGBA(screen)
		copy(out.Pix, canvas.Pix)
		if err := fn(i, out, g.Delay[i]); err != nil {
			return nil, err
		}
	}
	return g, nil
}

// ProcessAnimatedGIF applies the spec to every composed frame and encodes an
// animated GIF with the same loop count and frame delays. Each frame is quantised
// on its own, as the still encoder does; the frames are full-canvas, so disposal is
// "none" on output. Output size comes from the first frame and is the same for all.
func ProcessAnimatedGIF(src []byte, s spec.Spec, wm *image.NRGBA, lim Limits, maxFrames int) (Result, error) {
	// Guard the header here too, so the function is safe on its own and not only
	// because its callers guard first.
	if err := GuardHeader(src, lim); err != nil {
		return Result{}, err
	}
	out := &gif.GIF{}
	var filter string
	var w, h int
	meta, err := ForEachGIFFrame(src, maxFrames, func(i int, canvas *image.NRGBA, delay int) error {
		img, f, err := render(canvas, s, wm, lim)
		if err != nil {
			return err
		}
		if i == 0 {
			filter, w, h = f, img.Bounds().Dx(), img.Bounds().Dy()
		}
		pal, idx := quantizeGIF(img)
		pm := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		copy(pm.Pix, idx)
		out.Image = append(out.Image, pm)
		out.Delay = append(out.Delay, delay)
		out.Disposal = append(out.Disposal, gif.DisposalNone)
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	out.LoopCount = meta.LoopCount
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, out); err != nil {
		return Result{}, fmt.Errorf("encode animated gif: %w", err)
	}
	return Result{
		Bytes:      buf.Bytes(),
		Width:      w,
		Height:     h,
		Filter:     filter,
		AutoFilter: s.Filter == "",
	}, nil
}
