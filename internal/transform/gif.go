package transform

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/gif"
)

func isGIFHeader(b []byte) bool {
	return len(b) >= 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a")
}

// gifFirstFrame returns the first frame placed on the logical screen, as murklet
// does: the canvas has the screen's size and origin, the frame sits at its offset,
// and everything outside the frame stays transparent. Only the first frame is
// decoded, so an animation's size does not multiply memory.
func gifFirstFrame(src []byte) (*image.NRGBA, error) {
	cfg, err := gif.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return nil, ErrUnsupportedMedia
	}
	frame, err := gif.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, ErrUnsupportedMedia
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, errors.New("gif: empty logical screen")
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
	draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
	return canvas, nil
}
