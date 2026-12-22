// Package jpegenc writes baseline JPEG with 4:4:4 chroma, that is without
// chroma subsampling. Go's image/jpeg always subsamples colour 4:2:0, and
// murklet's encoder keeps 4:4:4, so this package keeps the two comparable.
//
// Quality scaling follows the IJG convention used by Go and murklet. The DCT
// is a plain floating-point transform. Byte output is not expected to match any
// other encoder: only the decoded pixels are comparable.
package jpegenc

import (
	"bufio"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
)

// zigzag[k] is the natural (row-major) index of the k-th coefficient in zig-zag order.
var zigzag = [64]int{
	0, 1, 8, 16, 9, 2, 3, 10, 17, 24, 32, 25, 18, 11, 4, 5,
	12, 19, 26, 33, 40, 48, 41, 34, 27, 20, 13, 6, 7, 14, 21, 28,
	35, 42, 49, 56, 57, 50, 43, 36, 29, 22, 15, 23, 30, 37, 44, 51,
	58, 59, 52, 45, 38, 31, 39, 46, 53, 60, 61, 54, 47, 55, 62, 63,
}

// Huffman table indices, in the order of huffmanSpecs.
const (
	huffLumDC = iota
	huffLumAC
	huffChrDC
	huffChrAC
)

// cosTable[x][u] = C(u)/2 * cos((2x+1)uπ/16), so the 2-D DCT is two 1-D passes.
var cosTable = func() (t [8][8]float64) {
	for x := 0; x < 8; x++ {
		for u := 0; u < 8; u++ {
			c := 1.0
			if u == 0 {
				c = 1 / math.Sqrt2
			}
			t[x][u] = c / 2 * math.Cos(float64((2*x+1)*u)*math.Pi/16)
		}
	}
	return t
}()

// Encode writes img as a baseline JPEG at quality 1..100 (clamped). Alpha is
// ignored: the caller decides how to treat transparency.
func Encode(w io.Writer, img image.Image, quality int) error {
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return errors.New("jpegenc: empty image")
	}
	if b.Dx() > 65535 || b.Dy() > 65535 {
		return errors.New("jpegenc: image dimensions exceed JPEG limits")
	}
	if quality < 1 {
		quality = 1
	}
	if quality > 100 {
		quality = 100
	}
	var qt [2][64]int32 // natural order
	scale := 200 - 2*quality
	if quality < 50 {
		scale = 5000 / quality
	}
	for t := 0; t < 2; t++ {
		for k := 0; k < 64; k++ {
			v := (int(unscaledQuantZigzag[t][k])*scale + 50) / 100
			if v < 1 {
				v = 1
			}
			if v > 255 {
				v = 255
			}
			qt[t][zigzag[k]] = int32(v)
		}
	}

	bw := bufio.NewWriter(w)
	e := &encoder{w: bw, qt: qt}
	e.marker(0xD8) // SOI
	e.dqt(&qt)
	e.sof(b.Dx(), b.Dy())
	e.dht()
	e.marker(0xDA) // SOS (fields below)
	e.write([]byte{0x00, 0x0C, 0x03, 1, 0x00, 2, 0x11, 3, 0x11, 0, 63, 0})
	e.encodeScan(img)
	e.flushBits()
	e.marker(0xD9) // EOI
	if e.err != nil {
		return e.err
	}
	return bw.Flush()
}

type encoder struct {
	w     *bufio.Writer
	qt    [2][64]int32 // quantisation tables, natural order
	err   error
	acc   uint32
	nbits uint
	codes [4][256]uint16
	lens  [4][256]uint8
}

func (e *encoder) write(p []byte) {
	if e.err == nil {
		_, e.err = e.w.Write(p)
	}
}

func (e *encoder) writeByte(b byte) {
	if e.err == nil {
		e.err = e.w.WriteByte(b)
	}
}

func (e *encoder) marker(m byte) { e.write([]byte{0xFF, m}) }

func (e *encoder) dqt(qt *[2][64]int32) {
	e.marker(0xDB)
	e.write([]byte{0x00, 2 + 2*65})
	for t := 0; t < 2; t++ {
		e.write([]byte{byte(t)})
		for k := 0; k < 64; k++ {
			e.write([]byte{byte(qt[t][zigzag[k]])})
		}
	}
}

