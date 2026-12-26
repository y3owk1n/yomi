// Package nn runs the recognizer network: convolutions with batch norm folded
// in, depthwise and pointwise layers, and line-context steps, in plain Go.
package nn

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"strings"
	"sync"
)

// layer is one step of the network as export.py writes it: a convolution
// with batch norm folded in, or a line-context step.
type layer struct {
	Op                     string `json:"op"`
	Cin, Cout, Groups      int
	Kh, Kw, Sh, Sw, Ph, Pw int
	Dh, Dw                 int
	Relu                   bool
	C                      int
	WOff                   int `json:"w"`
	BOff                   int `json:"b"`
	Rank, Classes          int // gated head: projection rank and character count
	PWOff                  int `json:"proj_w"`
	PBOff                  int `json:"proj_b"`
	CWOff                  int `json:"char_w"`
	CBOff                  int `json:"char_b"`
	pb, cw, cb             []float32
	w, b                   []float32
	wt                     []float32 // pointwise weights in tiles of 4 output channels: [co/4][ci][4]
	pwt                    []float32 // gated projection weights, tiled as wt
}

// Model is a loaded recognizer.
type Model struct {
	Height   int    `json:"height"`
	Stride   int    `json:"stride"`
	Alphabet string `json:"alphabet"`
	// Family names the scripts a recognizer reads. Labels names a router's
	// classes, the families it tells apart.
	Family string   `json:"family"`
	Labels []string `json:"labels"`
	// DType is how weights.bin stores each weight: "f16", IEEE half
	// precision, or float32 when empty.
	DType  string `json:"dtype"`
	Layers []layer
	// Twin gives the class each class of a gated head is easily taken for, 0 for none.
	// It is nil if no class has one.
	Twin []uint16 `json:"-"`
	// skip holds the classes Steps never picks.
	skip []int
}

// Without returns m reading every character but those of letters. The weights
// are shared. m must not have a gated head.
func (m *Model) Without(letters string) *Model {
	n := *m
	n.skip = nil
	for i, r := range []rune(m.Alphabet) {
		if strings.ContainsRune(letters, r) {
			n.skip = append(n.skip, i+1)
		}
	}
	return &n
}

// Load reads model.json and weights.bin from fsys. It returns an error for a
// model whose layers do not fit each other or the weights.
func Load(fsys fs.FS) (*Model, error) {
	raw, err := fs.ReadFile(fsys, "model.json")
	if err != nil {
		return nil, err
	}
	var m Model
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("model.json: %w", err)
	}
	bin, err := fs.ReadFile(fsys, "weights.bin")
	if err != nil {
		return nil, err
	}
	size := 4
	switch m.DType {
	case "":
	case "f16":
		size = 2
	default:
		return nil, fmt.Errorf("model.json: unknown dtype %q", m.DType)
	}
	if err := m.check(len(bin) / size); err != nil {
		return nil, fmt.Errorf("model.json: %w", err)
	}
	for i := range m.Layers {
		l := &m.Layers[i]
		// weights returns n weights from the one at off. Each layer decodes its
		// own, so none stay in memory in a layout no kernel reads.
		weights := func(off, n int) []float32 {
			f := make([]float32, n)
			for i := range f {
				if at := bin[(off+i)*size:]; size == 2 {
					f[i] = halfToFloat(binary.LittleEndian.Uint16(at))
				} else {
					f[i] = math.Float32frombits(binary.LittleEndian.Uint32(at))
				}
			}
			return f
		}
		switch l.Op {
		case "conv":
			l.w, l.b = weights(l.WOff, l.Cout*(l.Cin/l.Groups)*l.Kh*l.Kw), weights(l.BOff, l.Cout)
			if l.pointwise() {
				l.wt, l.w = tile4(l.w, l.Cout, l.Cin), nil
			}
		case "linectx":
			l.w, l.b = transpose(weights(l.WOff, l.C*l.C), l.C), weights(l.BOff, l.C)
		case "gated":
			l.w, l.b = weights(l.WOff, l.C), weights(l.BOff, 1)
			l.cw, l.cb = weights(l.CWOff, l.Classes*l.Rank), weights(l.CBOff, l.Classes)
			l.pwt, l.pb = tile4(weights(l.PWOff, l.Rank*l.C), l.Rank, l.C), weights(l.PBOff, l.Rank)
		}
	}
	return &m, nil
}

