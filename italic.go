package yomi

import "math"

const (
	// italicSlant is how far sideways italicRead moves a row for each row of height.
	italicSlant = 0.2
	// italicSharp is the least sharpness of an italic line set upright, as a share of
	// its own. Upright lines measure up to 0.5 and italic ones 0.9 to 2.
	italicSharp = 0.85
	// italicWide is the least prepared pixels wide a line is tried at. In a shorter
	// one an A or a 7 can pass for a slant.
	italicWide = 64
	// italicDoubt is the probability of its least sure character under which a line is
	// tried.
	italicDoubt = 0.98
)

// italicRead reads l, a Latin line, again set upright when it is italic and r, its
// reading, is unsure. The recognizer knows few italic letters with serifs. The surer
// reading stays, with its line.
func italicRead(l prepared, r reading) (prepared, reading) {
	if l.w < italicWide || r.leastSure() >= italicDoubt {
		return l, r
	}
	q := l.upright(italicSlant)
	if q.sharpness() < italicSharp*l.sharpness() {
		return l, r
	}
	if t := r.by.read(q.x, q.w); t.sureness() > r.sureness() {
		return q, t
	}
	return l, r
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

// sharpness is the sum of the squared steps in ink from column to column. Upright
// stems make the steps high.
func (l prepared) sharpness() float64 {
	ink := make([]float32, l.w)
	for i, v := range l.x {
		ink[i%l.w] += v
	}
	var sum float64
	for j := 1; j < l.w; j++ {
		step := float64(ink[j] - ink[j-1])
		sum += step * step
	}
	return sum
}
