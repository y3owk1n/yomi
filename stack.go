package yomi

import (
	"context"
	"image"
	"slices"

	"github.com/y3owk1n/yomi/internal/linefind"
)

const (
	// stackDoubt is the confidence under which a line may be a piece of a row.
	stackDoubt = 0.9
	// stackSure is the confidence a joined row must reach.
	stackSure = 0.7
	// stackLarge is the height from which a row is large type, as in linefind.
	stackLarge = 20
	// stackMaxH is the tallest joined row, in logical pixels.
	stackMaxH = 56
)

// stack is boxes that may be one row, and that row's read.
type stack struct {
	in   []int
	row  linefind.Box
	line Line
}

// joinStacked joins the pieces of rows of large Han, kana and Hangul. Their
// strokes are far apart, so the finder can take the upper and lower parts of
// one row for two lines. An unsure line and the boxes that touch or nearly
// touch it are read again as one row, which stands when it is surer than they
// were. Two rows of text read as one row are noise, and unsure.
func (p *page) joinStacked(ctx context.Context, lines []Line) []Line {
	boxes := p.boxes
	sure := make([]float64, len(lines))
	for i, l := range lines {
		sure[i], _, _ = lineSureness(l.Words)
	}
	gone := make([]bool, len(lines))
	tried := map[image.Rectangle]bool{}
	// The unsure pieces alone come first, since the row above may touch them.
	// Then the sure ones too, as a piece can read as whole glyphs.
	for _, limit := range []float64{stackDoubt, 2} {
		stacks := findStacks(boxes, tried, func(j int) bool { return !gone[j] && sure[j] < stackDoubt },
			func(j int) bool { return !gone[j] && sure[j] < limit })
		p.each(ctx, indices(len(stacks)), func(k int) {
			st := &stacks[k]
			q := *p
			q.hinted = true
			q.boxes = []linefind.Box{st.row}
			for j, b := range boxes {
				if !gone[j] && !slices.Contains(st.in, j) {
					q.boxes = append(q.boxes, b)
				}
			}
			// The router is cheap, and rules out most icons and photographs.
			l := q.prepare(0, st.row.Crop)
			if l.x == nil || l.route.labels[0] != "cjk" || l.route.margin() < hanMargin {
				return
			}
			words := q.read(0, l)
			fitInk(words, st.row.Ink)
			st.line = Line{Box: st.row.Crop, Words: words}
		})
		used := make([]bool, len(lines))
		for _, st := range stacks {
			if slices.ContainsFunc(st.in, func(j int) bool { return used[j] }) {
				continue
			}
			var parts, width float64
			for _, j := range st.in {
				w := float64(boxes[j].Ink.Dx())
				parts, width = parts+sure[j]*w, width+w
			}
			v, n, cjk := lineSureness(st.line.Words)
			// A row of large glyphs has about one for each height of its width.
			// Two rows of text can read as a lone sure glyph.
			full := 2*n*st.row.Ink.Dy() >= st.row.Ink.Dx()
			if !cjk || !full || v < stackSure || v <= parts/width {
				continue
			}
			for _, j := range st.in {
				gone[j], used[j] = true, true
			}
			i := st.in[0]
			gone[i], boxes[i], lines[i], sure[i] = false, st.row, st.line, v
		}
	}
	kept := lines[:0]
	for i, l := range lines {
		if !gone[i] {
			kept = append(kept, l)
		}
	}
	return kept
}

const (
	// wholeChars is the least characters a line read whole may have, as a share of
	// those its pieces read as.
	wholeChars = 0.75
	// wholeLead is added to its confidence, since its pieces are cut through letters.
	wholeLead = 0.1
)

// readWhole reads a line of large type that the finder has in pieces.
func (p *page) readWhole(w linefind.Whole) []Word {
	q := *p
	q.boxes = []linefind.Box{w.Box}
	words := q.read(0, q.prepare(0, w.Crop))
	fitInk(words, w.Ink)
	return words
}

// joinWhole replaces the pieces of each line in whole with its reading in reads, unless
// they are surer by wholeLead. The finder can take rows of tight text for pieces of one
// line. Those read as fewer characters when they are read as one.
func joinWhole(lines []Line, whole []linefind.Whole, reads [][]Word) {
	for k, w := range whole {
		var pieces []Word
		var box image.Rectangle
		for _, i := range w.Pieces {
			pieces = append(pieces, lines[i].Words...)
			box = box.Union(lines[i].Box)
		}
		if confidence(reads[k])+wholeLead <= confidence(pieces) || float64(letters(reads[k])) < wholeChars*float64(letters(pieces)) {
			continue
		}
		for _, i := range w.Pieces {
			lines[i].Words = nil
		}
		lines[w.Pieces[0]] = Line{Box: box, Words: reads[k]}
	}
}

// letters returns the number of characters in words.
func letters(words []Word) int {
	n := 0
	for _, w := range words {
		n += len(w.Chars)
	}
	return n
}

// findStacks returns the groups of boxes that may be one row. Each starts from
// a box seed allows and grows by those ok allows. A group whose ink is in tried
// is left out, and the others are added to it.
func findStacks(boxes []linefind.Box, tried map[image.Rectangle]bool, seed, ok func(int) bool) []stack {
	var stacks []stack
	grouped := make([]bool, len(boxes))
	for i := range boxes {
		if grouped[i] || !seed(i) {
			continue
		}
		in, ink := stackOf(boxes, i, ok)
		// Pieces side by side are no taller together. Large type breaks up
		// that way too, small type is words.
		tallest := 0
		for _, j := range in {
			tallest = max(tallest, boxes[j].Ink.Dy())
		}
		if len(in) < 2 || tried[ink] || ink.Dy() < stackLarge && ink.Dy()*5 < tallest*6 {
			continue
		}
		tried[ink] = true
		for _, j := range in {
			grouped[j] = true
		}
		// Padded as capitals, as a Han crop is.
		h := float64(ink.Dy())
		side := int(0.35*h + 0.5)
		crop := image.Rect(ink.Min.X-side, ink.Max.Y-int(1.365*h+0.5), ink.Max.X+side, ink.Max.Y+int(0.6*h+0.5))
		stacks = append(stacks, stack{in: in, row: linefind.Box{Crop: crop, Ink: ink}})
	}
	return stacks
}

// stackOf returns the boxes that make one row with box i, of those ok allows,
// and the ink they cover.
func stackOf(boxes []linefind.Box, i int, ok func(int) bool) ([]int, image.Rectangle) {
	in, ink := []int{i}, boxes[i].Ink
	for grew := true; grew; {
		grew = false
		for j, b := range boxes {
			if slices.Contains(in, j) || !ok(j) {
				continue
			}
			u := ink.Union(b.Ink)
			gapX := max(b.Ink.Min.X-ink.Max.X, ink.Min.X-b.Ink.Max.X)
			gapY := max(b.Ink.Min.Y-ink.Max.Y, ink.Min.Y-b.Ink.Max.Y)
			if u.Dy() <= stackMaxH && gapY <= u.Dy()/8 && gapX <= u.Dy()/3 {
				in, ink, grew = append(in, j), u, true
			}
		}
	}
	return in, ink
}

// lineSureness returns the mean confidence of the characters of words, their
// number, and whether most of them are Han, kana or Hangul.
func lineSureness(words []Word) (sure float64, n int, cjk bool) {
	c := 0
	for _, w := range words {
		for _, r := range w.Text {
			n++
			sure += float64(w.Confidence)
			if isCJK(r) {
				c++
			}
		}
	}
	if n == 0 {
		return 0, 0, false
	}
	return sure / float64(n), n, c*2 > n
}
