package linefind

import (
	"slices"
	"sort"
)

type line struct {
	blob            // the bounds of everything joined, small marks included
	sy0, sy1, n int // sums of the big members' tops and bottoms, and their count
	members     []blob
	marks       []blob // lines of marks folded in, outside the bounds until measured
}

// newLine returns a line of bs.
func newLine(bs ...blob) line {
	l := line{blob: boundsOf(bs), n: len(bs), members: bs}
	for _, b := range bs {
		l.sy0, l.sy1 = l.sy0+b.y0, l.sy1+b.y1
	}
	return l
}

// widen grows the line's bounds to hold b, a mark.
func (l *line) widen(b blob) { l.blob = l.union(b) }

// join adds b, a glyph, to the line.
func (l *line) join(b blob) {
	l.widen(b)
	l.sy0, l.sy1, l.n = l.sy0+b.y0, l.sy1+b.y1, l.n+1
	l.members = append(l.members, b)
}

// merge adds what o holds to the line.
func (l *line) merge(o line) {
	l.widen(o.blob)
	l.sy0, l.sy1, l.n = l.sy0+o.sy0, l.sy1+o.sy1, l.n+o.n
	l.members = append(l.members, o.members...)
	l.marks = append(l.marks, o.marks...)
}

// gap returns the widest gap to a glyph of the line whose core is ch tall.
func (p Params) gap(ch int) int { return int(p.GapEm*float64(ch) + 0.5) }

