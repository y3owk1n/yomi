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
	"math"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/y3owk1n/yomi/internal/linefind"
	"github.com/y3owk1n/yomi/internal/nn"
	"github.com/y3owk1n/yomi/internal/prep"
)

// Model is a loaded recognizer for one set of scripts.
type Model struct {
	net   *nn.Model
	alnum [128]int // the class of each ASCII letter and digit, 0 for none
}

// LoadModel reads a model (model.json and weights.bin) from fsys. Model
// packages call it on their embedded files.
func LoadModel(fsys fs.FS) (*Model, error) {
	net, err := nn.Load(fsys)
	if err != nil {
		return nil, err
	}
	m := &Model{net: net}
	for i, r := range []rune(net.Alphabet) {
		if isAlnum(r) {
			m.alnum[r] = i + 1
		}
	}
	return m, nil
}

// isAlnum reports whether r is an ASCII letter or digit.
func isAlnum(r rune) bool {
	return r < 0x80 && (unicode.IsLetter(r) || unicode.IsDigit(r))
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
	model    *Model
	byFamily map[string]*Model
	router   *Model
	workers  int
	pool     sync.Pool
	// noUrdu is the right-to-left recognizer without urduLetters, if any.
	noUrdu *nn.Model
	// digits is the model New was given with its digits alone.
	digits *nn.Model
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
	e := &Engine{model: m, byFamily: map[string]*Model{m.net.Family: m}, workers: runtime.NumCPU()}
	e.pool.New = func() any { return &nn.Scratch{} }
	for _, o := range opts {
		o(e)
	}
	e.digits = m.net.Without(strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return -1
		}
		return r
	}, m.net.Alphabet))
	if m, ok := e.byFamily["rtl"]; ok {
		e.noUrdu = m.net.Without(urduLetters)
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
	boxes, tinted := linefind.Find(frame, scale, linefind.DefaultParams())
	order := make([]int, len(boxes))
	for i := range order {
		order[i] = i
	}
	// Longest lines first, so no worker is left with a long one at the end.
	sort.Slice(order, func(a, b int) bool { return boxes[order[a]].Crop.Dx() > boxes[order[b]].Crop.Dx() })
	marks := make([][]Word, len(boxes))
	e.each(ctx, order, func(i int) { marks[i] = e.readNotes(frame, &boxes[i], scale) })
	// Every line is prepared and routed before any is read, so the scripts
	// the whole page is written in decide each line's recognizer.
	preps := make([]prepared, len(boxes))
	e.each(ctx, order, func(i int) { preps[i] = e.prepare(frame, boxes, i, boxes[i].Crop, scale) })
	var page map[string]int
	hinted := false
	if e.router != nil {
		if hinted = cjkHinted(preps); hinted {
			e.each(ctx, order, func(i int) { e.hanCrop(frame, boxes, i, scale, &preps[i]) })
		}
		page = pageFamilies(preps)
	}
	bounds := logicalBounds(frame, scale)
	lines := make([]Line, len(boxes))
	e.each(ctx, order, func(i int) {
		words := insertWords(e.readPrepared(frame, boxes, i, preps[i], scale, page, hinted), marks[i])
		ink := boxes[i].Ink
		if (ink.Min.Y <= 0 || ink.Max.Y >= bounds.Max.Y) && confidence(words) < cutFloor {
			words = slices.DeleteFunc(words, func(w Word) bool { return w.Confidence < cutWord })
		}
		fitInk(words, ink)
		lines[i] = Line{Box: boxes[i].Crop.Intersect(bounds), Words: words}
	})
	if e.noUrdu != nil && arabicOrPersian(lines) {
		e.each(ctx, order, func(i int) {
			if slices.ContainsFunc(lines[i].Words, hasUrdu) {
				lines[i].Words = insertWords(e.readNoUrdu(frame, boxes, i, preps[i], scale), marks[i])
				fitInk(lines[i].Words, boxes[i].Ink)
			}
		})
	}
	if mainFamily(page) == "cjk" {
		lines = e.joinStacked(ctx, frame, boxes, lines, scale, page)
	}
	lines = append(lines, e.readTinted(ctx, frame, tinted, lines, scale, page, hinted)...)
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
	settleYehKaf(out)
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

// readTinted reads the lines of tinted from their tint, and leaves out the words
// that lines, read from luma, already cover half of.
func (e *Engine) readTinted(ctx context.Context, frame *image.RGBA, tinted []linefind.Box, lines []Line, scale float64, page map[string]int, hinted bool) []Line {
	order := make([]int, len(tinted))
	for i := range order {
		order[i] = i
	}
	out := make([]Line, len(tinted))
	e.each(ctx, order, func(i int) {
		b := tinted[i]
		b.Crop = b.Crop.Intersect(logicalBounds(frame, scale))
		crop := linefind.Tint(frame, framePixels(frame, b.Crop, scale).Intersect(frame.Rect))
		whole := []linefind.Box{{Crop: b.Crop.Sub(b.Crop.Min), Ink: b.Ink.Sub(b.Crop.Min)}}
		words := e.readPrepared(crop, nil, 0, e.prepare(crop, whole, 0, whole[0].Crop, scale), scale, page, hinted)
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

// ReadLine reads box, a region of frame in logical pixels holding one line of
// text, without line finding, for a second look at a known line.
func (e *Engine) ReadLine(frame *image.RGBA, box image.Rectangle, scale float64) []Word {
	scale = max(1, scale)
	box = box.Intersect(logicalBounds(frame, scale))
	return e.readPrepared(frame, nil, 0, e.prepare(frame, []linefind.Box{{Crop: box, Ink: box}}, 0, box, scale), scale, nil, true)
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

// prepared is a line ready to read: its rectangle in frame pixels, its ink
// map and the router's view of it. x is nil for a line too short to read.
type prepared struct {
	r     image.Rectangle
	x     []float32
	w     int
	route route
}

// blankMinH is the shortest line, in logical pixels, whose crop has its
// neighbours blanked. A shorter box is a mark or a picture's detail, and
// with the text around it gone the recognizer reads it as letters.
const blankMinH = 9

func (e *Engine) prepare(frame *image.RGBA, boxes []linefind.Box, i int, crop image.Rectangle, scale float64) prepared {
	px := func(b image.Rectangle) image.Rectangle { return framePixels(frame, b, scale) }
	r := px(crop)
	r.Min.X, r.Max.X = max(r.Min.X, frame.Rect.Min.X), min(r.Max.X, frame.Rect.Max.X)
	// The marks of the lines above and below that reach into the crop read
	// as background. Only lines count: a box at least three fifths this
	// line's height and as wide as it is tall, so a mark of the line's own,
	// as a vowel sign set above it, stays. So does a box on the same row, as
	// an arrow beside a caption.
	ink := boxes[i].Ink
	var blank []image.Rectangle
	if ink.Dy() >= blankMinH {
		for j, b := range boxes {
			shared := min(b.Ink.Max.Y, ink.Max.Y) - max(b.Ink.Min.Y, ink.Min.Y)
			line := b.Ink.Dy()*5 >= ink.Dy()*3 && b.Ink.Dx() >= ink.Dy()
			if j != i && line && b.Ink.Overlaps(crop) && shared*3 < min(b.Ink.Dy(), ink.Dy()) {
				blank = append(blank, px(b.Ink.Inset(-1)))
			}
		}
	}
	// The line's footnote marks are read on their own.
	var cut []image.Rectangle
	for _, n := range boxes[i].Notes {
		cut = append(cut, px(n.Ink.Inset(-1)))
	}
	// Every model reads the same input: an ink map 32 rows tall.
	x, w := prep.PrepareBlanked(frame, r, e.model.net.Height, px(ink), blank, cut, resampled(scale))
	if x == nil || w < e.model.net.Stride {
		return prepared{}
	}
	p := prepared{r: r, x: x, w: w}
	if e.router != nil {
		s := e.pool.Get().(*nn.Scratch)
		p.route = e.routeLine(x, w, s)
		e.pool.Put(s)
	}
	return p
}

// logicalBounds returns the bounds of frame in logical pixels, rounded down as
// linefind.Find does.
func logicalBounds(frame *image.RGBA, scale float64) image.Rectangle {
	return image.Rect(0, 0, int(float64(frame.Rect.Dx())/scale), int(float64(frame.Rect.Dy())/scale))
}

// framePixels returns b, in logical pixels, in the pixels of frame.
func framePixels(frame *image.RGBA, b image.Rectangle, scale float64) image.Rectangle {
	lo := func(v int) int { return int(math.Floor(float64(v) * scale)) }
	hi := func(v int) int { return int(math.Ceil(float64(v) * scale)) }
	return image.Rect(lo(b.Min.X), lo(b.Min.Y), hi(b.Max.X), hi(b.Max.Y)).Add(frame.Rect.Min)
}

// resampled reports whether scale is a fraction, so the display server drew
// the frame at another resolution and scaled it.
func resampled(scale float64) bool { return math.Abs(scale-math.Round(scale)) > 0.01 }

// noteSure is the least probability of a footnote's digits. Quotes and
// accents that look like brackets read under it.
const noteSure = 0.9

// noteMarks matches one or more footnote marks.
var noteMarks = regexp.MustCompile(`^(\[[0-9]{1,3}\])+$`)

// readNotes reads the footnote marks of b, each from a crop of its own, where
// its small digits are the size the recognizer trained on. A mark whose digits
// do not read surely leaves b.Notes, and the line's read keeps it.
func (e *Engine) readNotes(frame *image.RGBA, b *linefind.Box, scale float64) []Word {
	if len(b.Notes) == 0 {
		return nil
	}
	s := e.pool.Get().(*nn.Scratch)
	defer e.pool.Put(s)
	var words []Word
	b.Notes = slices.DeleteFunc(b.Notes, func(n linefind.Note) bool {
		pads := []float64{0.4, 0.6} // a looser crop reads other marks
		if n.Digits.Empty() {
			pads = pads[:1]
		}
		for _, pad := range pads {
			if ws := e.readNote(frame, n, int(pad*float64(n.Ink.Dy())), scale, s); ws != nil {
				words = append(words, ws...)
				return false
			}
		}
		return true
	})
	return words
}

// readNote reads n from a crop with pad above and below it, and returns its
// marks as words, or nil when a digit reads under noteSure. The brackets of a
// mark known from its shape are blanked, since the recognizer often reads a
// small one as a 1.
func (e *Engine) readNote(frame *image.RGBA, n linefind.Note, pad int, scale float64, s *nn.Scratch) []Word {
	net := e.digits
	var cut []image.Rectangle
	if n.Digits.Empty() {
		net = e.model.net
	} else {
		cut = []image.Rectangle{
			framePixels(frame, image.Rect(n.Ink.Min.X-1, n.Ink.Min.Y-1, n.Digits.Min.X, n.Ink.Max.Y+1), scale),
			framePixels(frame, image.Rect(n.Digits.Max.X, n.Ink.Min.Y-1, n.Ink.Max.X+1, n.Ink.Max.Y+1), scale),
		}
	}
	crop := framePixels(frame, image.Rect(n.Ink.Min.X-3, n.Ink.Min.Y-pad, n.Ink.Max.X+3, n.Ink.Max.Y+pad), scale)
	x, w := prep.PrepareBlanked(frame, crop.Intersect(frame.Rect), net.Height, image.Rectangle{}, nil, cut, resampled(scale))
	if x == nil || w < net.Stride {
		return nil
	}
	var text []rune
	prev, sure := 0, float32(1)
	for _, st := range net.Steps(x, w, s) {
		if st.Class != 0 && st.Class != prev {
			text = append(text, []rune(net.Alphabet)[st.Class-1])
			sure = min(sure, st.Prob)
		}
		prev = st.Class
	}
	read := string(text)
	if !n.Digits.Empty() {
		if sure < noteSure {
			return nil
		}
		read = "[" + read + "]"
	}
	if !noteMarks.MatchString(read) {
		return nil
	}
	var words []Word
	at := 0
	for _, mark := range strings.SplitAfter(read, "]") {
		if mark == "" {
			break
		}
		w := Word{Text: mark, Confidence: sure}
		for range mark {
			x := func(i int) int { return n.Ink.Min.X + n.Ink.Dx()*i/len(read) }
			w.Chars = append(w.Chars, image.Rect(x(at), n.Ink.Min.Y, x(at+1), n.Ink.Max.Y))
			w.Box = w.Box.Union(w.Chars[len(w.Chars)-1])
			at++
		}
		words = append(words, w)
	}
	return words
}

// insertWords returns words, a line's, with each of marks where it stands.
func insertWords(words, marks []Word) []Word {
	for _, m := range marks {
		words = insertWord(words, m)
	}
	return words
}

// insertWord returns words, a line's from left to right, with n where it
// stands among them. A word that goes on past n is cut in two there.
func insertWord(words []Word, n Word) []Word {
	past := func(c image.Rectangle) bool { return c.Min.X+c.Max.X > n.Box.Min.X+n.Box.Max.X }
	for i, w := range words {
		k := slices.IndexFunc(w.Chars, past)
		if k < 0 {
			continue
		}
		if k == 0 || strings.ContainsFunc(w.Text, rightToLeft) {
			return slices.Insert(words, i, n)
		}
		part := func(from, to int) Word {
			p := Word{Text: string([]rune(w.Text)[from:to]), Chars: w.Chars[from:to:to], Confidence: w.Confidence}
			for _, c := range p.Chars {
				p.Box = p.Box.Union(c)
			}
			return p
		}
		return slices.Replace(words, i, i+1, part(0, k), n, part(k, len(w.Chars)))
	}
	return append(words, n)
}

// hanMargin is how far the router must lead for CJK on a line's Han crop
// (linefind.Box.Han) for the line to read from it. On Chinese Mac windows,
// labels lead by 6 to 35 there. The lines that lead by less are icons, which
// read as nothing, and app names in Latin.
const hanMargin = 6

// hanCrop prepares line i of a page with a CJK hint again from its Han crop,
// and keeps that in p when the router leads for CJK there by hanMargin.
// Linefind pads a line of one height as lowercase when the page has no
// capitals of its height, and a short Chinese label padded so, as 下载
// beside an icon in a sidebar, shrinks in the crop and read as т8.
func (e *Engine) hanCrop(frame *image.RGBA, boxes []linefind.Box, i int, scale float64, p *prepared) {
	if boxes[i].Han.Empty() || p.x == nil {
		return
	}
	q := e.prepare(frame, boxes, i, boxes[i].Han, scale)
	if q.x != nil && q.route.labels[0] == "cjk" && q.route.scores[0]-q.route.scores[1] >= hanMargin {
		*p = q
	}
}

const (
	// tallDoubt is the sureness under which a right-to-left line is read again.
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

// tallRead reads right-to-left line i again from taller crops while net is
// unsure of steps, and returns the surest read with the line it came from. The
// finder sizes a crop by the height of the glyphs. The joined letters of a
// short Arabic word are low for their font's line, so the crop is tighter than
// the ones net trained on. net makes every read, so their sureness compares.
func (e *Engine) tallRead(frame *image.RGBA, boxes []linefind.Box, i int, p prepared, scale float64, net *nn.Model, steps []nn.Step, s *nn.Scratch) (prepared, []nn.Step) {
	doubt := tallDoubt
	if p.w > tallWide {
		doubt = tallWideDoubt
	}
	sure := sureness(steps)
	for _, crop := range tallCrops(boxes, i) {
		if sure >= doubt {
			break
		}
		q := e.prepare(frame, boxes, i, crop, scale)
		if q.x == nil {
			continue
		}
		if st := net.Steps(q.x, q.w, s); sureness(st) > sure {
			p, steps, sure = q, st, sureness(st)
		}
	}
	return p, steps
}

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

// readPrepared reads p with the recognizers pick chooses for it on page.
// hinted lets cjkLabel read any short line, not only one read as noise. p is
// line i of boxes, or a region of its own, read as given, when boxes is nil.
func (e *Engine) readPrepared(frame *image.RGBA, boxes []linefind.Box, i int, p prepared, scale float64, page map[string]int, hinted bool) []Word {
	if p.x == nil {
		return nil
	}
	s := e.pool.Get().(*nn.Scratch)
	defer e.pool.Put(s)
	var (
		net   *nn.Model
		steps []nn.Step
		sure  float64
		base  []nn.Step // the base model's read, if any
	)
	tried := e.pick(p.route, p.w, page)
	for i, n := range tried {
		st := n.Steps(p.x, p.w, s)
		v := sureness(st)
		if n == e.model.net {
			base = st
		}
		// A short line the router's family reads as nothing is an icon or a
		// mark, and the page's main family would read it as characters. Only
		// cjkLabel reads it further.
		if i == 0 && v == 0 && p.w < pageWidth {
			break
		}
		if n.Family == "cjk" && cjkChars(st, []rune(n.Alphabet)) >= 2 {
			v += cjkLead
		}
		if net == nil || v > sure {
			net, steps, sure = n, st, v
		}
	}
	// A line another script's recognizer reads as mostly ASCII is Latin it was
	// sent away from, often for an arrow or icon beside a word, and the base
	// recognizer reads it too. The surer read stays. A read with CJK in it
	// stays as it is, since the base recognizer reads the CJK as noise, as 宗卷
	// after Macintosh HD, and latinRuns rereads its Latin.
	if net != nil && net != e.model.net && !slices.Contains(tried, e.model.net) && mostlyASCII(steps, []rune(net.Alphabet)) && cjkChars(steps, []rune(net.Alphabet)) == 0 {
		base = e.model.net.Steps(p.x, p.w, s)
		if sureness(base) >= sure {
			net, steps = e.model.net, base
		}
	}
	latin := net == e.model.net // whether steps read the line as Latin
	// The CJK recognizer has no æ or é, and can be surer of the @ or 6 it reads
	// instead than the base recognizer is of the right letter.
	if m, ok := e.byFamily["cjk"]; ok && net == m.net && net != e.model.net && mostlyASCII(steps, []rune(net.Alphabet)) && !sureCJK(steps, []rune(net.Alphabet)) {
		latin = true
		if base == nil {
			base = e.model.net.Steps(p.x, p.w, s)
		}
		if latinBeyond(base, []rune(e.model.net.Alphabet), []rune(net.Alphabet)) {
			net, steps = e.model.net, base
		}
	}
	// The phonetic recognizer rereads a line of Latin with a character under
	// phoneticDoubt.
	// Its read stands when it has a phonetic letter.
	if m, ok := e.byFamily[phoneticFamily]; ok && latin && net != m.net && leastSure(steps, []rune(net.Alphabet)) < phoneticDoubt {
		st := m.net.Steps(p.x, p.w, s)
		if latinBeyond(st, []rune(m.net.Alphabet), []rune(e.model.net.Alphabet)) {
			net, steps = m.net, st
		}
	}
	if n, st := e.cjkLabel(p, net, steps, hinted, s); n != nil {
		net, steps = n, st
	}
	if net == nil {
		return nil
	}
	if net.Family == "rtl" && boxes != nil {
		p, steps = e.tallRead(frame, boxes, i, p, scale, net, steps, s)
	}
	// A bold headline is read again from the crop its rows of ink give, and the
	// surer read stays. Lines of other scripts have Bold crops too, wrong ones.
	if net == e.model.net && boxes != nil && !boxes[i].Bold.Empty() {
		if q := e.prepare(frame, boxes, i, boxes[i].Bold, scale); q.x != nil {
			if st := net.Steps(q.x, q.w, s); sureness(st) > sureness(steps) {
				p, steps = q, st
			}
		}
	}
	if m, ok := e.byFamily["cjk"]; ok && net == m.net && net != e.model.net {
		steps = e.latinRuns(p, steps, m, s)
	}
	if net.Family == "cjk" || net.Family == "western" {
		steps = endMark(p, steps, net, s)
	}
	words := e.words(frame, p, scale, net, steps)
	if (net == e.model.net || net.Family == phoneticFamily) && boxes != nil && boxes[i].Parts != nil {
		return e.readParts(frame, boxes[i].Parts, words, scale, page, hinted)
	}
	return words
}

// partsMargin is how much surer the read of a line's larger side must be.
const partsMargin = 0.03

// readParts reads a line of two type sizes as its two sides. words is its read
// as one line, which stays unless the larger side's own read is surer. The crop
// of the whole line fits the smaller side, so only the larger is in doubt. On a
// line of one size the two reads come out about equal.
func (e *Engine) readParts(frame *image.RGBA, parts []linefind.Box, words []Word, scale float64, page map[string]int, hinted bool) []Word {
	large := 0
	if parts[1].Crop.Dy() > parts[0].Crop.Dy() {
		large = 1
	}
	read := func(i int) []Word {
		return e.readPrepared(frame, parts, i, e.prepare(frame, parts, i, parts[i].Crop, scale), scale, page, hinted)
	}
	alone := read(large)
	side := parts[large].Crop
	var within []Word
	for _, w := range words {
		if x := (w.Box.Min.X + w.Box.Max.X) / 2; x >= side.Min.X && x < side.Max.X {
			within = append(within, w)
		}
	}
	if confidence(alone) <= confidence(within)+partsMargin {
		return words
	}
	if large == 0 {
		return append(alone, read(1)...)
	}
	return append(read(0), alone...)
}

// confidence is the mean confidence of words, each counted by its characters.
func confidence(words []Word) float64 {
	sum, n := 0.0, 0
	for _, w := range words {
		c := len(w.Chars)
		sum, n = sum+float64(w.Confidence)*float64(c), n+c
	}
	return sum / float64(max(n, 1))
}

// readNoUrdu reads right-to-left line i, prepared as p, without urduLetters.
func (e *Engine) readNoUrdu(frame *image.RGBA, boxes []linefind.Box, i int, p prepared, scale float64) []Word {
	s := e.pool.Get().(*nn.Scratch)
	defer e.pool.Put(s)
	p, steps := e.tallRead(frame, boxes, i, p, scale, e.noUrdu, e.noUrdu.Steps(p.x, p.w, s), s)
	return e.words(frame, p, scale, e.noUrdu, steps)
}

// words returns the words of steps, net's read of p, with their lookalikes
// settled.
func (e *Engine) words(frame *image.RGBA, p prepared, scale float64, net *nn.Model, steps []nn.Step) []Word {
	words := decode(steps, []rune(net.Alphabet), net.Stride, p.x, p.r.Sub(frame.Rect.Min), p.w, scale)
	if net != e.model.net {
		words = slices.DeleteFunc(words, func(w Word) bool { return w.Text == roundIcon })
	}
	alike := lookalikeOf
	if net.Family == phoneticFamily {
		alike = phoneticLookalikeOf
	}
	settleDigits(words)
	settleScripts(words, alike)
	settleKana(words)
	settleQuotes(words)
	for i := range words {
		logicalOrder(&words[i])
	}
	return words
}

// phoneticFamily is the family of models/phonetic. The router has no class for
// it. phoneticDoubt is the probability of a line's least sure character under
// which the phonetic recognizer rereads the line. The other recognizers read
// 741 of 808 lines with a phonetic letter under it. The mean of the line hides
// one such letter among many sure ones.
const (
	phoneticFamily = "phonetic"
	phoneticDoubt  = 0.9
)

// cjkLead is added to the sureness of a CJK read with two or more CJK
// characters when it is compared with another recognizer's. The base recognizer
// reads a character it lacks as nothing, as it does an icon, and can then be
// the surer one, as of the digits of 10월 31일. An icon read as Han is mostly
// a single character.
const cjkLead = 0.1

// cjkLabelSure is the mean character probability at which cjkLabel takes
// the CJK recognizer's read. Chinese labels read at 0.7 to 1.0. Of 4,629
// short lines on English pages, the few it reads as CJK read under 0.66.
const cjkLabelSure = 0.7

// cjkLabel reads p, a line under pageWidth, with the CJK recognizer when the
// model New was given read it without a CJK character, or nothing read it.
// The router can send a label of two to four Han characters to Western,
// Indic or Southeast Asian by a wide margin, and a family not on the page
// falls back to that model, so the label reads as Latin noise. A line another
// family's recognizer read stays, since the CJK recognizer can read a short
// Hindi word as Han. The CJK read stands when it is two or more characters,
// all Han, kana or Hangul, at cjkLabelSure. It returns nil otherwise.
//
// On a page with no CJK hint it reads only a line the base model read as
// noise (not plainLatin). That is 801 of 4,629 short lines on English pages,
// and 702 of 761 Chinese labels.
func (e *Engine) cjkLabel(p prepared, net *nn.Model, steps []nn.Step, hinted bool, s *nn.Scratch) (*nn.Model, []nn.Step) {
	m, ok := e.byFamily["cjk"]
	if e.router == nil || !ok || p.w >= pageWidth || net != nil && net != e.model.net {
		return nil, nil
	}
	if net != nil && cjkChars(steps, []rune(net.Alphabet)) > 0 {
		return nil, nil
	}
	if !hinted && (net == nil || plainLatin(steps, []rune(net.Alphabet))) {
		return nil, nil
	}
	st := m.net.Steps(p.x, p.w, s)
	alpha := []rune(m.net.Alphabet)
	if n := cjkChars(st, alpha); n >= 2 && n == readChars(st, alpha) && sureness(st) >= cjkLabelSure {
		return m.net, st
	}
	return nil, nil
}

// latinRuns rereads with the base model the runs of Latin the CJK recognizer
// read in p, as Apple or macOS in a Chinese sentence, where it reads l as 1
// and O as 0. A run is ASCII letters and digits, two letters or more, and is
// reread when it holds a digit or a character under latinDoubt. The base
// model's characters from two steps before the run's first to two after its
// last, short of the characters around it, replace the run's when they are
// as many, all ASCII letters and digits and as sure. A read of another length
// or with other characters took in part of a character beside the run, as J
// for the edge of 到 or ( for （.
func (e *Engine) latinRuns(p prepared, steps []nn.Step, m *Model, s *nn.Scratch) []nn.Step {
	alpha := []rune(m.net.Alphabet)
	var at []int // the step of each character read
	prev := 0
	for t, st := range steps {
		if st.Class != prev && st.Class != 0 {
			at = append(at, t)
		}
		prev = st.Class
	}
	char := func(i int) rune { return alpha[steps[at[i]].Class-1] }
	base := e.model.net
	bAlpha := []rune(base.Alphabet)
	out := steps
	for i := 0; i < len(at); {
		if !isAlnum(char(i)) {
			i++
			continue
		}
		first, letters, doubt := i, 0, false
		for ; i < len(at) && isAlnum(char(i)); i++ {
			if unicode.IsLetter(char(i)) {
				letters++
			}
			doubt = doubt || unicode.IsDigit(char(i)) || steps[at[i]].Prob < latinDoubt
		}
		last := i
		if letters < 2 || !doubt || first == 0 && last == len(at) {
			continue
		}
		lo, hi := max(0, at[first]-2), min(len(steps), at[last-1]+3)
		if first > 0 {
			lo = max(lo, at[first-1]+1)
		}
		if last < len(at) {
			hi = min(hi, at[last])
		}
		// The base model reads the run with the characters on either side, for
		// the context a whole line would give.
		wlo, whi := max(0, lo-latinContext), min(len(steps), hi+latinContext)
		cw := (whi - wlo) * base.Stride
		sub := make([]float32, base.Height*cw)
		for y := range base.Height {
			copy(sub[y*cw:(y+1)*cw], p.x[y*p.w+wlo*base.Stride:(y+1)*p.w])
		}
		ws := base.Steps(sub, cw, s)[lo-wlo : hi-wlo]
		// The window starts past the space the CJK recognizer read before the
		// run, and the base model can read that space a step later, as before
		// GB in 402.84 GB. A space at either end of its read is dropped.
		k0 := slices.IndexFunc(ws, func(st nn.Step) bool { return st.Class != 0 && bAlpha[st.Class-1] != ' ' })
		k1 := len(ws) - 1
		for k1 > k0 && (ws[k1].Class == 0 || bAlpha[ws[k1].Class-1] == ' ') {
			k1--
		}
		if sureness(ws) < sureness(steps[lo:hi]) {
			continue
		}
		run := make([]nn.Step, hi-lo)
		n, prev := 0, 0
		for k, st := range ws {
			run[k].Prob = st.Prob
			if k < k0 || k > k1 {
				prev = 0
				continue
			}
			if st.Class != 0 {
				r := bAlpha[st.Class-1]
				if !isAlnum(r) || m.alnum[r] == 0 {
					n = -1
					break
				}
				run[k].Class = m.alnum[r]
				if st.Class != prev {
					n++
				}
			}
			prev = st.Class
		}
		if n != last-first {
			continue
		}
		if &out[0] == &steps[0] {
			out = slices.Clone(steps)
		}
		copy(out[lo:hi], run)
	}
	return out
}

// endMark adds the full stop or comma that net missed at the end of steps, its
// read of p. A mark with nothing after it is often left out, so when the line's
// ink ends in one its last endContext steps are read again with a blank step
// after them. The mark stands when it follows the letter the line ended on.
func endMark(p prepared, steps []nn.Step, net *nn.Model, s *nn.Scratch) []nn.Step {
	alpha := []rune(net.Alphabet)
	last := lastRead(steps)
	if last < 0 || !unicode.IsLetter(alpha[steps[last].Class-1]) || !endsLow(p.x, p.w) {
		return steps
	}
	lo := max(0, len(steps)-endContext)
	cw := (len(steps) - lo + 1) * net.Stride
	sub := make([]float32, net.Height*cw)
	for y := range net.Height {
		copy(sub[y*cw:(y+1)*cw], p.x[y*p.w+lo*net.Stride:(y+1)*p.w])
	}
	ws := net.Steps(sub, cw, s)
	mark := lastRead(ws)
	if mark < 1 || !strings.ContainsRune(".,。、", alpha[ws[mark].Class-1]) {
		return steps
	}
	k := mark - 1
	for k >= 0 && (ws[k].Class == 0 || ws[k].Class == ws[mark].Class) {
		k--
	}
	if k < 0 || ws[k].Class != steps[last].Class {
		return steps
	}
	out := append(slices.Clone(steps), nn.Step{Prob: 1})
	out[max(last+1, min(lo+mark, len(steps)))] = ws[mark]
	return out
}

// endContext is how many steps endMark reads again.
const endContext = 10

// lastRead returns the last step of steps that is not blank, or -1.
func lastRead(steps []nn.Step) int {
	last := len(steps) - 1
	for last >= 0 && steps[last].Class == 0 {
		last--
	}
	return last
}

// endsLow reports whether the last run of inked columns of ink, w columns wide,
// has nothing in the upper half, as a full stop or comma has.
func endsLow(ink []float32, w int) bool {
	blank := blankColumns(ink, w)
	end := w
	for end > 0 && blank[end-1] {
		end--
	}
	start := end
	for start > 0 && !blank[start-1] {
		start--
	}
	upper := blankColumns(ink[:len(ink)/2/w*w], w)
	return start > 0 && !slices.Contains(upper[start:end], false)
}

// latinDoubt and latinContext bound latinRuns. A run is reread when it holds
// a digit or a character under latinDoubt, which kept 19 of the 20 runs the
// reread changed on the CJK sets and skipped half the rest. The base model
// reads latinContext steps past the run's ends.
const (
	latinDoubt   = 0.9
	latinContext = 6
)

// plainLatin reports whether steps read only ASCII letters, digits and
// spaces, at a mean character probability of 0.8 or more.
func plainLatin(steps []nn.Step, alpha []rune) bool {
	prev := 0
	for _, st := range steps {
		if st.Class != prev && st.Class != 0 {
			r := alpha[st.Class-1]
			if r > unicode.MaxASCII || !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' {
				return false
			}
		}
		prev = st.Class
	}
	return sureness(steps) >= 0.8
}

// strayCJK and beyondSure decide when the base model's read replaces a mostly
// ASCII read from the CJK recognizer, for a letter such as æ. Icons read as
// Han or Hangul came at 0.95 or less, and real characters beside Latin at 1.0.
// The base model read æ and é at 0.98 or more.
const (
	strayCJK   = 0.98
	beyondSure = 0.95
)

// sureCJK reports whether steps read a Han, kana or Hangul character at
// strayCJK or more.
func sureCJK(steps []nn.Step, alpha []rune) bool {
	return slices.ContainsFunc(steps, func(st nn.Step) bool {
		return st.Class != 0 && st.Prob >= strayCJK && isCJK(alpha[st.Class-1])
	})
}

// latinBeyond reports whether steps read, at beyondSure or more, a Latin
// letter missing from other, another recognizer's alphabet. The letter must be
// beside another letter, since the base model can read a lone icon as ề.
func latinBeyond(steps []nn.Step, alpha, other []rune) bool {
	letter, beyond, prev := false, false, 0 // of the character before
	for _, st := range steps {
		if st.Class != prev && st.Class != 0 {
			r := alpha[st.Class-1]
			l := unicode.IsLetter(r)
			b := st.Prob >= beyondSure && unicode.Is(unicode.Latin, r) && !slices.Contains(other, r)
			if l && letter && (b || beyond) {
				return true
			}
			letter, beyond = l, b
		}
		prev = st.Class
	}
	return false
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// cjkChars counts the Han, kana and Hangul characters steps read.
func cjkChars(steps []nn.Step, alpha []rune) int {
	n, prev := 0, 0
	for _, st := range steps {
		if st.Class != prev && st.Class != 0 && isCJK(alpha[st.Class-1]) {
			n++
		}
		prev = st.Class
	}
	return n
}

// readChars counts the characters steps read, spaces aside.
func readChars(steps []nn.Step, alpha []rune) int {
	n, prev := 0, 0
	for _, st := range steps {
		if st.Class != prev && st.Class != 0 && alpha[st.Class-1] != ' ' {
			n++
		}
		prev = st.Class
	}
	return n
}

// mostlyASCII reports whether at least half the characters steps read are
// ASCII letters or digits.
func mostlyASCII(steps []nn.Step, alpha []rune) bool {
	ascii, n, prev := 0, 0, 0
	for _, st := range steps {
		if st.Class != prev && st.Class != 0 {
			c := alpha[st.Class-1]
			if c != ' ' {
				n++
				if c < 0x80 && (unicode.IsLetter(c) || unicode.IsDigit(c)) {
					ascii++
				}
			}
		}
		prev = st.Class
	}
	return n > 0 && ascii*2 >= n
}

// loneFloor is the confidence a one-character word needs. On the layout
// scenes it halves the stray words and costs one real word in 6,050 on the UI
// set.
const loneFloor = 0.5

// boxFloor is the confidence a lone character drawn as a box or a ring needs.
// An empty checkbox or radio button reads as one. boxShapes are those
// characters.
const boxFloor = 0.85

const boxShapes = "Oo0□○口品回日田ロ"

// gapBreak is the gap between two characters, as a share of the line's
// height, past which they are two words even when the recognizer read no space
// between them. Table columns and labels side by side sit further apart than
// any space the models trained on. The line finder's crops keep a glyph's
// top strokes, so they run taller than the ink. At 0.75 Hindi reads 0.4 to
// 0.5 points more words than at 0.8 and CJK 0.2 more characters, with
// Western, right-to-left and the layout scenes level. At 0.7 Korean words
// split into syllables, and at 0.6 Western and right-to-left lose a point.
const gapBreak = 0.75

// wordGap is the narrowest gap between two words, in columns of the ink map,
// which is 32 rows tall.
const wordGap = 4

// joins reports whether a and b are letters of a script that is not set at an
// even pitch.
func joins(a, b rune) bool {
	letter := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsMark(r) }
	return letter(a) && letter(b) && (!isWide(a) || !isWide(b))
}

// Han, kana and Hangul are about as wide as the line is tall, so gapBreak falls
// inside their words. Between two of them a word breaks at pitchBreak times the
// line's pitch, its median step from one such character to the next, and never
// under pitchFloor of the line's height. For Korean the floor is gapBreak, since
// it writes spaces and the recognizer reads them. A line with under two such
// steps has no pitch, and breaks at shortBreak of the height.
const (
	pitchBreak = 1.3
	pitchFloor = 0.6
	shortBreak = 0.9
)

// isWide reports whether r is one of the characters set at an even pitch.
func isWide(r rune) bool { return isCJK(r) || r == 'ー' }

// widePitch returns the median distance in steps between wide characters read
// side by side, or 0 when there are under two.
func widePitch(steps []nn.Step, alpha []rune) float64 {
	var gaps []int
	last, prev := -1, 0
	for j, st := range steps {
		if st.Class != prev && st.Class != 0 {
			wide := isWide(alpha[st.Class-1])
			if wide && last >= 0 {
				gaps = append(gaps, j-last)
			}
			last = -1
			if wide {
				last = j
			}
		}
		prev = st.Class
	}
	if len(gaps) < 2 {
		return 0
	}
	slices.Sort(gaps)
	return float64(gaps[(len(gaps)-1)/2])
}

// decode is greedy CTC: the best class per step, repeats and blanks dropped,
// spaces splitting words. A word's box spans the ink of its first to last
// character, and each character's box meets its neighbours' halfway between
// steps. It drops a lone character read below loneFloor, since that is nearly
// always an icon, such as a checkbox read as O or a search glass read as Q, and
// breaks a word at a gap wider than gapBreak, or pitchBreak between wide
// characters, unless a wide letter fills it.
func decode(steps []nn.Step, alpha []rune, stride int, ink []float32, r image.Rectangle, w int, scale float64) []Word {
	sx := float64(r.Dx()) / float64(w)
	// x is the frame column of column c of ink, in logical pixels.
	x := func(c float64) int {
		return int(math.Round((float64(r.Min.X) + min(c, float64(w))*sx) / scale))
	}
	blank := blankColumns(ink, w)
	y0, y1 := int(float64(r.Min.Y)/scale), int(float64(r.Max.Y)/scale)
	var (
		words []Word
		cur   []rune
		at    []int // the step each character of cur was read at
		conf  float32
		prev  int
		space bool // a space follows cur
		start int  // the column cur starts at
	)
	h := float64(r.Dy()) / (float64(stride) * sx) // the line's height in steps
	wideGap := shortBreak * h
	if pitch := widePitch(steps, alpha); pitch > 0 {
		wideGap = max(pitchFloor*h, pitchBreak*pitch)
	}
	// maxGap is the gap in steps past which a word breaks between a and b.
	maxGap := func(a, b rune) float64 {
		if !isWide(a) || !isWide(b) {
			return gapBreak * h
		}
		if unicode.Is(unicode.Hangul, b) {
			return max(wideGap, gapBreak*h)
		}
		return wideGap
	}
	// wideLetter reports whether ch, read at step j, is far from the last
	// character of cur only because one of them is a wide letter, as m is. No
	// gap lies between them then. An unsure character may be a picture's, and
	// does not join.
	wideLetter := func(ch rune, j int, prob float32) bool {
		if min(conf, prob) < loneFloor || !joins(cur[len(cur)-1], ch) {
			return false
		}
		from, to := widestBlank(blank, at[len(at)-1]*stride, (j+1)*stride)
		return !blank[from] || to-from < wordGap
	}
	// flush ends the word cur. The next character is read at step next.
	flush := func(next int) {
		if len(cur) == 0 {
			return
		}
		from, end, begin := start, (at[len(at)-1]+1)*stride, next*stride
		if next < len(steps) {
			to, on := widestBlank(blank, end, begin)
			end, begin = min(to, end+glyphReach), max(on, begin-glyphReach)
		} else {
			end = inkEnd(blank, end)
		}
		start = begin
		if len(cur) == 1 && (conf < loneFloor || conf < boxFloor && strings.ContainsRune(boxShapes, cur[0])) {
			cur, at = nil, nil
			return
		}
		chars := make([]image.Rectangle, len(cur))
		left := x(float64(from))
		for i := range cur {
			right := x(float64(end))
			if i+1 < len(cur) {
				right = x(float64((at[i]+at[i+1]+1)*stride) / 2)
			}
			chars[i] = image.Rect(left, y0, max(right, left+1), y1)
			left = chars[i].Max.X
		}
		words = append(words, Word{
			Text:       string(cur),
			Box:        image.Rect(chars[0].Min.X, y0, chars[len(chars)-1].Max.X, y1),
			Chars:      chars,
			Confidence: conf,
		})
		cur, at = nil, nil
	}
	for j, st := range steps {
		best := st.Class
		if best != prev && best != 0 {
			ch := alpha[best-1]
			if ch == ' ' {
				space = true
			} else {
				if len(cur) > 0 && (space || float64(j-at[len(at)-1]) > maxGap(cur[len(cur)-1], ch) && !wideLetter(ch, j, st.Prob)) {
					flush(j)
				}
				space = false
				if start == 0 && len(cur) == 0 {
					start = inkStart(blank, j*stride)
				}
				if len(cur) == 0 {
					conf = st.Prob
				}
				conf = min(conf, st.Prob)
				cur = append(cur, ch)
				at = append(at, j)
			}
		}
		prev = best
	}
	flush(len(steps))
	return words
}

const (
	// blankInk is the most ink of a blank column, as a share of a full
	// column's.
	blankInk = 0.02
	// glyphGap is the widest blank inside a character's ink, or between it and
	// the comma after it, in columns.
	glyphGap = 2
	// glyphReach is how far the ink of a word's first or last character goes on
	// from its step, in columns. Ink that goes on further is the fill or border
	// of a button.
	glyphReach = 12
	// glyphLead is how far before its step a line's first character starts when
	// the ink before it goes on past glyphReach, in columns.
	glyphLead = 4
)

// blankColumns reports which of the w columns of ink are blank. A row with ink
// in every column is a line above or below the text, as in a table, and does
// not count.
func blankColumns(ink []float32, w int) []bool {
	sums := make([]float32, w)
	for row := range slices.Chunk(ink, w) {
		if slices.Min(row) > blankInk {
			continue
		}
		for x, v := range row {
			sums[x] += v
		}
	}
	blank := make([]bool, w)
	for x, v := range sums {
		blank[x] = v <= blankInk*float32(len(ink)/w)
	}
	return blank
}

// widestBlank returns the widest blank run between columns a and b, the gap
// between two words, or a and b when there is none. The recognizer can read a
// word's last character over its first strokes, and a comma over the character
// before it, so the word ends at the gap and not at the last step.
func widestBlank(blank []bool, a, b int) (int, int) {
	from, to := a, a
	for c := a; c < min(b, len(blank)); c++ {
		start := c
		for c < min(b, len(blank)) && blank[c] {
			c++
		}
		if c-start > to-from {
			from, to = start, c
		}
	}
	if from == to {
		return a, b
	}
	return from, to
}

// inkEnd returns where the ink that goes on from column x ends, or x when it
// goes on past glyphReach.
func inkEnd(blank []bool, x int) int {
	end := x
	for c := x; c < len(blank) && c-end <= glyphGap; c++ {
		if !blank[c] {
			end = c + 1
		}
	}
	if end-x > glyphReach {
		return x
	}
	return end
}

// inkStart returns where the ink that leads up to column x starts, or
// glyphLead before x when it starts past glyphReach.
func inkStart(blank []bool, x int) int {
	start := x
	for c := x - 1; c >= 0 && start-c-1 <= glyphGap; c-- {
		if !blank[c] {
			start = c
		}
	}
	if x-start > glyphReach {
		return x - glyphLead
	}
	return start
}
