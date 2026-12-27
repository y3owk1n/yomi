// Package linefind finds text lines in a screen frame: flat colour plus glyph
// ink. It works at one pixel per logical pixel, marks ink against flat
// background runs, drops long straight runs (rules, borders, outlines), joins
// ink into blobs, groups glyph-sized blobs into lines, and crops each line
// from its baseline and x-height the way the recognizer was trained.
package linefind

import (
	"image"
	"slices"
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

// Box is a line found in a frame, in logical pixels. Crop is the region the
// recognizer reads, padded around the text the way it trained. Ink bounds the
// line's marks. Han is the crop for a line of one height that Crop pads as
// lowercase, were its glyphs Han, and empty for any other line. Bold is the crop
// of a line of display type whose x-height may be that of pieces of its letters,
// were they Latin, and empty for any other line. Glyph is the crop of a line of
// large type whose blobs are pieces of its glyphs, were they Han, kana or Hangul,
// and empty for any other line. Notes are the footnote marks in the line. Parts
// are the line in two, cut where its type size changes, as at a headword beside
// its smaller pronunciation, and nil for any other line. Cuts are the line in two
// at each gap where the size may change.
type Box struct {
	Crop, Ink, Han, Bold, Glyph image.Rectangle
	Notes                       []Note
	Parts                       []Box
	Cuts                        [][]Box
}

// Find returns the lines in img, the coloured lines that differ from their
// background in tint and not in luma, as a blue link on a grey picture does, and
// the lines of large type that lines has in pieces. It finds them with the fills
// behind text, as of selected text, and gradients taken out. It returns the fills
// too, since the reader takes them out of its crops.
func Find(img *image.RGBA, scale float64, p Params) (lines, tinted []Box, whole []Whole, fills []Fill) {
	l, w, h := luma1x(img, scale)
	blur := 1
	if enlarged(img, scale) {
		blur = 2
	}
	fills = findFills(l, w, h, blur)
	flatten(l, w, h, fills)
	if s := findSlopes(l, w, h); s != nil {
		s.level(l, w)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		t := tint1x(img, scale, w, h)
		tinted = findTinted(t, w, h, p)
		planes.put(t)
	})
	lines = findLuma(l, w, h, p)
	whole = wholes(l, w, h, p, lines)
	wg.Wait()
	planes.put(l)
	return lines, slices.DeleteFunc(tinted, func(b Box) bool { return found(b.Ink, lines) }), whole, fills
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
	// the first, finds its lines. addFaint keeps those on a plain background, which
	// leaves out the texture and photographs a low edge marks.
	lp := p
	lp.Edge = p.LowEdge
	var faint []Box
	var wg sync.WaitGroup
	wg.Go(func() { faint, _ = find(l, w, h, lp, false, false) })
	out, fused := find(l, w, h, p, false, true)
	out = refind(l, w, h, p, out, fused)
	wg.Wait()
	return addFaint(l, w, h, p, out, faint)
}

// addFaint adds the faint lines on a plain background to lines, the first pass's.
// Of text a little over Edge from its background, the first pass finds only the
// middle of each stroke, and the faint line takes the place of those pieces.
func addFaint(l []uint8, w, h int, p Params, lines, faint []Box) []Box {
	var inks []image.Rectangle
	for _, bs := range [][]Box{lines, faint} {
		for _, b := range bs {
			inks = append(inks, b.Ink)
		}
	}
	replaced := make([]bool, len(lines))
	faint = slices.DeleteFunc(faint, func(b Box) bool {
		pieces, ok := piecesOf(b.Ink, lines)
		if !ok || len(pieces) > 0 && contrast(l, w, h, b.Ink) > faintMost || !quiet(l, w, h, b.Ink, inks, p.QuietRing) {
			return true
		}
		for _, i := range pieces {
			replaced[i] = true
		}
		return false
	})
	kept := lines[:0]
	for i, b := range lines {
		if !replaced[i] {
			kept = append(kept, b)
		}
	}
	return append(kept, faint...)
}

// piecesOf returns the lines that overlap ink, the ink of a faint line. It reports
// false when one of them has the same bounds to a pixel, or has more than half of
// its own ink outside the faint line.
func piecesOf(ink image.Rectangle, lines []Box) ([]int, bool) {
	var pieces []int
	for i, b := range lines {
		both := b.Ink.Intersect(ink)
		if both.Empty() {
			continue
		}
		same := ink.In(b.Ink.Inset(-1)) && ink.Dx() <= b.Ink.Dx()+1 && ink.Dy() <= b.Ink.Dy()+1
		if same || 2*both.Dx()*both.Dy() < b.Ink.Dx()*b.Ink.Dy() {
			return nil, false
		}
		pieces = append(pieces, i)
	}
	return pieces, true
}

// faintMost is the most that the ink of faint text differs from its background.
// The first pass finds the whole strokes of clearer text, and LowEdge marks the
// blur around them too.
const faintMost = 100

