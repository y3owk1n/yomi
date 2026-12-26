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
}

const (
	// fillEdge is the least difference in luma between a fill and the page, and
	// fillSpread the most that either varies.
	fillEdge   = 12
	fillSpread = 4
	fillMinH   = 11
	fillMaxH   = 64
	// fillRound is the most rows and columns that a round corner takes.
	fillRound = 6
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

// findFills returns the fills of l, a frame's luma. They do not overlap.
func findFills(l []uint8, w, h int) []Fill {
	var mu sync.Mutex
	var found []Fill
	bands(h, func(y0, y1 int) {
		var fs []Fill
		for y := max(y0, 2); y < min(y1, h-fillMinH); y++ {
			fs = fillsFrom(fs, l, w, h, y)
		}
		mu.Lock()
		found = append(found, fs...)
		mu.Unlock()
	})
	slices.SortFunc(found, func(a, b Fill) int {
		return cmp.Or(a.Rect.Min.Y-b.Rect.Min.Y, a.Rect.Min.X-b.Rect.Min.X)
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

// fillsFrom appends to fs the fills whose first row is y.
func fillsFrom(fs []Fill, l []uint8, w, h, y int) []Fill {
	row := l[y*w : y*w+w]
	for x := 2; x < w-2; {
		s, level := x, int(row[x])
		for x < w-2 && near(row[x], level) {
			x++
		}
		if x == s {
			x++
		}
		page := int(row[s-2])
		if x-s < fillMinH || absInt(page-level) < fillEdge || !near(row[x+1], page) {
			continue
		}
		f := Fill{Rect: image.Rect(s, y, x, y), Level: level, Page: page}
		// The row above can be a blend of the fill and the page.
		up, up2 := l[(y-1)*w:y*w], l[(y-2)*w:(y-1)*w]
		round := !f.plain(up) && !f.plain(up2) && !f.wider(up)
		if round {
			if f.Rect.Min.Y = f.rounded(l, w); f.Rect.Min.Y == y {
				continue
			}
		}
		f.Rect.Max.Y = f.bottom(l, w, h)
		if round || f.blend(row[s-1]) || f.blend(row[x]) {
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

// rounded returns the first row of f, one of whose rows is known, when round
// corners narrow the rows above that one. It returns the known row when they do not.
func (f Fill) rounded(l []uint8, w int) int {
	y, s, x := f.Rect.Min.Y, f.Rect.Min.X, f.Rect.Max.X
	was := 0
	for up := y - 1; up >= max(2, y-fillRound); up-- {
		row := l[up*w : up*w+w]
		// The row above the first can be a blend of the fill and the page.
		if f.plain(row) || f.blend(row[(s+x)/2]) && f.plain(l[(up-1)*w:up*w]) {
			return up + 1
		}
		left, right := 0, 0
		for left <= fillRound && !near(row[s+left], f.Level) {
			left++
		}
		for right <= fillRound && !near(row[x-1-right], f.Level) {
			right++
		}
		if left < was || left > fillRound || absInt(left-right) > 1 {
			return y
		}
		was = left
	}
	return y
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
// it is.
func (f Fill) tight(l []uint8, w int) bool {
	left, right := false, false
	for y := f.Rect.Min.Y + fillRound; y < f.Rect.Max.Y-fillRound; y++ {
		row := l[y*w+f.Rect.Min.X : y*w+f.Rect.Max.X]
		for i := range min(fillRound, len(row)) {
			left = left || absInt(int(row[i])-f.Level) >= fillText
			right = right || absInt(int(row[len(row)-1-i])-f.Level) >= fillText
		}
	}
	return left && right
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
		if (left || right) && f.plain(row) || left && right && f.mostlyPage(row) || f.wider(row) {
			break
		}
	}
	// The last row can be a blend of the fill and the page.
	if last := l[(y-1)*w : y*w]; f.blend(last[s+1]) && f.blend(last[x-2]) {
		y--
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
	for y := r.Min.Y; y < r.Max.Y; y++ {
		was, n := false, 0
		for _, v := range l[y*w+r.Min.X : y*w+r.Max.X] {
			if near(v, f.Level) {
				level++
			}
			on := absInt(int(v)-f.Level) >= fillText
			if on {
				text++
				if absInt(int(v)-f.Page) >= 2*fillEdge && !f.blend(v) {
					apart++
				}
				if !was {
					n++
				}
			}
			was = on
		}
		if n > 0 {
			strokes, inked = strokes+n, inked+1
		}
		ends += is(r.Min.X, y, f.Level) + is(r.Max.X-1, y, f.Level)
		sides += is(r.Min.X-fillBeside, y, f.Page) + is(r.Max.X-1+fillBeside, y, f.Page)
		for k := fillBeside + 1; k <= fillClear; k++ {
			again += is(r.Min.X-k, y, f.Level) + is(r.Max.X-1+k, y, f.Level)
		}
	}
	if level*100 < fillLevel*dx*dy || text*100 < fillInked*dx*dy ||
		ends*100 < 2*fillEnds*dy || sides*100 < 2*fillSides*dy || again*100 > 2*fillAgain*dy*(fillClear-fillBeside) {
		return false
	}
	// Above and below it is the page, or the fill of another line.
	page, fill := 0, 0
	for x := r.Min.X; x < r.Max.X; x++ {
		page += is(x, r.Min.Y-2, f.Page) + is(x, r.Max.Y+1, f.Page)
		fill += is(x, r.Min.Y-2, f.Level) + is(x, r.Max.Y+1, f.Level)
	}
	if (page+fill)*100 < 2*fillAround*dx {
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
	return strokes*dy >= 2*inked*dx || dx >= 3*dy && strokes*2 >= 5*inked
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
		o := f.Rect.Inset(-1).Intersect(frame)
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
