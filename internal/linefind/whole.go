package linefind

import (
	"image"
	"slices"
	"sync"
)

// Whole is a line of large type that Find also returned in pieces.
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
)

// wholes returns the lines of large type that lines has in pieces. The finder can
// take the wide strokes of large type for background, and then it returns a word
// as several lines that overlap. Rows of text do not overlap. On a smaller frame
// the strokes are as thin as those of small type, so wholes shrinks the region
// around such pieces and finds its line again.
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
				if !seen[j] && r.Overlaps(ink) {
					ink, pieces, grew, seen[j] = ink.Union(r), append(pieces, j), true, true
				}
			}
		}
		if len(pieces) > 1 && ink.Dy() >= wholeMinH && ink.Dy() <= wholeMaxH && ink.Dx() >= ink.Dy() {
			out = append(out, Whole{Box{Ink: ink}, pieces})
		}
	}
	var wg sync.WaitGroup
	for i := range out {
		wg.Go(func() {
			ink := out[i].Ink
			if !quiet(l, w, h, ink, inks, p.QuietRing) {
				return
			}
			for k := 2; k <= shrinkMost && ink.Dy()/k >= shrunkH; k++ {
				if b, ok := findShrunk(l, w, h, p, ink, k); ok {
					out[i].Box = b
					return
				}
			}
		})
	}
	wg.Wait()
	return slices.DeleteFunc(out, func(w Whole) bool { return w.Crop.Empty() })
}

// findShrunk finds the line that covers ink on a frame k times smaller.
func findShrunk(l []uint8, w, h int, p Params, ink image.Rectangle, k int) (Box, bool) {
	r := ink.Inset(-ink.Dy() / 2).Intersect(image.Rect(0, 0, w, h))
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
