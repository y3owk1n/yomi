package linefind

import (
	"image"
	"slices"
	"sort"
	"sync"
)

type blob struct {
	x0, y0, x1, y1 int // inclusive
}

func (b blob) h() int { return b.y1 - b.y0 + 1 }

func (b blob) w() int { return b.x1 - b.x0 + 1 }

func (b blob) rect() image.Rectangle { return image.Rect(b.x0, b.y0, b.x1+1, b.y1+1) }

// union returns the bounds of b and o together.
func (b blob) union(o blob) blob {
	return blob{min(b.x0, o.x0), min(b.y0, o.y0), max(b.x1, o.x1), max(b.y1, o.y1)}
}

// boundsOf returns the bounds of bs together.
func boundsOf(bs []blob) blob {
	all := bs[0]
	for _, b := range bs[1:] {
		all = all.union(b)
	}
	return all
}

// run is a row's run of marked pixels.
type run struct {
	x0, x1, y int32
	parent    int32 // the index of another run of its blob, or its own
	blob      int32 // on a root, its blob, from 1
}

var runPool = sync.Pool{New: func() any { return new([]run) }}

// blobs returns the 8-connected blobs of marked pixels, in the order their
// first pixels come row by row. It joins runs of marked pixels, each to those
// it touches in the row above.
func blobs(e []bool, w, h int) []blob {
	pooled := runPool.Get().(*[]run)
	runs := (*pooled)[:0]
	defer func() {
		*pooled = runs
		runPool.Put(pooled)
	}()
	root := func(i int32) int32 {
		for runs[i].parent != i {
			runs[i].parent = runs[runs[i].parent].parent
			i = runs[i].parent
		}
		return i
	}
	above := int32(0) // the first run of the row above that can touch the next run
	for y := range h {
		row, first := e[y*w:y*w+w], int32(len(runs))
		for x := 0; x < w; x++ {
			if !row[x] {
				continue
			}
			x0 := x
			for x < w && row[x] {
				x++
			}
			k := int32(len(runs))
			runs = append(runs, run{x0: int32(x0), x1: int32(x - 1), y: int32(y), parent: k})
			for above < first && int(runs[above].x1) < x0-1 {
				above++
			}
			for i := above; i < first && int(runs[i].x0) <= x; i++ {
				runs[root(i)].parent = root(k)
			}
		}
		above = first
	}
	n := 0
	for i, r := range runs {
		if int(r.parent) == i {
			n++
		}
	}
	out := make([]blob, 0, n)
	for i, r := range runs {
		x0, x1, y := int(r.x0), int(r.x1), int(r.y)
		k := &runs[root(int32(i))].blob
		if *k == 0 {
			out = append(out, blob{x0, y, x1, y})
			*k = int32(len(out))
		}
		b := &out[*k-1]
		b.x0, b.x1, b.y1 = min(b.x0, x0), max(b.x1, x1), y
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
