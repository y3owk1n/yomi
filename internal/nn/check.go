package nn

import (
	"errors"
	"fmt"
)

// inputRows is the height of the ink map every model reads.
const inputRows = 32

// maxSpan bounds a kernel, stride, padding or dilation, so sums of them cannot
// overflow.
const maxSpan = 1 << 10

// check returns an error unless the layers fit each other, the alphabet or
// labels, and a weights.bin of total weights. The vector kernels read as many
// channels as a layer says it has, with no bounds tests, so a model that does
// not fit must not run.
func (m *Model) check(total int) error {
	if m.Height != inputRows {
		return fmt.Errorf("height %d, want %d", m.Height, inputRows)
	}
	if len(m.Layers) == 0 {
		return errors.New("no layers")
	}
	h, c, stride := m.Height, 1, 1 // the rows, channels and stride after the layers so far
	for i := range m.Layers {
		l := &m.Layers[i]
		if err := l.check(c, h, total); err != nil {
			return fmt.Errorf("layer %d: %w", i, err)
		}
		switch l.Op {
		case "conv":
			h, _ = l.out(h, 0)
			c = l.Cout
			stride *= l.Sw
			if stride > m.Stride {
				return fmt.Errorf("layer %d: stride past the model's %d", i, m.Stride)
			}
		case "gated":
			if i != len(m.Layers)-1 {
				return fmt.Errorf("layer %d: a gated head before the last layer", i)
			}
			c = l.Classes + 1
		}
	}
	if stride != m.Stride {
		return fmt.Errorf("the layers have a stride of %d, the model %d", stride, m.Stride)
	}
	if h != 1 {
		return fmt.Errorf("the layers leave %d rows, want 1", h)
	}
	classes := len([]rune(m.Alphabet)) + 1
	if len(m.Labels) > 0 {
		// A router, which has no characters and never a gated head.
		if m.Alphabet != "" || m.Layers[len(m.Layers)-1].Op == "gated" {
			return errors.New("labels on a recognizer")
		}
		classes = len(m.Labels)
	}
	if c != classes {
		return fmt.Errorf("the layers give %d classes, the alphabet or labels %d", c, classes)
	}
	return nil
}

// check returns an error unless l reads c channels of h rows and its weights
// lie within total.
func (l *layer) check(c, h, total int) error {
	in := l.C
	var parts [][]int // each run of weights: its offset, then its dimensions
	switch l.Op {
	case "conv":
		in = l.Cin
		for _, v := range []int{l.Kh, l.Kw, l.Sh, l.Sw, l.Dh, l.Dw} {
			if v < 1 || v > maxSpan {
				return fmt.Errorf("a kernel, stride or dilation of %d", v)
			}
		}
		// With this padding a line has one step for each stride of its width.
		if l.Ph < 0 || l.Ph > maxSpan || 2*l.Pw != l.Dw*(l.Kw-1) {
			return fmt.Errorf("a padding of %d by %d", l.Ph, l.Pw)
		}
		if h+2*l.Ph <= l.Dh*(l.Kh-1) {
			return fmt.Errorf("a kernel taller than its %d rows", h)
		}
		if l.Groups < 1 || l.Cin%l.Groups != 0 || l.Cout%l.Groups != 0 {
			return fmt.Errorf("%d groups of %d channels in and %d out", l.Groups, l.Cin, l.Cout)
		}
		parts = [][]int{{l.WOff, l.Cout, l.Cin / l.Groups, l.Kh, l.Kw}, {l.BOff, l.Cout}}
	case "linectx":
		parts = [][]int{{l.WOff, l.C, l.C}, {l.BOff, l.C}}
	case "gated":
		parts = [][]int{
			{l.WOff, l.C},
			{l.BOff, 1},
			{l.PWOff, l.Rank, l.C},
			{l.PBOff, l.Rank},
			{l.CWOff, l.Classes, l.Rank},
			{l.CBOff, l.Classes},
		}
	default:
		return fmt.Errorf("unknown op %q", l.Op)
	}
	if in != c {
		return fmt.Errorf("reads %d channels of %d", in, c)
	}
	for _, p := range parts {
		n := 1
		for _, d := range p[1:] {
			if p[0] < 0 || d < 1 || n > (total-p[0])/d {
				return errors.New("weights outside weights.bin")
			}
			n *= d
		}
	}
	return nil
}