func (e *encoder) sof(width, height int) {
	e.marker(0xC0)
	e.write([]byte{0x00, 17, 8, byte(height >> 8), byte(height), byte(width >> 8), byte(width), 3,
		1, 0x11, 0, // Y: 1x1, quant table 0
		2, 0x11, 1, // Cb: 1x1, quant table 1
		3, 0x11, 1, // Cr: 1x1, quant table 1
	})
}

func (e *encoder) dht() {
	type tbl struct {
		class byte // 0 DC, 1 AC
		id    byte
		index int
	}
	order := []tbl{{0, 0, huffLumDC}, {1, 0, huffLumAC}, {0, 1, huffChrDC}, {1, 1, huffChrAC}}
	var body []byte
	for _, t := range order {
		s := huffmanSpecs[t.index]
		body = append(body, t.class<<4|t.id)
		body = append(body, s.count[:]...)
		body = append(body, s.value...)
		e.buildCodes(t.index)
	}
	e.marker(0xC4)
	e.write([]byte{byte((len(body) + 2) >> 8), byte(len(body) + 2)})
	e.write(body)
}

// buildCodes assigns canonical Huffman codes from the count/value spec.
func (e *encoder) buildCodes(idx int) {
	s := huffmanSpecs[idx]
	code := uint16(0)
	k := 0
	for l := 1; l <= 16; l++ {
		for i := 0; i < int(s.count[l-1]); i++ {
			v := s.value[k]
			e.codes[idx][v] = code
			e.lens[idx][v] = uint8(l)
			code++
			k++
		}
		code <<= 1
	}
}

func (e *encoder) emit(bits uint32, n uint) {
	if n == 0 {
		return
	}
	e.acc = e.acc<<n | bits&(1<<n-1)
	e.nbits += n
	for e.nbits >= 8 {
		b := byte(e.acc >> (e.nbits - 8))
		e.writeByte(b)
		if b == 0xFF {
			e.writeByte(0x00) // byte stuffing
		}
		e.nbits -= 8
	}
	e.acc &= 1<<e.nbits - 1
}

func (e *encoder) emitHuff(table int, symbol byte) {
	e.emit(uint32(e.codes[table][symbol]), uint(e.lens[table][symbol]))
}

func (e *encoder) flushBits() {
	if e.nbits > 0 {
		e.emit(1<<(8-e.nbits)-1, 8-e.nbits) // pad with 1-bits
	}
}

// magnitude returns the number of bits needed for v, and the bits to write.
func magnitude(v int32) (size uint, bits uint32) {
	if v == 0 {
		return 0, 0
	}
	a := v
	if a < 0 {
		a = -a
	}
	for a >>= 1; a > 0; a >>= 1 {
		size++
	}
	size++
	if v < 0 {
		return size, uint32(v-1) & (1<<size - 1)
	}
	return size, uint32(v)
}

// writeBlock codes one quantised block (zig-zag order) and returns its DC value.
func (e *encoder) writeBlock(q *[64]int32, prevDC int32, dcTable, acTable int) int32 {
	diff := q[0] - prevDC
	size, bits := magnitude(diff)
	e.emitHuff(dcTable, byte(size))
	e.emit(bits, size)

	run := 0
	for k := 1; k < 64; k++ {
		if q[k] == 0 {
			run++
			continue
		}
		for run > 15 {
			e.emitHuff(acTable, 0xF0) // ZRL
			run -= 16
		}
		size, bits := magnitude(q[k])
		e.emitHuff(acTable, byte(run<<4)|byte(size))
		e.emit(bits, size)
		run = 0
	}
	if run > 0 {
		e.emitHuff(acTable, 0x00) // EOB
	}
	return q[0]
}

