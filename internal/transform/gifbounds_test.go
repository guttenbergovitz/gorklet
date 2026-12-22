package transform

import (
	"bytes"
	"errors"
	"image/gif"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// frameOutsideScreen is a GIF whose logical screen is 100x100 and whose only frame
// claims 65535x65535. The decoder must refuse it at the image descriptor, before any
// pixel memory is allocated. This test pins that behaviour: a change in the standard
// library that allocated first would show up here, as a slow or failing test.
func frameOutsideScreen() []byte {
	b := []byte("GIF89a")
	b = append(b, 100, 0, 100, 0, 0, 0, 0)                     // logical screen 100x100, no global table
	b = append(b, 0x2C, 0, 0, 0, 0, 0xFF, 0xFF, 0xFF, 0xFF, 0) // image descriptor 65535x65535
	return append(b, 2, 1, 0, 0x3B)                            // LZW min code, one sub-block, terminator, trailer
}

func TestFrameOutsideScreenIsRefusedBeforeAllocation(t *testing.T) {
	src := frameOutsideScreen()
	if _, err := gif.DecodeAll(bytes.NewReader(src)); err == nil {
		t.Fatal("standard decoder accepted a frame outside the logical screen")
	}
	lim := Limits{MaxSourceDimension: 16384, MaxPixels: 50_000_000, MaxTargetDimension: 8192}
	if _, err := Decode(src, lim); !errors.Is(err, ErrUnsupportedMedia) {
		t.Fatalf("Decode err = %v, want ErrUnsupportedMedia", err)
	}
	if _, err := ProcessAnimatedGIF(src, spec.Spec{Format: spec.GIF, W: 10}, nil, lim, 100); err == nil {
		t.Fatal("ProcessAnimatedGIF accepted the frame")
	}
}
