package transform

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

// animatedWebPWithExif returns testdata/anim.webp with an EXIF chunk carrying the
// given orientation. The VP8X EXIF flag is set so the chunk is read.
func animatedWebPWithExif(t *testing.T, orientation uint16) []byte {
	t.Helper()
	src, err := os.ReadFile("testdata/anim.webp")
	if err != nil {
		t.Fatal(err)
	}
	if len(src) < 30 || !bytes.Equal(src[12:16], []byte("VP8X")) {
		t.Fatal("testdata/anim.webp must be an extended WebP")
	}
	body := append([]byte(nil), src[12:]...) // chunk stream after "RIFF....WEBP"
	body[8] |= 0x08                          // VP8X payload byte 0 (src[20]): EXIF flag
	tiff := []byte("II*\x00")
	tiff = binary.LittleEndian.AppendUint32(tiff, 8)
	tiff = binary.LittleEndian.AppendUint16(tiff, 1)
	tiff = binary.LittleEndian.AppendUint16(tiff, 0x0112)
	tiff = binary.LittleEndian.AppendUint16(tiff, 3)
	tiff = binary.LittleEndian.AppendUint32(tiff, 1)
	tiff = binary.LittleEndian.AppendUint16(tiff, orientation)
	tiff = binary.LittleEndian.AppendUint16(tiff, 0)
	tiff = binary.LittleEndian.AppendUint32(tiff, 0)
	chunk := []byte("EXIF")
	chunk = binary.LittleEndian.AppendUint32(chunk, uint32(len(tiff)))
	chunk = append(chunk, tiff...)
	if len(tiff)%2 == 1 {
		chunk = append(chunk, 0)
	}
	out := []byte("RIFF")
	out = binary.LittleEndian.AppendUint32(out, uint32(4+len(body)+len(chunk)))
	out = append(out, "WEBP"...)
	out = append(out, body...)
	return append(out, chunk...)
}

// An animated WebP with EXIF orientation 6 (rotate 90) must come out rotated, as
// murklet does for the first frame of an animation.
func TestAnimatedWebPFirstFrameAppliesExifOrientation(t *testing.T) {
	lim := Limits{MaxSourceDimension: 16384, MaxPixels: 50_000_000}
	plain, err := Decode(animatedWebPWithExif(t, 1), lim)
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := Decode(animatedWebPWithExif(t, 6), lim)
	if err != nil {
		t.Fatal(err)
	}
	if rotated.Bounds().Dx() != plain.Bounds().Dy() || rotated.Bounds().Dy() != plain.Bounds().Dx() {
		t.Fatalf("orientation 6: got %v, want the transposed %v",
			rotated.Bounds().Size(), plain.Bounds().Size())
	}
}
