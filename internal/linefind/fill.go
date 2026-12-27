package linefind

import (
	"cmp"
	"image"
	"slices"
	"sync"
)

// Fill is a band of one luma on a page of another with text on it, as behind
// selected text. A selection of a few lines is a band for each.
type Fill struct {
	Rect        image.Rectangle
	Level, Page int
	Round       bool // whether its corners are round
	// Blur is how many pixels its edge is blended over, 1 or, in an enlarged frame, 2.
	Blur int
}

const (
	// fillEdge is the least difference in luma between a fill and the page, and
	// fillSpread the most that either varies.
	fillEdge   = 12
	fillSpread = 4
	fillMinH   = 11
	fillMaxH   = 64
	// fillRound is the most rows and columns that a round corner takes.
	fillRound = 10
	// fillBlend is how far from the fill the page is plain, beside a round corner.
	fillBlend = 4
	// fillBlendSoft is that in an enlarged frame, at most.
	fillBlendSoft = 8
	// fillPad is the most room beside the text of a round fill.
	fillPad = 9
	// fillText is the least difference in luma between a fill and text on it.
	fillText = 40
)

// What tells a fill with text on it from the space in or between large letters, in
// percent.
const (
	fillLevel  = 40 // least of its pixels at its own luma
	fillInked  = 8  // least of its pixels that are text
	fillEnds   = 40 // least of its rows' ends at its own luma
	fillSides  = 70 // least of its rows with the page fillBeside past their ends
	fillAgain  = 35 // most of the pixels from fillBeside to fillClear at its own luma
	fillAround = 90 // least of its columns with the page, or a fill, above and below
	fillApart  = 3  // least of its pixels that are surely text
)

const (
	// A letter's stroke is thinner than fillBeside, and up to fillClear past it is
	// mostly space again. Text beside a fill covers less.
	fillBeside = 4
	fillClear  = 20
)

// near reports whether v is the luma u of a fill or a page.
func near(v uint8, u int) bool { return absInt(int(v)-u) <= fillSpread }

// findFills returns the fills of l, a frame's luma, whose edges are blended over blur
// pixels. They do not overlap.
func findFills(l []uint8, w, h, blur int) []Fill {
	var mu sync.Mutex
	var found []Fill
	bands(h, func(y0, y1 int) {
		var fs []Fill
		for y := max(y0, 2); y < min(y1, h-fillMinH); y++ {
			fs = fillsFrom(fs, l, w, h, y, blur)
		}
		mu.Lock()
		found = append(found, fs...)
		mu.Unlock()
	})
	// The page between two marks on one line can look like a fill. The marks come first.
	// Of one fill found twice, the one further from the page comes first, since the
	// other took its luma from a blend. The bands end in any order, so no two may tie.
	slices.SortFunc(found, func(a, b Fill) int {
		return cmp.Or(a.open(l, w, h)-b.open(l, w, h), a.Rect.Min.Y-b.Rect.Min.Y, a.Rect.Min.X-b.Rect.Min.X,
			absInt(b.Level-b.Page)-absInt(a.Level-a.Page), a.Rect.Max.Y-b.Rect.Max.Y, a.Rect.Max.X-b.Rect.Max.X, a.Level-b.Level)
	})
	// The rows of a round corner each start a fill of their own.
	out := found[:0]
	for _, f := range found {
		if !slices.ContainsFunc(out, func(o Fill) bool { return o.Rect.Overlaps(f.Rect) }) {
			out = append(out, f)
		}
	}
	return out
}

// open returns 1 when f's own luma goes on above and below it, else 0.
func (f Fill) open(l []uint8, w, h int) int {
	x, up, down := (f.Rect.Min.X+f.Rect.Max.X)/2, f.Rect.Min.Y-2, f.Rect.Max.Y+1
	if up >= 0 && down < h && near(l[up*w+x], f.Level) && near(l[down*w+x], f.Level) {
		return 1
	}
	return 0
}

