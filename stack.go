package yomi

import (
	"context"
	"image"
	"slices"
	"strings"

	"github.com/y3owk1n/yomi/internal/linefind"
)

const (
	// stackDoubt is the confidence under which a line may be a piece of a row.
	stackDoubt = 0.9
	// stackSure is the confidence a joined row must reach, and a line read whole
	// whose pieces share a letter.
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

// rowBox returns the box of a row of large glyphs with the given ink. Its crop is
// padded as capitals, as a Han crop is.
func rowBox(ink image.Rectangle) linefind.Box {
	h := float64(ink.Dy())
	side := int(0.35*h + 0.5)
	crop := image.Rect(ink.Min.X-side, ink.Max.Y-int(1.365*h+0.5), ink.Max.X+side, ink.Max.Y+int(0.6*h+0.5))
	return linefind.Box{Crop: crop, Ink: ink}
}

const (
	// rowLead is the least the router leads by for CJK on a line that reads as nothing
	// and is read again as a row of large glyphs. It leads by less on many icons.
	rowLead = 1
	// rowSure is the confidence from which a line read with no CJK is not read again.
	rowSure = 0.95
)

// largeRow reads line i, which reads as words, again as a row of large glyphs when it
// may be Han, kana or Hangul on a page of any script, as a heading on an English page.
func (p *page) largeRow(i int, r route, words []Word) stack {
	ink := p.boxes[i].Ink
	if ink.Dy() < stackLarge || !twoGlyphs(ink) || !r.cjk() || len(words) == 0 && r.margin() < rowLead {
		return stack{}
	}
	if sure, _, _ := lineSureness(words); sure >= rowSure && !hasCJK(words) {
		return stack{}
	}
	st := stack{in: []int{i}, row: rowBox(ink)}
	p.readRow(&st, nil)
	return st
}

// twoGlyphs reports whether ink is wide enough for two Han, kana or Hangul glyphs.
func twoGlyphs(ink image.Rectangle) bool { return ink.Dx()*2 >= ink.Dy()*3 }

func hasCJK(words []Word) bool {
	return slices.ContainsFunc(words, func(w Word) bool { return strings.ContainsFunc(w.Text, isCJK) })
}

// readRow reads the row of st when the router is sure that it is CJK. gone, if not
// nil, marks the boxes that are part of another row now.
func (p *page) readRow(st *stack, gone []bool) {
	q := *p
	q.hinted, q.families = true, nil
	q.boxes = append(make([]linefind.Box, 0, len(p.boxes)+1), st.row)
	for j, b := range p.boxes {
		if (gone == nil || !gone[j]) && !slices.Contains(st.in, j) {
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
}

// joiner puts rows of large glyphs in place of the lines that are their pieces.
type joiner struct {
	*page
	ready []prepared
	lines []Line
	sure  []float64 // of each line
	// joined marks the lines that are or were in a row, and gone those whose
	// words another line has now.
	joined, gone []bool
}

func newJoiner(p *page, ready []prepared, lines []Line) *joiner {
	j := &joiner{p, ready, lines, make([]float64, len(lines)), make([]bool, len(lines)), make([]bool, len(lines))}
	for i, l := range lines {
		j.sure[i], _, _ = lineSureness(l.Words)
	}
	return j
}

// join puts each of stacks that has CJK, and is surer than its pieces, in their
// place. The first of two that share a piece stays.
func (j *joiner) join(stacks []stack) {
	used := make([]bool, len(j.lines))
	for _, st := range stacks {
		if slices.ContainsFunc(st.in, func(i int) bool { return used[i] }) {
			continue
		}
		var parts, width float64
		for _, i := range st.in {
			w := float64(j.boxes[i].Ink.Dx())
			parts, width = parts+j.sure[i]*w, width+w
		}
		v, n, cjk := lineSureness(st.line.Words)
		// A row of large glyphs has about one for each height of its width.
		// Two rows of text can read as a lone sure glyph.
		full := 2*n*st.row.Ink.Dy() >= st.row.Ink.Dx()
		if !cjk || !full || v < stackSure || v <= parts/width {
			continue
		}
		for _, i := range st.in {
			j.gone[i], used[i], j.joined[i] = true, true, true
			j.lines[i].Words = nil
		}
		i := st.in[0]
		j.gone[i], j.boxes[i], j.lines[i], j.sure[i] = false, st.row, st.line, v
	}
}

// joinStacked joins the pieces of rows of large Han, kana and Hangul. Their
// strokes are far apart, so the finder can take the upper and lower parts of
// one row for two lines. An unsure line and the boxes that touch or nearly
// touch it are read again as one row, which stands when it is surer than they
// were. Two rows of text read as one row are noise, and unsure.
func (j *joiner) joinStacked(ctx context.Context) {
	tried := map[image.Rectangle]bool{}
	// The unsure pieces alone come first, since the row above may touch them.
	// Then the sure ones too, as a piece can read as whole glyphs.
	for _, limit := range []float64{stackDoubt, 2} {
		stacks := findStacks(j.boxes, tried, func(i int) bool { return !j.gone[i] && j.sure[i] < stackDoubt },
			func(i int) bool { return !j.gone[i] && j.sure[i] < limit })
		// No piece of a row of Latin or of pictures looks like CJK.
		stacks = slices.DeleteFunc(stacks, func(st stack) bool {
			return !twoGlyphs(st.row.Ink) || !slices.ContainsFunc(st.in, func(i int) bool {
				return j.ready[i].route.cjk() || hasCJK(j.lines[i].Words)
			})
		})
		j.each(ctx, indices(len(stacks)), func(k int) { j.readRow(&stacks[k], j.gone) })
		j.join(stacks)
	}
}

const (
	// wholeChars is the least characters a line read whole may have, as a share of
	// those its pieces read as.
	wholeChars = 0.75
	// wholeLead is added to its confidence, since its pieces are cut through letters.
	wholeLead = 0.1
)

// readLarge reads w, a line of large type that the finder has in pieces, and the row of
// large glyphs it may be. joinStacked joins the pieces on a page of CJK, where stacked
// is set, so there it reads only the row.
func (p *page) readLarge(w linefind.Whole, ready []prepared, stacked bool) ([]Word, stack) {
	var words []Word
	cjk := stacked || slices.ContainsFunc(w.Pieces, func(i int) bool { return ready[i].route.cjk() })
	if !stacked {
		q := *p
		q.boxes = []linefind.Box{w.Box}
		l := q.prepare(0, w.Crop)
		words = q.read(0, l)
		fitInk(words, w.Ink)
		cjk = cjk || l.route.cjk()
	}
	st := stack{in: w.Pieces, row: rowBox(w.Ink)}
	if cjk && twoGlyphs(w.Ink) {
		p.readRow(&st, nil)
	}
	return words, st
}

// joinWhole replaces the pieces of each line in whole with its reading in reads, unless
// they are surer by wholeLead. The finder can take rows of tight text for pieces of one
// line. Those read as fewer characters when they are read as one. Pieces that share a
// letter are cut wrong, so a sure whole replaces them. It leaves the lines that joined
// marks, which are in a row of CJK.
func joinWhole(lines []Line, boxes []linefind.Box, whole []linefind.Whole, reads [][]Word, joined []bool) {
	for k, w := range whole {
		if slices.ContainsFunc(w.Pieces, func(i int) bool { return joined[i] }) {
			continue
		}
		var pieces []Word
		var box image.Rectangle
		for _, i := range w.Pieces {
			pieces = append(pieces, lines[i].Words...)
			box = box.Union(lines[i].Box)
		}
		sure := confidence(reads[k])
		worse := sure+wholeLead <= confidence(pieces) || float64(letters(reads[k])) < wholeChars*float64(letters(pieces))
		if worse && (sure < stackSure || !shareLetter(boxes, w.Pieces)) {
			continue
		}
		for _, i := range w.Pieces {
			lines[i].Words = nil
		}
		lines[w.Pieces[0]] = Line{Box: box, Words: reads[k]}
	}
}

// shareLetter reports whether two of pieces, places in boxes, overlap on one row.
func shareLetter(boxes []linefind.Box, pieces []int) bool {
	for n, i := range pieces {
		for _, j := range pieces[n+1:] {
			a, b := boxes[i].Ink, boxes[j].Ink
			if 2*a.Intersect(b).Dy() >= min(a.Dy(), b.Dy()) {
				return true
			}
		}
	}
	return false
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
		stacks = append(stacks, stack{in: in, row: rowBox(ink)})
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
// number, and whether two or more are Han, kana or Hangul.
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
	return sure / float64(n), n, c >= 2
}
