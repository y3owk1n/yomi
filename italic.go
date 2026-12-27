package yomi

import (
	"math"
	"strings"
)

// italicFamily is the family of models/italic. The router has no class for it.
const italicFamily = "italic"

const (
	// italicSlant is how far sideways a row moves for each row of height when a line is
	// set upright.
	italicSlant = 0.2
	// italicSharp is the least sharpness of italic letters set upright, as a share of
	// their own. Upright letters measure up to 0.5 and italic ones 0.9 to 2.
	italicSharp = 0.85
	// italicWide is how many prepared pixels wide a stretch is measured in, about seven
	// letters. In a shorter one an A or a 7 can pass for a slant.
	italicWide = 64
	// italicDoubt is the probability of its least sure character under which a line is
	// tried.
	italicDoubt = 0.98
)

// italicRead reads l, a Latin line, again when it slants and r, its reading, is unsure.
// The italic model reads it as it stands. That model, or without one r's, also reads it
// set upright when all of it slants. The surest reading stays, with its line.
func (p *page) italicRead(l prepared, r reading) (prepared, reading) {
	m, ok := p.byFamily[italicFamily]
	if r.leastSure() >= italicDoubt || !ok && l.w < italicWide {
		return l, r
	}
	q := l.upright(italicSlant)
	was, now := l.sharpness(), q.sharpness()
	if !ok {
		m = r.by
	} else if !slants(was, now) {
		return l, r
	} else if t := m.read(l.x, l.w); t.sureness() > r.sureness() {
		r = t
	}
	if now[l.w-1] < italicSharp*was[l.w-1] {
		return l, r
	}
	if t := m.read(q.x, q.w); t.sureness() > r.sureness() {
		return q, t
	}
	return l, r
}

// surerItalic reports whether some stretch of l slants and the italic model is as sure
// of it as r, its phonetic reading. It leaves r a pronunciation in slashes, brackets or
// bars, which can slant too.
func (p *page) surerItalic(l prepared, r reading) bool {
	m, ok := p.byFamily[italicFamily]
	return ok && r.count(func(c rune) bool { return strings.ContainsRune("/[|", c) }) == 0 &&
		slants(l.sharpness(), l.upright(italicSlant).sharpness()) && m.read(l.x, l.w).sureness() >= r.sureness()
}

// slants reports whether some stretch of a line is italic, from its sharpness as it
// stands and set upright. Stretches with little ink do not count.
func slants(was, now []float64) bool {
	end := len(was) - 1
	least := was[end] / float64(len(was)) * italicWide / 2
	for to := min(italicWide, end); ; to = min(to+italicWide/4, end) {
		from := max(0, to-italicWide)
		if s := was[to] - was[from]; s >= least && now[to]-now[from] >= italicSharp*s {
			return true
		}
		if to == end {
			return false
		}
	}
}

// upright returns l with its rows moved sideways by slant for each row above or below
// the middle one, which sets italic letters upright.
func (l prepared) upright(slant float64) prepared {
	h := len(l.x) / l.w
	x := make([]float32, len(l.x))
	for y := range h {
		from, to := l.x[y*l.w:(y+1)*l.w], x[y*l.w:(y+1)*l.w]
		whole, part := math.Modf(slant * (float64(h-1)/2 - float64(y)))
		d, k := int(whole), float32(part)
		side := 1
		if k < 0 {
			side, k = -1, -k
		}
		for j := range to {
			if a := j + d; a >= 0 && a < l.w {
				to[j] = from[a] * (1 - k)
			}
			if b := j + d + side; b >= 0 && b < l.w {
				to[j] += from[b] * k
			}
		}
	}
	l.x = x
	return l
}

// sharpness is the sum of the squared steps in ink from column to column, up to each
// column. Upright stems make the steps high.
func (l prepared) sharpness() []float64 {
	ink := make([]float32, l.w)
	for i, v := range l.x {
		ink[i%l.w] += v
	}
	sum := make([]float64, l.w)
	for j := 1; j < l.w; j++ {
		step := float64(ink[j] - ink[j-1])
		sum[j] = sum[j-1] + step*step
	}
	return sum
}
