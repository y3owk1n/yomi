// Package prep turns a line crop into the recognizer's input: an ink map
// Height rows tall, the same way train/prep.py does.
package prep

import (
	"encoding/binary"
	"image"
	"math"
	"slices"
	"sync"
	"sync/atomic"
)

// bgBand is how far either side of a luma the background's band reaches, and
// bgSnap how far past the crop's background, away from the ink, the
// background under a pixel may sit and still count as it.
const (
	bgBand = 8
	bgSnap = 32
)

// scratch holds the buffers one call reuses. Each keeps what its last use left
// in it.
type scratch struct {
	grey, ground, pre, suf []uint8
	ink, shrunk            []float32
	left, right            []int
	part, upper, lower     []float64
}

var pool = sync.Pool{New: func() any { return &scratch{} }}

// grow returns n values of b, which it makes larger when it is too small.
func grow[T any](b *[]T, n int) []T {
	if cap(*b) < n {
		*b = make([]T, n)
	}
	return (*b)[:n]
}

// Crop is a line's region of a frame, and what in it is not the line's. A tight
// line spacing puts the bottom of the line above and the top of the one below
// inside a line's crop, and the recognizer, trained on crops no other word
// reached into, misreads the line for them.
type Crop struct {
	Rect image.Rectangle
	// Blank holds other lines' marks that reach into Rect. They read as
	// background, except the pixels in Keep, the line's own marks. Every pixel in
	// Cut does too.
	Blank, Cut []image.Rectangle
	Keep       image.Rectangle
	// Fill is the area of plain background the line sits on, from Fill. Every
	// pixel past it reads as background. Empty is the whole crop, as in
	// train/prep.py.
	Fill image.Rectangle
	// Bands are the fills behind parts of the line. They are taken out first.
	Bands []Band
	// Resampled says the frame was scaled from another resolution, as a
	// fractional display scale is, which train/prep.py never sees.
	Resampled bool
}

// Maps is the memory of the ink maps of one read. Its zero value works.
type Maps struct {
	buf  []float32
	used atomic.Int64
}

var mapsPool = sync.Pool{New: func() any { return &Maps{} }}

// NewMaps returns Maps with the memory of an earlier read, if there is any.
func NewMaps() *Maps {
	m := mapsPool.Get().(*Maps)
	if n := int(m.used.Swap(0)); n > len(m.buf) {
		m.buf = make([]float32, n)
	}
	return m
}

// Free lets a later read write over every ink map m made.
func (m *Maps) Free() { mapsPool.Put(m) }

// get returns n values, which hold what their last use left in them.
func (m *Maps) get(n int) []float32 {
	end := int(m.used.Add(int64(n)))
	if end > len(m.buf) {
		return make([]float32, n)
	}
	return m.buf[end-n : end : end]
}

