// Command avifcmp compares AVIF encoders on the same source: size, encode time
// for the gav1d encoder at several speeds, and PSNR of every candidate after
// decoding with one decoder (gav1d), so encoder bias is not mixed into the score.
//
//	go run ./tools/avifcmp -src photo.jpg -q 75 -speeds 6,8 -ext murklet.avif,other.avif
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gen2brain/gav1d/avif"
)

var opaqueOnly *bool

func main() {
	src := flag.String("src", "", "source image (jpeg/png)")
	q := flag.Int("q", 75, "quality")
	speeds := flag.String("speeds", "6,8", "gav1d speeds to encode with")
	ext := flag.String("ext", "", "comma-separated external AVIF files to score")
	opaqueOnly = flag.Bool("opaque", false, "score only pixels where the source alpha is 255")
	flag.Parse()

	ref := load(*src)
	fmt.Printf("%s q=%d  %dx%d\n", *src, *q, ref.Bounds().Dx(), ref.Bounds().Dy())

	for _, s := range strings.Split(*speeds, ",") {
		sp, _ := strconv.Atoi(s)
		var buf bytes.Buffer
		t0 := time.Now()
		if err := avif.Encode(&buf, ref, avif.EncodeOptions{Quality: *q, Speed: sp}); err != nil {
			fmt.Println("encode error:", err)
			continue
		}
		report(fmt.Sprintf("gav1d speed=%d", sp), buf.Bytes(), time.Since(t0), ref)
	}
	for _, path := range strings.Split(*ext, ",") {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Println(err)
			continue
		}
		report(path, data, 0, ref)
	}
}

func report(name string, data []byte, took time.Duration, ref *image.NRGBA) {
	t0 := time.Now()
	dec, err := avif.Decode(bytes.NewReader(data))
	dt := time.Since(t0)
	if err != nil {
		fmt.Printf("%-28s decode error: %v\n", name, err)
		return
	}
	got := toNRGBA(dec)
	enc := ""
	if took > 0 {
		enc = fmt.Sprintf("enc=%6.0fms", float64(took.Microseconds())/1000)
	}
	fmt.Printf("%-28s size=%7dB  %s  PSNR=%6.2f dB  dec=%4.0fms\n",
		name, len(data), enc, psnr(ref, got), float64(dt.Microseconds())/1000)
}

func load(path string) *image.NRGBA {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer func() { _ = f.Close() }()
	img, _, err := image.Decode(f)
	if err != nil {
		panic(err)
	}
	return toNRGBA(img)
}

func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Bounds().Min == (image.Point{}) {
		return n
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

// psnr over RGB only (alpha ignored), 8-bit peak.
func psnr(a, b *image.NRGBA) float64 {
	if a.Bounds() != b.Bounds() {
		return math.NaN()
	}
	var se float64
	n := 0
	for y := 0; y < a.Bounds().Dy(); y++ {
		ra := a.Pix[y*a.Stride:]
		rb := b.Pix[y*b.Stride:]
		for x := 0; x < a.Bounds().Dx()*4; x += 4 {
			if *opaqueOnly && a.Pix[y*a.Stride+x+3] != 255 {
				continue
			}
			for c := 0; c < 3; c++ {
				d := float64(ra[x+c]) - float64(rb[x+c])
				se += d * d
				n++
			}
		}
	}
	mse := se / float64(n)
	if mse == 0 {
		return math.Inf(1)
	}
	return 10 * math.Log10(255*255/mse)
}
