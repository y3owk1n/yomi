package yomi

import (
	"context"
	"image"
	"math"
	"slices"

	"github.com/y3owk1n/yomi/internal/linefind"
	"github.com/y3owk1n/yomi/internal/prep"
)

// page is one frame being read.
type page struct {
	*Engine
	frame *image.RGBA
	maps  *prep.Maps // of the lines prepared
	scale float64    // frame pixels per logical pixel
	boxes []linefind.Box
	fills []linefind.Fill // in logical pixels
	// families holds the script families the page is written in, each with how
	// many lines are surely in it. Nil is a page of any.
	families map[string]int
	// hinted lets cjkLabel read any short line, not only one read as noise.
	hinted bool
	// region marks a page whose one box is a region to read as given, with no
	// taller crop.
	region bool
}

// bounds returns the frame's bounds in logical pixels, rounded down as
// linefind.Find does.
func (p *page) bounds() image.Rectangle {
	return image.Rect(0, 0, int(float64(p.frame.Rect.Dx())/p.scale), int(float64(p.frame.Rect.Dy())/p.scale))
}

// px returns b, in logical pixels, in the pixels of the frame.
func (p *page) px(b image.Rectangle) image.Rectangle {
	lo := func(v int) int { return int(math.Floor(float64(v) * p.scale)) }
	hi := func(v int) int { return int(math.Ceil(float64(v) * p.scale)) }
	return image.Rect(lo(b.Min.X), lo(b.Min.Y), hi(b.Max.X), hi(b.Max.Y)).Add(p.frame.Rect.Min)
}

// resampled reports whether the scale is a fraction, so the display server drew
// the frame at another resolution and scaled it.
func (p *page) resampled() bool { return math.Abs(p.scale-math.Round(p.scale)) > 0.01 }

// prepared is a line ready to read: its rectangle in frame pixels, its ink
// map and the router's view of it. x is nil for a line too short to read.
type prepared struct {
	r     image.Rectangle
	x     []float32
	w     int
	route route
}

// columns returns columns a up to b of the line's ink map, blank past its end,
// and how many they are.
func (l prepared) columns(a, b int) ([]float32, int) {
	n, h := b-a, len(l.x)/l.w
	out := make([]float32, h*n)
	for y := range h {
		copy(out[y*n:(y+1)*n], l.x[y*l.w+a:(y+1)*l.w])
	}
	return out, n
}

// blankMinH is the shortest line, in logical pixels, whose crop has its
// neighbours blanked. A shorter box is a mark or a picture's detail, and
// with the text around it gone the recognizer reads it as letters.
const blankMinH = 9

// prepare makes line i ready to read from crop, and routes it.
func (p *page) prepare(i int, crop image.Rectangle) prepared {
	l := p.inkMap(i, crop)
	if l.x != nil && p.router != nil {
		l.route = p.routeLine(l.x, l.w)
	}
	return l
}

// inkMap makes line i ready to read from crop by a model that is already chosen.
func (p *page) inkMap(i int, crop image.Rectangle) prepared {
	r := p.px(crop)
	r.Min.X, r.Max.X = max(r.Min.X, p.frame.Rect.Min.X), min(r.Max.X, p.frame.Rect.Max.X)
	// The marks of the lines above and below that reach into the crop read
	// as background. Only lines count: a box at least three fifths this
	// line's height and as wide as it is tall, so a mark of the line's own,
	// as a vowel sign set above it, stays. So does a box on the same row, as
	// an arrow beside a caption.
	ink := p.boxes[i].Ink
	var blank []image.Rectangle
	if ink.Dy() >= blankMinH {
		for j, b := range p.boxes {
			shared := min(b.Ink.Max.Y, ink.Max.Y) - max(b.Ink.Min.Y, ink.Min.Y)
			line := b.Ink.Dy()*5 >= ink.Dy()*3 && b.Ink.Dx() >= ink.Dy()
			if j != i && line && b.Ink.Overlaps(crop) && shared*3 < min(b.Ink.Dy(), ink.Dy()) {
				blank = append(blank, p.px(b.Ink.Inset(-1)))
			}
		}
	}
	// The line's footnote marks are read on their own.
	var cut []image.Rectangle
	for _, n := range p.boxes[i].Notes {
		cut = append(cut, p.px(n.Ink.Inset(-1)))
	}
	var bands []prep.Band
	for _, f := range p.fills {
		if q := p.px(f.Rect); q.Overlaps(r) {
			bands = append(bands, prep.Band{Rect: q, Level: f.Level, Page: f.Page, Round: f.Round, Blur: int(math.Ceil(float64(f.Blur) * p.scale))})
		}
	}
	// Every model reads the same input: an ink map 32 rows tall.
	x, w := p.maps.Prepare(p.frame, prep.Crop{
		Rect: r, Blank: blank, Cut: cut, Keep: p.px(ink), Fill: prep.Fill(p.frame, p.px(ink)), Bands: bands, Resampled: p.resampled(),
	}, p.base.net.Height)
	if x == nil || w < p.base.net.Stride {
		return prepared{}
	}
	return prepared{r: r, x: x, w: w}
}

// widen returns l stretched sideways by f.
func (l prepared) widen(f float64) prepared {
	w := int(float64(l.w)*f + 0.5)
	x := make([]float32, len(l.x)/l.w*w)
	for j := range w {
		at := min(max((float64(j)+0.5)/f-0.5, 0), float64(l.w-1))
		a := int(at)
		b, k := min(a+1, l.w-1), float32(at-float64(a))
		for y := 0; y*w < len(x); y++ {
			row := l.x[y*l.w:]
			x[y*w+j] = row[a]*(1-k) + row[b]*k
		}
	}
	l.x, l.w = x, w
	return l
}

