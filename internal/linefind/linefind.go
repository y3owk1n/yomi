// Package linefind finds text lines in a screen frame: flat colour plus glyph
// ink. It works at one pixel per logical pixel, marks ink against flat
// background runs, drops long straight runs (rules, borders, outlines), joins
// ink into blobs, groups glyph-sized blobs into lines, and crops each line
// from its baseline and x-height the way the recognizer was trained.
package linefind

import (
	"image"
	"math"
	"runtime"
	"slices"
	"sort"
	"sync"
)

// Params tune the finder, in logical pixels.
type Params struct {
	Edge      int     // how far ink differs from the background beside it
	LowEdge   int     // the same, for lines on a plain background found in a second pass
	TintEdge  int     // how far coloured ink's tint differs from the background beside it
	QuietRing int     // how far a plain background's luma may spread around its line
	RunMax    int     // horizontal ink runs at least this long are rules, not glyphs
	RunMaxV   int     // vertical ink runs at least this long are borders, not glyphs
	MinGlyphH int     // blobs at least this tall seed lines
	MaxGlyphH int     // blobs taller than this are not text
	GapEm     float64 // largest gap inside a line, in line heights
}

// DefaultParams are the values tuned on the development pages.
func DefaultParams() Params {
	return Params{
		Edge:      40,
		LowEdge:   15,
		TintEdge:  45,
		QuietRing: 8,
		RunMax:    24,
		RunMaxV:   16,
		MinGlyphH: 5,
		MaxGlyphH: 48,
		GapEm:     1.6,
	}
}

type blob struct {
	x0, y0, x1, y1 int // inclusive
}

func (b blob) h() int { return b.y1 - b.y0 + 1 }
func (b blob) w() int { return b.x1 - b.x0 + 1 }

func lum(p []uint8) int { return (299*int(p[0]) + 587*int(p[1]) + 114*int(p[2])) / 1000 }

// luma1x returns the frame's luma at one pixel per logical pixel, box
// filtering by k when scale is a whole k >= 2, and area resampling when it
// falls between.
func luma1x(img *image.RGBA, scale float64) ([]uint8, int, int) {
	r := math.Round(scale)
	if math.Abs(scale-r) > 0.01 {
		return lumaScaled(img, scale)
	}
	k := max(1, int(r))
	b := img.Rect
	w, h := b.Dx()/k, b.Dy()/k
	out := planes.get(w * h)
	bands(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			o := out[y*w : y*w+w]
			switch k {
			case 1:
				row := img.Pix[y*img.Stride : y*img.Stride+w*4]
				for x := range o {
					o[x] = uint8(lum(row[x*4 : x*4+3]))
				}
			case 2:
				r0 := img.Pix[2*y*img.Stride : 2*y*img.Stride+w*8]
				r1 := img.Pix[(2*y+1)*img.Stride : (2*y+1)*img.Stride+w*8]
				for x := range o {
					i := x * 8
					o[x] = uint8((lum(r0[i:i+3]) + lum(r0[i+4:i+7]) + lum(r1[i:i+3]) + lum(r1[i+4:i+7])) / 4)
				}
			default:
				for x := range o {
					sum := 0
					for dy := 0; dy < k; dy++ {
						row := img.Pix[(y*k+dy)*img.Stride:]
						for dx := 0; dx < k; dx++ {
							sum += lum(row[(x*k+dx)*4:])
						}
					}
					o[x] = uint8(sum / (k * k))
				}
			}
		}
	})
	return out, w, h
}

// tap is one frame pixel's share of an output pixel.
type tap struct {
	i int
	w float32
}

// taps returns, for each of n output pixels scale frame pixels wide, the
// frame pixels it covers, each with the fraction of the output pixel it makes
// up.
func taps(n, src int, scale float64) [][]tap {
	t := make([][]tap, n)
	for o := range t {
		lo, hi := float64(o)*scale, float64(o+1)*scale
		for i := int(lo); float64(i) < hi && i < src; i++ {
			c := math.Min(hi, float64(i+1)) - math.Max(lo, float64(i))
			t[o] = append(t[o], tap{i, float32(c / scale)})
		}
	}
	return t
}

// lumaScaled returns the frame's luma at one pixel per logical pixel for a
// fractional scale, each pixel the mean of the frame area it covers.
func lumaScaled(img *image.RGBA, scale float64) ([]uint8, int, int) {
	sw, sh := img.Rect.Dx(), img.Rect.Dy()
	w, h := int(float64(sw)/scale), int(float64(sh)/scale)
	xt, yt := taps(w, sw, scale), taps(h, sh, scale)
	rows := make([]float32, w*sh)
	bands(sh, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			src, o := img.Pix[y*img.Stride:], rows[y*w:y*w+w]
			for x, t := range xt {
				var v float32
				for _, p := range t {
					v += p.w * float32(lum(src[p.i*4:]))
				}
				o[x] = v
			}
		}
	})
	out := planes.get(w * h)
	bands(h, func(y0, y1 int) {
		acc := make([]float32, w)
		for y := y0; y < y1; y++ {
			clear(acc)
			for _, p := range yt[y] {
				for x, v := range rows[p.i*w : p.i*w+w] {
					acc[x] += p.w * v
				}
			}
			o := out[y*w : y*w+w]
			for x, v := range acc {
				o[x] = uint8(v + 0.5)
			}
		}
	})
	return out, w, h
}

// tint is how much bluer than red p is, from 0 to 255, with a grey at 128.
func tint(p []uint8) uint8 { return uint8((255 + int(p[2]) - int(p[0]) + 1) / 2) }

// tint1x returns the frame's tint at one pixel per logical pixel, each the
// mean of one frame pixel from every frame row it covers.
func tint1x(img *image.RGBA, scale float64, w, h int) []uint8 {
	out := planes.get(w * h)
	bands(h, func(y0, y1 int) {
		sum := make([]int, w)
		for y := y0; y < y1; y++ {
			clear(sum)
			r0 := int(float64(y) * scale)
			r1 := max(r0+1, int(float64(y+1)*scale))
			for r := r0; r < r1; r++ {
				row := img.Pix[r*img.Stride:]
				for x := range sum {
					sum[x] += int(tint(row[int(float64(x)*scale+float64(r-r0))*4:]))
				}
			}
			for x, v := range sum {
				out[y*w+x] = uint8(v / (r1 - r0))
			}
		}
	})
	return out
}

// Tint returns the region r of img, in frame pixels, with each pixel's tint
// as its grey.
func Tint(img *image.RGBA, r image.Rectangle) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := range r.Dy() {
		src, dst := img.Pix[img.PixOffset(r.Min.X, r.Min.Y+y):], out.Pix[y*out.Stride:]
		for x := range r.Dx() {
			v := tint(src[x*4:])
			dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = v, v, v, 255
		}
	}
	return out
}