// Prepare returns the ink map of c, height rows tall, and its width. It
// reproduces train/prep.py: integer luma, ink strength against the background
// under each pixel, underlines erased, integer box downsample when the crop is
// at least twice height, then bilinear (half-pixel centres, edge clamp) to
// height rows. The polarity and contrast come from the whole crop, blanked marks
// included. The rows of c.Rect above and below the frame are background, so the
// letters of a line that the frame's edge cuts keep their size. It returns nil
// for a crop under two pixels either way, or so narrow that the downsample would
// leave no column. The map is good until m is freed.
func (m *Maps) Prepare(img *image.RGBA, c Crop, height int) ([]float32, int) {
	r := c.Rect
	in := r.Intersect(img.Rect)
	r.Min.X, r.Max.X = in.Min.X, in.Max.X
	h, w := r.Dy(), r.Dx()
	if in.Dy() < 2 || w < max(2, h/height) {
		return nil, 0
	}
	s := pool.Get().(*scratch)
	defer pool.Put(s)
	g := grow(&s.grey, h*w)
	for y := in.Min.Y - r.Min.Y; y < in.Max.Y-r.Min.Y; y++ {
		row := img.Pix[(r.Min.Y+y-img.Rect.Min.Y)*img.Stride:]
		for x := range w {
			p := row[(r.Min.X+x-img.Rect.Min.X)*4:]
			g[y*w+x] = uint8((299*int32(p[0]) + 587*int32(p[1]) + 114*int32(p[2])) / 1000)
		}
	}
	flatten(g, w, r, in, c.Bands)
	inside := in.Intersect(c.Fill)
	if !inside.Empty() {
		in = inside
	}
	// Background: the luma most of the crop has. A crop fitted to a line of
	// text is mostly background, and its border can run past the edge of the
	// button or field the text sits in. A background drawn as a gradient, as
	// behind a video's title, spreads over many lumas while solid text sits on
	// one, so the pick is the busiest band of bgBand lumas first, then the
	// commonest luma in it.
	var hist [256]int
	for y := in.Min.Y - r.Min.Y; y < in.Max.Y-r.Min.Y; y++ {
		for _, v := range g[y*w+in.Min.X-r.Min.X : y*w+in.Max.X-r.Min.X] {
			hist[v]++
		}
	}
	band, best := 0, -1
	for v := range hist {
		n := 0
		for u := max(0, v-bgBand); u <= min(255, v+bgBand); u++ {
			n += hist[u]
		}
		if n > best {
			band, best = v, n
		}
	}
	bg := int32(max(0, band-bgBand))
	for v := bg; v <= int32(min(255, band+bgBand)); v++ {
		if hist[v] > hist[bg] {
			bg = v
		}
	}
	lo, hi := int32(0), int32(255)
	for hist[lo] == 0 {
		lo++
	}
	for hist[hi] == 0 {
		hi--
	}
	far, sign := hi, float32(-1)
	if bg-lo >= hi-bg {
		far, sign = lo, 1
	}
	erase := func(b, keep image.Rectangle) {
		b = b.Intersect(r)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if image.Pt(x, y).In(keep) {
					continue
				}
				i := (y-r.Min.Y)*w + x - r.Min.X
				g[i] = uint8(bg)
			}
		}
	}
	erase(image.Rect(r.Min.X, r.Min.Y, r.Max.X, in.Min.Y), image.Rectangle{})
	erase(image.Rect(r.Min.X, in.Max.Y, r.Max.X, r.Max.Y), image.Rectangle{})
	erase(image.Rect(r.Min.X, in.Min.Y, in.Min.X, in.Max.Y), image.Rectangle{})
	erase(image.Rect(in.Max.X, in.Min.Y, r.Max.X, in.Max.Y), image.Rectangle{})
	roundCorners(g, w, inside.Sub(r.Min), bg)
	for _, b := range c.Blank {
		erase(b, c.Keep)
	}
	for _, b := range c.Cut {
		erase(b, image.Rectangle{})
	}
	// The background under each pixel is the crop opened, for ink lighter
	// than the background, or closed, for darker, by a rectangle half the
	// crop tall and twice as wide. No stroke is thick enough and no icon wide
	// enough to hold the rectangle, so both stay ink. A bar or gradient under
	// the text, as a grey bar running out of a dark page, holds it and
	// becomes background. On a flat background, as nearly every crop has,
	// the result is bg itself.
	kh, kw := h/4*2+1, h/2*4+1
	x := grow(&s.ink, h*w)
	// Where no pixel is past bg and every rectangle holds bg, morph would give bg.
	if past := sign > 0 && hi > bg || sign < 0 && lo < bg; !past && plain(g, h, w, kh, kw, uint8(bg)) {
		var ink [256]float32
		for v := range ink {
			ink[v] = strength(bg, int32(v), far, sign)
		}
		for i, v := range g {
			x[i] = ink[v]
		}
	} else {
		s.level(x, g, h, w, kh, kw, bg, far, sign, c.Resampled)
	}
	eraseRules(x, h, w)
	eraseLines(x, h, w)

	if k := h / height; k >= 2 {
		nh, nw := h/k, w/k
		d := grow(&s.shrunk, nh*nw)
		inv := 1 / float32(k*k)
		for y := range nh {
			for xx := range nw {
				var sum float32
				for dy := range k {
					for dx := range k {
						sum += x[(y*k+dy)*w+xx*k+dx]
					}
				}
				d[y*nw+xx] = sum * inv
			}
		}
		x, h, w = d, nh, nw
	}
	ow := max(4, int(math.RoundToEven(float64(w)*float64(height)/float64(h))))
	out := m.get(height * ow)
	s.bilinear(out, x, h, w, height, ow)
	return out, ow
}