// band returns the rows from c0 to c1, a line's core, widened to where the
// middle of one of its marks can sit. Underscores and commas sit below the
// baseline.
func band(c0, c1 int) (int, int) {
	ch := c1 - c0 + 1
	return c0 - ch*2/5, c1 + ch*7/10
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

// sift sorts blobs by what they can be in a line. big are glyphs, small are
// marks (dots, commas, hyphens, quotes), and the rest are no text.
//
// Blobs over 2.2 times the median glyph height are tall, and wait for a second
// pass. At small sizes with tight leading, the marks below one row of Thai or
// Myanmar touch those above the next, and the blob they make spans both rows.
// Grouped with the rest, it can seed a line whose core covers both, which then
// takes in the glyphs of both rows.
func sift(bs []blob, p Params) (big, tall, small []blob) {
	var hs []int
	for _, b := range bs {
		switch {
		case b.h() > p.MaxGlyphH:
			continue // a picture, a panel, or a frame around something
		case b.w() <= 3 && b.h() >= 18:
			continue // the side of a highlight, a field or a button
		case b.h() >= p.MinGlyphH:
			big = append(big, b)
			hs = append(hs, b.h())
		default:
			small = append(small, b)
		}
	}
	if len(big) == 0 {
		return big, tall, small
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
	return kept, tall, small
}

// group makes lines of the glyphs in big and the marks in small, in one pass
// from left to right. A glyph seeds or joins a line. A mark only joins, which
// extends the line so the next glyph's gap is measured from it, as in "v7.13".
// loose are the marks that joined no line.
func group(big, small []blob, p Params) (lines []line, loose []blob) {
	all := slices.Concat(big, small)
	order := make([]int, len(all))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool { return all[order[i]].x0 < all[order[j]].x0 })
	for _, k := range order {
		b, glyph := all[k], k < len(big)
		best, bestOv := -1, 0
		for i, ln := range lines {
			c0, c1 := ln.core()
			ch := c1 - c0 + 1
			if b.x0-ln.x1 > p.gap(ch) || b.x1 < ln.x0 {
				continue
			}
			if glyph {
				ov := overlap(b.y0, b.y1, c0, c1)
				if ov*2 >= min(b.h(), ch) && ov > bestOv {
					best, bestOv = i, ov
				}
				continue
			}
			cy := (b.y0 + b.y1) / 2
			if top, bottom := band(c0, c1); cy >= top && cy <= bottom {
				ov := ch - absInt(cy-(c0+c1)/2)
				if best < 0 || ov > bestOv {
					best, bestOv = i, ov
				}
			}
		}
		switch {
		case best >= 0 && glyph:
			lines[best].join(b)
		case best >= 0:
			lines[best].widen(b)
		case glyph:
			lines = append(lines, newLine(b))
		default:
			loose = append(loose, b)
		}
	}
	return lines, loose
}

// markN is the most glyphs a line of marks has. A longer one may be small text.
const markN = 4

// joinMarks folds each line of marks into the nearest row, by gap, above or below it.
// The vowel signs of large Myanmar, Thai or Hindi type are tall enough to seed lines.
// Left alone they read as text, and the row's crop cuts through them. They stay out of
// the row's bounds, which measure takes the size of its letters from.
func joinMarks(lines []line, gap func(row, m line) (int, bool)) []line {
	for i := 0; i < len(lines); i++ {
		m := lines[i]
		row, near := -1, 0
		for j, ln := range lines {
			if g, ok := gap(ln, m); ok && (row < 0 || g < near) {
				row, near = j, g
			}
		}
		if row < 0 {
			continue
		}
		lines[row].marks = append(lines[row].marks, m.blob)
		lines = slices.Delete(lines, i, i+1)
		i--
	}
	return lines
}

// markGap returns how far m is from l's core, and whether m may be marks of l.
// Marks are no taller than the core, within the line's width, have no more
// glyphs than it, and are within a quarter of the core's height of the core.
func (l line) markGap(m line) (int, bool) {
	c0, _ := l.core()
	return l.markGapFrom(m, c0)
}

// markGapFrom is markGap with the row top as another place for m to be close above.
func (l line) markGapFrom(m line, top int) (int, bool) {
	c0, c1 := l.core()
	ch := c1 - c0 + 1
	reach := max(2, ch/4)
	if m.n > markN || l.n < max(2, m.n) || m.h() > ch || m.x0 < l.x0-reach || m.x1 > l.x1+reach {
		return 0, false
	}
	if m.y0 >= c0 && m.y1 <= c1 {
		return 0, false
	}
	gap := min(absInt(c0-m.y1), absInt(top-m.y1))
	if m.y0 >= c0 {
		gap = absInt(m.y0 - c1)
	}
	return gap, gap <= reach
}

// signGap is markGap once the tall letters have joined their rows. A sign can then
// also sit right on the top of a row, as on an Arabic alef. It is at most a third of
// the row's height. In large type it may be a piece of a letter.
func (l line) signGap(m line) (int, bool) {
	if l.h() >= scrapMinH || m.h()*3 > l.h() {
		return 0, false
	}
	return l.markGapFrom(m, l.y0)
}

// joinTall joins each tall blob to the line whose core it overlaps most, as
// group would have. A blob overlapping two lines' cores on different rows
// is marks fused across them, so it widens its line without making it
// taller, and the pieces of each row on either side of it merge. Lines that
// are pieces of the blob itself, as the dots and detached tail of a large
// Arabic word, do not count as rows. Lines on one row that it spans, as the
// halves of a heading in large type split at a wide gap, merge with it. A blob
// overlapping none, such as a heading's glyph, seeds a line.
func joinTall(lines []line, tall []blob, p Params) []line {
	sort.Slice(tall, func(i, j int) bool { return tall[i].x0 < tall[j].x0 })
	for _, b := range tall {
		best, bestOv, hits := -1, 0, []int(nil)
		row, rowOv, rows := -1, 0, []int(nil)
		for i, ln := range lines {
			c0, c1 := ln.core()
			ch := c1 - c0 + 1
			if g := p.gap(ch); b.x0-ln.x1 > g || ln.x0-b.x1 > g {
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
			if !ln.pieceOf(b) {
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
		lines, row = joinRows(lines, hits, row)
		switch {
		case best < 0:
			lines = append(lines, newLine(b))
		case len(hits) > 1:
			ln := &lines[row]
			ln.x0, ln.x1 = min(ln.x0, b.x0), max(ln.x1, b.x1)
		default:
			lines[best].join(b)
		}
	}
	return lines
}

// joinLoose joins the marks group met before the line they belong to, as the
// tilde of "~/path" or the quote of "'word". Each joins a line in whose band it
// sits and that starts within a gap to its right or ends within one to its left.
func joinLoose(lines []line, loose []blob, p Params) {
	for _, b := range loose {
		cy := (b.y0 + b.y1) / 2
		for i := range lines {
			ln := &lines[i]
			c0, c1 := ln.core()
			g := p.gap(c1 - c0 + 1)
			if top, bottom := band(c0, c1); cy < top || cy > bottom {
				continue
			}
			if (ln.x0-b.x1 >= 0 && ln.x0-b.x1 <= g) || (b.x0-ln.x1 >= 0 && b.x0-ln.x1 <= g) {
				ln.widen(b)
				break
			}
		}
	}
}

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
			g := p.gap(ch)
			top, bottom := band(c0, c1)
			if b.h()*2 > ch || cy < top || cy > bottom || b.x0 < ln.x0-g || b.x1 > ln.x1+g {
				continue
			}
			ln.widen(b)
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
				lines[i].merge(b)
				lines = append(lines[:j], lines[j+1:]...)
				merged = true
				j--
			}
		}
	}
	return lines
}