func absInt(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// flatRun is how long a run of near-equal luma must be to count as
// background, and flatSpread how far its values may spread.
const (
	flatRun    = 6
	flatSpread = 6
	// stemWidth is the narrowest ink a tall vertical run sits in for it to
	// count as a glyph's stroke and not a border.
	stemWidth = 3
	// strokeRun is the longest even run that can still be the inside of a
	// glyph's stroke: three flat runs, past a 26 px bold figure's 6.
	strokeRun = 3 * flatRun
)

// buffers holds the frame-sized slices one read leaves for the next, since a
// read of a large frame would otherwise allocate tens of megabytes.
type buffers[T any] struct{ pool sync.Pool }

var (
	planes buffers[uint8]
	masks  buffers[bool]
)

// get returns n values, which hold what their last use left in them.
func (b *buffers[T]) get(n int) []T {
	if s, ok := b.pool.Get().(*[]T); ok && cap(*s) >= n {
		return (*s)[:n]
	}
	return make([]T, n)
}

func (b *buffers[T]) put(s []T) { b.pool.Put(&s) }

// bands runs fn over [0, n) split into one band per CPU, in parallel.
func bands(n int, fn func(lo, hi int)) {
	k := min(runtime.NumCPU(), max(1, n/16))
	var wg sync.WaitGroup
	for i := range k {
		lo, hi := n*i/k, n*(i+1)/k
		wg.Go(func() { fn(lo, hi) })
	}
	wg.Wait()
}

// edges marks ink: per row, runs of at least flatRun pixels within
// flatSpread of each other are background, and any other pixel that differs
// by more than p.Edge from the nearest background on each side that has one
// is ink. Then it clears straight runs of at least RunMax (horizontal) or
// RunMaxV (vertical) marked pixels, which rules, borders and outlines make
// and glyphs at text sizes do not. Rows, then columns, run in parallel bands.
// With strokes set, as refind sets it, a short run whose level does not
// persist down its column is ink too. The caller puts the marks back in masks.
func edges(l []uint8, w, h int, p Params, strokes bool) []bool {
	e, cleared := masks.get(w*h), masks.get(w*h)
	defer masks.put(cleared)
	clear(e)
	clear(cleared)
	bands(h, func(y0, y1 int) {
		flat := make([]bool, w)
		left := make([]int, w)
		right := make([]int, w)
		type run struct{ s, e, level int }
		var runs []run
		for y := y0; y < y1; y++ {
			row := l[y*w : y*w+w]
			for x := range flat {
				flat[x] = false
			}
			allFlat := true
			runs = runs[:0]
			for x := 0; x < w; {
				lo, hi, s := row[x], row[x], x
				for x < w && max(hi, row[x])-min(lo, row[x]) <= flatSpread {
					lo, hi = min(lo, row[x]), max(hi, row[x])
					x++
				}
				if x-s >= flatRun {
					runs = append(runs, run{s, x, (int(lo) + int(hi)) / 2})
				} else {
					allFlat = false
				}
				if x == s {
					x++
				}
			}
			// A row of background alone marks nothing.
			if allFlat && len(runs) == 1 {
				continue
			}
			// A run is background when it is at the level of the row's longest
			// run or too long to be a stroke.
			var bg run
			for _, r := range runs {
				if r.e-r.s > bg.e-bg.s {
					bg = r
				}
			}
			ground := func(k int) bool {
				return k >= 0 && k < len(runs) &&
					(absInt(runs[k].level-bg.level) <= p.Edge || runs[k].e-runs[k].s > strokeRun)
			}
			for k, r := range runs {
				// The tops of a row of bold glyphs set without spaces, as Thai is,
				// are flat runs at the ink's level, a few rows deep, between gaps
				// too narrow to be runs. Taken for background, they make the gaps
				// ink, which joins the row into one blob. Background persists
				// down its column, and a stroke does not.
				if strokes && r.e-r.s <= strokeRun && !persists(l, w, h, (r.s+r.e)/2, y, r.level) {
					continue
				}
				// A short run whose level differs from the runs on both sides,
				// which agree with each other and are background, is the inside
				// of a stroke too wide to be anything but even, as in large bold
				// text. It is ink, not background. Two strokes beside a gap too
				// wide to be a run do not make the gap a stroke.
				if r.e-r.s <= strokeRun && ground(k-1) && ground(k+1) &&
					absInt(r.level-runs[k-1].level) > p.Edge &&
					absInt(r.level-runs[k+1].level) > p.Edge &&
					absInt(runs[k-1].level-runs[k+1].level) <= p.Edge {
					continue
				}
				for i := r.s; i < r.e; i++ {
					flat[i] = true
				}
			}
			last := -1
			for x := range w {
				if flat[x] {
					last = int(row[x])
				}
				left[x] = last
			}
			last = -1
			for x := w - 1; x >= 0; x-- {
				if flat[x] {
					last = int(row[x])
				}
				right[x] = last
			}
			er := e[y*w : y*w+w]
			for x := range w {
				if flat[x] {
					continue
				}
				v := int(row[x])
				dl := left[x] < 0 || absInt(v-left[x]) > p.Edge
				dr := right[x] < 0 || absInt(v-right[x]) > p.Edge
				if dl && dr && (left[x] >= 0 || right[x] >= 0) {
					er[x] = true
				}
			}
			for x := 0; x < w; {
				if !er[x] {
					x++
					continue
				}
				s := x
				for x < w && er[x] {
					x++
				}
				if x-s >= p.RunMax {
					for i := s; i < x; i++ {
						cleared[y*w+i] = true
					}
				}
			}
		}
	})
	// The column pass walks the rows top to bottom with a count per column of
	// the marked run it is in, so it reads memory in order.
	bands(w, func(x0, x1 int) {
		run := make([]int, x1-x0)
		end := func(x, y int) {
			if n := run[x-x0]; n >= p.RunMaxV && !stem(e, w, x, y-n, y) {
				for i := y - n; i < y; i++ {
					cleared[i*w+x] = true
				}
			}
			run[x-x0] = 0
		}
		for y := range h {
			er := e[y*w+x0 : y*w+x1]
			for i, m := range er {
				if m {
					run[i]++
				} else if run[i] > 0 {
					end(x0+i, y)
				}
			}
		}
		for x := x0; x < x1; x++ {
			end(x, h)
		}
	})
	bands(h, func(y0, y1 int) {
		for i, c := range cleared[y0*w : y1*w] {
			if c {
				e[y0*w+i] = false
			}
		}
	})
	bridge(e, cleared, l, w, h, p.Edge)
	return e
}

// persistRows is how many rows a flat run's level must hold down its column
// for persists to call it background, and persistSpread how far it may drift.
const (
	persistRows   = 12
	persistSpread = 20
)

// persists reports whether column x holds within persistSpread of level for
// persistRows rows through row y.
func persists(l []uint8, w, h, x, y, level int) bool {
	k := 1
	for i := y - 1; i >= 0 && k < persistRows && absInt(int(l[i*w+x])-level) <= persistSpread; i-- {
		k++
	}
	for i := y + 1; i < h && k < persistRows && absInt(int(l[i*w+x])-level) <= persistSpread; i++ {
		k++
	}
	return k >= persistRows
}

// bridgeInk is the tallest stroke on either side of a cut that bridge
// joins, half a body glyph at one pixel per point.
const bridgeInk = 8

// bridge marks the pixels of a cut one row deep through body text: an
// unmarked pixel the row pass did not clear, between marked strokes of at
// most bridgeInk rows directly above and below, within edge of both their
// lumas. A flat run at the text's own level, as the crossbar of an e at body
// sizes, is background to the row pass, and every stroke beside it compares
// against it and goes unmarked, which cuts the row's glyphs in two.
func bridge(e, cleared []bool, l []uint8, w, h, edge int) {
	stroke := func(x, y, dy int) int {
		n := 0
		for ; y >= 0 && y < h && e[y*w+x] && n <= bridgeInk; y += dy {
			n++
		}
		return n
	}
	var mu sync.Mutex
	var cuts []int // marked at the end, since stroke reads e
	bands(h, func(y0, y1 int) {
		var found []int
		for y := max(y0, 1); y < min(y1, h-1); y++ {
			up, row, down := e[(y-1)*w:y*w], e[y*w:(y+1)*w], e[(y+1)*w:(y+2)*w]
			for x, marked := range row {
				i := y*w + x
				if !up[x] || !down[x] || marked || cleared[i] {
					continue
				}
				v := int(l[i])
				if absInt(v-int(l[i-w])) <= edge && absInt(v-int(l[i+w])) <= edge &&
					stroke(x, y-1, -1) <= bridgeInk && stroke(x, y+1, 1) <= bridgeInk {
					found = append(found, i)
				}
			}
		}
		mu.Lock()
		cuts = append(cuts, found...)
		mu.Unlock()
	})
	for _, i := range cuts {
		e[i] = true
	}
}

// stem reports whether the marked run in column x from row y0 up to y1 is a
// glyph's stroke rather than a border: at least half its rows sit in ink at
// least stemWidth wide, as the stem of large bold text does. A border or the
// side of a field is one or two pixels wide.
func stem(e []bool, w, x, y0, y1 int) bool {
	wide := 0
	for y := y0; y < y1; y++ {
		row := e[y*w : y*w+w]
		a, b := x, x
		for a > 0 && row[a-1] {
			a--
		}
		for b+1 < w && row[b+1] {
			b++
		}
		if b-a+1 >= stemWidth {
			wide++
		}
	}
	return wide*2 >= y1-y0
}

// blobs returns the 8-connected blobs of marked pixels, in the order their
// first pixels come row by row. It joins runs of marked pixels, each to those
// it touches in the row above.
func blobs(e []bool, w, h int) []blob {
	type run struct {
		x0, x1, y int
		parent    int // the index of another run of its blob, or its own
	}
	var runs []run
	root := func(i int) int {
		for runs[i].parent != i {
			runs[i].parent = runs[runs[i].parent].parent
			i = runs[i].parent
		}
		return i
	}
	above := 0 // the first run of the row above that can touch the next run
	for y := range h {
		row, first := e[y*w:y*w+w], len(runs)
		for x := 0; x < w; x++ {
			if !row[x] {
				continue
			}
			x0 := x
			for x < w && row[x] {
				x++
			}
			k := len(runs)
			runs = append(runs, run{x0, x - 1, y, k})
			for above < first && runs[above].x1 < x0-1 {
				above++
			}
			for i := above; i < first && runs[i].x0 <= x; i++ {
				runs[root(i)].parent = root(k)
			}
		}
		above = first
	}
	index := make([]int, len(runs)) // a root's blob, from 1
	var out []blob
	for i, r := range runs {
		k := &index[root(i)]
		if *k == 0 {
			out = append(out, blob{r.x0, r.y, r.x1, r.y})
			*k = len(out)
		}
		b := &out[*k-1]
		b.x0, b.x1, b.y1 = min(b.x0, r.x0), max(b.x1, r.x1), r.y
	}
	return out
}

// splitRows cuts apart rows of text that touch. CJK faces set with no
// leading, as LiHei Pro and Apple LiGothic set them, run the bottom of one
// row's glyphs into the top of the next, so a paragraph becomes one blob as
// tall as all its rows.
//
// A blob over 1.6 times the median glyph height is cut at each row where its
// ink thins to half its median row or less. Heiti TC and LiSong Pro join only
// some glyphs of one row to those below, so a blob can be one glyph wide. A
// blob narrower than it is tall is cut only where rowsBeside finds rows. The
// cuts stand only when every piece they leave is at least three fifths of a
// glyph tall, within a third of the pieces' mean height, and inked in at
// least half the columns it spans. The marks above a Thai row, the strokes
// of a large glyph and the ascenders above a bold Latin word's x-height fail
// those tests. The cuts are also dropped when a blob that is not
// cut, within twice the cut blob's height of it, reaches a piece's height
// above and below a cut. That blob is a glyph of the same row, as in a heading
// of large bold Thai, whose letters thin halfway up. The frame is then
// labelled again with the cut rows cleared in e.
func splitRows(l []uint8, e []bool, w, h int, bs []blob, p Params) []blob {
	var hs []int
	for _, b := range bs {
		if b.h() >= p.MinGlyphH && b.h() <= p.MaxGlyphH {
			hs = append(hs, b.h())
		}
	}
	if len(hs) == 0 {
		return bs
	}
	sort.Ints(hs)
	mh := hs[len(hs)/2]
	piece := max(p.MinGlyphH, mh*3/5)
	cuts := map[int][]int{} // blob index to the frame rows it is cut at
	for i, b := range bs {
		narrow := b.w() < b.h()
		if b.h()*5 <= mh*8 || b.h() > 8*p.MaxGlyphH {
			continue
		}
		ink := inkOf(l, w, h, b, p.Edge)
		prof := make([]int, b.h())
		for y := range b.h() {
			for x := range b.w() {
				if ink[y*b.w()+x] {
					prof[y]++
				}
			}
		}
		sorted := slices.Clone(prof)
		sort.Ints(sorted)
		med := sorted[len(sorted)/2]
		var rows []int
		last := 0
		for y := piece; y < b.h()-piece; y++ {
			if prof[y]*2 > med {
				continue
			}
			// The thinnest row of the run of thin ones.
			end := y
			for end+1 < b.h()-piece && prof[end+1]*2 <= med {
				end++
			}
			cut := y
			for k := y; k <= end; k++ {
				if prof[k] < prof[cut] {
					cut = k
				}
			}
			if cut-last >= piece {
				rows = append(rows, cut)
				last = cut + 1
			}
			y = end
		}
		if len(rows) == 0 || b.h()-last < piece || !even(rows, b.h()) || !filled(ink, b, rows) {
			continue
		}
		for k := range rows {
			rows[k] += b.y0
		}
		if narrow && !rowsBeside(bs, b, rows, mh) {
			continue
		}
		cuts[i] = rows
	}
	spans := func(i, y int) bool {
		b := bs[i]
		g := 2 * b.h()
		for j, o := range bs {
			if _, cut := cuts[j]; cut || j == i || o.h() > p.MaxGlyphH ||
				o.x1 < b.x0-g || o.x0 > b.x1+g || o.y0 > y-piece || o.y1 < y+piece {
				continue
			}
			return true
		}
		return false
	}
	var clearRows []blob // one row each, the columns to clear
	for i, rows := range cuts {
		if slices.ContainsFunc(rows, func(y int) bool { return spans(i, y) }) {
			continue
		}
		for _, y := range rows {
			clearRows = append(clearRows, blob{bs[i].x0, y, bs[i].x1, y})
		}
	}
	if len(clearRows) == 0 {
		return bs
	}
	for _, c := range clearRows {
		clear(e[c.y0*w+c.x0 : c.y0*w+c.x1+1])
	}
	return blobs(e, w, h)
}

// rowsBeside reports whether each piece of b left by cuts at the frame rows
// is as tall as a glyph, within a fifth of the median, and has a glyph beside
// it with its top and bottom within a row of the piece's, so the pieces are
// rows of text that touch. A Myanmar glyph with a medial below it splits into
// a glyph and a shorter mark.
func rowsBeside(bs []blob, b blob, rows []int, mh int) bool {
	g := 2 * b.h()
	top := b.y0
	for _, y := range append(slices.Clone(rows), b.y1+1) {
		if ph := y - top; ph*5 < mh*4 || ph*4 > mh*5 {
			return false
		}
		if !slices.ContainsFunc(bs, func(o blob) bool {
			return o != b && o.h() <= mh*5/4 && o.x1 >= b.x0-g && o.x0 <= b.x1+g &&
				absInt(o.y0-top) <= 1 && absInt(o.y1-(y-1)) <= 1
		}) {
			return false
		}
		top = y + 1
	}
	return true
}

// commonest returns the luma with the most pixels in hist, the darkest of a tie.
func commonest(hist *[256]int) int {
	mode := 0
	for v := range hist {
		if hist[v] > hist[mode] {
			mode = v
		}
	}
	return mode
}

// inkOf marks the pixels of b's bounds that differ by over half of edge from
// the commonest luma of the ring just outside them, the background, since bold
// type can cover more of its bounds than the background does. Unlike the edge
// map, which marks a stroke's outline, it fills a bold stroke, so a row
// through the middle of bold letters is not thin.
func inkOf(l []uint8, w, h int, b blob, edge int) []bool {
	var hist [256]int
	for y := max(0, b.y0-1); y <= min(h-1, b.y1+1); y++ {
		for x := max(0, b.x0-1); x <= min(w-1, b.x1+1); x++ {
			if y < b.y0 || y > b.y1 || x < b.x0 || x > b.x1 {
				hist[l[y*w+x]]++
			}
		}
	}
	bg := commonest(&hist)
	ink := make([]bool, b.w()*b.h())
	for y := b.y0; y <= b.y1; y++ {
		for x := b.x0; x <= b.x1; x++ {
			ink[(y-b.y0)*b.w()+x-b.x0] = absInt(int(l[y*w+x])-bg)*2 > edge
		}
	}
	return ink
}

// filled reports whether each piece of b left by cuts at rows, which count
// from b's top, has ink in at least half the columns from its first inked
// column to its last.
func filled(ink []bool, b blob, rows []int) bool {
	top := 0
	for _, y := range append(slices.Clone(rows), b.h()) {
		first, last, inked := -1, -1, 0
		for x := range b.w() {
			for yy := top; yy < y; yy++ {
				if ink[yy*b.w()+x] {
					if first < 0 {
						first = x
					}
					last = x
					inked++
					break
				}
			}
		}
		if first < 0 || inked*2 < last-first+1 {
			return false
		}
		top = y + 1
	}
	return true
}

// even reports whether cuts at rows split a blob h tall into pieces each
// within a third of their mean height.
func even(rows []int, h int) bool {
	mean := float64(h) / float64(len(rows)+1)
	prev := 0
	for _, y := range append(slices.Clone(rows), h) {
		if d := float64(y - prev); d < mean*2/3 || d > mean*4/3 {
			return false
		}
		prev = y
	}
	return true
}

type line struct {
	x0, y0, x1, y1 int // bounds of everything joined, small marks included
	sy0, sy1, n    int // sums of the big members' tops and bottoms, and their count
	members        []blob
}

func (l line) h() int { return l.y1 - l.y0 + 1 }

func (l line) w() int { return l.x1 - l.x0 + 1 }

// absorbMarks folds a line of one blob into a line at least twice its height
// that it sits beside, in that line's band, as the first pass folds in small
// marks. The comma of a large figure is too tall to count as a small mark, but
// the figure's digits wait for the tall pass, so the first pass gives the
// comma a line of its own, and below the digits' baseline it overlaps them too
// little for mergeStacked.
func absorbMarks(lines []line, p Params) []line {
	for i := 0; i < len(lines); i++ {
		if len(lines[i].members) != 1 {
			continue
		}
		b := lines[i].members[0]
		cy := (b.y0 + b.y1) / 2
		for j := range lines {
			if j == i || len(lines[j].members) < 2 {
				continue
			}
			ln := &lines[j]
			c0, c1 := ln.core()
			ch := c1 - c0 + 1
			g, up, down := int(p.GapEm*float64(ch)+0.5), ch*2/5, ch*7/10
			if b.h()*2 > ch || cy < c0-up || cy > c1+down || b.x0 < ln.x0-g || b.x1 > ln.x1+g {
				continue
			}
			ln.x0, ln.x1 = min(ln.x0, b.x0), max(ln.x1, b.x1)
			ln.y0, ln.y1 = min(ln.y0, b.y0), max(ln.y1, b.y1)
			lines = append(lines[:i], lines[i+1:]...)
			i--
			break
		}
	}
	return lines
}

// mergeStacked merges lines that lie mostly over one another. A CJK glyph
// stacks separate parts, such as a Hangul syllable's final consonant, and a
// part too low to join its line's core seeds a second line along the bottom
// of the first, which would read the same text again. The upper parts of a
// large heading's glyphs can seed one that overlaps its row by half. Lines of
// text never overlap like this, so lines whose spans share over two fifths of
// the smaller one's height, and whose bounds share over half its width, are
// one line. Two lines of three or more glyphs whose cores are within 1.6
// times each other's height and share no row are two rows of tight type,
// even when a picture's blobs beside the upper one stretch its span over the
// lower.
func mergeStacked(lines []line) []line {
	for merged := true; merged; {
		merged = false
		for i := 0; i < len(lines); i++ {
			for j := i + 1; j < len(lines); j++ {
				a, b := lines[i], lines[j]
				a0, a1 := a.span()
				b0, b1 := b.span()
				ac0, ac1 := a.core()
				bc0, bc1 := b.core()
				ah, bh := ac1-ac0+1, bc1-bc0+1
				rows := a.n >= 3 && b.n >= 3 && max(ah, bh)*5 < min(ah, bh)*8 && overlap(ac0, ac1, bc0, bc1) == 0
				if overlap(a0, a1, b0, b1)*5 <= min(a1-a0+1, b1-b0+1)*2 || rows ||
					overlap(a.x0, a.x1, b.x0, b.x1)*2 <= min(a.w(), b.w()) {
					continue
				}
				lines[i] = line{
					min(a.x0, b.x0), min(a.y0, b.y0), max(a.x1, b.x1), max(a.y1, b.y1),
					a.sy0 + b.sy0, a.sy1 + b.sy1, a.n + b.n, append(a.members, b.members...),
				}
				lines = append(lines[:j], lines[j+1:]...)
				merged = true
				j--
			}
		}
	}
	return lines
}

// span is the vertical extent of the line's big members, leaving out any
// taller than 2.2 core heights. At small sizes with tight leading, the Thai
// marks below one row touch those above the next. The blob they make is 2.4
// core heights or more, it joins one row, and its bounds would overlap the
// next row enough to merge the two. The tallest CJK glyphs reach 1.9.
func (l line) span() (int, int) {
	c0, c1 := l.core()
	ch := c1 - c0 + 1
	y0, y1 := l.y1, l.y0
	for _, b := range l.members {
		if b.h()*5 <= ch*11 {
			y0, y1 = min(y0, b.y0), max(y1, b.y1)
		}
	}
	return y0, y1
}

// core is the line's band for joining: the mean top and bottom of its big
// members. Unlike the union of their bounds, it cannot creep down a row one
// descender at a time.
func (l line) core() (int, int) { return l.sy0 / l.n, l.sy1 / l.n }

func overlap(a0, a1, b0, b1 int) int {
	return max(0, min(a1, b1)-max(a0, b0)+1)
}

// oneRow reports whether every line in hits has a core overlapping best's by
// at least half the shorter of the two.
func oneRow(lines []line, hits []int, best int) bool {
	b0, b1 := lines[best].core()
	for _, i := range hits {
		c0, c1 := lines[i].core()
		if overlap(c0, c1, b0, b1)*2 < min(c1-c0+1, b1-b0+1) {
			return false
		}
	}
	return true
}

// pieceOf reports whether the line lies inside b's bounds and is under a
// third of its height, as the dots, loops and detached tail of a large Arabic
// word do. Such a line is part of b's glyphs, not a row of its own. Where
// marks fuse across two rows, each row's line is at least half b's height.
func (l line) pieceOf(b blob) bool {
	return l.x0 >= b.x0 && l.x1 <= b.x1 && l.y0 >= b.y0 && l.y1 <= b.y1 && l.h()*3 <= b.h()
}

// mergeLines folds the lines in hits, which are in ascending order, into the
// first of them and drops the rest.
func mergeLines(lines []line, hits []int) []line {
	ln := &lines[hits[0]]
	for _, i := range hits[1:] {
		o := lines[i]
		ln.x0, ln.x1 = min(ln.x0, o.x0), max(ln.x1, o.x1)
		ln.y0, ln.y1 = min(ln.y0, o.y0), max(ln.y1, o.y1)
		ln.sy0, ln.sy1, ln.n = ln.sy0+o.sy0, ln.sy1+o.sy1, ln.n+o.n
		ln.members = append(ln.members, o.members...)
	}
	for k := len(hits) - 1; k > 0; k-- {
		lines = slices.Delete(lines, hits[k], hits[k]+1)
	}
	return lines
}

// within reports whether b lies inside the columns of a taller member, as a
// piece of a large glyph does when its strokes come apart. Its height is not
// the glyph's.
func (l line) within(b blob) bool {
	for _, m := range l.members {
		if m.h() > b.h() && m.x0 <= b.x0 && b.x1 <= m.x1 {
			return true
		}
	}
	return false
}

// What makes a gap in a line a change of type size.
const (
	sizeMin  = 3    // fewest letters on each side
	sizeBig  = 12   // least height of the larger side's capitals, in pixels
	sizeGap  = 0.3  // least gap, in those heights
	sizeBase = 0.12 // most the two baselines may differ, in those heights
	sizeCap  = 1.3  // least ratio of the capitals
	sizeXH   = 1.4  // least ratio of the x-heights
	sizeMean = 1.2  // least ratio of the mean heights, a cheap test made first
)

// parts cuts a line where its type size changes and crops each side to its own
// size. A crop of the whole line fits the smaller type and cuts the tops off
// the larger. The gap may hold none of the small marks, which are not members.
// It returns nil for a line of one size.
func (l line) parts(marks []blob, frame image.Rectangle) []Box {
	if len(l.members) < 2*sizeMin || l.h() < sizeBig {
		return nil
	}
	type side struct {
		base    int
		xh, cap float64
	}
	measure := func(ms []blob) (side, bool) {
		base, hs := line{members: ms}.metrics()
		if len(hs) < sizeMin {
			return side{}, false
		}
		sd := side{base, float64(hs[len(hs)/4]), float64(hs[len(hs)-1])}
		if sd.cap < 1.25*sd.xh { // one height, taken as lowercase
			sd.cap = 1.3 * sd.xh
		}
		return sd, true
	}
	ms := slices.Clone(l.members)
	sort.Slice(ms, func(i, j int) bool { return ms[i].x0 < ms[j].x0 })
	total := 0
	for _, m := range ms {
		total += m.h()
	}
	var a, b side
	cut, at, best := 0, 0, 0.0
	end, sum := ms[0].x1, 0
	for k := 1; k < len(ms); k++ {
		sum += ms[k-1].h()
		lo, hi := end, ms[k].x0
		end = max(end, ms[k].x1)
		if k < sizeMin || len(ms)-k < sizeMin || float64(hi-lo) < sizeGap*sizeBig {
			continue
		}
		// Text of one size has about the same mean height on both sides.
		nl, nr := float64(k), float64(len(ms)-k)
		left, right := float64(sum)/nl, float64(total-sum)/nr
		if max(left, right) < sizeMean*min(left, right) {
			continue
		}
		lo, hi = l.widestGap(marks, lo, hi)
		gap := float64(hi - lo - 1)
		p, ok1 := measure(ms[:k])
		q, ok2 := measure(ms[k:])
		if !ok1 || !ok2 {
			continue
		}
		large, small := p, q
		if q.cap > p.cap {
			large, small = q, p
		}
		if large.cap < max(sizeBig, sizeCap*small.cap) || large.xh < sizeXH*small.xh || gap < sizeGap*large.cap ||
			float64(absInt(p.base-q.base)) > max(1, sizeBase*large.cap) {
			continue
		}
		// Keep the cut that best divides the heights in two.
		if v := nl * nr * (left - right) * (left - right); v > best {
			cut, at, best, a, b = k, (lo+hi+1)/2, v, p, q
		}
	}
	if cut == 0 {
		return nil
	}
	box := func(x0, x1 int, ms []blob, s side) Box {
		y0, y1 := ms[0].y0, ms[0].y1
		for _, m := range ms {
			y0, y1 = min(y0, m.y0), max(y1, m.y1)
		}
		top, bot := cropRows(y0, y1, s.base, s.xh)
		return Box{
			Crop: image.Rect(max(frame.Min.X, x0), top, min(frame.Max.X, x1), bot),
			Ink:  image.Rect(x0, y0, x1, y1+1).Intersect(frame),
		}
	}
	return []Box{
		box(l.x0-int(sideXH*a.xh+0.5), at, ms[:cut], a),
		box(at, l.x1+1+int(sideXH*b.xh+0.5), ms[cut:], b),
	}
}

// widestGap returns the ends of the widest run of columns between x0 and x1
// with none of marks in l's rows.
func (l line) widestGap(marks []blob, x0, x1 int) (int, int) {
	in := []blob{{x0: x1}}
	for _, m := range marks {
		if m.x1 > x0 && m.x0 < x1 && m.y1 >= l.y0 && m.y0 <= l.y1 {
			in = append(in, m)
		}
	}
	sort.Slice(in, func(i, j int) bool { return in[i].x0 < in[j].x0 })
	lo, hi := x0, x0
	for _, m := range in {
		if m.x0-x0 > hi-lo {
			lo, hi = x0, m.x0
		}
		x0 = max(x0, m.x1)
	}
	return lo, hi
}

// cropRows returns the top and bottom of the crop of a line with ink from y0 to
// y1.
func cropRows(y0, y1, base int, xh float64) (int, int) {
	return min(y0-1, base-int(aboveXH*xh+0.5)), max(y1+2, base+1+int(belowXH*xh+0.5))
}

// metrics returns a line's baseline (the lower median blob bottom) and the
// heights of the blobs that sit on it, sorted. Of an even count the higher of
// the middle two wins, so a comma or descender among two members never sets
// the baseline below the glyph beside it. A member under half the median
// member's height does not vote when it stands beside the others, not over
// or under one as a dot or a vowel sign does. Where large type crosses the
// edge of a picture behind it, the picture leaves fragments a few pixels
// tall. They end at their own height, and as many of them as glyphs would
// set the baseline.
func (l line) metrics() (int, []int) {
	heights := make([]int, len(l.members))
	for i, b := range l.members {
		heights[i] = b.h()
	}
	sort.Ints(heights)
	median := heights[len(heights)/2]
	beside := func(b blob) bool {
		for _, m := range l.members {
			if m.h() > b.h() && overlap(m.x0, m.x1, b.x0, b.x1) > 0 {
				return false
			}
		}
		return true
	}
	var bottoms []int
	for _, b := range l.members {
		if b.h()*2 >= median || !beside(b) {
			bottoms = append(bottoms, b.y1)
		}
	}
	sort.Ints(bottoms)
	base := bottoms[(len(bottoms)-1)/2]
	var hs []int
	for _, b := range l.members {
		if absInt(b.y1-base) <= 1 && !l.within(b) {
			hs = append(hs, b.h())
		}
	}
	sort.Ints(hs)
	return base, hs
}

// displayMinH is the least height of a line of display type, whose x-height
// rowMetrics may measure. minXH and maxXH bound that x-height, as a share of
// the line's height. A line with ascenders and descenders has one of about 0.5,
// and one with ascenders alone 0.7. A line of one height has no row where the
// ink widens, and its share comes out near 1.
const (
	displayMinH = 16
	minXH       = 0.45
	maxXH       = 0.85
)

// inPieces reports whether most of the line, by width, is blobs over twice xh
// tall. xh is then the height of a piece of a glyph. In bold type with serifs,
// letters touch, so a word can be one blob, and others break into pieces.
func (l line) inPieces(xh float64) bool {
	tall, all := 0, 0
	for _, m := range l.members {
		all += m.w()
		if float64(m.h()) > 2*xh {
			tall += m.w()
		}
	}
	return tall*2 > all
}

// rowMetrics returns the baseline and x-height of a line from how much ink each
// of its rows has. Most letters start at the x-height and end at the baseline,
// so the ink grows most at the first and shrinks most at the second. ok is
// false when the x-height is outside minXH to maxXH.
func (l line) rowMetrics(luma []uint8, w int) (base int, xh float64, ok bool) {
	b := blob{l.x0, l.y0, l.x1, l.y1}
	var hist [256]int
	for y := b.y0; y <= b.y1; y++ {
		for _, v := range luma[y*w+b.x0 : y*w+b.x1+1] {
			hist[v]++
		}
	}
	bg := commonest(&hist)
	lighter := peak(luma, w, b) > bg
	rows := make([]int, b.h()+1)
	for y := range b.h() {
		for _, v := range luma[(b.y0+y)*w+b.x0 : (b.y0+y)*w+b.x1+1] {
			if int(v) > bg == lighter {
				rows[y] += absInt(int(v) - bg)
			}
		}
	}
	bottom, top := b.h()-1, 0
	for y := b.h() / 2; y < b.h(); y++ {
		if rows[y]-rows[y+1] > rows[bottom]-rows[bottom+1] {
			bottom = y
		}
	}
	rise := rows[0]
	for y := 1; y < bottom; y++ {
		if d := rows[y] - rows[y-1]; d > rise {
			top, rise = y, d
		}
	}
	xh = float64(bottom - top + 1)
	share := xh / float64(b.h())
	return b.y0 + bottom, xh, share >= minXH && share <= maxXH
}

// The blobs of a line are pieces of letters when rowMetrics finds an x-height
// at least boldXH times theirs. A bold m breaks into stems 0.7 x-heights tall.
// The tallest glyph must also be boldCap times that x-height, as capitals are.
// Hangul's is 1.15 times.
const (
	boldXH  = 1.15
	boldCap = 1.25
)

// noBaseline is how far above the bottom of a line's ink, as a share of its
// height, the median bottom of its glyphs may sit and still be its baseline.
// Latin descenders reach about a quarter, the split CJK heading that set it
// 0.58.
const noBaseline = 0.55

// Crop geometry in x-heights, matching the training crops: the font's line
// box is about 2.3 x-heights, ascent 1.8 and descent 0.5, and training pads
// each side by 10-35% of it. Measured against the ground-truth crops on the
// development pages, 2.3 and 1.0 came out 17% tall, so these are 15% less.
const (
	aboveXH = 1.95
	belowXH = 0.85
	sideXH  = 0.5
)

// hanXH is the x-height of a line of Han glyphs, relative to their height.
// A Han glyph stands about as tall as a capital, and capitals stand about
// 1.4 x-heights.
const hanXH = 0.7

// Box is a line found in a frame, in logical pixels. Crop is the region the
// recognizer reads, padded around the text the way it trained. Ink bounds the
// line's marks. Han is the crop for a line of one height that Crop pads as
// lowercase, were its glyphs Han, and empty for any other line. Bold is the crop
// of a line of display type whose x-height may be that of pieces of its letters,
// were they Latin, and empty for any other line. Notes are the footnote marks in
// the line. Parts are the line in two, cut where its type size changes, as at a
// headword beside its smaller pronunciation, and nil for any other line.
type Box struct {
	Crop, Ink, Han, Bold image.Rectangle
	Notes                []Note
	Parts                []Box
}

// Note is a raised footnote mark in a line, as [3]. Ink bounds the mark, and
// Digits what stands between its brackets. Digits is empty where a bracket
// touches its digits or the next mark, and Ink may then hold several marks.
type Note struct {
	Ink, Digits image.Rectangle
}

// Find returns the lines in img, and the coloured lines that differ from their
// background in tint and not in luma, as a blue link on a grey picture does.
func Find(img *image.RGBA, scale float64, p Params) (lines, tinted []Box) {
	l, w, h := luma1x(img, scale)
	var wg sync.WaitGroup
	wg.Go(func() {
		t := tint1x(img, scale, w, h)
		tinted = findTinted(t, w, h, p)
		planes.put(t)
	})
	lines = findLuma(l, w, h, p)
	wg.Wait()
	planes.put(l)
	return lines, slices.DeleteFunc(tinted, func(b Box) bool { return found(b.Ink, lines) })
}

// tintAspect is the least width of a tinted line in heights. A narrower one is
// nearly always an icon.
const tintAspect = 1.5

// findTinted returns the lines of t, a frame's tint, on a plain background.
func findTinted(t []uint8, w, h int, p Params) []Box {
	p.Edge = p.TintEdge
	out, _ := find(t, w, h, p, false, false)
	var inks []image.Rectangle
	for _, b := range out {
		inks = append(inks, b.Ink)
	}
	return slices.DeleteFunc(out, func(b Box) bool {
		return float64(b.Ink.Dx()) < tintAspect*float64(b.Ink.Dy()) || !quiet(t, w, h, b.Ink, inks, p.QuietRing)
	})
}

// found reports whether lines about as tall as ink cover half of it. The
// scraps a picture leaves around a tinted line are shorter or taller.
func found(ink image.Rectangle, lines []Box) bool {
	n := 0
	for _, b := range lines {
		if o := b.Ink.Intersect(ink); o.Dy()*2 >= ink.Dy() && b.Ink.Dy() <= ink.Dy()*2 {
			n += o.Dx()
		}
	}
	return n*2 >= ink.Dx()
}

// findLuma returns the lines of l, a frame's luma.
func findLuma(l []uint8, w, h int, p Params) []Box {
	if p.LowEdge >= p.Edge {
		out, _ := find(l, w, h, p, false, true)
		return out
	}
	// Faint text, as grey on white or white on a light bar, differs from its
	// background by less than Edge. A second pass at LowEdge, run alongside
	// the first, adds the lines it finds where the first found none and the
	// background around the line is plain, which leaves out the texture and
	// photographs a low edge marks.
	lp := p
	lp.Edge = p.LowEdge
	var faint []Box
	var wg sync.WaitGroup
	wg.Go(func() { faint, _ = find(l, w, h, lp, false, false) })
	out, fused := find(l, w, h, p, false, true)
	out = refind(l, w, h, p, out, fused)
	wg.Wait()
	first := len(out)
	var inks []image.Rectangle
	for _, bs := range [][]Box{out, faint} {
		for _, b := range bs {
			inks = append(inks, b.Ink)
		}
	}
	for _, b := range faint {
		if !overlapsAny(b.Ink, out[:first]) && quiet(l, w, h, b.Ink, inks, p.QuietRing) {
			out = append(out, b)
		}
	}
	return out
}

// refind finds the lines of each fused box again, from the region around its
// ink with strokes on, and puts the lines whose ink centres fall in the box's
// ink in its place. Where the ground around the box is not plain, as in a
// photograph, it keeps the box, since strokes would turn the photograph's
// flat patches into ink.
func refind(l []uint8, w, h int, p Params, out []Box, fused []bool) []Box {
	var inks []image.Rectangle
	for _, b := range out {
		inks = append(inks, b.Ink)
	}
	var keep []Box
	for i, b := range out {
		if !fused[i] || !quiet(l, w, h, b.Ink, inks, p.QuietRing) {
			keep = append(keep, b)
			continue
		}
		r := b.Ink.Inset(-b.Ink.Dy()).Intersect(image.Rect(0, 0, w, h))
		sub := make([]uint8, r.Dx()*r.Dy())
		for y := r.Min.Y; y < r.Max.Y; y++ {
			copy(sub[(y-r.Min.Y)*r.Dx():], l[y*w+r.Min.X:y*w+r.Max.X])
		}
		found, _ := find(sub, r.Dx(), r.Dy(), p, true, false)
		// A crop may run past an edge of r only where that is the frame's edge.
		rows := image.Rect(0, 0, r.Dx(), r.Dy())
		if r.Min.Y == 0 {
			rows.Min.Y = -h
		}
		if r.Max.Y == h {
			rows.Max.Y += h
		}
		place := func(crop image.Rectangle) image.Rectangle { return crop.Intersect(rows).Add(r.Min) }
		for _, f := range found {
			f.Crop, f.Ink = place(f.Crop), f.Ink.Add(r.Min)
			if !f.Han.Empty() {
				f.Han = place(f.Han)
			}
			for i := range f.Parts {
				f.Parts[i].Crop, f.Parts[i].Ink = place(f.Parts[i].Crop), f.Parts[i].Ink.Add(r.Min)
			}
			if !f.Bold.Empty() {
				f.Bold = place(f.Bold)
			}
			for i, n := range f.Notes {
				f.Notes[i] = Note{n.Ink.Add(r.Min), n.Digits.Add(r.Min)}
			}
			c := f.Ink.Min.Add(f.Ink.Max).Div(2)
			if c.In(b.Ink) {
				keep = append(keep, f)
			}
		}
	}
	return keep
}

func overlapsAny(r image.Rectangle, boxes []Box) bool {
	for _, b := range boxes {
		if r.Overlaps(b.Ink) {
			return true
		}
	}
	return false
}

// quietShare is the least share of the ring around a faint line that must
// sit within QuietRing of the ring's commonest luma.
const quietShare = 0.8

// quiet reports whether the ring of pixels around ink, half its height wide,
// is plain: at least quietShare of it within spread of its commonest luma.
// Pixels inside any line's ink in inks are left out, so the text beside a
// line, or the other pieces of a large heading, do not count against it,
// while a photograph's texture does.
func quiet(l []uint8, w, h int, ink image.Rectangle, inks []image.Rectangle, spread int) bool {
	m := max(2, ink.Dy()/2)
	o := ink.Inset(-m).Intersect(image.Rect(0, 0, w, h))
	var near []image.Rectangle
	for _, r := range inks {
		if r.Overlaps(o) {
			near = append(near, r)
		}
	}
	var hist [256]int
	n := 0
	for y := o.Min.Y; y < o.Max.Y; y++ {
		for x := o.Min.X; x < o.Max.X; x++ {
			pt := image.Pt(x, y)
			if pt.In(ink) || slices.ContainsFunc(near, pt.In) {
				continue
			}
			hist[l[y*w+x]]++
			n++
		}
	}
	if n == 0 {
		return false
	}
	mode := commonest(&hist)
	k := 0
	for v := max(0, mode-spread); v <= min(255, mode+spread); v++ {
		k += hist[v]
	}
	return float64(k) >= quietShare*float64(n)
}

// A member at least fusedHeight tall and fusedWidth times as wide makes find
// report its line as fused. BBC Thai's first headline row is one member of
// 283 by 24 px. About one line in seven hundred of the evaluation sets and
// development pages has one.
const (
	fusedWidth  = 10
	fusedHeight = 16
)

// find runs the finder over l, the frame's luma at one pixel per logical
// pixel, with p.Edge, and reports which lines look fused: one member of large
// type as wide as a word or more, and the rows stacked on such a line. With
// split it cuts touching rows apart. Find leaves that to its first pass:
// refind's region holds one fused line and the rows beside it, too few glyphs
// for their median height to tell a row from a heading's strokes, and the
// faint pass only adds lines where the first found none.
func find(l []uint8, w, h int, p Params, strokes, split bool) ([]Box, []bool) {
	e := edges(l, w, h, p, strokes)
	bs := blobs(e, w, h)
	if split {
		bs = splitRows(l, e, w, h, bs, p)
	}
	masks.put(e)

	var big, small []blob
	for _, b := range bs {
		switch {
		case b.h() > p.MaxGlyphH:
			continue // a picture, a panel, or a frame around something
		case b.w() <= 3 && b.h() >= 18:
			continue // the side of a highlight, a field or a button
		case b.h() >= p.MinGlyphH:
			big = append(big, b)
		default:
			small = append(small, b)
		}
	}
	// Blobs over 2.2 times the median glyph height wait for a second pass.
	// At small sizes with tight leading, the marks below one row of Thai or
	// Myanmar touch those above the next, and the blob they make spans both
	// rows. Grouped with the rest, it can seed a line whose core covers both,
	// which then takes in the glyphs of both rows.
	var tall []blob
	if len(big) > 0 {
		hs := make([]int, len(big))
		for i, b := range big {
			hs[i] = b.h()
		}
		sort.Ints(hs)
		mh := hs[len(hs)/2]
		kept := big[:0]
		for _, b := range big {
			if b.h()*5 > mh*11 {
				tall = append(tall, b)
			} else {
				kept = append(kept, b)
			}
		}
		big = kept
	}
	// One pass left to right over every blob. Big blobs seed or join lines.
	// Small marks (dots, commas, hyphens, quotes) only join, which extends the
	// line so the next glyph's gap is measured from them, as in "v7.13".
	all := append(append([]blob{}, big...), small...)
	isBig := make([]bool, len(all))
	for i := range big {
		isBig[i] = true
	}
	order := make([]int, len(all))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool { return all[order[i]].x0 < all[order[j]].x0 })

	var lines []line
	var leftover []blob
	for _, k := range order {
		b := all[k]
		best, bestOv := -1, 0
		for i, ln := range lines {
			c0, c1 := ln.core()
			ch := c1 - c0 + 1
			gap := b.x0 - ln.x1
			if gap > int(p.GapEm*float64(ch)+0.5) || b.x1 < ln.x0 {
				continue
			}
			if isBig[k] {
				ov := overlap(b.y0, b.y1, c0, c1)
				if ov*2 < min(b.h(), ch) {
					continue
				}
				if ov > bestOv {
					best, bestOv = i, ov
				}
				continue
			}
			up, down := ch*2/5, ch*7/10 // underscores and commas sit below the baseline
			cy := (b.y0 + b.y1) / 2
			if cy >= c0-up && cy <= c1+down {
				ov := ch - absInt(cy-(c0+c1)/2)
				if best < 0 || ov > bestOv {
					best, bestOv = i, ov
				}
			}
		}
		if best < 0 {
			if isBig[k] {
				lines = append(lines, line{b.x0, b.y0, b.x1, b.y1, b.y0, b.y1, 1, []blob{b}})
			} else {
				leftover = append(leftover, b)
			}
			continue
		}
		ln := &lines[best]
		ln.x0, ln.x1 = min(ln.x0, b.x0), max(ln.x1, b.x1)
		ln.y0, ln.y1 = min(ln.y0, b.y0), max(ln.y1, b.y1)
		if isBig[k] {
			ln.sy0, ln.sy1, ln.n = ln.sy0+b.y0, ln.sy1+b.y1, ln.n+1
			ln.members = append(ln.members, b)
		}
	}

	// A tall blob joins the line whose core it overlaps most, as the first
	// pass would have. A blob overlapping two lines' cores on different rows
	// is marks fused across them, so it widens its line without making it
	// taller. Lines that are pieces of the blob itself, as the dots and
	// detached tail of a large Arabic word, do not count as rows. Lines on
	// one row that it spans, as the halves of a heading in large type split
	// at a wide gap, merge with it. A blob overlapping none, such as a
	// heading's glyph, seeds a line.
	sort.Slice(tall, func(i, j int) bool { return tall[i].x0 < tall[j].x0 })
	for _, b := range tall {
		best, bestOv, hits := -1, 0, []int(nil)
		row, rowOv, rows := -1, 0, []int(nil)
		for i, ln := range lines {
			c0, c1 := ln.core()
			ch := c1 - c0 + 1
			g := int(p.GapEm*float64(ch) + 0.5)
			if b.x0-ln.x1 > g || ln.x0-b.x1 > g {
				continue
			}
			ov := overlap(b.y0, b.y1, c0, c1)
			if ov*2 < min(b.h(), ch) {
				continue
			}
			hits = append(hits, i)
			if ov > bestOv {
				best, bestOv = i, ov
			}
			if !lines[i].pieceOf(b) {
				rows = append(rows, i)
				if ov > rowOv {
					row, rowOv = i, ov
				}
			}
		}
		if len(hits) > 1 && (len(rows) < 2 || oneRow(lines, rows, row)) {
			lines = mergeLines(lines, hits)
			best, hits = hits[0], hits[:1]
		}
		switch {
		case best < 0:
			lines = append(lines, line{b.x0, b.y0, b.x1, b.y1, b.y0, b.y1, 1, []blob{b}})
		case len(hits) > 1:
			ln := &lines[row]
			ln.x0, ln.x1 = min(ln.x0, b.x0), max(ln.x1, b.x1)
		default:
			ln := &lines[best]
			ln.x0, ln.x1 = min(ln.x0, b.x0), max(ln.x1, b.x1)
			ln.y0, ln.y1 = min(ln.y0, b.y0), max(ln.y1, b.y1)
			ln.sy0, ln.sy1, ln.n = ln.sy0+b.y0, ln.sy1+b.y1, ln.n+1
			ln.members = append(ln.members, b)
		}
	}

	lines = absorbMarks(lines, p)
	lines = mergeStacked(lines)

	// A small mark the pass met before any line could take it, as the tilde
	// of "~/path" or the quote of "'word", joins a line in whose band it sits
	// and that starts within a gap to its right or ends within one to its left.
	for _, b := range leftover {
		cy := (b.y0 + b.y1) / 2
		for i := range lines {
			ln := &lines[i]
			c0, c1 := ln.core()
			ch := c1 - c0 + 1
			g, up, down := int(p.GapEm*float64(ch)+0.5), ch*2/5, ch*7/10
			if cy < c0-up || cy > c1+down {
				continue
			}
			if (ln.x0-b.x1 >= 0 && ln.x0-b.x1 <= g) || (b.x0-ln.x1 >= 0 && b.x0-ln.x1 <= g) {
				ln.x0, ln.x1 = min(ln.x0, b.x0), max(ln.x1, b.x1)
				ln.y0, ln.y1 = min(ln.y0, b.y0), max(ln.y1, b.y1)
				break
			}
		}
	}

	for i := range lines {
		lines[i] = dropIcon(lines[i], l, w)
	}

	// x-height per line. A line with blobs of two heights on its baseline
	// (lowercase and ascenders or capitals) knows its x-height: the lower
	// quartile. A line of one height (no ascenders, or all capitals) is
	// ambiguous, and takes whichever known x-height or cap height on the
	// page its height is nearest, relatively.
	type known struct{ xh, cap float64 }
	bases := make([]int, len(lines))
	xhs := make([]float64, len(lines))
	ambiguous := make([]float64, len(lines))
	// lower marks a line of display type, glyph blobs at least 16 px tall,
	// whose top sits 1.25 to 1.6 times their height above its baseline, as
	// far as capitals reach over lowercase. Large bold type runs its lowercase
	// into blobs of their own and a second pass joins its capitals, so its
	// blobs are lowercase and must not take the page's capital height.
	lower := make([]bool, len(lines))
	var page []known
	for i, ln := range lines {
		base, hs := ln.metrics()
		bases[i] = base
		// The parts of large CJK glyphs end at many heights, and their median
		// bottom can sit mid-glyph, which crops the line to its ink. A baseline
		// that far above the ink's bottom is none, and the line reads as one
		// height standing on its ink.
		if float64(ln.y1-base) > noBaseline*float64(ln.h()) {
			bases[i] = ln.y1
			ambiguous[i] = float64(ln.h())
			continue
		}
		if len(hs) == 0 {
			ambiguous[i] = float64(ln.h())
			continue
		}
		lo, hi := float64(hs[len(hs)/4]), float64(hs[len(hs)-1])
		if hi >= 1.25*lo {
			xhs[i] = lo
			// Fonts set capitals 1.25 to 1.8 times their x-height. A pair
			// further apart is an icon beside small text, and as the page's
			// evidence it would read a large figure as capitals of a far
			// smaller x-height and crop it to the top of its digits.
			if hi <= 1.8*lo {
				page = append(page, known{lo, hi})
			}
		} else {
			ambiguous[i] = float64(hs[len(hs)/2])
			reach := float64(base-ln.y0+1) / hi
			lower[i] = hi >= 16 && reach >= 1.25 && reach <= 1.6
		}
	}
	for i, v := range ambiguous {
		if v == 0 {
			continue
		}
		xhs[i] = v // no evidence: read as lowercase
		bestErr := 0.15
		for _, k := range page {
			if e := math.Abs(v-k.xh) / k.xh; e < bestErr {
				xhs[i], bestErr = v, e
			}
			if e := math.Abs(v-k.cap) / k.cap; e < bestErr && !lower[i] {
				xhs[i], bestErr = v*k.xh/k.cap, e
			}
		}
	}

	// A line of display type with no blob on its baseline, or with the height of
	// a piece of a glyph as its x-height, is measured from its rows of ink.
	// In other lines of display type the two may disagree. boldBases and boldXHs
	// hold what the rows give there.
	boldBases := make([]int, len(lines))
	boldXHs := make([]float64, len(lines))
	for i, ln := range lines {
		_, hs := ln.metrics()
		if ln.h() < displayMinH || ln.w() < 2*ln.h() || len(hs) > 0 && ambiguous[i] > 0 {
			continue
		}
		base, xh, ok := ln.rowMetrics(l, w)
		if !ok {
			continue
		}
		if len(hs) == 0 || ln.inPieces(xhs[i]) {
			bases[i], xhs[i], ambiguous[i] = base, xh, 0
		} else if xh >= boldXH*xhs[i] && float64(hs[len(hs)-1]) >= boldCap*xh && absInt(base-bases[i]) <= int(xh/6) {
			boldBases[i], boldXHs[i] = base, xh
		}
	}

	out := make([]Box, 0, len(lines))
	fused := make([]bool, len(lines))
	for i, ln := range lines {
		for _, m := range ln.members {
			fused[i] = fused[i] || m.h() >= fusedHeight && m.w() >= fusedWidth*m.h()
		}
		xh := xhs[i]
		side := int(sideXH*xh + 0.5)
		crop := func(base int, xh float64, side int) image.Rectangle {
			top, bot := cropRows(ln.y0, ln.y1, base, xh)
			return image.Rect(max(0, ln.x0-side), top, min(w, ln.x1+1+side), bot)
		}
		b := Box{
			Crop: crop(bases[i], xh, side),
			Ink:  image.Rect(ln.x0, ln.y0, ln.x1+1, ln.y1+1),
		}
		// A line of one height that took its height as its x-height may be
		// Han, which wants the crop of capitals.
		if v := ambiguous[i]; v > 0 && xh == v {
			b.Han = crop(bases[i], hanXH*v, side)
		}
		if bx := boldXHs[i]; bx > 0 {
			b.Bold = crop(boldBases[i], bx, int(sideXH*bx+0.5))
		}
		b.Notes = notes(ln.members, bases[i])
		b.Parts = ln.parts(small, image.Rect(0, 0, w, h))
		out = append(out, b)
	}
	stacked(lines, fused)
	return out, fused
}

