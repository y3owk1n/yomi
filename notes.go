package yomi

import (
	"image"
	"regexp"
	"slices"
	"strings"

	"github.com/y3owk1n/yomi/internal/linefind"
	"github.com/y3owk1n/yomi/internal/prep"
)

// noteSure is the least probability of a footnote's digits. Quotes and
// accents that look like brackets read under it.
const noteSure = 0.9

// noteMarks matches one or more footnote marks.
var noteMarks = regexp.MustCompile(`^(\[[0-9]{1,3}\])+$`)

// readNotes reads the footnote marks of b, each from a crop of its own, where
// its small digits are the size the recognizer trained on. A mark whose digits
// do not read surely leaves b.Notes, and the line's read keeps it.
func (p *page) readNotes(b *linefind.Box) []Word {
	if len(b.Notes) == 0 {
		return nil
	}
	var words []Word
	b.Notes = slices.DeleteFunc(b.Notes, func(n linefind.Note) bool {
		pads := []float64{0.4, 0.6} // a looser crop reads other marks
		if n.Digits.Empty() {
			pads = pads[:1]
		}
		for _, pad := range pads {
			if ws := p.readNote(n, int(pad*float64(n.Ink.Dy()))); ws != nil {
				words = append(words, ws...)
				return false
			}
		}
		return true
	})
	return words
}

// readNote reads n from a crop with pad above and below it, and returns its
// marks as words, or nil when a digit reads under noteSure. The brackets of a
// mark known from its shape are blanked, since the recognizer often reads a
// small one as a 1.
func (p *page) readNote(n linefind.Note, pad int) []Word {
	m := p.digits
	var cut []image.Rectangle
	if n.Digits.Empty() {
		m = p.base
	} else {
		cut = []image.Rectangle{
			p.px(image.Rect(n.Ink.Min.X-1, n.Ink.Min.Y-1, n.Digits.Min.X, n.Ink.Max.Y+1)),
			p.px(image.Rect(n.Digits.Max.X, n.Ink.Min.Y-1, n.Ink.Max.X+1, n.Ink.Max.Y+1)),
		}
	}
	crop := p.px(image.Rect(n.Ink.Min.X-3, n.Ink.Min.Y-pad, n.Ink.Max.X+3, n.Ink.Max.Y+pad))
	x, w := p.maps.Prepare(p.frame, prep.Crop{Rect: crop.Intersect(p.frame.Rect), Cut: cut, Resampled: p.resampled()}, m.net.Height)
	if x == nil || w < m.net.Stride {
		return nil
	}
	var text []rune
	sure := float32(1)
	r := m.read(x, w)
	for j, c := range r.chars {
		text = append(text, c)
		sure = min(sure, r.steps[j].Prob)
	}
	read := string(text)
	if !n.Digits.Empty() {
		if sure < noteSure {
			return nil
		}
		read = "[" + read + "]"
	}
	if !noteMarks.MatchString(read) {
		return nil
	}
	var words []Word
	at := 0
	for _, mark := range strings.SplitAfter(read, "]") {
		if mark == "" {
			break
		}
		w := Word{Text: mark, Confidence: sure}
		for range mark {
			x := func(i int) int { return n.Ink.Min.X + n.Ink.Dx()*i/len(read) }
			w.Chars = append(w.Chars, image.Rect(x(at), n.Ink.Min.Y, x(at+1), n.Ink.Max.Y))
			w.Box = w.Box.Union(w.Chars[len(w.Chars)-1])
			at++
		}
		words = append(words, w)
	}
	return words
}

// insertWords returns words, a line's, with each of marks where it stands.
func insertWords(words, marks []Word) []Word {
	for _, m := range marks {
		words = insertWord(words, m)
	}
	return words
}

// insertWord returns words, a line's from left to right, with n where it
// stands among them. A word that goes on past n is cut in two there.
func insertWord(words []Word, n Word) []Word {
	past := func(c image.Rectangle) bool { return c.Min.X+c.Max.X > n.Box.Min.X+n.Box.Max.X }
	for i, w := range words {
		k := slices.IndexFunc(w.Chars, past)
		if k < 0 {
			continue
		}
		if k == 0 || strings.ContainsFunc(w.Text, rightToLeft) {
			return slices.Insert(words, i, n)
		}
		part := func(from, to int) Word {
			p := Word{Text: string([]rune(w.Text)[from:to]), Chars: w.Chars[from:to:to], Confidence: w.Confidence}
			for _, c := range p.Chars {
				p.Box = p.Box.Union(c)
			}
			return p
		}
		return slices.Replace(words, i, i+1, part(0, k), n, part(k, len(w.Chars)))
	}
	return append(words, n)
}
