package linefind

import (
	"bytes"
	"image"
	"math"
	"runtime"
	"sync"
)

func lum(p []uint8) int { return (299*int(p[0]) + 587*int(p[1]) + 114*int(p[2])) / 1000 }

// luma1x returns the frame's luma at one pixel per logical pixel, box
// filtering by k when scale is a whole k >= 2, and area resampling when it
// falls between.
func luma1x(img *image.RGBA, scale float64) ([]uint8, int, int) {
	r := math.Round(scale)
	if math.Abs(scale-r) > 0.01 {
		return lumaScaled(img, scale)
	}
	k := max(1, int(r))
	b := img.Rect
	w, h := b.Dx()/k, b.Dy()/k
	out := planes.get(w * h)
	bands(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			o := out[y*w : y*w+w]
			switch k {
			case 1:
				row := img.Pix[y*img.Stride : y*img.Stride+w*4]
				for x := range o {
					o[x] = uint8(lum(row[x*4 : x*4+3]))
				}
			case 2:
				r0 := img.Pix[2*y*img.Stride : 2*y*img.Stride+w*8]
				r1 := img.Pix[(2*y+1)*img.Stride : (2*y+1)*img.Stride+w*8]
				for x := range o {
					i := x * 8
					o[x] = uint8((lum(r0[i:i+3]) + lum(r0[i+4:i+7]) + lum(r1[i:i+3]) + lum(r1[i+4:i+7])) / 4)
				}
			default:
				for x := range o {
					sum := 0
					for dy := 0; dy < k; dy++ {
						row := img.Pix[(y*k+dy)*img.Stride:]
						for dx := 0; dx < k; dx++ {
							sum += lum(row[(x*k+dx)*4:])
						}
					}
					o[x] = uint8(sum / (k * k))
				}
			}
		}
	})
	return out, w, h
}

// tap is one frame pixel's share of an output pixel.
type tap struct {
	i int
	w float32
}

// taps returns, for each of n output pixels scale frame pixels wide, the
// frame pixels it covers, each with the fraction of the output pixel it makes
// up.
func taps(n, src int, scale float64) [][]tap {
	t := make([][]tap, n)
	for o := range t {
		lo, hi := float64(o)*scale, float64(o+1)*scale
		for i := int(lo); float64(i) < hi && i < src; i++ {
			c := math.Min(hi, float64(i+1)) - math.Max(lo, float64(i))
			t[o] = append(t[o], tap{i, float32(c / scale)})
		}
	}
	return t
}

// lumaScaled returns the frame's luma at one pixel per logical pixel for a
// fractional scale, each pixel the mean of the frame area it covers.
func lumaScaled(img *image.RGBA, scale float64) ([]uint8, int, int) {
	sw, sh := img.Rect.Dx(), img.Rect.Dy()
	w, h := int(float64(sw)/scale), int(float64(sh)/scale)
	xt, yt := taps(w, sw, scale), taps(h, sh, scale)
	rows := make([]float32, w*sh)
	bands(sh, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			src, o := img.Pix[y*img.Stride:], rows[y*w:y*w+w]
			for x, t := range xt {
				var v float32
				for _, p := range t {
					v += p.w * float32(lum(src[p.i*4:]))
				}
				o[x] = v
			}
		}
	})
	out := planes.get(w * h)
	bands(h, func(y0, y1 int) {
		acc := make([]float32, w)
		for y := y0; y < y1; y++ {
			clear(acc)
			for _, p := range yt[y] {
				for x, v := range rows[p.i*w : p.i*w+w] {
					acc[x] += p.w * v
				}
			}
			o := out[y*w : y*w+w]
			for x, v := range acc {
				o[x] = uint8(v + 0.5)
			}
		}
	})
	return out, w, h
}

// tint is how much bluer than red p is, from 0 to 255, with a grey at 128.
func tint(p []uint8) uint8 { return uint8((255 + int(p[2]) - int(p[0]) + 1) / 2) }