func (e *encoder) encodeScan(img image.Image) {
	b := img.Bounds()
	const bs = 8
	bw := (b.Dx() + bs - 1) / bs
	bh := (b.Dy() + bs - 1) / bs
	var yBlk, cbBlk, crBlk [64]float64
	var pred [3]int32
	for by := 0; by < bh; by++ {
		for bx := 0; bx < bw; bx++ {
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					px := b.Min.X + min(bx*8+x, b.Dx()-1)
					py := b.Min.Y + min(by*8+y, b.Dy()-1)
					r, g, bb := rgb8(img, px, py)
					yy, cb, cr := color.RGBToYCbCr(r, g, bb)
					yBlk[y*8+x] = float64(yy) - 128
					cbBlk[y*8+x] = float64(cb) - 128
					crBlk[y*8+x] = float64(cr) - 128
				}
			}
			pred[0] = e.writeBlock(e.quantise(&yBlk, 0), pred[0], huffLumDC, huffLumAC)
			pred[1] = e.writeBlock(e.quantise(&cbBlk, 1), pred[1], huffChrDC, huffChrAC)
			pred[2] = e.writeBlock(e.quantise(&crBlk, 1), pred[2], huffChrDC, huffChrAC)
		}
	}
}

// aanScale[k] scales the AAN outputs so that the quantiser divisor folds them in.
var aanScale = [8]float64{1.0, 1.387039845, 1.306562965, 1.175875602, 1.0, 0.785694958, 0.541196100, 0.275899379}

// quantise computes the forward DCT of a level-shifted block with the AAN
// (Arai, Agui, Nakajima) factorisation, as libjpeg's float DCT does, and
// quantises it into zig-zag order. The divisor carries the AAN scale factors.
func (e *encoder) quantise(blk *[64]float64, table int) *[64]int32 {
	var ws [64]float64
	for r := 0; r < 8; r++ {
		fdct1D(blk[r*8:r*8+8], ws[r*8:r*8+8])
	}
	var out [64]int32
	for c := 0; c < 8; c++ {
		var col [8]float64
		for r := 0; r < 8; r++ {
			col[r] = ws[r*8+c]
		}
		var res [8]float64
		fdct1D(col[:], res[:])
		for r := 0; r < 8; r++ {
			n := r*8 + c
			div := float64(e.qt[table][n]) * aanScale[r] * aanScale[c] * 8
			out[n] = int32(math.Round(res[r] / div))
		}
	}
	var zz [64]int32
	for k := 0; k < 64; k++ {
		zz[k] = out[zigzag[k]]
	}
	return &zz
}

// fdct1D is the AAN forward transform of 8 contiguous values: out[i] is the
// i-th frequency of in.
func fdct1D(in, out []float64) {
	d0, d1, d2, d3 := in[0], in[1], in[2], in[3]
	d4, d5, d6, d7 := in[4], in[5], in[6], in[7]
	tmp0 := d0 + d7
	tmp7 := d0 - d7
	tmp1 := d1 + d6
	tmp6 := d1 - d6
	tmp2 := d2 + d5
	tmp5 := d2 - d5
	tmp3 := d3 + d4
	tmp4 := d3 - d4

	tmp10 := tmp0 + tmp3
	tmp13 := tmp0 - tmp3
	tmp11 := tmp1 + tmp2
	tmp12 := tmp1 - tmp2
	out[0] = tmp10 + tmp11
	out[4] = tmp10 - tmp11
	z1 := (tmp12 + tmp13) * 0.707106781
	out[2] = tmp13 + z1
	out[6] = tmp13 - z1

	tmp10 = tmp4 + tmp5
	tmp11 = tmp5 + tmp6
	tmp12 = tmp6 + tmp7
	z5 := (tmp10 - tmp12) * 0.382683433
	z2 := 0.541196100*tmp10 + z5
	z4 := 1.306562965*tmp12 + z5
	z3 := tmp11 * 0.707106781
	z11 := tmp7 + z3
	z13 := tmp7 - z3
	out[5] = z13 + z2
	out[3] = z13 - z2
	out[1] = z11 + z4
	out[7] = z11 - z4
}

func rgb8(img image.Image, x, y int) (r, g, b uint8) {
	if rgba, ok := img.(*image.RGBA); ok {
		i := rgba.PixOffset(x, y)
		return rgba.Pix[i], rgba.Pix[i+1], rgba.Pix[i+2]
	}
	c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
	return c.R, c.G, c.B
}