// fillsFrom appends to fs the fills whose first row is y.
func fillsFrom(fs []Fill, l []uint8, w, h, y, blur int) []Fill {
	row := l[y*w : y*w+w]
	for x := 2; x < w-2; {
		s, level := x, int(row[x])
		for x < w-2 && near(row[x], level) {
			x++
		}
		if x == s {
			x++
		}
		if x-s < fillMinH {
			continue
		}
		left, right := row[max(0, s-fillBlend)], row[min(w, x+fillBlend)-1]
		if blur > 1 {
			level = int(row[(s+x)/2]) // the first pixels are a blend
			left, right = settled(row, s-2, -1), settled(row, x+1, 1)
		}
		f := Fill{Rect: image.Rect(s, y, x, y), Level: level, Page: int(row[s-2]), Blur: blur}
		past := row[x+1]
		// A round corner blends more pixels than a side does.
		if far := (Fill{Level: level, Page: int(left)}); far.blend(row[s-2]) && far.blend(past) {
			f.Page, past = far.Page, right
		}
		if absInt(f.Page-level) < fillEdge || !near(past, f.Page) {
			continue
		}
		row, y, level := row, y, level
		if blur > 1 {
			// The first rows are a blend, and text can start right below them.
			for range blur {
				next := l[(y+1)*w : (y+2)*w]
				if near(next[(s+x)/2], level) {
					break
				}
				var hist [256]int
				for _, v := range next[s:x] {
					hist[v]++
				}
				v := commonest(&hist)
				if near(uint8(v), level) || (v > level) != (level > f.Page) {
					break
				}
				row, y, level = next, y+1, v
			}
			f.Rect.Min.Y, f.Level = y, level
		}
		// The row above can be a blend of the fill and the page.
		up, up2 := l[(y-1)*w:y*w], l[(y-2)*w:(y-1)*w]
		round := !f.plain(up) && !f.plain(up2) && !f.wider(up)
		if round {
			if f.Rect.Min.Y = f.rounded(l, w); f.Rect.Min.Y == y && !f.starts(l, w, y) {
				continue
			}
			f.Round = true
		}
		// Corners too small to be round can still narrow this row.
		was := f.Rect
		if round || f.blend(row[s-1]) || f.blend(row[x]) {
			f.grow(l, w, h, y)
		}
		f.Rect.Max.Y = f.bottom(l, w, h)
		// Part of a large glyph and a button can grow too.
		if !round && f.Rect.Dx() > was.Dx() && !f.tight(l, w) {
			f.Rect = was
			f.Rect.Max.Y = f.bottom(l, w, h)
		}
		if f.blend(row[s-1]) || f.blend(row[x]) {
			f.widen(l, w)
		}
		top := l[f.Rect.Min.Y*w:]
		f.Round = !near(top[f.Rect.Min.X], level) && !near(top[f.Rect.Max.X-1], level)
		if f.behindText(l, w, h) && (!round || f.tight(l, w)) {
			fs = append(fs, f)
		}
	}
	return fs
}

// settled returns the first luma of row, from x on in steps of step, that the next one
// is like, or the one fillBlendSoft steps on.
func settled(row []uint8, x, step int) uint8 {
	for range fillBlendSoft {
		if next := x + step; next < 0 || next >= len(row) || absInt(int(row[next])-int(row[x])) <= 1 {
			break
		}
		x += step
	}
	return row[x]
}

// starts reports whether row y is the first of f. The rows above it are the page, past
// up to f.Blur rows that are a blend of the two.
func (f Fill) starts(l []uint8, w, y int) bool {
	mid := (f.Rect.Min.X + f.Rect.Max.X) / 2
	for up := y - 1; up >= max(0, y-1-f.Blur); up-- {
		if f.plain(l[up*w : up*w+w]) {
			return true
		}
		if !f.blend(l[up*w+mid]) {
			return false
		}
	}
	return false
}

// rounded returns the first row of f, one of whose rows is known, when round
// corners narrow the rows above that one. It returns the known row when they do not.
func (f Fill) rounded(l []uint8, w int) int {
	y, was := f.Rect.Min.Y, 0
	for up := y - 1; up >= max(2, y-fillRound); up-- {
		if f.starts(l, w, up+1) {
			return up + 1
		}
		left, ok := f.corners(l[up*w : up*w+w])
		if left < was || !ok {
			return y
		}
		was = left
	}
	return y
}

// corners returns how far past f's left side its luma starts in row, and whether
// round corners can be why, since it ends as far before the right side.
func (f Fill) corners(row []uint8) (int, bool) {
	left, right := 0, 0
	for left <= fillRound && !near(row[f.Rect.Min.X+left], f.Level) {
		left++
	}
	for right <= fillRound && !near(row[f.Rect.Max.X-1-right], f.Level) {
		right++
	}
	return left, left <= fillRound && absInt(left-right) <= 1
}

