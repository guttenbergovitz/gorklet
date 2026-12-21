package transform

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// tiffWithOrientation is a little-endian TIFF block whose IFD0 holds one
// orientation entry with the given value, laid out as the crate expects.
func tiffWithOrientation(v uint16) []byte {
	b := []byte{'I', 'I', 42, 0, 8, 0, 0, 0}
	b = binary.LittleEndian.AppendUint16(b, 1) // one entry
	b = binary.LittleEndian.AppendUint16(b, 0x0112)
	b = binary.LittleEndian.AppendUint16(b, 3) // SHORT
	b = binary.LittleEndian.AppendUint32(b, 1)
	b = binary.LittleEndian.AppendUint16(b, v)
	b = append(b, 0, 0)
	return binary.LittleEndian.AppendUint32(b, 0) // no next IFD
}

func pngChunk(typ string, data []byte) []byte {
	var b []byte
	b = binary.BigEndian.AppendUint32(b, uint32(len(data)))
	b = append(b, typ...)
	b = append(b, data...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

func TestOrientationTiffRules(t *testing.T) {
	cases := map[string]struct {
		tiff []byte
		want int
	}{
		"rotate 90":       {tiffWithOrientation(6), 6},
		"value 9 ignored": {tiffWithOrientation(9), 1},
		"value 0 ignored": {tiffWithOrientation(0), 1},
		"bad magic":       {append([]byte{'X', 'X'}, tiffWithOrientation(6)[2:]...), 1},
		"truncated":       {tiffWithOrientation(6)[:10], 1},
	}
	for name, c := range cases {
		if got := tiffOrientation(c.tiff); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

func TestPNGWithExifRotatesOnDecode(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for x := 0; x < 4; x++ {
		img.Set(x, 0, color.NRGBA{R: 255, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	src := buf.Bytes()
	// Insert eXIf before the first IDAT, where murklet's decoder reads it.
	idat := bytes.Index(src, []byte("IDAT")) - 4
	before := append(append(append([]byte{}, src[:idat]...), pngChunk("eXIf", tiffWithOrientation(6))...), src[idat:]...)
	out, err := Decode(before, Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if b := out.Bounds(); b.Dx() != 2 || b.Dy() != 4 {
		t.Fatalf("orientation 6 should turn 4x2 into 2x4, got %dx%d", b.Dx(), b.Dy())
	}

	// After IDAT murklet does not see it, so the image stays as stored.
	iend := len(src) - 12
	after := append(append(append([]byte{}, src[:iend]...), pngChunk("eXIf", tiffWithOrientation(6))...), src[iend:]...)
	late, err := Decode(after, Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if b := late.Bounds(); b.Dx() != 4 || b.Dy() != 2 {
		t.Fatalf("eXIf after IDAT must be ignored, got %dx%d", b.Dx(), b.Dy())
	}

	plain, err := Decode(src, Limits{MaxSourceDimension: 1 << 16, MaxPixels: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if b := plain.Bounds(); b.Dx() != 4 || b.Dy() != 2 {
		t.Fatalf("no EXIF must keep 4x2, got %dx%d", b.Dx(), b.Dy())
	}
}

func webpChunk(fourcc string, payload []byte) []byte {
	b := append([]byte(fourcc), binary.LittleEndian.AppendUint32(nil, uint32(len(payload)))...)
	b = append(b, payload...)
	if len(payload)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func riff(chunks ...[]byte) []byte {
	body := []byte("WEBP")
	for _, c := range chunks {
		body = append(body, c...)
	}
	return append(append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...), body...)
}

func TestWebPExifOnlyInExtendedFiles(t *testing.T) {
	vp8x := webpChunk("VP8X", []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	junk := webpChunk("JUNK", []byte{1, 2, 3}) // odd size, so padding is exercised
	exif := webpChunk("EXIF", tiffWithOrientation(3))

	if got := orientationOf(riff(vp8x, junk, exif), "webp"); got != 3 {
		t.Fatalf("extended file: got %d, want 3", got)
	}
	if got := orientationOf(riff(junk, exif), "webp"); got != 1 {
		t.Fatalf("simple file must ignore EXIF, got %d", got)
	}
	if got := orientationOf(riff(vp8x, junk, exif), "gif"); got != 1 {
		t.Fatalf("unknown format must have no orientation, got %d", got)
	}
}