// strength is how much ink a pixel of luma v is on a background of luma bg, when the
// strongest ink of the crop is far. sign is 1 for ink darker than the background.
func strength(bg, v, far int32, sign float32) float32 {
	return min(1, max(0, float32(bg-v)*sign/float32(max(32, abs32(bg-far)))))
}

// plain reports whether every kh rows by kw columns of g, cut at the crop's edges, hold
// a pixel of bg. Each such window crosses one of three rows, and has over kw/2 of its
// columns or all of them.
func plain(g []uint8, h, w, kh, kw int, bg uint8) bool {
	most := min(kw/2, w-1)
	for _, y := range [3]int{kh / 2, h / 2, h - 1 - kh/2} {
		run := 0
		for _, v := range g[y*w : y*w+w] {
			if run++; v == bg {
				run = 0
			}
			if run > most {
				return false
			}
		}
	}
	return true
}

// level sets x to the ink of g, with the background under each pixel found by morph.
func (s *scratch) level(x []float32, g []uint8, h, w, kh, kw int, bg, far int32, sign float32, resampled bool) {
	// On a flat background the first pass already gives bg everywhere, and
	// so would the second, so the second runs only when the first does not.
	b := grow(&s.ground, h*w)
	copy(b, g)
	s.morph(b, h, w, kh, kw, sign > 0)
	if slices.ContainsFunc(b, func(v uint8) bool { return int32(v) != bg }) {
		s.morph(b, h, w, kh, kw, sign < 0)
	}
	// A resampled frame, as a scaled display downsampled with a Lanczos
	// filter, rings: beside every stroke sits a halo a little past the
	// background, on the side away from the ink. A line has strokes
	// everywhere, so every window holds a halo and the opening moves the
	// whole line's background by its depth, which turns the gaps between
	// letters into faint ink. In such a frame a background up to bgSnap past
	// bg on that side is bg. A bar under the text, the case the opening is
	// for, lies toward the ink. A frame at its own resolution has no halos,
	// and there the snap would only add strays on pictures.
	if resampled {
		for i, v := range b {
			if d := (int32(v) - bg) * int32(sign); d > 0 && d <= bgSnap {
				b[i] = uint8(bg)
			}
		}
	}
	for i, v := range g {
		x[i] = strength(int32(b[i]), int32(v), far, sign)
	}
}

// morph sets each pixel of g, h rows of w, to the largest, when hi is set, or
// else the smallest of the kh rows by kw columns around it, cut at the crop's
// edges. kh and kw are odd. The smallest is the largest of the inverted
// values, inverted back.
func (s *scratch) morph(g []uint8, h, w, kh, kw int, hi bool) {
	if !hi {
		invert(g)
	}
	s.dilateRows(g, w, kw)
	s.dilateCols(g, h, w, kh)
	if !hi {
		invert(g)
	}
}

func invert(g []uint8) {
	for i, v := range g {
		g[i] = 255 - v
	}
}

// maxInto sets each byte of dst to the larger of a's and b's, eight at a time.
// a and b are at least as long as dst. dst may be a, or start before b.
func maxInto(dst, a, b []uint8) {
	const top = 0x8080808080808080
	n := len(dst)
	a, b = a[:n], b[:n]
	i := 0
	for ; i+8 <= n; i += 8 {
		p, q := binary.LittleEndian.Uint64(a[i:i+8]), binary.LittleEndian.Uint64(b[i:i+8])
		// The top bit of a byte of ge is set where p's byte is at least q's.
		// There p's top bit is larger, or the top bits agree and p's low bits
		// are at least q's.
		ge := (p&^q | ^(p^q)&(p|top-q&^top)) & top
		mask := ge >> 7 * 0xff
		binary.LittleEndian.PutUint64(dst[i:i+8], p&mask|q&^mask)
	}
	for ; i < n; i++ {
		dst[i] = max(a[i], b[i])
	}
}

// dilateRows sets each value of g, rows of w, to the largest within kw/2 of it
// in its row. The largest of a window comes from the largest of two half as
// long, so the windows double until two of them cover kw.
func (s *scratch) dilateRows(g []uint8, w, kw int) {
	r := min(kw/2, w-1)
	kw = 2*r + 1
	buf := grow(&s.pre, w+2*r)
	for ; len(g) >= w; g = g[w:] {
		clear(buf[:r])
		copy(buf[r:], g[:w])
		clear(buf[r+w:])
		n, span := len(buf), 1
		for ; span*2 <= kw; span *= 2 {
			n -= span
			maxInto(buf[:n], buf, buf[span:])
		}
		maxInto(g[:w], buf, buf[kw-span:])
	}
}

