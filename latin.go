package yomi

import (
	"image"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/y3owk1n/yomi/internal/linefind"
)

const (
	// stripSure is how sure a read must be that only adds to the first one.
	stripSure = 0.93
	// stripPad is the background on each side of a strip, in logical pixels.
	stripPad = 8
	// stripInk is the least share of a strip that its text covers.
	stripInk = 0.75
)

// latinStrips reads each run of Latin in l, a line of CJK, again with the base model, cut
// out as a line of its own. The crop of l is sized for its CJK, and Latin reads better in
// one of its own size. words is r, the reading of l, decoded.
func (p *page) latinStrips(l prepared, r reading, words []Word) []Word {
	var text []rune
	var at []int // the step each character was read at
	for j, c := range r.chars {
		if c != ' ' {
			text, at = append(text, c), append(at, j)
		}
	}
	var blank []bool
	for i := 0; i < len(text); i++ {
		first := i
		for i < len(text) && text[i] <= unicode.MaxASCII {
			i++
		}
		last := i
		for first < last && !isAlnum(text[first]) {
			first++
		}
		for first < last && !isAlnum(text[last-1]) {
			last--
		}
		if first == 0 && last == len(text) || !readable(text[first:last]) {
			continue
		}
		if blank == nil {
			blank = blankColumns(l.x, l.w)
		}
		// cut returns the middle of the gap between character k and the next, or -1
		// when they touch. A step can come just before the ink of its character, and
		// endMark can put a mark past the last column.
		stride := r.by.net.Stride
		cut := func(k int) int {
			from, to := widestBlank(blank, (at[k]+1)*stride, max(at[k+1], at[k]+2)*stride)
			if from >= len(blank) || !blank[from] {
				from, to = widestBlank(blank, at[k]*stride, (at[k+1]+1)*stride)
			}
			if from >= len(blank) || !blank[from] {
				return -1
			}
			for from > 0 && blank[from-1] {
				from--
			}
			for to < len(blank) && blank[to] {
				to++
			}
			return (from + to) / 2
		}
		from, to := 0, l.w
		if first > 0 {
			from = cut(first - 1)
		}
		if last < len(text) {
			to = cut(last - 1)
		}
		if from < 0 || to < 0 {
			continue
		}
		s := p.readStrip(l, from, to)
		run := text[first:last]
		surer := s.sure >= (reading{r.by, r.steps[at[first] : at[last-1]+1]}).sureness()
		if s.fits(run) && (surer || s.sure >= stripSure && s.adds(run)) {
			words = s.splice(words)
		}
	}
	return words
}

// readable reports whether text, a run of ASCII, is enough for the base model to go by.
// A single letter is not, with digits or without.
func readable(text []rune) bool {
	letters := 0
	for _, c := range text {
		if unicode.IsLetter(c) {
			letters++
		}
	}
	return letters >= 2 || letters == 0 && len(text) >= 2
}

// strip is a part of a line read as a line of its own, from x0 to x1 in logical pixels.
type strip struct {
	x0, x1 int
	words  []Word
	sure   float64
}

// readStrip reads columns from to to of l with the base model. The strip has no words
// when the finder sees no one line in it, or the model reads more than ASCII.
func (p *page) readStrip(l prepared, from, to int) strip {
	lo := l.r.Sub(p.frame.Rect.Min)
	x := func(col int) int {
		return int(math.Round((float64(lo.Min.X) + float64(col*lo.Dx())/float64(l.w)) / p.scale))
	}
	s := strip{x0: x(from), x1: x(to)}
	y0, y1 := int(float64(lo.Min.Y)/p.scale), int(math.Ceil(float64(lo.Max.Y)/p.scale))
	src := p.px(image.Rect(s.x0, y0, s.x1, y1)).Intersect(p.frame.Rect)
	if src.Empty() {
		return s
	}
	q := *p
	q.frame = padded(p.frame, src, int(math.Round(stripPad*p.scale)))
	q.boxes, _, _, q.fills = linefind.Find(q.frame, p.scale, linefind.DefaultParams())
	i := slices.IndexFunc(q.boxes, func(b linefind.Box) bool {
		return float64(b.Ink.Dx()) >= stripInk*float64(s.x1-s.x0)
	})
	if i < 0 {
		return s
	}
	m := q.inkMap(i, q.boxes[i].Crop)
	if m.x == nil {
		return s
	}
	r := p.base.read(m.x, m.w)
	if r.count(func(c rune) bool { return c > unicode.MaxASCII }) > 0 {
		return s
	}
	s.words, s.sure = q.decode(m, r), r.sureness()
	place := func(b image.Rectangle) image.Rectangle {
		return image.Rect(b.Min.X+s.x0-stripPad, y0, b.Max.X+s.x0-stripPad, y1)
	}
	for i := range s.words {
		w := &s.words[i]
		w.Box = place(w.Box)
		for k := range w.Chars {
			w.Chars[k] = place(w.Chars[k])
		}
	}
	return s
}

