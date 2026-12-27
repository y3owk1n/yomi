// Package yomi reads text off screen frames: flat colour and anti-aliased
// glyphs, as app windows draw them. It finds the lines of a frame, reads each
// with a small convolutional recognizer, and returns words with their boxes
// and a confidence.
//
// It is pure Go with no cgo, no runtime model downloads and no network. A
// model is a package of its own under models/, with its weights embedded, so a
// program links only the scripts it imports:
//
//	m, err := latin.Model()
//	e := yomi.New(m)
//	lines, err := e.Read(ctx, frame, 2)
//
// Frames and the text read from them are screen content. Nothing here logs
// them, writes them anywhere, or keeps them past the call.
package yomi

import (
	"context"
	"image"
	"io/fs"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/y3owk1n/yomi/internal/linefind"
	"github.com/y3owk1n/yomi/internal/nn"
	"github.com/y3owk1n/yomi/internal/prep"
)

// Model is a loaded recognizer for one set of scripts.
type Model struct {
	net   *nn.Model
	alpha []rune   // the character of each class from 1
	alnum [128]int // the class of each ASCII letter and digit, 0 for none
	// simplified tells the classes of the Simplified characters in hanPairs.
	simplified []bool
}

// LoadModel reads a model (model.json and weights.bin) from fsys. Model
// packages call it on their embedded files. It returns an error for a model
// whose layers, weights and alphabet do not fit together, or that reads lines
// of a height other than 32 rows.
func LoadModel(fsys fs.FS) (*Model, error) {
	net, err := nn.Load(fsys)
	if err != nil {
		return nil, err
	}
	m := &Model{net: net, alpha: []rune(net.Alphabet)}
	for i, r := range m.alpha {
		if isAlnum(r) {
			m.alnum[r] = i + 1
		}
	}
	if net.Family == "cjk" {
		m.pairHan()
	}
	return m, nil
}

// without returns m with letters left out of what it can read.
func (m *Model) without(letters string) *Model {
	return &Model{net: m.net.Without(letters), alpha: m.alpha, alnum: m.alnum}
}

// read reads x, an ink map w columns wide.
func (m *Model) read(x []float32, w int) reading {
	return reading{m, m.net.Steps(x, w)}
}

// Word is one word read off a frame. Box is in logical pixels (frame pixels
// divided by the scale Read was given), and from Read it spans the line's ink
// from top to bottom, as an app's own text bounds do. Text is in logical order, so an
// Arabic or Hebrew word reads as written, not as drawn. Chars holds one box
// per character of Text, in Text's order. Each spans from halfway to the
// character drawn before it to halfway to the one drawn after, and the first
// and last reach the ends of their ink, so the boxes tile Box. Confidence is 0
// to 1, the lowest probability the recognizer gave any of the word's characters.
type Word struct {
	Text       string
	Box        image.Rectangle
	Chars      []image.Rectangle
	Confidence float32
}

// Line is a line of words in the order they sit on screen, left to right,
// with the box it was read from.
type Line struct {
	Box   image.Rectangle
	Words []Word
}

// Engine reads frames with the model New was given, and with any added by
// WithModel when a router picks among them. It is safe for concurrent use.
type Engine struct {
	base     *Model // the one New was given
	byFamily map[string]*Model
	router   *Model
	workers  int
	// noUrdu is the right-to-left recognizer without urduLetters, if any.
	noUrdu *Model
	// digits is base with its digits alone.
	digits *Model
}

// Option configures an Engine.
type Option func(*Engine)

// WithWorkers caps how many lines are read at once. The default is one per
// CPU.
func WithWorkers(n int) Option {
	return func(e *Engine) { e.workers = max(1, n) }
}

// New returns an Engine that reads with m.
func New(m *Model, opts ...Option) *Engine {
	e := &Engine{base: m, byFamily: map[string]*Model{m.net.Family: m}, workers: runtime.NumCPU()}
	for _, o := range opts {
		o(e)
	}
	e.digits = m.without(strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return -1
		}
		return r
	}, m.net.Alphabet))
	if m, ok := e.byFamily["rtl"]; ok {
		e.noUrdu = m.without(urduLetters)
	}
	return e
}