// hanMargin is how far the router must lead for CJK on a line's Han crop
// (linefind.Box.Han) for the line to read from it. On Chinese Mac windows,
// labels lead by 6 to 35 there. The lines that lead by less are icons, which
// read as nothing, and app names in Latin.
const hanMargin = 6

// hanCrop prepares line i of a page with a CJK hint again from its Han crop,
// and returns that in place of l when the router leads for CJK there by hanMargin.
// Linefind pads a line of one height as lowercase when the page has no
// capitals of its height, and a short Chinese label padded so, as 下载
// beside an icon in a sidebar, shrinks in the crop and read as т8.
func (p *page) hanCrop(i int, l prepared) prepared {
	if p.boxes[i].Han.Empty() || l.x == nil {
		return l
	}
	q := p.prepare(i, p.boxes[i].Han)
	if q.x != nil && q.route.labels[0] == "cjk" && q.route.margin() >= hanMargin {
		return q
	}
	return l
}

const (
	// tallDoubt is the sureness under which tallRead reads a line again.
	tallDoubt = 0.97
	// A line over tallWide prepared pixels costs more to read again, and is
	// only under tallWideDoubt.
	tallWide      = 192
	tallWideDoubt = 0.9
	// tallCrop is the height of the taller crop over that of the first.
	tallCrop = 1.3
	// rowMinH is the least ink height of a label that counts for its row.
	rowMinH = 6
	// rowGain is the least height of a row over that of a label it sizes a crop for.
	rowGain = 1.2
	// looseCrop is how much taller than the row's crop a label's own is when the
	// finder took a whole bold word for one lowercase letter.
	looseCrop = 1.1
)

// tallCrops returns the taller crops of box i. The first is its own crop,
// tallCrop times as tall. The second is padded around the ink of its row, as
// the labels of a menu share a font and some have the tall letters the others
// lack. It is left out when the row is under rowGain times as tall as the box,
// unless the box's own crop is at least looseCrop times as tall as the row's.
func tallCrops(boxes []linefind.Box, i int) []image.Rectangle {
	crop := boxes[i].Crop
	// Split as the crop is, about 0.7 of it above the baseline.
	pad := func(y0, y1 int, more float64) image.Rectangle {
		return image.Rect(crop.Min.X, y0-int(0.7*more+0.5), crop.Max.X, y1+int(0.3*more+0.5))
	}
	own := boxes[i].Ink
	y0, y1 := own.Min.Y, own.Max.Y
	for j, b := range boxes {
		h, shared := b.Ink.Dy(), min(b.Ink.Max.Y, own.Max.Y)-max(b.Ink.Min.Y, own.Min.Y)
		if j != i && h >= rowMinH && h <= 2*own.Dy() && own.Dy() <= 2*h && shared*3 >= 2*min(h, own.Dy()) {
			y0, y1 = min(y0, b.Ink.Min.Y), max(y1, b.Ink.Max.Y)
		}
	}
	crops := []image.Rectangle{pad(crop.Min.Y, crop.Max.Y, (tallCrop-1)*float64(crop.Dy()))}
	if h := float64(y1 - y0); h >= rowGain*float64(own.Dy()) || float64(crop.Dy()) >= looseCrop*2*h {
		crops = append(crops, pad(y0, y1, h))
	}
	return crops
}

// fitInk gives words and their characters the top and bottom of ink, the
// line's marks. The recognizer reads a crop padded above and below the text,
// and boxes that tall make a short word look square.
func fitInk(words []Word, ink image.Rectangle) {
	for i := range words {
		w := &words[i]
		w.Box.Min.Y, w.Box.Max.Y = ink.Min.Y, ink.Max.Y
		for j := range w.Chars {
			w.Chars[j].Min.Y, w.Chars[j].Max.Y = ink.Min.Y, ink.Max.Y
		}
	}
}

// readTinted reads tinted, the lines whose colour alone sets them off, from their
// tint. It leaves out the words that lines, read from luma, already cover half of.
func (p *page) readTinted(ctx context.Context, tinted []linefind.Box, lines []Line) []Line {
	out := make([]Line, len(tinted))
	p.each(ctx, indices(len(tinted)), func(i int) {
		b := tinted[i]
		b.Crop = b.Crop.Intersect(p.bounds())
		q := *p
		q.frame = linefind.Tint(p.frame, p.px(b.Crop).Intersect(p.frame.Rect))
		q.boxes = []linefind.Box{{Crop: b.Crop.Sub(b.Crop.Min), Ink: b.Ink.Sub(b.Crop.Min)}}
		q.fills = nil // they are lumas, and places in the whole frame
		q.region = true
		words := q.read(0, q.prepare(0, q.boxes[0].Crop))
		for j := range words {
			words[j].Box = words[j].Box.Add(b.Crop.Min)
			for k := range words[j].Chars {
				words[j].Chars[k] = words[j].Chars[k].Add(b.Crop.Min)
			}
		}
		fitInk(words, b.Ink)
		out[i] = Line{Box: b.Crop, Words: slices.DeleteFunc(words, func(w Word) bool { return covered(w.Box, lines) })}
	})
	return out
}

// covered reports whether the words of lines cover half of box.
func covered(box image.Rectangle, lines []Line) bool {
	n := 0
	for _, l := range lines {
		if !l.Box.Overlaps(box) {
			continue
		}
		for _, w := range l.Words {
			if o := w.Box.Intersect(box); o.Dy()*2 >= min(w.Box.Dy(), box.Dy()) {
				n += o.Dx()
			}
		}
	}
	return n*2 > box.Dx()
}