// padded returns the part r of img with pad more columns on each side, copies of its
// first and last.
func padded(img *image.RGBA, r image.Rectangle, pad int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx()+2*pad, r.Dy()))
	for y := range r.Dy() {
		row := out.Pix[out.PixOffset(0, y):]
		copy(row[4*pad:], img.Pix[img.PixOffset(r.Min.X, r.Min.Y+y):][:4*r.Dx()])
		for x := range pad {
			copy(row[4*x:4*x+4], row[4*pad:])
			copy(row[4*(pad+r.Dx()+x):][:4], row[4*(pad+r.Dx()-1):])
		}
	}
	return out
}

// fits reports whether s may replace text, the first read of it. It must differ, be about
// as long, lose no full stop and have the same first and last characters. Then no edge of
// a neighbour is in it and no letter was cut off.
func (s strip) fits(text []rune) bool {
	got := s.text()
	slack := max(2, len(text)/4)
	return len(got) > 0 && !slices.Equal(got, text) && innerStops(got) >= innerStops(text) && got[0] == text[0] && got[len(got)-1] == text[len(text)-1] &&
		len(got) >= len(text)-slack && len(got) <= len(text)+slack
}

// adds reports whether s has all of text and more. The first read more often misses a
// thin character, as the full stop in report.pdf, than the second one makes one up.
func (s strip) adds(text []rune) bool {
	n := 0
	for _, c := range s.text() {
		switch {
		case n < len(text) && c == text[n]:
			n++
		case !isAlnum(c) && !strings.ContainsRune("./-_@", c):
			return false
		}
	}
	return n == len(text)
}

// text returns the characters of s, without its spaces.
func (s strip) text() []rune {
	var out []rune
	for _, w := range s.words {
		out = append(out, []rune(w.Text)...)
	}
	return out
}

// splice returns words with those of s in place of the characters it covers. A word that
// goes on past a side of s joins the word there, as in 用Python写.
func (s strip) splice(words []Word) []Word {
	var out, after []Word
	part := s.words
	for _, w := range words {
		a, b := 0, len(w.Chars)
		for a < b && middle(w.Chars[a]) < s.x0 {
			a++
		}
		for b > a && middle(w.Chars[b-1]) >= s.x1 {
			b--
		}
		switch {
		case a == len(w.Chars):
			out = append(out, w)
			continue
		case b == 0:
			after = append(after, w)
			continue
		}
		if a > 0 {
			part[0] = glue(w.slice(0, a), part[0])
		}
		if b < len(w.Chars) {
			part[len(part)-1] = glue(part[len(part)-1], w.slice(b, len(w.Chars)))
		}
	}
	return slices.Concat(out, part, after)
}

func middle(r image.Rectangle) int { return (r.Min.X + r.Max.X) / 2 }

// slice returns characters a to b of w as a word.
func (w Word) slice(a, b int) Word {
	box := w.Box
	box.Min.X, box.Max.X = w.Chars[a].Min.X, w.Chars[b-1].Max.X
	return Word{Text: string([]rune(w.Text)[a:b]), Box: box, Chars: w.Chars[a:b], Confidence: w.Confidence}
}

// glue returns a and b, side by side, as one word.
func glue(a, b Word) Word {
	return Word{a.Text + b.Text, a.Box.Union(b.Box), slices.Concat(a.Chars, b.Chars), min(a.Confidence, b.Confidence)}
}

// innerStops returns how many full stops text has between two letters or digits.
func innerStops(text []rune) int {
	n := 0
	for i := 1; i+1 < len(text); i++ {
		if text[i] == '.' && isAlnum(text[i-1]) && isAlnum(text[i+1]) {
			n++
		}
	}
	return n
}
