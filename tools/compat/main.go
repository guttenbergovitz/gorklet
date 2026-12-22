// Command compat runs the same /load requests against two servers (murklet and
// gorklet) and compares status, Content-Type, output dimensions and, when the
// dimensions match, PSNR after decoding both outputs with one decoder.
//
//	go run ./tools/compat -a http://127.0.0.1:9877 -b http://127.0.0.1:9911 -q queries.txt
//
// queries.txt holds one raw query per line (without the leading /load?).
// Exit status is 1 when any status, content type or dimension differs.
package main

import (
	"bufio"
	"bytes"
	"context"
	"flag"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gen2brain/gav1d/avif"
	_ "github.com/kolesa-team/go-webp/v2/webp"
)

type result struct {
	status int
	ctype  string
	cc     string
	vary   string
	xcache string
	body   string // error responses only: the exact text body
	raw    []byte // 200 responses: the exact bytes, for formats the harness cannot decode
	img    *image.NRGBA
	err    error
}

func fetch(base, query, accept string) result {
	c := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, base+"/load?"+query, nil)
	if err != nil {
		return result{err: err}
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.Do(req)
	if err != nil {
		return result{err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	r := result{
		status: resp.StatusCode,
		ctype:  resp.Header.Get("Content-Type"),
		cc:     resp.Header.Get("Cache-Control"),
		vary:   resp.Header.Get("Vary"),
		xcache: resp.Header.Get("X-Cache"),
	}
	if resp.StatusCode != http.StatusOK {
		r.body = string(body)
		return r
	}
	r.raw = body
	r.img, r.err = decode(body, r.ctype)
	return r
}

func decode(body []byte, ctype string) (*image.NRGBA, error) {
	var img image.Image
	var err error
	if ctype == "image/avif" {
		img, err = avif.Decode(bytes.NewReader(body))
	} else {
		img, _, err = image.Decode(bytes.NewReader(body))
	}
	if err != nil {
		return nil, err
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out, nil
}

// psnr returns the lower of two scores: the RGB channels, and the alpha channel
// on its own. Opaque images score the same as before; a difference that lives
// only in transparency is no longer scored as identical.
func psnr(a, b *image.NRGBA) float64 {
	rgb := channelPSNR(a, b, 0, 3)
	alpha := channelPSNR(a, b, 3, 4)
	return math.Min(rgb, alpha)
}

// channelPSNR scores channels [from, to) of every pixel.
func channelPSNR(a, b *image.NRGBA, from, to int) float64 {
	var se float64
	n := 0
	for y := 0; y < a.Bounds().Dy(); y++ {
		ra := a.Pix[y*a.Stride:]
		rb := b.Pix[y*b.Stride:]
		for x := 0; x < a.Bounds().Dx()*4; x += 4 {
			for c := from; c < to; c++ {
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

func main() {
	a := flag.String("a", "", "reference server (murklet)")
	b := flag.String("b", "", "server under test (gorklet)")
	qf := flag.String("q", "", "file with queries, one per line")
	minPSNR := flag.Float64("min-psnr", 40, "report DIFF when a lossless output pair has PSNR below this (dB); +Inf means identical")
	minPSNRLossy := flag.Float64("min-psnr-lossy", 30, "same for lossy outputs (JPEG, AVIF, or no f: JPEG by default)")
	flag.Parse()

	f, err := os.Open(*qf)
	if err != nil {
		panic(err)
	}
	sc := bufio.NewScanner(f)
	bad := 0
	total := 0
	for sc.Scan() {
		// One query per line; an optional second tab-separated field is the Accept header.
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		q, accept, _ := strings.Cut(line, "\t")
		total++
		ra, rb := fetch(*a, q, accept), fetch(*b, q, accept)
		var issues []string
		// Byte-identical 200 responses are equal even when the harness cannot decode
		// them (animated WebP passthrough): identical bytes decode identically.
		identical := ra.status == http.StatusOK && rb.status == http.StatusOK && bytes.Equal(ra.raw, rb.raw)
		if (ra.err != nil || rb.err != nil) && !identical {
			issues = append(issues, fmt.Sprintf("transport a=%v b=%v", ra.err, rb.err))
		}
		if ra.status != rb.status {
			issues = append(issues, fmt.Sprintf("status %d vs %d", ra.status, rb.status))
		}
		if ra.status == http.StatusOK && rb.status == http.StatusOK {
			if ra.ctype != rb.ctype {
				issues = append(issues, fmt.Sprintf("content-type %q vs %q", ra.ctype, rb.ctype))
			}
			if ra.cc != rb.cc {
				issues = append(issues, fmt.Sprintf("cache-control %q vs %q", ra.cc, rb.cc))
			}
			if ra.vary != rb.vary {
				issues = append(issues, fmt.Sprintf("vary %q vs %q", ra.vary, rb.vary))
			}
			if ra.xcache != rb.xcache {
				issues = append(issues, fmt.Sprintf("x-cache %q vs %q", ra.xcache, rb.xcache))
			}
			if ra.img != nil && rb.img != nil {
				da, db := ra.img.Bounds(), rb.img.Bounds()
				if da != db {
					issues = append(issues, fmt.Sprintf("dims %dx%d vs %dx%d", da.Dx(), da.Dy(), db.Dx(), db.Dy()))
				}
			}
		}
		if ra.status >= 400 && ra.body != rb.body {
			issues = append(issues, fmt.Sprintf("error body %q vs %q", ra.body, rb.body))
		}
		detail := ""
		if len(issues) == 0 && ra.img != nil && rb.img != nil {
			p := psnr(ra.img, rb.img)
			detail = fmt.Sprintf("PSNR=%.2f", p)
			bar := *minPSNR
			if lossyOutput(q) {
				bar = *minPSNRLossy
			}
			if p < bar {
				issues = append(issues, fmt.Sprintf("PSNR below %.1f dB", bar))
			}
		}
		mark := "OK  "
		if len(issues) > 0 {
			mark = "DIFF"
			bad++
		}
		fmt.Printf("%s %-60s %s %s\n", mark, q, detail, strings.Join(issues, "; "))
	}
	fmt.Printf("\n%d queries, %d with differences\n", total, bad)
	_ = f.Close()
	if bad > 0 {
		os.Exit(1)
	}
}

// lossyOutput reports whether the query's output format is lossy. Without f the
// format is JPEG unless negotiated, so it counts as lossy.
func lossyOutput(q string) bool {
	vals, err := url.ParseQuery(q)
	if err != nil {
		return true
	}
	switch strings.ToLower(vals.Get("f")) {
	case "png", "webp", "gif":
		return false
	}
	return true
}