// pointwise reports whether l is a 1x1 convolution, which reads its weights
// from wt and not w.
func (l *layer) pointwise() bool {
	return l.Kh == 1 && l.Kw == 1 && l.Groups == 1 && l.Sh == 1 && l.Sw == 1
}

// halfToFloat widens an IEEE 754 half-precision number.
func halfToFloat(h uint16) float32 {
	sign := uint32(h>>15) << 31
	exp := uint32(h>>10) & 0x1f
	frac := uint32(h) & 0x3ff
	switch {
	case exp == 0 && frac == 0:
		return math.Float32frombits(sign)
	case exp == 0: // subnormal: normalize it
		e := uint32(127 - 15 + 1)
		for frac&0x400 == 0 {
			frac <<= 1
			e--
		}
		return math.Float32frombits(sign | e<<23 | (frac&0x3ff)<<13)
	case exp == 0x1f:
		return math.Float32frombits(sign | 0xff<<23 | frac<<13)
	}
	return math.Float32frombits(sign | (exp+127-15)<<23 | frac<<13)
}

// tensor is channel-major: data[c*h*w + y*w + x].
type tensor struct {
	c, h, w int
	data    []float32
}

// scratch holds the buffers one forward pass reuses. a and b take the layers'
// outputs in turn, and the rest belong to one step each.
type scratch struct {
	a, b, wide, tile, planes []float32
	line                     []float32
	open, proj, rows, logits []float32
	taps                     []int
}

var pool = sync.Pool{New: func() any { return &scratch{} }}

// get returns n floats of which. They hold what the last use left in them.
func (s *scratch) get(which *[]float32, n int) []float32 {
	if cap(*which) < n {
		*which = make([]float32, n)
	}
	return (*which)[:n]
}

// Forward runs the network on an ink map of Height rows and returns the
// logits, T rows of len(Alphabet)+1 classes, T = width / Stride.
func (m *Model) Forward(in []float32, w int) ([]float32, int, int) {
	s := pool.Get().(*scratch)
	defer pool.Put(s)
	x := m.run(in, w, s, len(m.Layers))
	// x is (classes, 1, T): return it as T rows of classes.
	t, c := x.w, x.c
	out := make([]float32, t*c)
	for k := range c {
		for j := range t {
			out[j*c+k] = x.data[k*t+j]
		}
	}
	return out, t, c
}

// Step is one time step's most likely class (0 is the CTC blank) and its
// probability.
type Step struct {
	Class int
	Prob  float32
	// Lead is how far the logit of Class is above its twin's, if it has one.
	Lead float32
}

// Steps runs the network and returns each time step's most likely class. A
// gated head computes character logits only at the steps its blank logit
// leaves open.
func (m *Model) Steps(in []float32, w int) []Step {
	s := pool.Get().(*scratch)
	defer pool.Put(s)
	last := &m.Layers[len(m.Layers)-1]
	if last.Op != "gated" {
		// x is (classes, 1, T). Walking it a class row at a time reads memory
		// in order, where a step's logits lie T apart.
		x := m.run(in, w, s, len(m.Layers))
		t, c := x.w, x.c
		for _, k := range m.skip {
			for j := range t {
				x.data[k*t+j] = float32(math.Inf(-1))
			}
		}
		steps := make([]Step, t)
		top := s.get(&s.line, t)
		copy(top, x.data[:t])
		for k := 1; k < c; k++ {
			for j, v := range x.data[k*t : (k+1)*t] {
				if v > top[j] {
					top[j], steps[j].Class = v, k
				}
			}
		}
		// The softmax of each step's best class. Classes more than 20 below
		// it add under exp(-20) each, so the sum skips them.
		sum := make([]float64, t)
		for k := range c {
			for j, v := range x.data[k*t : (k+1)*t] {
				if v > top[j]-20 {
					sum[j] += math.Exp(float64(v - top[j]))
				}
			}
		}
		for j := range steps {
			steps[j].Prob = float32(1 / sum[j])
		}
		return steps
	}
	return gated(last, m.run(in, w, s, len(m.Layers)-1), m.Twin, s)
}

// charSteps is how many steps have their character logits in memory at a time, a
// multiple of the steps charTile covers. A long Chinese line has 200 steps of
// twelve thousand characters, 10 MB of logits.
const charSteps = 16