// grow moves the sides of f, known from row y, out as the corners at its top do.
func (f *Fill) grow(l []uint8, w, h, y int) {
	was := f.Rect
	for y++; y < min(h, f.Rect.Min.Y+fillRound); y++ {
		row := l[y*w : y*w+w]
		s, x := f.Rect.Min.X, f.Rect.Max.X
		for s > 2 && f.Rect.Min.X-s < fillRound && near(row[s-1], f.Level) {
			s--
		}
		for x < w-2 && x-f.Rect.Max.X < fillRound && near(row[x], f.Level) {
			x++
		}
		if absInt((was.Min.X-s)-(x-was.Max.X)) > 1 {
			return
		}
		f.Rect.Min.X, f.Rect.Max.X = s, x
	}
}

// widen moves the sides of f out to those of its middle row, since round corners
// can narrow the row that it was found by.
func (f *Fill) widen(l []uint8, w int) {
	row := l[(f.Rect.Min.Y+f.Rect.Max.Y)/2*w:][:w]
	for range 2 {
		if s := f.Rect.Min.X; s > 0 && near(row[s-1], f.Level) {
			f.Rect.Min.X--
		}
		if x := f.Rect.Max.X; x < w && near(row[x], f.Level) {
			f.Rect.Max.X++
		}
	}
}

// tight reports whether text comes close to both sides of f, as that of a marked word
// does. A button or a selected row with round corners has room there, and reads as
// it is. An icon button is about as wide as it is tall.
func (f Fill) tight(l []uint8, w int) bool {
	if 2*f.Rect.Dx() < 3*f.Rect.Dy() {
		return false
	}
	first, last := f.text(l, w)
	return first < fillPad && last >= f.Rect.Dx()-fillPad
}

// text returns the first and last columns with text of f, a round fill.
func (f Fill) text(l []uint8, w int) (first, last int) {
	first, last = f.Rect.Dx(), -1
	for y := f.Rect.Min.Y; y < f.Rect.Max.Y; y++ {
		row := l[y*w : y*w+w]
		side, ok := f.corners(row)
		if f.Blur > 1 && min(y-f.Rect.Min.Y, f.Rect.Max.Y-1-y) >= f.Rect.Dy()/3 {
			side = 0 // past the corners, where the blur of text can reach the sides
		} else if !ok {
			continue // the blend of an uneven corner is no text
		}
		for i := side; i < f.Rect.Dx()-side; i++ {
			if absInt(int(row[f.Rect.Min.X+i])-f.Level) >= fillText {
				first, last = min(first, i), max(last, i)
			}
		}
	}
	return first, last
}

// side returns how many pixels a round corner of f leaves to the page at either end
// of row.
func (f Fill) side(row []uint8) int {
	if !f.Round {
		return 0
	}
	cut, ok := f.corners(row)
	if !ok {
		return 0
	}
	return cut
}

// plain reports whether row has no text between f's sides, only page, or page
// beside the fill of a line above or below f.
func (f Fill) plain(row []uint8) bool {
	page, other := 0, 0
	for _, v := range row[f.Rect.Min.X:f.Rect.Max.X] {
		if near(v, f.Page) {
			page++
		} else if !near(v, f.Level) {
			other++
		}
	}
	return page > 2 && other <= 2
}

// mostlyPage reports whether row is the page between f's sides, but for the tops of
// the letters of a line close below.
func (f Fill) mostlyPage(row []uint8) bool {
	n := 0
	for _, v := range row[f.Rect.Min.X:f.Rect.Max.X] {
		if near(v, f.Page) {
			n++
		}
	}
	return n*10 >= 7*f.Rect.Dx()
}

// wider reports whether the fill in row goes on past a side of f, as that of a
// longer line above or below f does.
func (f Fill) wider(row []uint8) bool {
	s, x := f.Rect.Min.X, f.Rect.Max.X
	return near(row[s-1], f.Level) && near(row[s-2], f.Level) || near(row[x], f.Level) && near(row[x+1], f.Level)
}

// bottom returns the row past the last of f, whose first row is known. There the
// page comes back or the sides move.
func (f Fill) bottom(l []uint8, w, h int) int {
	s, x, y := f.Rect.Min.X, f.Rect.Max.X, f.Rect.Min.Y+1
	for ; y < h && y-f.Rect.Min.Y <= fillMaxH; y++ {
		row := l[y*w : y*w+w]
		left, right := near(row[s+1], f.Page), near(row[x-2], f.Page)
		if f.side(row) > 0 {
			continue
		}
		// The feet of letters in the page's luma can touch both round sides for a row.
		ends := (left || right) && f.plain(row) && (!f.Round || f.plain(l[min(y+1, h-1)*w:][:w]))
		if ends || left && right && f.mostlyPage(row) || f.wider(row) {
			break
		}
	}
	// The last rows can be a blend of the fill and the page.
	for range f.Blur {
		if last := l[(y-1)*w : y*w]; f.blend(last[s+1]) && f.blend(last[x-2]) {
			y--
		}
	}
	return y
}