// noteRise is how far a footnote mark ends above the text beside it, and
// noteMinH the least height of its brackets.
const (
	noteRise = 2
	noteMinH = 9
)

// notes returns the footnote marks among members, the glyphs of a line whose
// baseline is at base. Marks are a run of glyphs that starts and ends at the
// height of a bracket, all of it noteRise above the text beside it. Brackets
// of the text's own size end below it.
func notes(members []blob, base int) []Note {
	ms := slices.Clone(members)
	sort.Slice(ms, func(i, j int) bool { return ms[i].x0 < ms[j].x0 })
	var out []Note
	for i := 0; i < len(ms); i++ {
		l := ms[i]
		low, top := base, ms[i].y0+1 // the lowest and highest ink beside the run
		if i > 0 {
			low, top = max(low, ms[i-1].y1), ms[i-1].y0
		}
		if l.h() < noteMinH || l.y1+noteRise > low && i > 0 {
			continue
		}
		j := i + 1
		for j < len(ms) && ms[j].x0-ms[j-1].x1 <= l.h()/2 && ms[j].y0 >= l.y0-1 && ms[j].y1 <= l.y1+1 && ms[j].h()*2 >= l.h() {
			j++
		}
		if j < len(ms) {
			low, top = max(low, ms[j].y1), min(top, ms[j].y0)
		}
		r := ms[j-1]
		if l.y1+noteRise <= low && absInt(r.y0-l.y0) <= 1 && absInt(r.y1-l.y1) <= 1 && r.x1-l.x0+1 >= l.h()*3/4 {
			ns := marks(ms[i:j])
			// Words beside a descender pass for touching marks, so those must
			// also clear the baseline and rise above the text beside them.
			if !ns[0].Digits.Empty() || l.y1+noteRise <= base && l.y0 < top {
				out = append(out, ns...)
			}
		}
		i = j - 1
	}
	return out
}