// gated applies a gated head to features x (C channels, one row, T steps).
// The steps it opens share one pass over the character weights.
func gated(l *layer, x tensor, twin []uint16, buf *scratch) []Step {
	t, c := x.w, x.c
	steps := make([]Step, t)
	var open []int
	f := make([]float32, c)
	for j := range t {
		for k := range c {
			f[k] = x.data[k*t+j]
		}
		b := l.b[0]
		for k, v := range f {
			b += l.w[k] * v
		}
		if b >= 0 {
			steps[j] = Step{Prob: sigmoid(b)}
			continue
		}
		steps[j] = Step{Prob: 1 - sigmoid(b)} // the probability of not blank, for now
		open = append(open, j)
	}
	if len(open) == 0 {
		return steps
	}
	h := project(l, x, open, buf)
	var z []float32
	for s, j := range open {
		if s%charSteps == 0 {
			z = charLogits(l, h[s*l.Rank:min(len(h), (s+charSteps)*l.Rank)], buf)
		}
		row := z[s%charSteps*l.Classes:][:l.Classes]
		best := 0
		for ci, v := range row {
			if v > row[best] {
				best = ci
			}
		}
		// Classes more than 20 below the best add under exp(-20) each, under
		// 3e-5 together even for twelve thousand classes, so the softmax sum
		// skips them.
		top, floor := row[best], row[best]-20
		var total float64
		for _, v := range row {
			if v > floor {
				total += math.Exp(float64(v - top))
			}
		}
		p := float32(1/total) * steps[j].Prob // softmax of the best class times P(not blank)
		pBlank := 1 - steps[j].Prob
		if pBlank >= p {
			steps[j] = Step{Prob: pBlank}
		} else {
			steps[j] = Step{Class: best + 1, Prob: p}
			if twin != nil && twin[best+1] != 0 {
				steps[j].Lead = top - row[twin[best+1]-1]
			}
		}
	}
	return steps
}

// project returns the projections of x's steps in open, Rank each. The steps
// are the positions of one pointwise convolution, so the projection runs in
// the same kernel. Steps of zeros follow, up to a multiple of four, so every
// step goes through charTile.
func project(l *layer, x tensor, open []int, s *scratch) []float32 {
	t, c, n := x.w, x.c, len(open)
	in := s.get(&s.open, c*n)
	for k := range c {
		row := x.data[k*t : (k+1)*t]
		for i, j := range open {
			in[k*n+i] = row[j]
		}
	}
	out := s.get(&s.proj, l.Rank*n)
	matmul(l.pwt, l.pb, in, out, c, l.Rank, n, false, s)
	h := s.get(&s.rows, (n+3)&^3*l.Rank)
	for r := range l.Rank {
		for i := range n {
			h[i*l.Rank+r] = out[r*n+i]
		}
	}
	clear(h[n*l.Rank:])
	return h
}

// charLogits computes the character logits of the steps whose projections h
// holds, Rank each: z[s*Classes+c] = cb[c] + cw[c] . h[s]. For each run of four
// classes, charTile works through the steps its register tile covers, reading
// each class's weights once per tile. Steps left over go one at a time.
func charLogits(l *layer, h []float32, buf *scratch) []float32 {
	r, c := l.Rank, l.Classes
	n := len(h) / r
	z := buf.get(&buf.logits, n*c)
	ci := 0
	for ; ci+4 <= c; ci += 4 {
		w0, w1, w2, w3 := l.cw[ci*r:(ci+1)*r], l.cw[(ci+1)*r:(ci+2)*r], l.cw[(ci+2)*r:(ci+3)*r], l.cw[(ci+3)*r:(ci+4)*r]
		s := charTile(w0, w1, w2, w3, l.cb[ci:ci+4], h, r, n, c, z[ci:])
		for ; s < n; s++ {
			hs := h[s*r : (s+1)*r]
			for i, w := range [][]float32{w0, w1, w2, w3} {
				v := l.cb[ci+i]
				for k, x := range hs {
					v += w[k] * x
				}
				z[s*c+ci+i] = v
			}
		}
	}
	for ; ci < c; ci++ {
		w := l.cw[ci*r : (ci+1)*r]
		for s := range n {
			v := l.cb[ci]
			for k, x := range h[s*r : (s+1)*r] {
				v += w[k] * x
			}
			z[s*c+ci] = v
		}
	}
	return z
}

