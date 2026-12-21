package transform

import "math"

// Port of color_quant 1.1.0 (NeuQuant, Anthony Dekker 1994), the quantiser
// behind gif 0.14.2's Frame::from_rgba_speed, which murklet's GIF output uses.
// Arithmetic follows the Rust source step for step. Products are wrapped in
// float64(...) so Go cannot fuse them into FMA instructions, which Rust does
// not emit; that keeps the float results identical.

const (
	nqRadiusDec      = 30
	nqAlphaBiasShift = 10
	nqInitAlpha      = 1 << nqAlphaBiasShift
	nqGamma          = 1024.0
	nqBeta           = 1.0 / nqGamma
	nqBetaGamma      = nqBeta * nqGamma
)

// Four primes near 500; the first one not dividing the sample count is the step.
var nqPrimes = [4]int{499, 491, 478, 503}

type nqNeuron struct{ r, g, b, a float64 }

type nqColor struct{ r, g, b, a int32 }

type neuQuant struct {
	network   []nqNeuron
	colormap  []nqColor
	netindex  [256]int
	bias      []float64
	freq      []float64
	samplefac int32
	netsize   int
}

// newNeuQuant trains a network on RGBA pixels (4 bytes each).
func newNeuQuant(samplefac int32, colors int, pixels []byte) *neuQuant {
	nq := &neuQuant{
		network:   make([]nqNeuron, 0, colors),
		colormap:  make([]nqColor, colors),
		bias:      make([]float64, 0, colors),
		freq:      make([]float64, 0, colors),
		samplefac: samplefac,
		netsize:   colors,
	}
	freq := 1.0 / float64(colors)
	for i := 0; i < colors; i++ {
		tmp := float64(i) * 256.0 / float64(colors)
		a := 255.0
		if i < 16 {
			a = float64(i) * 16.0
		}
		nq.network = append(nq.network, nqNeuron{r: tmp, g: tmp, b: tmp, a: a})
		nq.freq = append(nq.freq, freq)
		nq.bias = append(nq.bias, 0.0)
	}
	nq.learn(pixels)
	nq.buildColormap()
	nq.buildNetindex()
	return nq
}

// indexOf returns the colormap index closest to the RGBA pixel.
func (nq *neuQuant) indexOf(r, g, b, a byte) int {
	return nq.searchNetindex(b, g, r, a)
}

// colorMapRGB returns the palette as packed RGB triples.
func (nq *neuQuant) colorMapRGB() []byte {
	out := make([]byte, 0, nq.netsize*3)
	for _, e := range nq.colormap {
		out = append(out, byte(e.r), byte(e.g), byte(e.b))
	}
	return out
}

func (nq *neuQuant) salterSingle(alpha float64, i int, b, g, r, a float64) {
	n := &nq.network[i]
	n.b -= float64(alpha * (n.b - b))
	n.g -= float64(alpha * (n.g - g))
	n.r -= float64(alpha * (n.r - r))
	n.a -= float64(alpha * (n.a - a))
}

func (nq *neuQuant) alterNeighbour(alpha float64, rad, i int, b, g, r, a float64) {
	lo := max(i-rad, 0)
	hi := min(i+rad, nq.netsize)
	j := i + 1
	k := i - 1
	q := 0
	for j < hi || k > lo {
		radSq := float64(rad) * float64(rad)
		al := float64(alpha*(radSq-float64(float64(q)*float64(q)))) / radSq
		q++
		if j < hi {
			p := &nq.network[j]
			p.b -= float64(al * (p.b - b))
			p.g -= float64(al * (p.g - g))
			p.r -= float64(al * (p.r - r))
			p.a -= float64(al * (p.a - a))
			j++
		}
		if k > lo {
			p := &nq.network[k]
			p.b -= float64(al * (p.b - b))
			p.g -= float64(al * (p.g - g))
			p.r -= float64(al * (p.r - r))
			p.a -= float64(al * (p.a - a))
			k--
		}
	}
}

// contest finds the closest neuron (for frequency updates) and the best biased
// neuron, which it returns.
func (nq *neuQuant) contest(b, g, r, a float64) int {
	bestd := math.MaxFloat64
	bestbiasd := bestd
	bestpos := -1
	bestbiaspos := -1
	for i := 0; i < nq.netsize; i++ {
		bestbiasdBiased := bestbiasd + nq.bias[i]
		n := nq.network[i]
		dist := math.Abs(n.b - b)
		dist += math.Abs(n.r - r)
		if dist < bestd || dist < bestbiasdBiased {
			dist += math.Abs(n.g - g)
			dist += math.Abs(n.a - a)
			if dist < bestd {
				bestd = dist
				bestpos = i
			}
			biasdist := dist - nq.bias[i]
			if biasdist < bestbiasd {
				bestbiasd = biasdist
				bestbiaspos = i
			}
		}
		nq.freq[i] -= float64(nqBeta * nq.freq[i])
		nq.bias[i] += float64(nqBetaGamma * nq.freq[i])
	}
	nq.freq[bestpos] += nqBeta
	nq.bias[bestpos] -= nqBetaGamma
	return bestbiaspos
}

