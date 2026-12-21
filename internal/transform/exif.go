package transform

import "encoding/binary"

// jpegOrientation returns the EXIF orientation (1..8) of a JPEG, or 1 when
// absent or unreadable. Only the APP1 Exif segment, IFD0, tag 0x0112 is read.
func jpegOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(b) {
		if b[i] != 0xFF {
			return 1
		}
		marker := b[i+1]
		if marker == 0xDA || marker == 0xD9 { // start of scan / end of image
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(b[i+2 : i+4]))
		if segLen < 2 || i+2+segLen > len(b) {
			return 1
		}
		seg := b[i+4 : i+2+segLen]
		if marker == 0xE1 && len(seg) >= 14 && string(seg[:6]) == "Exif\x00\x00" {
			return tiffOrientation(seg[6:])
		}
		i += 2 + segLen
	}
	return 1
}

// tiffOrientation reads IFD0's orientation tag from a raw TIFF block, the form
// PNG eXIf and WebP EXIF chunks carry. It follows the image crate's rules: the
// byte-order magic must be exact, the tag must be a single SHORT, and a value
// outside 1..8 means no orientation.
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch {
	case t[0] == 'I' && t[1] == 'I' && t[2] == 42 && t[3] == 0:
		bo = binary.LittleEndian
	case t[0] == 'M' && t[1] == 'M' && t[2] == 0 && t[3] == 42:
		bo = binary.BigEndian
	default:
		return 1
	}
	ifd := int(bo.Uint32(t[4:8]))
	if ifd < 0 || ifd+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[ifd : ifd+2]))
	for k := 0; k < n; k++ {
		e := ifd + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:e+2]) == 0x0112 && bo.Uint16(t[e+2:e+4]) == 3 && bo.Uint32(t[e+4:e+8]) == 1 {
			v := int(bo.Uint16(t[e+8 : e+10]))
			if v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// pngExif returns the payload of an eXIf chunk, or nil. Like the png decoder
// murklet uses, it only looks before the first IDAT: metadata placed after the
// image data is not seen.
func pngExif(b []byte) []byte {
	if len(b) < 8 || string(b[:8]) != "\x89PNG\r\n\x1a\n" {
		return nil
	}
	for i := 8; i+8 <= len(b); {
		n := int(binary.BigEndian.Uint32(b[i : i+4]))
		typ := string(b[i+4 : i+8])
		if n < 0 || i+8+n > len(b) {
			return nil
		}
		switch typ {
		case "eXIf":
			return b[i+8 : i+8+n]
		case "IDAT", "IEND":
			return nil
		}
		i += 8 + n + 4 // length, type, data, CRC
	}
	return nil
}

// webpExif returns the payload of an EXIF chunk, or nil. Like murklet's WebP
// decoder, it reads metadata only from an extended (VP8X) file; a simple file
// with a trailing EXIF chunk has none.
func webpExif(b []byte) []byte {
	if len(b) < 20 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" || string(b[12:16]) != "VP8X" {
		return nil
	}
	for i := 12; i+8 <= len(b); {
		n := int(binary.LittleEndian.Uint32(b[i+4 : i+8]))
		typ := string(b[i : i+4])
		if n < 0 || i+8+n > len(b) {
			return nil
		}
		if typ == "EXIF" {
			return b[i+8 : i+8+n]
		}
		i += 8 + n + n%2 // chunks are padded to an even length
	}
	return nil
}

// orientationOf returns the EXIF orientation of a source decoded as format
// (the name image.Decode reports), or 1 when it has none.
func orientationOf(src []byte, format string) int {
	switch format {
	case "jpeg":
		return jpegOrientation(src)
	case "png":
		if t := pngExif(src); t != nil {
			return tiffOrientation(t)
		}
	case "webp":
		if t := webpExif(src); t != nil {
			return tiffOrientation(t)
		}
	}
	return 1
}
