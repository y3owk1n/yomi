package linefind

import (
	"image"
	"math"
	"slices"
	"sort"
)

// size is where a line's letters stand and how tall they are.
type size struct {
	base int     // the row its baseline is on
	xh   float64 // its x-height
	// flat is the height of a line whose glyphs are all of one height, and 0
	// for any other. It may be of lowercase, capitals or Han.
	flat float64
	// boldBase and boldXH are what the rows of ink give a line of display type
	// where they disagree with its blobs. boldXH is 0 for any other line.
	boldBase int
	boldXH   float64
}

// measure returns the sizes of lines, the text of one page.
//
// A line with blobs of two heights on its baseline (lowercase and ascenders or
// capitals) knows its x-height: the lower quartile. A line of one height (no
// ascenders, or all capitals) is ambiguous, and takes whichever known x-height
// or cap height on the page its height is nearest, relatively.
func measure(lines []line, l []uint8, w int) []size {
	type known struct{ xh, cap float64 }
	var page []known
	sizes := make([]size, len(lines))
	// lower marks a line of display type, glyph blobs at least 16 px tall,
	// whose top sits 1.25 to 1.6 times their height above its baseline, as
	// far as capitals reach over lowercase. Large bold type runs its lowercase
	// into blobs of their own and a second pass joins its capitals, so its
	// blobs are lowercase and must not take the page's capital height.
	lower := make([]bool, len(lines))
	glyphs := make([][]int, len(lines)) // the heights of those on the baseline
	for i, ln := range lines {
		base, hs := ln.metrics()
		glyphs[i] = hs
		s := &sizes[i]
		s.base = base
		// The parts of large CJK glyphs end at many heights, and their median
		// bottom can sit mid-glyph, which crops the line to its ink. A baseline
		// that far above the ink's bottom is none, and the line reads as one
		// height standing on its ink.
		if float64(ln.y1-base) > noBaseline*float64(ln.h()) {
			s.base, s.flat = ln.y1, float64(ln.h())
			continue
		}
		if len(hs) == 0 {
			s.flat = float64(ln.h())
			continue
		}
		lo, hi := float64(hs[len(hs)/4]), float64(hs[len(hs)-1])
		if hi >= 1.25*lo {
			s.xh = lo
			// Fonts set capitals 1.25 to 1.8 times their x-height. A pair
			// further apart is an icon beside small text, and as the page's
			// evidence it would read a large figure as capitals of a far
			// smaller x-height and crop it to the top of its digits.
			if hi <= 1.8*lo {
				page = append(page, known{lo, hi})
			}
		} else {
			s.flat = float64(hs[len(hs)/2])
			reach := float64(base-ln.y0+1) / hi
			lower[i] = hi >= 16 && reach >= 1.25 && reach <= 1.6
		}
	}
	for i := range sizes {
		s := &sizes[i]
		if s.flat == 0 {
			continue
		}
		s.xh = s.flat // no evidence: read as lowercase
		bestErr := 0.15
		for _, k := range page {
			if e := math.Abs(s.flat-k.xh) / k.xh; e < bestErr {
				s.xh, bestErr = s.flat, e
			}
			if e := math.Abs(s.flat-k.cap) / k.cap; e < bestErr && !lower[i] {
				s.xh, bestErr = s.flat*k.xh/k.cap, e
			}
		}
	}

	// A line of display type with no blob on its baseline, or with the height of
	// a piece of a glyph as its x-height, is measured from its rows of ink.
	// In other lines of display type the two may disagree.
	for i, ln := range lines {
		s, hs := &sizes[i], glyphs[i]
		if ln.h() < displayMinH || ln.w() < 2*ln.h() || len(hs) > 0 && s.flat > 0 {
			continue
		}
		base, xh, ok := ln.rowMetrics(l, w)
		if !ok {
			continue
		}
		if len(hs) == 0 || ln.inPieces(s.xh) {
			s.base, s.xh, s.flat = base, xh, 0
		} else if xh >= boldXH*s.xh && float64(hs[len(hs)-1]) >= boldCap*xh && absInt(base-s.base) <= int(xh/6) {
			s.boldBase, s.boldXH = base, xh
		}
	}
	return sizes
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
	b := l.blob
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

// glyphPiece is the most the x-height of a line may be, as a share of its height,
// for its blobs to be pieces of Han glyphs.
const glyphPiece = 0.5

// cropRows returns the top and bottom of the crop of a line with ink from y0 to
// y1.
func cropRows(y0, y1, base int, xh float64) (int, int) {
	return min(y0-1, base-int(aboveXH*xh+0.5)), max(y1+2, base+1+int(belowXH*xh+0.5))
}

// What makes a gap in a line a change of type size.
const (
	sizeMin  = 3    // fewest letters on each side
	sizeBig  = 12   // least height of the larger side's capitals, in pixels
	sizeGap  = 0.3  // least gap, in those heights
	sizeBase = 0.12 // most the two baselines may differ, in those heights
	sizeCap  = 1.3  // least ratio of the capitals
	sizeXH   = 1.4  // least ratio of the x-heights
	sizeMean = 1.2  // least ratio of the mean heights
)

// What makes a gap one where the type size may change.
const (
	cutMin  = 2    // fewest marks on each side
	cutMean = 1.05 // least ratio of the mean heights
)

// parts cuts a line where its type size changes and crops each side to its own
// size. A crop of the whole line fits the smaller type and cuts the tops off
// the larger. The gap may hold none of the small marks, which are not members.
// parts is nil for a line of one size. cuts has the line cut at each wide gap with
// taller letters on one side, where the size may change.
func (l line) parts(marks []blob, frame image.Rectangle) (parts []Box, cuts [][]Box) {
	if len(l.members) < 2*cutMin || l.h() < sizeBig {
		return nil, nil
	}
	type side struct {
		base, letters int
		xh, cap       float64
	}
	measure := func(ms []blob) side {
		base, hs := line{members: ms}.metrics()
		if len(hs) == 0 {
			return side{}
		}
		sd := side{base, len(hs), float64(hs[len(hs)/4]), float64(hs[len(hs)-1])}
		if sd.cap < 1.25*sd.xh { // one height, taken as lowercase
			sd.cap = 1.3 * sd.xh
		}
		return sd
	}
	box := func(x0, x1 int, ms []blob, s side) Box {
		all := boundsOf(ms)
		top, bot := cropRows(all.y0, all.y1, s.base, s.xh)
		return Box{
			Crop: image.Rect(max(frame.Min.X, x0), top, min(frame.Max.X, x1), bot),
			Ink:  image.Rect(x0, all.y0, x1, all.y1+1).Intersect(frame),
		}
	}
	ms := slices.Clone(l.members)
	sort.Slice(ms, func(i, j int) bool { return ms[i].x0 < ms[j].x0 })
	total := 0
	for _, m := range ms {
		total += m.h()
	}
	best := 0.0
	end, sum := ms[0].x1, 0
	for k := 1; k < len(ms); k++ {
		sum += ms[k-1].h()
		lo, hi := end, ms[k].x0
		end = max(end, ms[k].x1)
		if k < cutMin || len(ms)-k < cutMin || float64(hi-lo) < sizeGap*sizeBig {
			continue
		}
		// Text of one size has about the same mean height on both sides.
		nl, nr := float64(k), float64(len(ms)-k)
		left, right := float64(sum)/nl, float64(total-sum)/nr
		ratio := max(left, right) / min(left, right)
		if ratio < cutMean {
			continue
		}
		lo, hi = l.widestGap(marks, lo, hi)
		gap := float64(hi - lo) // blur at the edges hides up to a pixel of it
		a, b := measure(ms[:k]), measure(ms[k:])
		if a.letters == 0 || b.letters == 0 {
			continue
		}
		large, small := a, b
		if b.cap > a.cap {
			large, small = b, a
		}
		if large.cap < max(sizeBig, small.cap) || large.xh < small.xh || gap < sizeGap*large.cap {
			continue
		}
		at := (lo + hi + 1) / 2
		cuts = append(cuts, []Box{
			box(l.x0-int(sideXH*a.xh+0.5), at, ms[:k], a),
			box(at, l.x1+1+int(sideXH*b.xh+0.5), ms[k:], b),
		})
		if min(k, len(ms)-k, a.letters, b.letters) < sizeMin || ratio < sizeMean ||
			large.cap < sizeCap*small.cap || large.xh < sizeXH*small.xh ||
			float64(absInt(a.base-b.base)) > max(1, sizeBase*large.cap) {
			continue
		}
		// Keep the cut that best divides the heights in two.
		if v := nl * nr * (left - right) * (left - right); v > best {
			best, parts = v, cuts[len(cuts)-1]
		}
	}
	return parts, cuts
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