func (nq *neuQuant) learn(pixels []byte) {
	initrad := nq.netsize / 8
	const radiusbiasshift = 6
	const radiusbias = 1 << radiusbiasshift
	biasRadius := initrad * radiusbias
	alphadec := 30 + (int(nq.samplefac)-1)/3
	lengthcount := len(pixels) / 4
	samplepixels := lengthcount / int(nq.samplefac)

	nCycles := nq.netsize >> 1
	if nCycles <= 100 {
		nCycles = 100
	}
	delta := samplepixels / nCycles
	if delta == 0 {
		delta = 1
	}

	alpha := nqInitAlpha
	rad := biasRadius >> radiusbiasshift
	if rad <= 1 {
		rad = 0
	}
	pos := 0
	step := nqPrimes[3]
	for _, p := range nqPrimes {
		if lengthcount%p != 0 {
			step = p
			break
		}
	}

	for i := 0; i < samplepixels; {
		p := pixels[4*pos : 4*pos+4]
		r, g, b, a := float64(p[0]), float64(p[1]), float64(p[2]), float64(p[3])
		j := nq.contest(b, g, r, a)
		alphaF := float64(alpha) / float64(nqInitAlpha)
		nq.salterSingle(alphaF, j, b, g, r, a)
		if rad > 0 {
			nq.alterNeighbour(alphaF, rad, j, b, g, r, a)
		}
		pos += step
		for pos >= lengthcount {
			pos -= lengthcount
		}
		i++
		if i%delta == 0 {
			alpha -= alpha / alphadec
			biasRadius -= biasRadius / nqRadiusDec
			rad = biasRadius >> radiusbiasshift
			if rad <= 1 {
				rad = 0
			}
		}
	}
}

func nqClamp(v float64) int32 {
	x := int32(math.Round(v))
	if x < 0 {
		return 0
	}
	if x > 255 {
		return 255
	}
	return x
}

func (nq *neuQuant) buildColormap() {
	for i := 0; i < nq.netsize; i++ {
		nq.colormap[i].b = nqClamp(nq.network[i].b)
		nq.colormap[i].g = nqClamp(nq.network[i].g)
		nq.colormap[i].r = nqClamp(nq.network[i].r)
		nq.colormap[i].a = nqClamp(nq.network[i].a)
	}
}

// buildNetindex sorts the colormap by green and builds the green-index lookup.
func (nq *neuQuant) buildNetindex() {
	previouscol := 0
	startpos := 0
	for i := 0; i < nq.netsize; i++ {
		p := nq.colormap[i]
		smallpos := i
		smallval := int(p.g)
		for j := i + 1; j < nq.netsize; j++ {
			if q := nq.colormap[j]; int(q.g) < smallval {
				smallpos = j
				smallval = int(q.g)
			}
		}
		q := nq.colormap[smallpos]
		if i != smallpos {
			p, q = q, p
			nq.colormap[i] = p
			nq.colormap[smallpos] = q
		}
		if smallval != previouscol {
			nq.netindex[previouscol] = (startpos + i) >> 1
			for j := previouscol + 1; j < smallval; j++ {
				nq.netindex[j] = i
			}
			previouscol = smallval
			startpos = i
		}
	}
	maxNetpos := nq.netsize - 1
	nq.netindex[previouscol] = (startpos + maxNetpos) >> 1
	for j := previouscol + 1; j < 256; j++ {
		nq.netindex[j] = maxNetpos
	}
}

// searchNetindex returns the closest colormap entry, starting at the green
// index and working outwards. The early exits match color_quant exactly: a
// `break` leaves the whole loop.
func (nq *neuQuant) searchNetindex(b, g, r, a byte) int {
	bestd := int32(1 << 30)
	best := 0
	i := nq.netindex[g]
	j := 0
	if i > 0 {
		j = i - 1
	}
	gi, bi, ri, ai := int32(g), int32(b), int32(r), int32(a)
	for i < nq.netsize || j > 0 {
		if i < nq.netsize {
			p := nq.colormap[i]
			e := p.g - gi
			dist := e * e
			if dist >= bestd {
				break
			}
			e = p.b - bi
			dist += e * e
			if dist < bestd {
				e = p.r - ri
				dist += e * e
				if dist < bestd {
					e = p.a - ai
					dist += e * e
					if dist < bestd {
						bestd = dist
						best = i
					}
				}
			}
			i++
		}
		if j > 0 {
			p := nq.colormap[j]
			e := p.g - gi
			dist := e * e
			if dist >= bestd {
				break
			}
			e = p.b - bi
			dist += e * e
			if dist < bestd {
				e = p.r - ri
				dist += e * e
				if dist < bestd {
					e = p.a - ai
					dist += e * e
					if dist < bestd {
						bestd = dist
						best = j
					}
				}
			}
			j--
		}
	}
	return best
}
