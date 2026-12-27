package linefind

const (
	// slopeBlock is the side of the blocks that a frame's backgrounds are measured
	// in, in logical pixels.
	slopeBlock = 8
	// slopeSpread is the most that a block with nothing on it varies, and slopeStep
	// the most between two such blocks side by side.
	slopeSpread = 12
	slopeStep   = 8
	// slopeBlocks is the least number of blocks in a background, and slopeRange the
	// least change in luma over it, for it to be a gradient. In one, under slopeFlat
	// percent of the blocks are within slopeNear of the commonest luma. More are in
	// a flat page with a shadow on it.
	slopeBlocks = 40
	slopeRange  = 24
	slopeNear   = 3
	slopeFlat   = 35
	// slopeReach is how many blocks a gradient is followed behind text, or across the
	// page's luma, and slopeHoles the most of the page in its box, in percent.
	slopeReach = 12
	slopeHoles = 15
)

// slopes are the gradients in a frame, measured in blocks.
type slopes struct {
	w, h int
	luma []int16 // of the background in each block
	area []int32 // the background of each block, or 0
	to   []int   // the luma that each background is given, or -1 for one not a gradient
}

// findSlopes returns the gradients of l, a frame's luma, or nil when it has none.
func findSlopes(l []uint8, w, h int) *slopes {
	s := &slopes{w: w / slopeBlock, h: h / slopeBlock}
	plain := s.plain(l, w)
	if !s.join(plain) {
		return nil
	}
	s.fill(plain)
	return s
}

// plain returns the mean luma of each block of l that has nothing on it, and -1
// for the others.
func (s *slopes) plain(l []uint8, w int) []int16 {
	mean := make([]int16, s.w*s.h)
	bands(s.h, func(y0, y1 int) {
		for by := y0; by < y1; by++ {
			for bx := range s.w {
				lo, hi, sum := uint8(255), uint8(0), 0
				for y := 1; y < slopeBlock; y += 2 {
					row := l[(by*slopeBlock+y)*w+bx*slopeBlock:]
					for x := y / 2 % 2; x < slopeBlock; x += 2 {
						lo, hi, sum = min(lo, row[x]), max(hi, row[x]), sum+int(row[x])
					}
				}
				mean[by*s.w+bx] = -1
				if hi-lo <= slopeSpread {
					mean[by*s.w+bx] = int16(sum / (slopeBlock * slopeBlock / 4))
				}
			}
		}
	})
	return mean
}

// join joins the plain blocks into backgrounds and reports whether one is a
// gradient. The strokes of large letters make areas too small to be one.
func (s *slopes) join(plain []int16) bool {
	s.area, s.to = make([]int32, len(plain)), []int{-1}
	found := false
	var blocks []int
	for i := range plain {
		if plain[i] < 0 || s.area[i] != 0 {
			continue
		}
		id := int32(len(s.to))
		s.area[i], blocks = id, append(blocks[:0], i)
		var hist [256]int
		for k := 0; k < len(blocks); k++ {
			at := blocks[k]
			hist[plain[at]]++
			visit := func(n int) {
				if plain[n] >= 0 && s.area[n] == 0 && absInt(int(plain[n]-plain[at])) <= slopeStep {
					s.area[n] = id
					blocks = append(blocks, n)
				}
			}
			x := at % s.w
			if x > 0 {
				visit(at - 1)
			}
			if x < s.w-1 {
				visit(at + 1)
			}
			if at >= s.w {
				visit(at - s.w)
			}
			if at+s.w < len(plain) {
				visit(at + s.w)
			}
		}
		if len(blocks) < slopeBlocks {
			for _, at := range blocks {
				s.area[at] = -1
			}
			continue
		}
		to := middle(&hist, len(blocks))
		found = found || to >= 0
		s.to = append(s.to, to)
		if page := commonest(&hist); to < 0 && hist[page]*100 >= slopeFlat*len(blocks) {
			found = s.across(plain, blocks, int16(page)) || found
		}
	}
	return found
}

// across finds the gradients in blocks, an area that is mostly a flat page, and reports
// whether there is one. A gradient that starts darker than the page and ends lighter has
// the page's luma on the way, and joins it there. A shadow does not cross that luma.
func (s *slopes) across(plain []int16, blocks []int, page int16) bool {
	found := false
	area := s.area[blocks[0]]
	var in []int
	for _, i := range blocks {
		if plain[i] == page || s.area[i] != area {
			continue
		}
		id := int32(len(s.to))
		s.area[i], in = id, append(in[:0], i)
		var hist [256]int
		crosses := false
		for k := 0; k < len(in); k++ {
			at := in[k]
			hist[plain[at]]++
			if plain[at] == page {
				continue
			}
			x, y := at%s.w, at/s.w
			for _, d := range [4][2]int{{-1, x}, {1, s.w - 1 - x}, {-s.w, y}, {s.w, s.h - 1 - y}} {
				n, over := past(plain, at, d[0], d[1], page)
				crosses = crosses || over
				for b := at + d[0]; n > 0; b, n = b+d[0], n-1 {
					if s.area[b] == area {
						s.area[b], in = id, append(in, b)
					}
				}
			}
		}
		to := -1
		if crosses && len(in) >= slopeBlocks && s.solid(plain, in, page) {
			to = middle(&hist, len(in))
		}
		found = found || to >= 0
		s.to = append(s.to, to)
	}
	return found
}