// dilateCols sets each value of g, h rows of w, to the largest within kh/2 of
// it in its column, by van Herk / Gil-Werman. It splits the rows into blocks of
// kh and keeps running maxima down and up within each. A window's largest is
// the larger of the upward maximum at its start and the downward maximum at its
// end.
func (s *scratch) dilateCols(g []uint8, h, w, kh int) {
	r := kh / 2
	m := h + 2*r
	pre, suf := grow(&s.pre, m*w), grow(&s.suf, m*w)
	clear(pre[:r*w])
	copy(pre[r*w:], g)
	clear(pre[(r+h)*w:])
	copy(suf, pre)
	for j := 1; j < m; j++ {
		if j%kh != 0 {
			cur := pre[j*w : j*w+w]
			maxInto(cur, cur, pre[(j-1)*w:])
		}
	}
	for j := m - 2; j >= 0; j-- {
		if j%kh != kh-1 {
			cur := suf[j*w : j*w+w]
			maxInto(cur, cur, suf[(j+1)*w:])
		}
	}
	for y := range h {
		maxInto(g[y*w:y*w+w], suf[y*w:], pre[(y+kh-1)*w:])
	}
}

// eraseLines clears the lines drawn under or through words that eraseRules
// leaves. A line is a thin band at least 0.8 of the crop's height long. An
// underline has text above it and nearly nothing below. A strikethrough has text
// on both sides and blank stretches between the letters. A flat stroke, as in 工 or
// a joined Arabic word, has a soft edge or varies in strength.
func eraseLines(x []float32, h, w int) {
	// inked is the share of columns a to b with ink of at least floor in rows
	// y0 to y1.
	inked := func(y0, y1, a, b int, floor float32) float64 {
		n := 0
		for c := a; c < b; c++ {
			for y := y0; y < y1; y++ {
				if x[y*w+c] >= floor {
					n++
					break
				}
			}
		}
		return float64(n) / float64(b-a)
	}
	thin := max(2, h/10)
	// The last two rows can hold a button's edge, and the headline of Devanagari
	// letters is above two fifths.
	for y := h - 3; y >= max(thin+1, (2*h+4)/5); y-- {
		row := x[y*w : y*w+w]
		for b := 0; b < w; b++ {
			a, lo, hi := b, float32(1), float32(0)
			for b < w && row[b] >= 0.5 {
				lo, hi = min(lo, row[b]), max(hi, row[b])
				b++
			}
			if 5*(b-a) < 4*h {
				continue
			}
			top := y
			for y-top < thin && inked(top-1, top, a, b, 0.5) >= 0.9 {
				top--
			}
			if y-top == thin {
				continue
			}
			even := hi-lo <= 0.03
			above := inked(max(0, top-h/2), top-1, a, b, 0.5)
			under := y >= h/2 && above >= 0.4 && (even || inked(top-1, top, a, b, 0.5) <= 0.02) &&
				inked(y+1, min(h, y+1+thin), a, b, 0.25) <= 0.15
			through := even && above >= 0.2 && b-a < w && inked(y+2, min(h, y+h/3), a, b, 0.5) >= 0.2
			if through {
				blank := 0
				for c := a; c < b; c++ {
					if x[(top-1)*w+c] < 0.5 && x[(y+1)*w+c] < 0.5 {
						blank++
					}
				}
				through = 4*blank >= b-a
			}
			if !under && !through {
				continue
			}
			// The pixel past each end can be partly covered. A stroke that a
			// strikethrough crosses goes on from the rows beside it.
			for c := max(0, a-1); c < min(w, b+1); c++ {
				ink := float32(0)
				if !under {
					ink = max(x[(top-1)*w+c], x[(y+1)*w+c])
				}
				for r := top; r <= y; r++ {
					x[r*w+c] = min(x[r*w+c], ink)
				}
			}
		}
	}
}

