package linefind

import (
	"image"
	"slices"
	"sort"
)

// Note is a raised footnote mark in a line, as [3]. Ink bounds the mark, and
// Digits what stands between its brackets. Digits is empty where a bracket
// touches its digits or the next mark, and Ink may then hold several marks.
type Note struct {
	Ink, Digits image.Rectangle
}

// noteRise is how far a footnote mark ends above the text beside it, and
// noteMinH the least height of its brackets.
const (
	noteRise = 2
	noteMinH = 9
)

// notes returns the footnote marks among members, the glyphs of a line whose
// baseline is at base. Marks are a run of glyphs that starts and ends at the
// height of a bracket, all of it noteRise above the text beside it. Brackets
// of the text's own size end below it.
func notes(members []blob, base int) []Note {
	ms := slices.Clone(members)
	sort.Slice(ms, func(i, j int) bool { return ms[i].x0 < ms[j].x0 })
	var out []Note
	for i := 0; i < len(ms); i++ {
		l := ms[i]
		low, top := base, ms[i].y0+1 // the lowest and highest ink beside the run
		if i > 0 {
			low, top = max(low, ms[i-1].y1), ms[i-1].y0
		}
		if l.h() < noteMinH || l.y1+noteRise > low && i > 0 {
			continue
		}
		j := i + 1
		for j < len(ms) && ms[j].x0-ms[j-1].x1 <= l.h()/2 && ms[j].y0 >= l.y0-1 && ms[j].y1 <= l.y1+1 && ms[j].h()*2 >= l.h() {
			j++
		}
		if j < len(ms) {
			low, top = max(low, ms[j].y1), min(top, ms[j].y0)
		}
		r := ms[j-1]
		if l.y1+noteRise <= low && absInt(r.y0-l.y0) <= 1 && absInt(r.y1-l.y1) <= 1 && r.x1-l.x0+1 >= l.h()*3/4 {
			ns := marks(ms[i:j])
			// Words beside a descender pass for touching marks, so those must
			// also clear the baseline and rise above the text beside them.
			if !ns[0].Digits.Empty() || l.y1+noteRise <= base && l.y0 < top {
				out = append(out, ns...)
			}
		}
		i = j - 1
	}
	return out
}

// marks splits run, the glyphs of one or more footnote marks, into the marks,
// or returns it as one where a bracket touches a digit or another bracket.
func marks(run []blob) []Note {
	bracket := func(b blob) bool { return b.w()*5 <= b.h()*2 && absInt(b.y1-run[0].y1) <= 1 }
	bounds := func(bs []blob) image.Rectangle {
		r := image.Rectangle{}
		for _, b := range bs {
			r = r.Union(image.Rect(b.x0, b.y0, b.x1+1, b.y1+1))
		}
		return r
	}
	whole := []Note{{Ink: bounds(run)}}
	var out []Note
	for i := 0; i < len(run); {
		j := i + 1
		for j < len(run) && run[j].y1 < run[i].y1 {
			j++
		}
		if j == i+1 || j == len(run) || !bracket(run[i]) || !bracket(run[j]) {
			return whole
		}
		ink := bounds(run[i : j+1])
		out = append(out, Note{ink, image.Rect(run[i].x1+1, ink.Min.Y, run[j].x0, ink.Max.Y)})
		i = j + 1
	}
	return out
}