// tint1x returns the frame's tint at one pixel per logical pixel, each the
// mean of one frame pixel from every frame row it covers.
func tint1x(img *image.RGBA, scale float64, w, h int) []uint8 {
	out := planes.get(w * h)
	bands(h, func(y0, y1 int) {
		sum := make([]int, w)
		for y := y0; y < y1; y++ {
			clear(sum)
			r0 := int(float64(y) * scale)
			r1 := max(r0+1, int(float64(y+1)*scale))
			for r := r0; r < r1; r++ {
				row := img.Pix[r*img.Stride:]
				for x := range sum {
					sum[x] += int(tint(row[int(float64(x)*scale+float64(r-r0))*4:]))
				}
			}
			for x, v := range sum {
				out[y*w+x] = uint8(v / (r1 - r0))
			}
		}
	})
	return out
}

// Tint returns the region r of img, in frame pixels, with each pixel's tint
// as its grey.
func Tint(img *image.RGBA, r image.Rectangle) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := range r.Dy() {
		src, dst := img.Pix[img.PixOffset(r.Min.X, r.Min.Y+y):], out.Pix[y*out.Stride:]
		for x := range r.Dx() {
			v := tint(src[x*4:])
			dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = v, v, v, 255
		}
	}
	return out
}

func absInt(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// buffers holds the frame-sized slices one read leaves for the next, since a
// read of a large frame would otherwise allocate tens of megabytes.
type buffers[T any] struct{ pool sync.Pool }

var (
	planes buffers[uint8]
	masks  buffers[bool]
)

// get returns n values, which hold what their last use left in them.
func (b *buffers[T]) get(n int) []T {
	if s, ok := b.pool.Get().(*[]T); ok && cap(*s) >= n {
		return (*s)[:n]
	}
	return make([]T, n)
}

func (b *buffers[T]) put(s []T) { b.pool.Put(&s) }

// bands runs fn over [0, n) split into one band per CPU, in parallel.
func bands(n int, fn func(lo, hi int)) {
	k := min(runtime.NumCPU(), max(1, n/16))
	var wg sync.WaitGroup
	for i := range k {
		lo, hi := n*i/k, n*(i+1)/k
		wg.Go(func() { fn(lo, hi) })
	}
	wg.Wait()
}

// flatRun is how long a run of near-equal luma must be to count as
// background, and flatSpread how far its values may spread.
const (
	flatRun    = 6
	flatSpread = 6
	// stemWidth is the narrowest ink a tall vertical run sits in for it to
	// count as a glyph's stroke and not a border.
	stemWidth = 3
	// strokeRun is the longest even run that can still be the inside of a
	// glyph's stroke: three flat runs, past a 26 px bold figure's 6.
	strokeRun = 3 * flatRun
	// secondShare is how long a second background's longest run is, at least, as a
	// share of the row's longest. At half, three evaluation sets read a little worse.
	secondShare = 0.75
)

// flatRow is a run of near-equal luma in a row, from s up to e.
type flatRow struct{ s, e, level int }

// rowScratch holds what edges reuses from row to row.
type rowScratch struct {
	flat        []bool
	left, right []int
	runs        []flatRow
}

var rowPool = sync.Pool{New: func() any { return &rowScratch{} }}

// edges marks ink: per row, runs of at least flatRun pixels within
// flatSpread of each other are background, and any other pixel that differs
// by more than p.Edge from the nearest background on each side that has one
// is ink. Then it clears straight runs of at least RunMax (horizontal) or
// RunMaxV (vertical) marked pixels, which rules, borders and outlines make
// and glyphs at text sizes do not. Rows, then columns, run in parallel bands.
// With strokes set, as refind sets it, a short run whose level does not
// persist down its column is ink too. The caller puts the marks back in masks.
func edges(l []uint8, w, h int, p Params, strokes bool) []bool {
	e, cleared := masks.get(w*h), masks.get(w*h)
	defer masks.put(cleared)
	clear(e)
	clear(cleared)
	bands(h, func(y0, y1 int) {
		s := rowPool.Get().(*rowScratch)
		if len(s.flat) < w {
			s.flat, s.left, s.right = make([]bool, w), make([]int, w), make([]int, w)
		}
		flat, left, right, runs := s.flat[:w], s.left[:w], s.right[:w], s.runs
		defer func() {
			s.runs = runs
			rowPool.Put(s)
		}()
		for y := y0; y < y1; y++ {
			row := l[y*w : y*w+w]
			// A row the same as the one above, as in blank space, marks the same.
			// With strokes set, a mark depends on the rows around it too.
			if y > y0 && !strokes && bytes.Equal(row, l[(y-1)*w:y*w]) {
				copy(e[y*w:y*w+w], e[(y-1)*w:y*w])
				copy(cleared[y*w:y*w+w], cleared[(y-1)*w:y*w])
				continue
			}
			clear(flat)
			allFlat := true
			runs = runs[:0]
			for x := 0; x < w; {
				lo, hi, s := row[x], row[x], x
				for x < w && max(hi, row[x])-min(lo, row[x]) <= flatSpread {
					lo, hi = min(lo, row[x]), max(hi, row[x])
					x++
				}
				if x-s >= flatRun {
					runs = append(runs, flatRow{s, x, (int(lo) + int(hi)) / 2})
				} else {
					allFlat = false
				}
				if x == s {
					x++
				}
			}
			// A row of background alone marks nothing.
			if allFlat && len(runs) == 1 {
				continue
			}
			// A run is background when it is at the level of the row's longest
			// run or too long to be a stroke. A row can have a second background,
			// as in a window beside a page a little wider than it.
			var bg flatRow
			for _, r := range runs {
				if r.e-r.s > bg.e-bg.s {
					bg = r
				}
			}
			second := bg
			longest := int(secondShare * float64(bg.e-bg.s))
			for _, r := range runs {
				if r.e-r.s >= longest && absInt(r.level-bg.level) > p.Edge {
					second, longest = r, r.e-r.s
				}
			}
			ground := func(k int) bool {
				return k >= 0 && k < len(runs) &&
					(min(absInt(runs[k].level-bg.level), absInt(runs[k].level-second.level)) <= p.Edge || runs[k].e-runs[k].s > strokeRun)
			}
			for k, r := range runs {
				// The tops of a row of bold glyphs set without spaces, as Thai is,
				// are flat runs at the ink's level, a few rows deep, between gaps
				// too narrow to be runs. Taken for background, they make the gaps
				// ink, which joins the row into one blob. Background persists
				// down its column, and a stroke does not.
				if strokes && r.e-r.s <= strokeRun && !persists(l, w, h, (r.s+r.e)/2, y, r.level) {
					continue
				}
				// A short run whose level differs from the runs on both sides,
				// which agree with each other and are background, is the inside
				// of a stroke too wide to be anything but even, as in large bold
				// text. It is ink, not background. Two strokes beside a gap too
				// wide to be a run do not make the gap a stroke.
				if r.e-r.s <= strokeRun && ground(k-1) && ground(k+1) &&
					absInt(r.level-runs[k-1].level) > p.Edge &&
					absInt(r.level-runs[k+1].level) > p.Edge &&
					absInt(runs[k-1].level-runs[k+1].level) <= p.Edge {
					continue
				}
				for i := r.s; i < r.e; i++ {
					flat[i] = true
				}
			}
			last := -1
			for x := range w {
				if flat[x] {
					last = int(row[x])
				}
				left[x] = last
			}
			last = -1
			for x := w - 1; x >= 0; x-- {
				if flat[x] {
					last = int(row[x])
				}
				right[x] = last
			}
			er := e[y*w : y*w+w]
			for x := range w {
				if flat[x] {
					continue
				}
				v := int(row[x])
				dl := left[x] < 0 || absInt(v-left[x]) > p.Edge
				dr := right[x] < 0 || absInt(v-right[x]) > p.Edge
				if dl && dr && (left[x] >= 0 || right[x] >= 0) {
					er[x] = true
				}
			}
			for x := 0; x < w; {
				if !er[x] {
					x++
					continue
				}
				s := x
				for x < w && er[x] {
					x++
				}
				if x-s >= p.RunMax {
					for i := s; i < x; i++ {
						cleared[y*w+i] = true
					}
				}
			}
		}
	})
	// The column pass walks the rows top to bottom with a count per column of
	// the marked run it is in, so it reads memory in order.
	bands(w, func(x0, x1 int) {
		run := make([]int, x1-x0)
		end := func(x, y int) {
			if n := run[x-x0]; n >= p.RunMaxV && !stem(e, w, x, y-n, y) {
				for i := y - n; i < y; i++ {
					cleared[i*w+x] = true
				}
			}
			run[x-x0] = 0
		}
		for y := range h {
			er := e[y*w+x0 : y*w+x1]
			for i, m := range er {
				if m {
					run[i]++
				} else if run[i] > 0 {
					end(x0+i, y)
				}
			}
		}
		for x := x0; x < x1; x++ {
			end(x, h)
		}
	})
	bands(h, func(y0, y1 int) {
		for i, c := range cleared[y0*w : y1*w] {
			if c {
				e[y0*w+i] = false
			}
		}
	})
	bridge(e, cleared, l, w, h, p.Edge)
	return e
}

// persistRows is how many rows a flat run's level must hold down its column
// for persists to call it background, and persistSpread how far it may drift.
const (
	persistRows   = 12
	persistSpread = 20
)

// persists reports whether column x holds within persistSpread of level for
// persistRows rows through row y.
func persists(l []uint8, w, h, x, y, level int) bool {
	k := 1
	for i := y - 1; i >= 0 && k < persistRows && absInt(int(l[i*w+x])-level) <= persistSpread; i-- {
		k++
	}
	for i := y + 1; i < h && k < persistRows && absInt(int(l[i*w+x])-level) <= persistSpread; i++ {
		k++
	}
	return k >= persistRows
}

// bridgeInk is the tallest stroke on either side of a cut that bridge
// joins, half a body glyph at one pixel per point.
const bridgeInk = 8

// bridge marks the pixels of a cut one row deep through body text: an
// unmarked pixel the row pass did not clear, between marked strokes of at
// most bridgeInk rows directly above and below, within edge of both their
// lumas. A flat run at the text's own level, as the crossbar of an e at body
// sizes, is background to the row pass, and every stroke beside it compares
// against it and goes unmarked, which cuts the row's glyphs in two.
func bridge(e, cleared []bool, l []uint8, w, h, edge int) {
	stroke := func(x, y, dy int) int {
		n := 0
		for ; y >= 0 && y < h && e[y*w+x] && n <= bridgeInk; y += dy {
			n++
		}
		return n
	}
	var mu sync.Mutex
	var cuts []int // marked at the end, since stroke reads e
	bands(h, func(y0, y1 int) {
		var found []int
		for y := max(y0, 1); y < min(y1, h-1); y++ {
			up, row, down := e[(y-1)*w:y*w], e[y*w:(y+1)*w], e[(y+1)*w:(y+2)*w]
			for x, marked := range row {
				i := y*w + x
				if !up[x] || !down[x] || marked || cleared[i] {
					continue
				}
				v := int(l[i])
				if absInt(v-int(l[i-w])) <= edge && absInt(v-int(l[i+w])) <= edge &&
					stroke(x, y-1, -1) <= bridgeInk && stroke(x, y+1, 1) <= bridgeInk {
					found = append(found, i)
				}
			}
		}
		mu.Lock()
		cuts = append(cuts, found...)
		mu.Unlock()
	})
	for _, i := range cuts {
		e[i] = true
	}
}

// stem reports whether the marked run in column x from row y0 up to y1 is a
// glyph's stroke rather than a border: at least half its rows sit in ink at
// least stemWidth wide, as the stem of large bold text does. A border or the
// side of a field is one or two pixels wide.
func stem(e []bool, w, x, y0, y1 int) bool {
	wide := 0
	for y := y0; y < y1; y++ {
		row := e[y*w : y*w+w]
		a, b := x, x
		for a > 0 && row[a-1] {
			a--
		}
		for b+1 < w && row[b+1] {
			b++
		}
		if b-a+1 >= stemWidth {
			wide++
		}
	}
	return wide*2 >= y1-y0
}