// eraseRules clears long runs of ink in the crop's bottom quarter, below the
// baseline, where they form a band at most a tenth of the crop thick. A run
// is at least the crop's height long, and either at least half strong or, as
// an underline falling between two pixel rows at 1x leaves it, faint but even
// along its length. No glyph stroke there is that long, so the band is an
// underline, which the recognizers never saw and which fills the gaps between
// words. A band starting on the quarter's top row takes the rows just above
// it with the same runs, up to that thickness. Browsers break an underline at
// each descender, so its pieces can be a few letters long. Higher up, the
// headline of Devanagari and the joins of Arabic run as long as a word. A
// thicker band is the background past a button's edge, and a run reaching the
// crop's side is a table rule. The recognizers saw both in training and read
// them as nothing.
func eraseRules(x []float32, h, w int) {
	// runs adds to out the runs of at least floor ink that a rule could be:
	// at least h long, touching neither side and, when even is set, no more
	// uneven than a drawn line.
	runs := func(out [][2]int, row []float32, floor float32, even bool) [][2]int {
		for i := 0; i < len(row); {
			if row[i] < floor {
				i++
				continue
			}
			s, lo, hi := i, row[i], row[i]
			for i < len(row) && row[i] >= floor {
				lo, hi = min(lo, row[i]), max(hi, row[i])
				i++
			}
			if i-s >= h && s > 0 && i < len(row) && (!even || hi-lo <= 0.15) {
				out = append(out, [2]int{s, i})
			}
		}
		return out
	}
	// A rule is ink at least half strong, or at 1x a line that falls between
	// two rows and leaves each faint but even along its length. The faint edge
	// below Arabic joins varies letter by letter.
	spans := func(y int) [][2]int {
		row := x[y*w : y*w+w]
		return runs(runs(nil, row, 0.5, false), row, 0.25, true)
	}
	long := func(y int) bool { return len(spans(y)) > 0 }
	thin := max(2, h/10)
	top := h * 3 / 4
	for y := top; y < h; {
		if !long(y) {
			y++
			continue
		}
		s := y
		for y < h && long(y) {
			y++
		}
		if y-s > thin {
			continue
		}
		// An underline the quarter's top row cuts through starts above it, in
		// a row with the same runs.
		for s == top && s > 0 && y-s < thin && sameRuns(spans(s-1), spans(s)) {
			s--
			top = s
		}
		for r := s; r < y; r++ {
			for _, sp := range spans(r) {
				clear(x[r*w+sp[0] : r*w+sp[1]])
			}
		}
	}
}

// sameRuns reports whether a and b are the same runs, each end within 3 px.
func sameRuns(a, b [][2]int) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	for i := range a {
		if absInt(a[i][0]-b[i][0]) > 3 || absInt(a[i][1]-b[i][1]) > 3 {
			return false
		}
	}
	return true
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// bilinear writes x, ih rows of iw, to out as oh rows of ow.
func (s *scratch) bilinear(out, x []float32, ih, iw, oh, ow int) {
	x0s, x1s, fxs := grow(&s.left, ow), grow(&s.right, ow), grow(&s.part, ow)
	for j := range ow {
		xs := min(max((float64(j)+0.5)*float64(iw)/float64(ow)-0.5, 0), float64(iw-1))
		x0 := int(math.Floor(xs))
		x0s[j], x1s[j], fxs[j] = x0, min(x0+1, iw-1), xs-float64(x0)
	}
	// along sets row to row y of x, ow wide.
	along := func(row []float64, y int) {
		in := x[y*iw : y*iw+iw]
		for j, fx := range fxs {
			row[j] = float64(in[x0s[j]])*(1-fx) + float64(in[x1s[j]])*fx
		}
	}
	top, bot := grow(&s.upper, ow), grow(&s.lower, ow)
	topY, botY := -1, -1
	for i := range oh {
		ys := min(max((float64(i)+0.5)*float64(ih)/float64(oh)-0.5, 0), float64(ih-1))
		y0 := int(math.Floor(ys))
		y1 := min(y0+1, ih-1)
		fy := ys - float64(y0)
		if y0 == botY {
			top, bot, topY, botY = bot, top, botY, topY
		}
		if y0 != topY {
			along(top, y0)
			topY = y0
		}
		if y1 != botY {
			along(bot, y1)
			botY = y1
		}
		for j := range out[i*ow : (i+1)*ow] {
			out[i*ow+j] = float32(top[j]*(1-fy) + bot[j]*fy)
		}
	}
}
