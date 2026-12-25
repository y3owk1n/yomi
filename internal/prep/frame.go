package prep

import "image"

const (
	// frameEdge is the least difference in luma between a frame's edge and the
	// background inside it. frameSame is the most between two of its sides.
	frameEdge = 32
	frameSame = 40
	// frameMin is the least height of a frame's inside, in pixels.
	frameMin = 6
)

// Frame returns the inside of the frame drawn close around the line whose ink
// is ink, or an empty rectangle when there is none. A frame is the border of a
// tag, or the edge of a fill, as behind selected text. It has four sides of about
// one luma, each at most the ink's height away from the ink, and a clear margin
// just inside its top and bottom. Without that margin heavy letters, which can
// cover more than their background does, look like a fill. It is also wider than
// it is tall. A square one is an icon, such as a box with a mark in it.
func Frame(img *image.RGBA, ink image.Rectangle) image.Rectangle {
	none := image.Rectangle{}
	ink = ink.Intersect(img.Rect)
	d := ink.Dy()
	if d < frameMin || ink.Dx() < frameMin {
		return none
	}
	reach := ink.Inset(-d).Intersect(img.Rect)
	luma := func(x, y int) int {
		p := img.Pix[(y-img.Rect.Min.Y)*img.Stride+(x-img.Rect.Min.X)*4:]
		return (299*int(p[0]) + 587*int(p[1]) + 114*int(p[2])) / 1000
	}
	// The background is the commonest luma of the ink's box. A dozen rows of a
	// few hundred pixels tell.
	var hist [256]int
	bg := 0
	for y := ink.Min.Y; y < ink.Max.Y; y += max(1, d/12) {
		for x := ink.Min.X; x < ink.Max.X; x += max(1, ink.Dx()/256) {
			v := luma(x, y)
			if hist[v]++; hist[v] > hist[bg] {
				bg = v
			}
		}
	}
	// edge returns the mean luma of n pixels, from (x, y) in steps of (dx, dy),
	// and whether under one in twenty of them is background.
	edge := func(x, y, dx, dy, n int) (int, bool) {
		sum, miss := 0, 0
		for range n {
			v := luma(x, y)
			if absInt(v-bg) < frameEdge {
				if miss++; miss*20 > n {
					return 0, false
				}
			}
			sum += v
			x, y = x+dx, y+dy
		}
		return sum / n, true
	}

	// The ends of the ink can hold a border's round corners.
	in := min(d, ink.Dx()) / 4
	top := ink.Min.Y + d/4
	side, ok := 0, false
	for ; top > reach.Min.Y && !ok; top-- {
		side, ok = edge(ink.Min.X+in, top-1, 1, 0, ink.Dx()-2*in)
	}
	if !ok {
		return none
	}
	top++
	same := func(x, y, dx, dy, n int) bool {
		v, ok := edge(x, y, dx, dy, n)
		return ok && absInt(v-side) <= frameSame
	}
	bottom := ink.Max.Y - d/4
	for bottom < reach.Max.Y && !same(ink.Min.X+in, bottom, 1, 0, ink.Dx()-2*in) {
		bottom++
	}
	if bottom == reach.Max.Y || bottom-top < frameMin {
		return none
	}

	// The left and right sides are looked for from the outside in, since a
	// letter's stem can be as tall. They can stop short of a round corner.
	c := (bottom - top) * 3 / 20
	inward := func(x, dx, n int) (int, bool) {
		seen := false
		for range n {
			is := same(x, top+c, 0, 1, bottom-top-2*c)
			if seen && !is {
				return x, true
			}
			seen = seen || is
			x += dx
		}
		return 0, false
	}
	half := min(d, ink.Dx()) / 2
	left, ok1 := inward(reach.Min.X, 1, ink.Min.X+half-reach.Min.X)
	right, ok2 := inward(reach.Max.X-1, -1, reach.Max.X-ink.Max.X+half)
	if !ok1 || !ok2 || (right+1-left)*4 < (bottom-top)*5 {
		return none
	}
	for _, y := range [2]int{top + 1, bottom - 2} {
		n := 0
		for x := left; x <= right; x++ {
			if absInt(luma(x, y)-bg) < frameEdge {
				n++
			}
		}
		if n*10 < (right+1-left)*9 {
			return none
		}
	}
	return image.Rect(left, top, right+1, bottom)
}

// roundCorners gives the background to the pixels of g, rows w long, that a
// frame's round corners leave inside in: from each corner, the run of other
// pixels at the side of each row, until a row has none.
func roundCorners(g []uint8, w int, in image.Rectangle, bg int32) {
	half := min(in.Dx(), in.Dy()) / 2
	for _, x0 := range [2][2]int{{in.Min.X, 1}, {in.Max.X - 1, -1}} {
		for _, y0 := range [2][2]int{{in.Min.Y, 1}, {in.Max.Y - 1, -1}} {
			for i := range half {
				row := (y0[0] + i*y0[1]) * w
				n := 0
				for n < half && abs32(int32(g[row+x0[0]+n*x0[1]])-bg) >= frameEdge/2 {
					g[row+x0[0]+n*x0[1]] = uint8(bg)
					n++
				}
				if n == 0 {
					break
				}
			}
		}
	}
}
