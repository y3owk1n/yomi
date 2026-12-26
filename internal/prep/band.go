package prep

import (
	"image"
	"slices"
)

// Band is a fill behind some of a line, as of selected text, in frame pixels.
type Band struct {
	Rect        image.Rectangle
	Level, Page int  // the lumas of the fill and of the page around it
	Blur        int  // how far past Rect the edge of the fill can reach
	Round       bool // whether its corners are round
}

const (
	// bandSpread is the most a fill or a page varies.
	bandSpread = 6
	// bandText is the least difference in luma between the page and the text
	// beside a band for that text to set the contrast of the band's.
	bandText = 48
)

// flatten takes bs out of g, the luma of r in rows w long, so that a line has one
// background. The text on a band gets the contrast of the text beside it. in is the
// part of r inside the frame.
func flatten(g []uint8, w int, r, in image.Rectangle, bs []Band) {
	if len(bs) == 0 {
		return
	}
	row := func(y, x0, x1 int) []uint8 {
		return g[(y-r.Min.Y)*w+x0-r.Min.X : (y-r.Min.Y)*w+x1-r.Min.X]
	}
	page := bs[0].Page
	darker, lighter := 0, 0
	for y := in.Min.Y; y < in.Max.Y; y++ {
		for i, v := range row(y, in.Min.X, in.Max.X) {
			pt := image.Pt(in.Min.X+i, y)
			if !slices.ContainsFunc(bs, func(b Band) bool { return pt.In(b.Rect.Inset(-b.Blur)) }) {
				darker, lighter = max(darker, page-int(v)), max(lighter, int(v)-page)
			}
		}
	}
	sign, contrast := 1, lighter
	if darker > lighter {
		sign, contrast = -1, darker
	}
	if contrast < bandText {
		sign, contrast = 1, 0
		if page >= 128 {
			sign = -1
		}
	}
	for _, b := range bs {
		o := b.Rect.Inset(-b.Blur).Intersect(in)
		for y := o.Min.Y; y < o.Max.Y; y++ {
			px := row(y, o.Min.X, o.Max.X)
			for i, v := range px {
				pt := image.Pt(o.Min.X+i, y)
				blend := int(v) >= min(b.Level, b.Page)-bandSpread && int(v) <= max(b.Level, b.Page)+bandSpread
				if blend && !slices.ContainsFunc(bs, func(b Band) bool { return pt.In(b.Rect) }) {
					px[i] = uint8(page)
				}
			}
		}
	}
	for _, b := range bs {
		o := b.Rect.Intersect(in)
		if b.Round && o.Dx() == b.Rect.Dx() {
			roundCorners(g, w, o.Sub(r.Min), int32(b.Level))
		}
		most := 1
		for y := o.Min.Y; y < o.Max.Y; y++ {
			for _, v := range row(y, o.Min.X, o.Max.X) {
				most = max(most, absInt(int(v)-b.Level))
			}
		}
		to := contrast
		if to == 0 {
			to = most
		}
		for y := o.Min.Y; y < o.Max.Y; y++ {
			px := row(y, o.Min.X, o.Max.X)
			for i, v := range px {
				px[i] = uint8(min(255, max(0, page+sign*absInt(int(v)-b.Level)*to/most)))
			}
		}
	}
}