// blend reports whether v is between the fill and the page.
func (f Fill) blend(v uint8) bool {
	return !near(v, f.Level) && !near(v, f.Page) && int(v) > min(f.Level, f.Page) && int(v) < max(f.Level, f.Page)
}

// behindText tells a fill with text on it from the space inside or between the
// strokes of large letters.
func (f Fill) behindText(l []uint8, w, h int) bool {
	r, dx, dy := f.Rect, f.Rect.Dx(), f.Rect.Dy()
	if dy < fillMinH || dy > fillMaxH || dx < dy {
		return false
	}
	is := func(x, y, luma int) int {
		if x >= 0 && y >= 0 && x < w && y < h && near(l[y*w+x], luma) {
			return 1
		}
		return 0
	}
	// Most of a fill is its own luma, at the ends of its rows too. Beside it is the
	// page, for further than a letter's stroke is wide.
	level, text, apart, strokes, inked := 0, 0, 0, 0, 0
	ends, sides, again := 0, 0, 0
	wide := 2*dx >= 3*dy // an icon is not
	// The blur of an enlarged frame covers more of the fill, and runs strokes together.
	like, strip, stroke := fillSpread, fillSpread, fillText
	if f.Blur > 1 {
		contrast := absInt(f.Page - f.Level)
		like, strip, stroke = max(like, contrast/4), contrast/2, max(stroke, contrast/2)
	}
	stem := [2]int{} // the rows with f's luma again past the page on its left and right
	for y := r.Min.Y; y < r.Max.Y; y++ {
		was, n := false, 0
		row := l[y*w : y*w+w]
		side := f.side(row)
		for _, v := range row[r.Min.X+side : r.Max.X-side] {
			d := absInt(int(v) - f.Level)
			if d <= like {
				level++
			}
			if d >= fillText {
				text++
				if absInt(int(v)-f.Page) >= 2*fillEdge && !f.blend(v) {
					apart++
				}
			}
			on := d >= stroke
			if on && !was {
				n++
			}
			was = on
		}
		if n > 0 {
			strokes, inked = strokes+n, inked+1
		}
		for _, x := range [2]int{r.Min.X + side, r.Max.X - 1 - side} {
			if absInt(int(row[x])-f.Level) <= like {
				ends++
			}
		}
		for _, d := range [2][2]int{{r.Min.X, -1}, {r.Max.X - 1, 1}} {
			x := d[0] + fillBeside*d[1]
			n := is(x, y, f.Page)
			if n == 0 && wide && is(x, y, f.Level) == 0 {
				// The next glyph of a Han or kana line starts there, after a strip of page.
				for k := 1; k <= f.Blur+1; k++ {
					if x := d[0] + k*d[1]; x >= 0 && x < w && absInt(int(row[x])-f.Page) <= strip {
						n = 1
					}
				}
			}
			sides += n
		}
		for i, x := range [2]int{r.Min.X, r.Max.X - 1} {
			n := 0
			for k := fillBeside + 1; k <= fillClear; k++ {
				n += is(x+(2*i-1)*k, y, f.Level)
			}
			again += n
			stem[i] += min(n, 1)
		}
	}
	if level*100 < fillLevel*dx*dy || text*100 < fillInked*dx*dy ||
		ends*100 < 2*fillEnds*dy || sides*100 < 2*fillSides*dy || again*100 > 2*fillAgain*dy*(fillClear-fillBeside) {
		return false
	}
	// Above and below it is the page, or the fill of another line.
	up, down := r.Min.Y-1-f.Blur, r.Max.Y+f.Blur
	page, above, below := 0, 0, 0
	for x := r.Min.X; x < r.Max.X; x++ {
		// Nearer than up and down there can be a thin border.
		page += max(is(x, up, f.Page), is(x, r.Min.Y-2, f.Page)) + max(is(x, down, f.Page), is(x, r.Max.Y+1, f.Page))
		above, below = above+is(x, up, f.Level), below+is(x, down, f.Level)
	}
	if (page+above+below)*100 < 2*fillAround*dx {
		return false
	}
	// Between two lines of a fill the page goes on beside it. The stem of a large
	// letter has the letter's background past it.
	oneSide, bothSides := 2*max(stem[0], stem[1]) > dy, 2*min(stem[0], stem[1]) > dy
	if oneSide && 2*min(above, below) > dx || bothSides && 2*max(above, below) > dx {
		return false
	}
	// Text of neither the page's luma nor one between is surely text. Any other can
	// be the hole of a letter, unless it crosses the rows many times.
	if apart*100 >= fillApart*dx*dy {
		return true
	}
	if page*100 < 2*fillAround*dx && (dx < 2*dy || strokes < 3*inked) {
		return false
	}
	if f.Round {
		first, last := f.text(l, w)
		if last < first {
			return false
		}
		dx = last - first + 1 // the room beside the text has no strokes
	}
	if strokes*dy >= 2*inked*dx || dx >= 3*dy && strokes*2 >= 5*inked {
		return true
	}
	return wide && strokes >= 2*inked && f.alone(l, w, h) // a 口 has one gap to a row
}

