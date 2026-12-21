package transform

import (
	"image"
	"image/color"
	"image/gif"
	"io"
	"sort"
)

// encodeGIF writes a still GIF the way murklet does through the image crate
// (gif 0.14.2, speed 1):
//   - pixels with alpha != 0 become opaque; alpha-0 pixels share the colour of
//     the first alpha-0 pixel, which becomes the transparent entry;
//   - up to 256 distinct colours give an exact palette, sorted by (r,g,b,a);
//   - more colours go through NeuQuant (speed 1, 256 entries, 4 channels).
//
// The stdlib writer then stores the paletted frame. It marks the first palette
// entry with alpha 0 as transparent and writes that entry's colour as black,
// so the transparent colour's RGB is lost. Transparent pixels still composite
// to the background, so visible output is unchanged.
func encodeGIF(w io.Writer, img *image.NRGBA) error {
	pal, idx := quantizeGIF(img)
	b := img.Bounds()
	pm := image.NewPaletted(image.Rect(0, 0, b.Dx(), b.Dy()), pal)
	copy(pm.Pix, idx)
	return gif.Encode(w, pm, nil)
}

// quantizeGIF returns the palette and one index per pixel, row by row.
func quantizeGIF(img *image.NRGBA) (color.Palette, []uint8) {
	b := img.Bounds()
	n := b.Dx() * b.Dy()
	buf := make([]byte, n*4)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			si := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			di := (y*b.Dx() + x) * 4
			copy(buf[di:di+4], img.Pix[si:si+4])
		}
	}

	// Alpha pass, as color_quant's caller does it: non-zero alpha becomes opaque;
	// alpha-0 pixels take the colour of the first alpha-0 pixel.
	var transparent *[4]byte
	for i := 0; i < n; i++ {
		p := buf[i*4 : i*4+4]
		if p[3] != 0 {
			p[3] = 0xFF
			continue
		}
		if transparent != nil {
			p[0], p[1], p[2], p[3] = transparent[0], transparent[1], transparent[2], transparent[3]
		} else {
			t := [4]byte{p[0], p[1], p[2], p[3]}
			transparent = &t
		}
	}

	distinct := make(map[[4]byte]struct{})
	for i := 0; i < n; i++ {
		distinct[[4]byte{buf[i*4], buf[i*4+1], buf[i*4+2], buf[i*4+3]}] = struct{}{}
		if len(distinct) > 256 {
			break
		}
	}

	if len(distinct) > 256 {
		return quantizeNeuQuant(buf, transparent)
	}

	colors := make([][4]byte, 0, len(distinct))
	for c := range distinct {
		colors = append(colors, c)
	}
	sort.Slice(colors, func(i, j int) bool {
		a, c := colors[i], colors[j]
		for k := 0; k < 4; k++ {
			if a[k] != c[k] {
				return a[k] < c[k]
			}
		}
		return false
	})
	lookup := make(map[[4]byte]uint8, len(colors))
	pal := make(color.Palette, len(colors))
	for i, c := range colors {
		lookup[c] = uint8(i)
		pal[i] = paletteEntry(c[0], c[1], c[2], c[3])
	}
	idx := make([]uint8, n)
	for i := 0; i < n; i++ {
		idx[i] = lookup[[4]byte{buf[i*4], buf[i*4+1], buf[i*4+2], buf[i*4+3]}]
	}
	return pal, idx
}

func quantizeNeuQuant(buf []byte, transparent *[4]byte) (color.Palette, []uint8) {
	nq := newNeuQuant(1, 256, buf)
	n := len(buf) / 4
	idx := make([]uint8, n)
	for i := 0; i < n; i++ {
		p := buf[i*4 : i*4+4]
		idx[i] = uint8(nq.indexOf(p[0], p[1], p[2], p[3]))
	}
	rgb := nq.colorMapRGB()
	pal := make(color.Palette, 256)
	for i := range pal {
		pal[i] = paletteEntry(rgb[i*3], rgb[i*3+1], rgb[i*3+2], 0xFF)
	}
	if transparent != nil {
		t := uint8(nq.indexOf(transparent[0], transparent[1], transparent[2], transparent[3]))
		pal[t] = color.NRGBA{}
	}
	return pal, idx
}

// paletteEntry keeps alpha 0 entries transparent for the stdlib writer; other
// entries are opaque.
func paletteEntry(r, g, b, a byte) color.NRGBA {
	if a == 0 {
		return color.NRGBA{r, g, b, 0}
	}
	return color.NRGBA{r, g, b, 0xFF}
}
