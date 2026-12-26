package linefind

import (
	"image"
	"slices"
	"sync"
)

// Whole is a line of large type that Find also returned in pieces, or as one line
// with some of its ink missing.
type Whole struct {
	Box
	Pieces []int // the lines of Find that are its pieces
}

const (
	// wholeMinH and wholeMaxH bound the height of a line found whole.
	wholeMinH = 20
	wholeMaxH = 100
	// shrunkH is the least height of a line on the smaller frame, and
	// shrinkMost how many times smaller that frame may be.
	shrunkH    = 9
	shrinkMost = 4
	// wholeWidth and wholeHeight are how much of its pieces a line must cover.
	wholeWidth  = 0.8
	wholeHeight = 0.7
	// wholeReach is how far beside its pieces to look for a line, in their heights.
	wholeReach = 16
	// wholeCrop is the least height of its crop, in ink heights. The finder can miss
	// the tail of a g.
	wholeCrop = 1.5
	// scrapMinH is the least height of a line that has strokes of its letters beside it,
	// and of one line that is looked for again by itself.
	scrapMinH = 30
)

// wholes returns the lines of large type that lines has in pieces. The finder can
// take the wide strokes of large type for background, and then it returns a word
// as several lines that overlap. Rows of text do not overlap. On a smaller frame
// the strokes are as thin as those of small type, so wholes shrinks the row that such
// pieces are on and finds its line again. A letter can be in no piece at all, and one
// line can miss the tops of its letters, so wholes looks for each large line again too.
func wholes(l []uint8, w, h int, p Params, lines []Box) []Whole {
	var inks []image.Rectangle
	for _, b := range lines {
		inks = append(inks, b.Ink)
	}
	seen := make([]bool, len(lines))
	var out []Whole
	for i := range lines {
		if seen[i] {
			continue
		}
		seen[i] = true
		ink, pieces := inks[i], []int{i}
		for grew := true; grew; {
			grew = false
			for j, r := range inks {
				if !seen[j] && (r.Overlaps(ink) || scrapOf(r, ink) || scrapOf(ink, r)) {
					ink, pieces, grew, seen[j] = ink.Union(r), append(pieces, j), true, true
				}
			}
		}
		if (len(pieces) > 1 || ink.Dy() >= scrapMinH) && ink.Dy() >= wholeMinH && ink.Dy() <= wholeMaxH && ink.Dx() >= ink.Dy() {
			out = append(out, Whole{Box{Ink: ink}, pieces})
		}
	}
	var wg sync.WaitGroup
	for i := range out {
		wg.Go(func() {
			ink := out[i].Ink
			// Half a letter beside a heading can be past the edge of its banner.
			if !quiet(l, w, h, ink, inks, p.QuietRing) && !quietRing(l, w, h, ink, inks, p.QuietRing, ink.Dy()/4) {
				return
			}
			// A smaller frame can find letters that a larger one misses.
			for k := 2; k <= shrinkMost && ink.Dy()/k >= shrunkH; k++ {
				b, ok := findShrunk(l, w, h, p, ink, k)
				if best := out[i].Box; ok && (best.Crop.Empty() || b.Ink.Dx()*10 > best.Ink.Dx()*11) {
					out[i].Box = b
				}
			}
		})
	}
	wg.Wait()
	return withPieces(out, lines, inks, h)
}

// scrapOf reports whether r may be a stroke of a letter in the large line ink, whose
// row it is on. It is close to a side of the line and at most two thirds as high.
func scrapOf(r, ink image.Rectangle) bool {
	return ink.Dy() >= scrapMinH && ink.Dx() > 2*ink.Dy() && r.Dy()*3 <= ink.Dy()*2 &&
		r.Min.Y >= ink.Min.Y-2 && r.Max.Y <= ink.Max.Y+2 &&
		max(r.Min.X-ink.Max.X, ink.Min.X-r.Max.X)*2 <= ink.Dy()
}

// withPieces returns the lines of found that are large type, each once and the widest
// first, with the lines that lie mostly in it as its pieces. inks are the inks of
// lines, and h is the height of the frame.
func withPieces(found []Whole, lines []Box, inks []image.Rectangle, h int) []Whole {
	slices.SortStableFunc(found, func(a, b Whole) int { return b.Ink.Dx() - a.Ink.Dx() })
	var out []Whole
	for _, f := range found {
		if f.Crop.Empty() || f.Ink.Dy() < wholeMinH || slices.ContainsFunc(out, func(o Whole) bool { return o.Ink.Overlaps(f.Ink) }) {
			continue
		}
		f.Pieces = nil
		for j, r := range inks {
			if in := r.Intersect(f.Ink); in.Dx()*2 > r.Dx() && in.Dy()*2 > r.Dy() {
				f.Pieces = append(f.Pieces, j)
			}
		}
		if len(f.Pieces) == 0 || len(f.Pieces) == 1 && complete(lines[f.Pieces[0]], f.Ink) {
			continue
		}
		if m := (int(wholeCrop*float64(f.Ink.Dy())) - f.Crop.Dy() + 1) / 2; m > 0 {
			f.Crop.Min.Y, f.Crop.Max.Y = max(0, f.Crop.Min.Y-m), min(h, f.Crop.Max.Y+m)
		}
		out = append(out, f)
	}
	return out
}

// complete reports whether b has all of ink, the ink of the same line on a smaller
// frame, and its blobs are not pieces of its glyphs.
func complete(b Box, ink image.Rectangle) bool {
	d := ink.Dy() / 8
	return b.Glyph.Empty() && ink.In(b.Ink.Inset(-d)) && b.Ink.In(ink.Inset(-d))
}

// findShrunk finds the line that covers ink on a frame k times smaller. It can be longer
// than ink.
func findShrunk(l []uint8, w, h int, p Params, ink image.Rectangle, k int) (Box, bool) {
	r := ink.Inset(-ink.Dy() / 2)
	r.Min.X, r.Max.X = r.Min.X-wholeReach*ink.Dy(), r.Max.X+wholeReach*ink.Dy()
	r = r.Intersect(image.Rect(0, 0, w, h))
	sw, sh := r.Dx()/k, r.Dy()/k
	small := make([]uint8, sw*sh)
	for y := range sh {
		for x := range sw {
			sum := k * k / 2
			for dy := range k {
				at := (r.Min.Y+k*y+dy)*w + r.Min.X + k*x
				for _, v := range l[at : at+k] {
					sum += int(v)
				}
			}
			small[y*sw+x] = uint8(sum / (k * k))
		}
	}
	grown := func(q image.Rectangle) image.Rectangle {
		return image.Rectangle{Min: q.Min.Mul(k), Max: q.Max.Mul(k)}.Add(r.Min)
	}
	for _, edge := range []int{p.Edge, p.LowEdge} {
		p.Edge = edge
		found, _ := find(small, sw, sh, p, false, false)
		for _, b := range found {
			b = Box{Crop: grown(b.Crop), Ink: grown(b.Ink)}
			o := b.Ink.Intersect(ink)
			if float64(o.Dx()) >= wholeWidth*float64(ink.Dx()) && float64(o.Dy()) >= wholeHeight*float64(ink.Dy()) {
				return b, true
			}
		}
	}
	return Box{}, false
}