// past returns how many blocks a gradient goes on from the block at, step by step for up
// to most blocks, to the next one not of the page's luma. over reports whether the page's
// luma is between the two, and only then may blocks of it be.
func past(plain []int16, at, step, most int, page int16) (n int, over bool) {
	for n = 1; n <= min(most, slopeReach); n++ {
		v := plain[at+n*step]
		if v == page {
			continue
		}
		over = (plain[at] < page) != (v < page)
		if v < 0 || absInt(int(v-plain[at])) > slopeStep || n > 1 && !over {
			break
		}
		return n, over
	}
	return 0, false
}

// solid reports whether the box around the blocks of in has nearly none of the page
// in it besides them, as a banner's has. Dark parts all over a page do.
func (s *slopes) solid(plain []int16, in []int, page int16) bool {
	x0, y0, x1, y1 := s.w, s.h, 0, 0
	for _, i := range in {
		x0, y0, x1, y1 = min(x0, i%s.w), min(y0, i/s.w), max(x1, i%s.w+1), max(y1, i/s.w+1)
	}
	n := 0
	for y := y0; y < y1; y++ {
		for i := y*s.w + x0; i < y*s.w+x1; i++ {
			if plain[i] == page && s.area[i] != s.area[in[0]] {
				n++
			}
		}
	}
	return n*100 <= slopeHoles*(x1-x0)*(y1-y0)
}

// middle returns the luma halfway along a gradient whose n blocks have the lumas
// of hist, or -1 when they are those of a flat background.
func middle(hist *[256]int, n int) int {
	lo, hi := 0, 255
	for hist[lo] == 0 {
		lo++
	}
	for hist[hi] == 0 {
		hi--
	}
	most, near := commonest(hist), 0
	for v := max(0, most-slopeNear); v <= min(255, most+slopeNear); v++ {
		near += hist[v]
	}
	if hi-lo < slopeRange || near*100 >= slopeFlat*n {
		return -1
	}
	return (lo + hi) / 2
}

// fill gives each block with something on it the background of the plain blocks on
// two opposite sides of it, when both are of one.
func (s *slopes) fill(plain []int16) {
	s.luma = make([]int16, len(plain))
	behind := make([]int32, len(plain))
	look := func(at, step, n int) int {
		for k := 1; k <= min(n, slopeReach); k++ {
			if s.area[at+k*step] > 0 {
				return k
			}
		}
		return 0
	}
	bands(s.h, func(y0, y1 int) {
		for at := y0 * s.w; at < y1*s.w; at++ {
			if s.area[at] > 0 {
				s.luma[at], behind[at] = plain[at], s.area[at]
				continue
			}
			x, y := at%s.w, at/s.w
			for _, d := range [2][3]int{{s.w, y, s.h - 1 - y}, {1, x, s.w - 1 - x}} {
				a, b := look(at, -d[0], d[1]), look(at, d[0], d[2])
				from, till := at-a*d[0], at+b*d[0]
				if a > 0 && b > 0 && s.area[from] == s.area[till] {
					s.luma[at] = int16((int(plain[from])*b + int(plain[till])*a) / (a + b))
					behind[at] = s.area[from]
					break
				}
			}
		}
	})
	s.area = behind
}

// level takes the gradients out of l, a frame's luma in rows w long, so that each
// has one luma.
func (s *slopes) level(l []uint8, w int) {
	bands(s.h, func(y0, y1 int) {
		for by := y0; by < y1; by++ {
			for bx := range s.w {
				at := by*s.w + bx
				to := s.to[s.area[at]]
				if to < 0 {
					continue
				}
				dx, dy := s.rise(at, 1, bx, s.w), s.rise(at, s.w, by, s.h)
				for y := range slopeBlock {
					row := l[(by*slopeBlock+y)*w+bx*slopeBlock:][:slopeBlock]
					// What to add at the row's first pixel, half a pixel in.
					add := float32(to) + 0.5 - float32(s.luma[at]) - dy*(float32(y)-(slopeBlock-1)/2.0) + dx*(slopeBlock-1)/2.0
					for x, v := range row {
						row[x] = uint8(min(255, max(0, float32(v)+add-dx*float32(x))))
					}
				}
			}
		}
	})
}

// rise returns how much a gradient's luma goes up per pixel across the block at,
// from the blocks step before and after it. The block is number i of n that way.
func (s *slopes) rise(at, step, i, n int) float32 {
	a, b := at, at
	if i > 0 && s.area[at-step] == s.area[at] {
		a -= step
	}
	if i < n-1 && s.area[at+step] == s.area[at] {
		b += step
	}
	if a == b {
		return 0
	}
	return float32(s.luma[b]-s.luma[a]) / float32((b-a)/step*slopeBlock)
}