func sigmoid(v float32) float32 { return float32(1 / (1 + math.Exp(-float64(v)))) }

// out returns the height and width l makes of an input of h by w.
func (l *layer) out(h, w int) (int, int) {
	return (h+2*l.Ph-l.Dh*(l.Kh-1)-1)/l.Sh + 1, (w+2*l.Pw-l.Dw*(l.Kw-1)-1)/l.Sw + 1
}

// run applies the first n layers to an ink map of Height rows.
func (m *Model) run(in []float32, w int, s *scratch, n int) tensor {
	x := tensor{1, m.Height, w, in}
	// Each buffer gets the size of its largest output first, or it would grow and
	// leave garbage at each wider layer.
	bufs := [2]*[]float32{&s.a, &s.b}
	var sizes [2]int
	turn, oh, ow := 0, m.Height, w
	for i := range n {
		if l := &m.Layers[i]; l.Op != "linectx" {
			oh, ow = l.out(oh, ow)
			sizes[turn] = max(sizes[turn], l.Cout*oh*ow)
			turn = 1 - turn
		}
	}
	for i, b := range bufs {
		s.get(b, sizes[i])
	}
	turn = 0
	for i := range n {
		l := &m.Layers[i]
		if l.Op == "linectx" {
			lineContext(l, x, s)
			continue
		}
		oh, ow := l.out(x.h, x.w)
		y := tensor{l.Cout, oh, ow, s.get(bufs[turn], l.Cout*oh*ow)}
		turn = 1 - turn
		switch {
		case l.pointwise():
			pointwise(l, x, y, s)
		case l.Groups == l.Cin && l.Cin == l.Cout && l.Sw <= 2:
			depthwise(l, x, y, s)
		default:
			direct(l, x, y, s)
		}
		x = y
	}
	return x
}

// tile4 rearranges a (cout, cin) weight matrix into tiles of four output
// channels, [co/4][ci][4], so the pointwise kernel reads four weights at
// once. The last tile is zero padded.
func tile4(w []float32, cout, cin int) []float32 {
	tiles := (cout + 3) / 4
	t := make([]float32, tiles*cin*4)
	for co := range cout {
		for ci := range cin {
			t[(co/4)*cin*4+ci*4+co%4] = w[co*cin+ci]
		}
	}
	return t
}

// pointwise is a 1x1 convolution: out[co][p] = b[co] + sum over ci of
// w[co][ci] * in[ci][p]. For each tile of four output channels, positions
// works through the positions its register tile covers, summing every input
// channel before one store. Positions left over go one at a time.
func pointwise(l *layer, x, y tensor, s *scratch) {
	matmul(l.wt, l.b, x.data, y.data, l.Cin, l.Cout, x.h*x.w, l.Relu, s)
}

// matmul writes out[co*n+p] = bias[co] + sum over ci of w[co][ci] * in[ci*n+p]
// for cout channels and n positions, w tiled by tile4, clamped at zero when
// relu is set. s has the buffers for a short line and a short last tile.
func matmul(wt, bias, in, out []float32, cin, cout, n int, relu bool, s *scratch) {
	run := blockRun()
	if run == 0 {
		matmulRows(wt, bias, in, out, cin, cout, n, relu)
		return
	}
	r := 0
	if relu {
		r = 1
	}
	// A line shorter than a block is copied into rows as long as one.
	step := max(n, run)
	if n < run {
		wide := s.get(&s.wide, cin*run)
		for ci := range cin {
			copy(wide[ci*run:(ci+1)*run], in[ci*n:(ci+1)*n])
		}
		in = wide
	}
	// Positions in blocks of run, every tile over one block before the next,
	// keep the block's inputs in L1 where whole rows stream from L2 once per
	// tile. The last block ends at n, overlapping the one before.
	full := cout &^ 3
	if n < run {
		full = 0
	}
	for p0 := 0; p0 < n; p0 += run {
		q := min(p0, step-run)
		for co := 0; co < full; co += 4 {
			b := (*[4]float32)(bias[co : co+4])
			runBlock(wt[co*cin:(co+4)*cin], b, in[q:], out[co*n+q:], cin, n, r)
		}
		// The kernel writes four rows of sixteen. A short line has shorter rows and
		// a last tile may have fewer, so the kernel writes to tmp for them, and
		// the real part is copied out.
		for co := full; co < cout; co += 4 {
			var b [4]float32
			nco := copy(b[:], bias[co:cout])
			tmp := s.get(&s.tile, 4*step)
			runBlock(wt[co*cin:(co+4)*cin], &b, in[q:], tmp[q:], cin, step, r)
			for i := range nco {
				copy(out[(co+i)*n+q:(co+i+1)*n], tmp[i*step+q:i*step+q+run])
			}
		}
	}
}

