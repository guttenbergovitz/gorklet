package jpegenc

import (
	"math"
	"math/rand"
	"testing"
)

// naiveQuantise is the straightforward separable DCT, kept as the reference.
func naiveQuantise(blk *[64]float64, qt *[64]int32) [64]int32 {
	var tmp [64]float64
	for y := range 8 {
		for u := range 8 {
			s := 0.0
			for x := range 8 {
				s += blk[y*8+x] * cosTable[x][u]
			}
			tmp[y*8+u] = s
		}
	}
	var out [64]int32
	for v := range 8 {
		for u := range 8 {
			s := 0.0
			for y := range 8 {
				s += tmp[y*8+u] * cosTable[y][v]
			}
			out[v*8+u] = int32(math.Round(s / float64(qt[v*8+u])))
		}
	}
	return out
}

// The AAN transform must agree with the reference: after quantisation every
// coefficient differs by at most one step (rounding of values near .5).
func TestAANMatchesNaiveDCT(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for _, quality := range []int{50, 75, 90} {
		e := &encoder{}
		scale := 200 - 2*quality
		for tbl := range 2 {
			for k := range 64 {
				v := max((int(unscaledQuantZigzag[tbl][k])*scale+50)/100, 1)
				e.qt[tbl][zigzag[k]] = int32(v)
			}
		}
		for range 300 {
			var blk [64]float64
			for i := range blk {
				blk[i] = rng.Float64()*255 - 128
			}
			for tbl := range 2 {
				want := naiveQuantise(&blk, &e.qt[tbl])
				got := e.quantise(&blk, tbl)
				for k := range 64 {
					n := zigzag[k]
					d := got[k] - want[n]
					if d < -1 || d > 1 {
						t.Fatalf("q=%d tbl=%d coef %d: aan %d, naive %d", quality, tbl, n, got[k], want[n])
					}
				}
			}
		}
	}
}