// foldTails folds a line of one blob into the line it hangs in. The bowl of a last ن
// starts left of the other letters, so it can seed a line. It lies mostly under the
// word, shares a third of its own rows with it, and is at most two thirds as high.
func foldTails(lines []line) []line {
	for i := 0; i < len(lines); i++ {
		if len(lines[i].members) != 1 {
			continue
		}
		b := lines[i]
		b0, b1 := b.span()
		for j := range lines {
			a := &lines[j]
			a0, a1 := a.span()
			if j == i || a.w() <= b.w() || b0 < a0 || b.h()*3 > a.h()*2 ||
				overlap(a0, a1, b0, b1)*3 < b.h() || overlap(a.x0, a.x1, b.x0, b.x1)*2 <= b.w() {
				continue
			}
			a.merge(b)
			lines = append(lines[:i], lines[i+1:]...)
			i--
			break
		}
	}
	return lines
}

const (
	// pieceN is the most glyphs of a piece that joinPieces joins to its line.
	pieceN = 6
	// pieceGap is the most room between them, pieceRows the least share of the lower
	// one's rows in the other, and pieceMin its least height, in heights of the taller.
	pieceGap  = 0.5
	pieceRows = 0.66
	pieceMin  = 0.4
)

// joinPieces joins a line of a few glyphs to the line beside it on plain ground. A line
// can start with a glyph that hangs low, as the ر at the left end of an Arabic word,
// and the next glyph then shares too few rows with it and seeds another.
func joinPieces(lines []line, l []uint8, w, h, ring int) []line {
	for merged := true; merged; {
		merged = false
		for i := 0; i < len(lines); i++ {
			for j := i + 1; j < len(lines); j++ {
				a, b := lines[i], lines[j]
				if !a.pieceBeside(b) || !quiet(l, w, h, a.union(b.blob).rect(), nil, ring) {
					continue
				}
				lines = mergeLines(lines, []int{i, j})
				merged = true
				j--
			}
		}
	}
	return lines
}

// pieceBeside reports whether l and o stand side by side on one row and one may be a
// piece of the other. wholes joins large type, and pieces of wholeMinH that overlap.
func (l line) pieceBeside(o line) bool {
	lo, hi := min(l.h(), o.h()), max(l.h(), o.h())
	gap := max(l.x0-o.x1, o.x0-l.x1)
	if hi >= scrapMinH || hi >= wholeMinH && gap < 0 || min(l.n, o.n) > pieceN {
		return false
	}
	return float64(lo) >= pieceMin*float64(hi) && float64(gap) <= pieceGap*float64(hi) &&
		float64(overlap(l.y0, l.y1, o.y0, o.y1)) >= pieceRows*float64(lo) &&
		overlap(l.x0, l.x1, o.x0, o.x1)*2 <= min(l.w(), o.w())
}

const (
	// stopGap is the most room beside a stop or comma inside a line, in core heights.
	stopGap = 2.5
	// stopMaxH is the tallest core of a line that joinAtStops joins. Chinese marks have
	// room around them too, and joining taller Chinese lines lost about as much as it won.
	stopMaxH = 9
)

// joinCommas puts each comma that is a line of its own at the end of the line before it.
// A comma as tall as a glyph seeds a line, as it hangs too low to join one. It returns
// small with those commas added.
func joinCommas(lines []line, small []blob) ([]line, []blob) {
	for i := 0; i < len(lines); i++ {
		m := lines[i].blob
		if lines[i].n != 1 {
			continue
		}
		row := slices.IndexFunc(lines, func(l line) bool { return l.n >= 2 && m.x0 > l.x1 && l.stop(m) })
		if row < 0 {
			continue
		}
		lines[row].widen(m)
		small = append(small, m)
		lines = slices.Delete(lines, i, i+1)
		i--
	}
	return lines, small
}

// joinAtStops joins the pieces of a line cut beside a stop or comma. In a fixed-width
// font the mark fills little of its cell, and with a space beside it the gap is wider
// than GapEm allows.
func joinAtStops(lines []line, small []blob, l []uint8, w, h, ring int) []line {
	for i := 0; i < len(lines); i++ {
		for j := 0; j < len(lines); j++ {
			if i == j || !lines[i].goesOn(lines[j], small) || !quiet(l, w, h, lines[i].union(lines[j].blob).rect(), nil, ring) {
				continue
			}
			lines[i].merge(lines[j])
			lines = slices.Delete(lines, j, j+1)
			if j < i {
				i--
			}
			j = -1
		}
	}
	return lines
}