// matmulRows is matmul a tile at a time over whole rows.
func matmulRows(wt, bias, in, out []float32, cin, cout, n int, relu bool) {
	for tile := 0; tile*4 < cout; tile++ {
		co := tile * 4
		w := wt[tile*cin*4 : (tile+1)*cin*4]
		nco := min(4, cout-co)
		var b [4]float32
		copy(b[:nco], bias[co:co+nco])
		p := positions(w, b, in, out[co*n:], n, nco, relu)
		for ; p < n; p++ {
			for i := range nco {
				v := b[i]
				for ci := range cin {
					v += w[ci*4+i] * in[ci*n+p]
				}
				if relu && v < 0 {
					v = 0
				}
				out[(co+i)*n+p] = v
			}
		}
	}
}

// addScaled adds k times src to dst, as far as the shorter runs.
func addScaled(dst, src []float32, k float32) {
	n := min(len(dst), len(src))
	for i := axpyVec(dst, src, k); i < n; i++ {
		dst[i] += k * src[i]
	}
}

// depthwise convolves each channel with its own kernel, at a stride of one or
// two. It first copies the channel into rows padded with zeros. Each weight, or
// tap, of an output row then reads a run of input as long as that row, and tapRow
// adds the runs in one kernel call.
func depthwise(l *layer, x, y tensor, s *scratch) {
	// taps16 reads at least sixteen columns for each tap.
	stride := max(y.w, 16) + (l.Kw-1)*l.Dw/l.Sw
	// At a stride of two a tap reads every other column, so the even columns of a
	// row come first and the odd ones after them.
	plane := stride
	if l.Sw == 2 {
		stride *= 2
	}
	off := s.taps[:0] // where each tap starts, from the first
	for ky := range l.Kh {
		for kx := range l.Kw {
			c := kx * l.Dw
			off = append(off, ky*l.Dh*stride+c%l.Sw*plane+c/l.Sw)
		}
	}
	s.taps = off
	buf := s.get(&s.planes, x.h*stride)
	clear(buf) // the padding stays zero, since each channel writes the same columns
	for c := range l.Cout {
		in := x.data[c*x.h*x.w : (c+1)*x.h*x.w]
		for iy := range x.h {
			row, to := in[iy*x.w:(iy+1)*x.w], buf[iy*stride:(iy+1)*stride]
			if l.Sw == 1 {
				copy(to[l.Pw:], row)
				continue
			}
			everyOther(to[(l.Pw+1)/2:plane], row[l.Pw%2:])
			everyOther(to[plane+l.Pw/2:], row[1-l.Pw%2:])
		}
		k := l.w[c*l.Kh*l.Kw : (c+1)*l.Kh*l.Kw]
		for oy := range y.h {
			// The kernel's rows from top up to end are in the input.
			iy := oy*l.Sh - l.Ph
			top, end := 0, l.Kh
			for top < end && iy+top*l.Dh < 0 {
				top++
			}
			for end > top && iy+(end-1)*l.Dh >= x.h {
				end--
			}
			from := buf
			if top < end {
				from = buf[(iy+top*l.Dh)*stride:]
			}
			out := y.data[(c*y.h+oy)*y.w : (c*y.h+oy+1)*y.w]
			tapRow(out, from, k[top*l.Kw:end*l.Kw], off, l.b[c], l.Relu)
		}
	}
}

// everyOther copies every other value of src to dst, as far as both reach.
func everyOther(dst, src []float32) {
	for i := range min(len(dst), (len(src)+1)/2) {
		dst[i] = src[2*i]
	}
}