// alone reports whether the page is around f, for as far as f is high, and f's luma is
// not. Around the hole of a letter is the letter's background. Half of the first and
// last rows is one run of f's luma, which that of an m is not.
func (f Fill) alone(l []uint8, w, h int) bool {
	dy := f.Rect.Dy()
	for _, y := range [2]int{f.Rect.Min.Y, f.Rect.Max.Y - 1} {
		run, most := 0, 0
		for _, v := range l[y*w+f.Rect.Min.X : y*w+f.Rect.Max.X] {
			run++
			if !near(v, f.Level) {
				run = 0
			}
			most = max(most, run)
		}
		if 2*most < f.Rect.Dx() {
			return false
		}
	}
	in, out := f.Rect.Inset(-3), f.Rect.Inset(-dy).Intersect(image.Rect(0, 0, w, h))
	page, level := 0, 0
	for y := out.Min.Y; y < out.Max.Y; y += 2 {
		for x := out.Min.X; x < out.Max.X; x++ {
			if image.Pt(x, y).In(in) {
				x = in.Max.X - 1
				continue
			}
			if v := l[y*w+x]; near(v, f.Page) {
				page++
			} else if near(v, f.Level) {
				level++
			}
		}
	}
	return page >= 5*level
}

// square gives f's luma to the pixels of l that its round corners leave to the page.
func (f Fill) square(l []uint8, w int) {
	r := f.Rect
	for _, c := range [4][4]int{
		{r.Min.X, r.Min.Y, 1, 1},
		{r.Max.X - 1, r.Min.Y, -1, 1},
		{r.Min.X, r.Max.Y - 1, 1, -1},
		{r.Max.X - 1, r.Max.Y - 1, -1, -1},
	} {
		for i := range fillRound {
			at, n := (c[1]+i*c[3])*w+c[0], 0
			for n < fillRound && !near(l[at+n*c[2]], f.Level) {
				l[at+n*c[2]] = uint8(f.Level)
				n++
			}
			if n == 0 {
				break
			}
		}
	}
}

// flatten takes the fills out of l. A pixel of one gets the luma as far from the
// page's as it was from the fill's, and the blend around one gets the page's.
func flatten(l []uint8, w, h int, fs []Fill) {
	frame := image.Rect(0, 0, w, h)
	for _, f := range fs {
		if f.Round {
			f.square(l, w)
		}
		for y := f.Rect.Min.Y; y < f.Rect.Max.Y; y++ {
			row := l[y*w+f.Rect.Min.X : y*w+f.Rect.Max.X]
			for i, v := range row {
				d := absInt(int(v) - f.Level)
				if f.Page >= 128 {
					d = -d
				}
				row[i] = uint8(min(255, max(0, f.Page+d)))
			}
		}
	}
	for _, f := range fs {
		o := f.Rect.Inset(-f.Blur).Intersect(frame)
		for y := o.Min.Y; y < o.Max.Y; y++ {
			for x := o.Min.X; x < o.Max.X; x++ {
				if pt := image.Pt(x, y); pt.In(f.Rect) {
					x = f.Rect.Max.X - 1
				} else if v := l[y*w+x]; (f.blend(v) || near(v, f.Level)) && !slices.ContainsFunc(fs, func(o Fill) bool { return pt.In(o.Rect) }) {
					l[y*w+x] = uint8(f.Page)
				}
			}
		}
	}
}