// marks splits run, the glyphs of one or more footnote marks, into the marks,
// or returns it as one where a bracket touches a digit or another bracket.
func marks(run []blob) []Note {
	bracket := func(b blob) bool { return b.w()*5 <= b.h()*2 && absInt(b.y1-run[0].y1) <= 1 }
	bounds := func(bs []blob) image.Rectangle {
		r := image.Rectangle{}
		for _, b := range bs {
			r = r.Union(image.Rect(b.x0, b.y0, b.x1+1, b.y1+1))
		}
		return r
	}
	whole := []Note{{Ink: bounds(run)}}
	var out []Note
	for i := 0; i < len(run); {
		j := i + 1
		for j < len(run) && run[j].y1 < run[i].y1 {
			j++
		}
		if j == i+1 || j == len(run) || !bracket(run[i]) || !bracket(run[j]) {
			return whole
		}
		ink := bounds(run[i : j+1])
		out = append(out, Note{ink, image.Rect(run[i].x1+1, ink.Min.Y, run[j].x0, ink.Max.Y)})
		i = j + 1
	}
	return out
}

// dropIcon takes an icon off the start of a line, as the symbol beside each
// item of a sidebar. Its ink read with the label, and a label of dense Han
// characters, as 下載項目 beside a round download arrow, read as Cyrillic
// noise. An icon is the line's first members, touching one another, at least
// iconMinH tall and iconTaller times the height of the rest, about as wide as
// tall, no wider than the rest, set iconGap of its height before it and drawn
// in a colour of its own, iconInk from the rest's. A capital is no taller
// than the ascenders after it, a word's first letter sits closer and a word
// is the colour of the line, as an Urdu word as tall and wide as an icon at
// the left end of its line.
func dropIcon(ln line, l []uint8, w int) line {
	ms := slices.Clone(ln.members)
	sort.Slice(ms, func(i, j int) bool { return ms[i].x0 < ms[j].x0 })
	icon := ms[0]
	k := 1
	for ; k < len(ms) && ms[k].x0 <= icon.x1+1; k++ {
		icon = blob{icon.x0, min(icon.y0, ms[k].y0), max(icon.x1, ms[k].x1), max(icon.y1, ms[k].y1)}
	}
	if k == len(ms) {
		return ln
	}
	rest := ms[k]
	for _, m := range ms[k+1:] {
		rest = blob{rest.x0, min(rest.y0, m.y0), max(rest.x1, m.x1), max(rest.y1, m.y1)}
	}
	square := icon.w()*4 >= icon.h()*3 && icon.w()*20 <= icon.h()*27
	if icon.h() < iconMinH || rest.w() < icon.w() || float64(icon.h()) < iconTaller*float64(rest.h()) || !square || float64(rest.x0-icon.x1-1) < iconGap*float64(icon.h()) {
		return ln
	}
	if absInt(peak(l, w, icon)-peak(l, w, rest)) < iconInk {
		return ln
	}
	out := line{x0: rest.x0, y0: ln.y0, x1: ln.x1, y1: ln.y1, members: ms[k:]}
	if ln.y0 == icon.y0 {
		out.y0 = rest.y0
	}
	if ln.y1 == icon.y1 {
		out.y1 = rest.y1
	}
	for _, m := range out.members {
		out.sy0, out.sy1, out.n = out.sy0+m.y0, out.sy1+m.y1, out.n+1
	}
	return out
}