// tapRow writes out[p] = b + sum over t of k[t] * in[off[t]+p], clamped at zero
// when relu is set. Each tap can read max(16, len(out)) values of in.
func tapRow(out, in, k []float32, off []int, b float32, relu bool) {
	if blockRun() == 0 || len(k) == 0 {
		for p := range out {
			out[p] = b
		}
		for t, v := range k {
			addScaled(out, in[off[t]:], v)
		}
		if relu {
			reluRow(out)
		}
		return
	}
	r := 0
	if relu {
		r = 1
	}
	n := len(out)
	if n < 16 {
		var row [16]float32
		taps16(&row[0], &in[0], &k[0], &off[0], len(k), 16, b, r)
		copy(out, row[:])
		return
	}
	end := n &^ 15
	taps16(&out[0], &in[0], &k[0], &off[0], len(k), end, b, r)
	if end < n {
		taps16(&out[n-16], &in[n-16], &k[0], &off[0], len(k), 16, b, r)
	}
}

// direct is a plain grouped convolution, used by the first layer. For each
// kernel tap it gathers the input row the tap reads, at the layer's stride,
// once, and adds it into every output channel's row scaled by the tap's
// weight, so the inner loop is a run of multiply-adds with no bounds tests.
func direct(l *layer, x, y tensor, s *scratch) {
	cpg := l.Cin / l.Groups
	opg := l.Cout / l.Groups
	tap := s.get(&s.line, y.w)
	for oy := range y.h {
		for co := range l.Cout {
			row := y.data[(co*y.h+oy)*y.w : (co*y.h+oy+1)*y.w]
			for i := range row {
				row[i] = l.b[co]
			}
		}
		for g := range l.Groups {
			for ci := range cpg {
				in := x.data[(g*cpg+ci)*x.h*x.w : (g*cpg+ci+1)*x.h*x.w]
				for ky := range l.Kh {
					iy := oy*l.Sh - l.Ph + ky*l.Dh
					if iy < 0 || iy >= x.h {
						continue
					}
					irow := in[iy*x.w : (iy+1)*x.w]
					for kx := range l.Kw {
						off := kx*l.Dw - l.Pw
						for ox := range tap {
							tap[ox] = 0
							if ix := ox*l.Sw + off; ix >= 0 && ix < x.w {
								tap[ox] = irow[ix]
							}
						}
						for co := g * opg; co < (g+1)*opg; co++ {
							k := l.w[((co*cpg+ci)*l.Kh+ky)*l.Kw+kx]
							row := y.data[(co*y.h+oy)*y.w : (co*y.h+oy+1)*y.w]
							addScaled(row, tap, k)
						}
					}
				}
			}
		}
		if l.Relu {
			for co := range l.Cout {
				reluRow(y.data[(co*y.h+oy)*y.w : (co*y.h+oy+1)*y.w])
			}
		}
	}
}

// transpose returns the n by n matrix w with its rows as columns.
func transpose(w []float32, n int) []float32 {
	t := make([]float32, n*n)
	for i := range n {
		for j := range n {
			t[j*n+i] = w[i*n+j]
		}
	}
	return t
}

// lineContext adds relu(W * mean + b) to every step, the mean taken over the
// line (x has one row here). l.w is W transposed, so each channel's mean scales a
// row of it.
func lineContext(l *layer, x tensor, s *scratch) {
	n := x.h * x.w
	buf := s.get(&s.line, 2*l.C)
	sum, add := buf[:l.C], buf[l.C:]
	c := 0
	// Four channels at a time, since each addition to a sum waits on the last.
	for ; c+4 <= l.C; c += 4 {
		r0, r1, r2, r3 := x.data[c*n:][:n], x.data[(c+1)*n:][:n], x.data[(c+2)*n:][:n], x.data[(c+3)*n:][:n]
		var s0, s1, s2, s3 float32
		for p, v := range r0 {
			s0 += v
			s1 += r1[p]
			s2 += r2[p]
			s3 += r3[p]
		}
		sum[c], sum[c+1], sum[c+2], sum[c+3] = s0, s1, s2, s3
	}
	for ; c < l.C; c++ {
		sum[c] = 0
		for _, v := range x.data[c*n:][:n] {
			sum[c] += v
		}
	}
	copy(add, l.b)
	for c, v := range sum {
		addScaled(add, l.w[c*l.C:][:l.C], v/float32(n))
	}
	for c, v := range add {
		if v > 0 {
			row := x.data[c*n : (c+1)*n]
			for p := range row {
				row[p] += v
			}
		}
	}
}