// Read finds the lines of frame and reads them. scale is frame pixels per
// logical pixel: 1, 2 on a HiDPI display, or a fraction such as 1.25 or 1.5
// on a display scaled between. Lines come back top to bottom. Canceling ctx
// stops lines not yet started, and Read returns ctx's error.
func (e *Engine) Read(ctx context.Context, frame *image.RGBA, scale float64) ([]Line, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	scale = max(1, scale)
	boxes, tinted, whole, fills := linefind.Find(frame, scale, linefind.DefaultParams())
	maps := prep.NewMaps()
	defer maps.Free()
	p := &page{Engine: e, frame: frame, maps: maps, scale: scale, boxes: boxes, fills: fills}
	// Longest lines first, so no worker is left with a long one at the end.
	order := indices(len(boxes))
	sort.Slice(order, func(a, b int) bool { return boxes[order[a]].Crop.Dx() > boxes[order[b]].Crop.Dx() })
	marks := make([][]Word, len(boxes))
	e.each(ctx, order, func(i int) { marks[i] = p.readNotes(&boxes[i]) })
	// Every line is prepared and routed before any is read, so the scripts
	// the whole page is written in decide each line's recognizer.
	ready := make([]prepared, len(boxes))
	e.each(ctx, order, func(i int) { ready[i] = p.prepare(i, boxes[i].Crop) })
	if e.router != nil {
		if p.hinted = cjkHinted(ready); p.hinted {
			e.each(ctx, order, func(i int) { ready[i] = p.hanCrop(i, ready[i]) })
		}
		p.families = pageFamilies(ready)
	}
	bounds := p.bounds()
	lines := make([]Line, len(boxes))
	stacked := mainFamily(p.families) == "cjk"
	reads := make([][]Word, len(whole))
	// The rows of large glyphs that whole and boxes may be.
	rows, large := make([]stack, len(whole)), make([]stack, len(boxes))
	e.each(ctx, indices(len(whole)+len(boxes)), func(i int) {
		if i < len(whole) {
			reads[i], rows[i] = p.readLarge(whole[i], ready, stacked)
			return
		}
		i = order[i-len(whole)]
		words := insertWords(p.read(i, ready[i]), marks[i])
		ink := boxes[i].Ink
		if (ink.Min.Y <= 0 || ink.Max.Y >= bounds.Max.Y) && confidence(words) < cutFloor {
			words = slices.DeleteFunc(words, func(w Word) bool { return w.Confidence < cutWord })
		}
		fitInk(words, ink)
		lines[i] = Line{Box: boxes[i].Crop.Intersect(bounds), Words: words}
		large[i] = p.largeRow(i, ready[i].route, words)
	})
	if e.noUrdu != nil && arabicOrPersian(lines) {
		e.each(ctx, order, func(i int) {
			if slices.ContainsFunc(lines[i].Words, hasUrdu) {
				lines[i].Words = insertWords(p.readNoUrdu(i, ready[i]), marks[i])
				fitInk(lines[i].Words, boxes[i].Ink)
			}
		})
	}
	j := newJoiner(p, ready, lines)
	j.join(append(rows, large...))
	if stacked {
		j.joinStacked(ctx)
	} else {
		joinWhole(lines, p.boxes, whole, reads, j.joined)
	}
	lines = append(lines, p.readTinted(ctx, tinted, lines)...)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(lines, func(a, b int) bool {
		la, lb := lines[a].Box, lines[b].Box
		if la.Min.Y != lb.Min.Y {
			return la.Min.Y < lb.Min.Y
		}
		return la.Min.X < lb.Min.X
	})
	out := lines[:0]
	for _, l := range lines {
		if len(l.Words) > 0 {
			out = append(out, l)
		}
	}
	if settleYehKaf(out) && arabicOrPersian(out) {
		settleTehMarbuta(out)
	}
	return out, nil
}

// cutFloor is the mean confidence a line at the frame's top or bottom edge
// needs to keep all its words. Under it, only words at cutWord or more stay. A
// scrolled window often cuts such a line, and with most of its height cut off
// the line reads as noise.
const (
	cutFloor = 0.7
	cutWord  = 0.97
)

// ReadLine reads box, a region of frame in logical pixels holding one line of
// text, without line finding, for a second look at a known line.
func (e *Engine) ReadLine(frame *image.RGBA, box image.Rectangle, scale float64) []Word {
	scale = max(1, scale)
	maps := prep.NewMaps()
	defer maps.Free()
	p := &page{Engine: e, frame: frame, maps: maps, scale: scale, hinted: true, region: true}
	box = box.Intersect(p.bounds())
	p.boxes = []linefind.Box{{Crop: box, Ink: box}}
	return p.read(0, p.prepare(0, box))
}

// indices returns 0 to n-1.
func indices(n int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = i
	}
	return s
}

// each runs f for each index in order on the engine's workers, and stops
// starting new ones once ctx is done.
func (e *Engine) each(ctx context.Context, order []int, f func(int)) {
	next := make(chan int, len(order))
	for _, i := range order {
		next <- i
	}
	close(next)
	var wg sync.WaitGroup
	for range max(1, min(e.workers, len(order))) {
		wg.Go(func() {
			for i := range next {
				if ctx.Err() != nil {
					return
				}
				f(i)
			}
		})
	}
	wg.Wait()
}