// contrast returns the most a pixel in ink differs from the commonest luma of
// the ring around it.
func contrast(l []uint8, w, h int, ink image.Rectangle) int {
	var hist [256]int
	o := ink.Inset(-2).Intersect(image.Rect(0, 0, w, h))
	for y := o.Min.Y; y < o.Max.Y; y++ {
		for x := o.Min.X; x < o.Max.X; x++ {
			if !image.Pt(x, y).In(ink) {
				hist[l[y*w+x]]++
			}
		}
	}
	ground, most := commonest(&hist), 0
	for y := ink.Min.Y; y < ink.Max.Y; y++ {
		for _, v := range l[y*w+ink.Min.X : y*w+ink.Max.X] {
			most = max(most, absInt(int(v)-ground))
		}
	}
	return most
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
			for _, c := range f.Cuts { // Parts is one of them
				for i := range c {
					c[i].Crop, c[i].Ink = place(c[i].Crop), c[i].Ink.Add(r.Min)
				}
			}
			if !f.Bold.Empty() {
				f.Bold = place(f.Bold)
			}
			if !f.Glyph.Empty() {
				f.Glyph = place(f.Glyph)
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

// quietShare is the least share of the ring around a faint line that must
// sit within QuietRing of the ring's commonest luma.
const quietShare = 0.8

// quiet reports whether the ring of pixels around ink, half its height wide,
// is plain: at least quietShare of it within spread of its commonest luma.
// Pixels inside any line's ink in inks are left out, so the text beside a
// line, or the other pieces of a large heading, do not count against it,
// while a photograph's texture does.
func quiet(l []uint8, w, h int, ink image.Rectangle, inks []image.Rectangle, spread int) bool {
	return quietRing(l, w, h, ink, inks, spread, ink.Dy()/2)
}

// quietRing is quiet with a ring m pixels wide, or 2 when m is less.
func quietRing(l []uint8, w, h int, ink image.Rectangle, inks []image.Rectangle, spread, m int) bool {
	m = max(2, m)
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

// overlapped reports whether r, line i or a part of it, overlaps another line, as
// the upper and lower halves of a row of large type do.
func overlapped(r image.Rectangle, lines []line, i int) bool {
	for j, o := range lines {
		if j != i && o.rect().Overlaps(r) {
			return true
		}
	}
	return false
}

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

	big, tall, small := sift(bs, p)
	lines, loose := group(big, small, p)
	lines = joinMarks(lines, line.markGap)
	lines = joinTall(lines, tall, p)
	lines = absorbMarks(lines, p)
	lines = mergeStacked(lines)
	joinLoose(lines, loose, p)
	lines = foldTails(lines)
	lines = joinPieces(lines, l, w, h, p.QuietRing)
	lines = joinMarks(lines, line.signGap)
	lines, small = joinCommas(lines, small)
	lines = joinAtStops(lines, small, l, w, h, p.QuietRing)
	for i := range lines {
		lines[i] = dropIcon(lines[i], l, w)
	}
	lines = cutPictures(lines, small, l, w, h, p.QuietRing)
	sizes := measure(lines, l, w)

	out := make([]Box, 0, len(lines))
	fused := make([]bool, len(lines))
	for i, ln := range lines {
		for _, m := range ln.marks {
			ln.widen(m)
		}
		for _, m := range ln.members {
			fused[i] = fused[i] || m.h() >= fusedHeight && m.w() >= fusedWidth*m.h()
		}
		s := sizes[i]
		crop := func(base int, xh float64, side int) image.Rectangle {
			top, bot := cropRows(ln.y0, ln.y1, base, xh)
			return image.Rect(max(0, ln.x0-side), top, min(w, ln.x1+1+side), bot)
		}
		side := int(sideXH*s.xh + 0.5)
		b := Box{
			Crop: crop(s.base, s.xh, side),
			Ink:  image.Rect(ln.x0, ln.y0, ln.x1+1, ln.y1+1),
		}
		// A line of one height that took its height as its x-height may be
		// Han, which wants the crop of capitals.
		if s.flat > 0 && s.xh == s.flat {
			b.Han = crop(s.base, hanXH*s.flat, side)
		}
		if s.boldXH > 0 {
			b.Bold = crop(s.boldBase, s.boldXH, int(sideXH*s.boldXH+0.5))
		} else if ln.h() >= displayMinH && ln.w() >= ln.h() && s.xh <= glyphPiece*float64(ln.h()) && !overlapped(lines[i].rect(), lines, i) {
			b.Glyph = crop(ln.y1, hanXH*float64(ln.h()), side)
		}
		b.Notes = notes(ln.members, s.base)
		b.Parts, b.Cuts = ln.parts(small, image.Rect(0, 0, w, h))
		out = append(out, b)
	}
	stacked(lines, fused)
	return out, fused
}

// A member at least fusedHeight tall and fusedWidth times as wide makes find
// report its line as fused. BBC Thai's first headline row is one member of
// 283 by 24 px. About one line in seven hundred of the evaluation sets and
// development pages has one.
const (
	fusedWidth  = 10
	fusedHeight = 16
)

// stackedTallest is the shortest tallest member a line stacked on a fused
// line needs to be refound with it. Body text at 16 px stays under it.
const stackedTallest = 20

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