// goesOn reports whether o goes on where l ends, with a stop or comma between them.
func (l line) goesOn(o line, small []blob) bool {
	gap := o.x0 - l.x1
	if l.n < 2 || o.n < 2 || gap <= 0 || float64(gap) > stopGap*stopMaxH {
		return false
	}
	c0, c1 := l.core()
	o0, o1 := o.core()
	ch := c1 - c0 + 1
	if ch > stopMaxH || float64(gap) > stopGap*float64(ch) {
		return false
	}
	if d := max(1, ch/3); absInt(c0-o0) > d || absInt(c1-o1) > d {
		return false
	}
	ends := func(m blob) bool { return m.x1 == l.x1 && l.stop(m) || m.x0 == o.x0 && o.stop(m) }
	return slices.ContainsFunc(small, ends) || slices.ContainsFunc(l.members, ends) || slices.ContainsFunc(o.members, ends)
}

// stop reports whether m is a stop or comma just before or after the letters of l. A
// comma can be tall enough to count as one of them.
func (l line) stop(m blob) bool {
	c0, c1 := l.core()
	ch := c1 - c0 + 1
	if m.w()*2 > ch || m.y0 <= c0+ch/3 || m.y1 < c1-ch/4 || m.y1 > c1+ch/2 {
		return false
	}
	x0, x1 := l.x1, l.x0
	for _, b := range l.members {
		if b != m {
			x0, x1 = min(x0, b.x0), max(x1, b.x1)
		}
	}
	gap := max(m.x0-x1, x0-m.x1)
	return gap > 0 && gap <= ch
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

// level reports whether the tops of l and o, and their bottoms, are within a
// third of l's core of each other.
func (l line) level(o line) bool {
	c0, c1 := l.core()
	d := max(1, (c1-c0+1)/3)
	return absInt(l.y0-o.y0) <= d && absInt(l.y1-o.y1) <= d
}

// joinRows merges the lines in hits, which are in ascending order, that share a
// row. It returns the lines, and where the one at keep is now. A line of one
// glyph stays, since it may be a mark. So does one that is not level with the
// other. In tight type its glyphs reach into the next row, and the crop of both
// would take that row in.
func joinRows(lines []line, hits []int, keep int) ([]line, int) {
	for a := 0; a < len(hits); a++ {
		i := hits[a]
		for b := len(hits) - 1; b > a; b-- {
			j := hits[b]
			if lines[i].n < 2 || lines[j].n < 2 || !oneRow(lines, []int{j}, i) || !lines[i].level(lines[j]) {
				continue
			}
			lines = mergeLines(lines, []int{i, j})
			hits = slices.Delete(hits, b, b+1)
			for k := b; k < len(hits); k++ {
				hits[k]--
			}
			switch {
			case keep == j:
				keep = i
			case keep > j:
				keep--
			}
		}
	}
	return lines, keep
}

// mergeLines folds the lines in hits, which are in ascending order, into the
// first of them and drops the rest.
func mergeLines(lines []line, hits []int) []line {
	for _, i := range hits[1:] {
		lines[hits[0]].merge(lines[i])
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

// tallest returns the height of the line's tallest member.
func (l line) tallest() int {
	t := 0
	for _, m := range l.members {
		t = max(t, m.h())
	}
	return t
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
		icon = icon.union(ms[k])
	}
	if k == len(ms) {
		return ln
	}
	rest := boundsOf(ms[k:])
	square := icon.w()*4 >= icon.h()*3 && icon.w()*20 <= icon.h()*27
	if icon.h() < iconMinH || rest.w() < icon.w() || float64(icon.h()) < iconTaller*float64(rest.h()) || !square || float64(rest.x0-icon.x1-1) < iconGap*float64(icon.h()) {
		return ln
	}
	if absInt(peak(l, w, icon)-peak(l, w, rest)) < iconInk {
		return ln
	}
	out := newLine(ms[k:]...)
	// The line's marks may reach past the glyphs left.
	out.x1 = ln.x1
	if ln.y0 != icon.y0 {
		out.y0 = ln.y0
	}
	if ln.y1 != icon.y1 {
		out.y1 = ln.y1
	}
	for _, m := range ln.marks {
		if m.x0 > icon.x1 {
			out.marks = append(out.marks, m)
		}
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