// peak returns the luma in b farthest from its median, the ink's own colour
// where the median is the background.
func peak(l []uint8, w int, b blob) int {
	var hist [256]int
	for y := b.y0; y <= b.y1; y++ {
		for _, v := range l[y*w+b.x0 : y*w+b.x1+1] {
			hist[v]++
		}
	}
	med, n := 0, 0
	for ; n*2 < b.w()*b.h(); med++ {
		n += hist[med]
	}
	far := med
	for v, c := range hist {
		if c > 0 && absInt(v-med) > absInt(far-med) {
			far = v
		}
	}
	return far
}

// iconMinH, iconTaller, iconGap and iconInk bound dropIcon. The download arrow
// beside 下載項目 is 17 px tall, 1.3 times the label's height, 0.5 of its own
// height before it and blue, 100 luma from black text and 150 from white.
// Sidebar icons sit 0.41 to 0.8 of their height before their label, and a
// Korean word space 0.31.
const (
	iconMinH   = 10
	iconTaller = 1.15
	iconGap    = 0.4
	iconInk    = 40
)

// stackedTallest is the shortest tallest member a line stacked on a fused
// line needs to be refound with it. Body text at 16 px stays under it.
const stackedTallest = 20

// tallest returns the height of the line's tallest member.
func (l line) tallest() int {
	t := 0
	for _, m := range l.members {
		t = max(t, m.h())
	}
	return t
}

// stacked marks as fused every line set directly above or below a fused line,
// within its tallest member's height and overlapping it in x, whose tallest
// member is at least stackedTallest and within half again of the fused
// line's. Those are the other rows of the same headline. They share its type,
// so their bold tops lose ink the same way even where no blob ran together.
// BBC Thai's second headline row measured a 13 px x-height for 16 px glyphs.
func stacked(lines []line, fused []bool) {
	for grew := true; grew; {
		grew = false
		for i, a := range lines {
			if !fused[i] {
				continue
			}
			ta := a.tallest()
			for j, b := range lines {
				if fused[j] || overlap(a.x0, a.x1, b.x0, b.x1) == 0 {
					continue
				}
				gap := max(b.y0-a.y1, a.y0-b.y1)
				tb := b.tallest()
				if gap >= 0 && gap <= ta && tb >= stackedTallest && tb*3 >= ta*2 && ta*3 >= tb*2 {
					fused[j], grew = true, true
				}
			}
		}
	}
}
