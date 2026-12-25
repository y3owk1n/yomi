package linefind

import (
	"image"
	"slices"
)

const (
	// cutText is the fewest glyphs of the text beside a picture.
	cutText = 4
	// cutTaller is the least height of a line with pieces of a picture, in heights
	// of its text.
	cutTaller = 1.5
)

// cutPictures cuts each line where text ends and a picture starts. A photo's
// edge leaves pieces at the height of the text beside it, which join its line
// and make its crop too tall. The text is on a plain background and the picture
// is not. Between them is a gap as wide as the text is tall.
func cutPictures(lines []line, small []blob, l []uint8, w, h int, spread int) []line {
	for i := 0; i < len(lines); i++ {
		if left, right, ok := cutPicture(lines, i, small, l, w, h, spread); ok {
			lines[i] = left
			lines = append(lines, right) // may be cut again
		}
	}
	return lines
}

// cutPicture returns line i in two, cut at its first gap between text and a
// picture, if it has one.
func cutPicture(lines []line, i int, small []blob, l []uint8, w, h int, spread int) (left, right line, ok bool) {
	ln := lines[i]
	if len(ln.members) <= cutText {
		return left, right, false
	}
	c0, c1 := ln.core()
	ms := slices.Clone(ln.members)
	slices.SortFunc(ms, func(a, b blob) int { return a.x0 - b.x0 })
	end := ms[0].x1
	for k := 1; k < len(ms); k++ {
		lo, hi := end, ms[k].x0
		end = max(end, ms[k].x1)
		if hi-lo <= c1-c0 {
			continue
		}
		lo, hi = ln.widestGap(small, lo, hi)
		left, right = newLine(ms[:k:k]...), newLine(ms[k:]...)
		text := func(side line) bool {
			return len(side.members) >= cutText && hi-lo >= side.h() &&
				float64(ln.h()) >= cutTaller*float64(side.h()) && !overlapped(side.rect(), lines, i)
		}
		textLeft, textRight := text(left), text(right)
		if !textLeft && !textRight {
			continue
		}
		inks := []image.Rectangle{left.rect(), right.rect()}
		for j, o := range lines {
			if j != i {
				inks = append(inks, o.rect())
			}
		}
		plainLeft := quiet(l, w, h, left.rect(), inks, spread)
		plainRight := quiet(l, w, h, right.rect(), inks, spread)
		if plainLeft && !plainRight && textLeft || plainRight && !plainLeft && textRight {
			shareSmall(ln, &left, &right, small, (lo+hi)/2)
			return left, right, true
		}
	}
	return left, right, false
}

// shareSmall gives the small blobs and the marks of ln to its two parts, left
// and right of mid.
func shareSmall(ln line, left, right *line, small []blob, mid int) {
	side := func(m blob) *line {
		if m.x0 > mid {
			return right
		}
		return left
	}
	for _, m := range small {
		if m.x0 < ln.x0 || m.x1 > ln.x1 {
			continue
		}
		s := side(m)
		if top, bottom := band(s.core()); (m.y0+m.y1)/2 >= max(top, ln.y0) && (m.y0+m.y1)/2 <= min(bottom, ln.y1) {
			s.widen(m)
		}
	}
	for _, m := range ln.marks {
		s := side(m)
		s.marks = append(s.marks, m)
	}
}
