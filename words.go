package yomi

import (
	"image"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/y3owk1n/yomi/internal/linefind"
)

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
func widePitch(r reading) float64 {
	var gaps []int
	last := -1
	for j, c := range r.chars {
		wide := isWide(c)
		if wide && last >= 0 {
			gaps = append(gaps, j-last)
		}
		last = -1
		if wide {
			last = j
		}
	}
	if len(gaps) < 2 {
		return 0
	}
	slices.Sort(gaps)
	return float64(gaps[(len(gaps)-1)/2])
}

// decode is greedy CTC: the best class per step, repeats and blanks dropped,
// spaces splitting words, but for stray ones. A word's box spans the ink of its first to last
// character, and each character's box meets its neighbours' halfway between
// steps. It drops a lone character read below loneFloor, since that is nearly
// always an icon, such as a checkbox read as O or a search glass read as Q, and
// breaks a word at a gap wider than gapBreak, or pitchBreak between wide
// characters, unless a wide letter fills it.
func decode(read reading, ink []float32, r image.Rectangle, w int, scale float64) []Word {
	stride := read.by.net.Stride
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
		space bool // a space follows cur
		start int  // the column cur starts at
	)
	h := float64(r.Dy()) / (float64(stride) * sx) // the line's height in steps
	wideGap := shortBreak * h
	if pitch := widePitch(read); pitch > 0 {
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
		if next < len(read.steps) {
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
	stray := straySpaces(read, blank)
	for j, ch := range read.chars {
		if ch == ' ' {
			space = !stray[j]
			continue
		}
		prob := read.steps[j].Prob
		if len(cur) > 0 && (space || float64(j-at[len(at)-1]) > maxGap(cur[len(cur)-1], ch) && !wideLetter(ch, j, prob)) {
			flush(j)
		}
		space = false
		if start == 0 && len(cur) == 0 {
			start = inkStart(blank, j*stride)
		}
		if len(cur) == 0 {
			conf = prob
		}
		conf = min(conf, prob)
		cur = append(cur, ch)
		at = append(at, j)
	}
	flush(len(read.steps))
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

// thinChars are the characters about half as wide as the others in most fonts.
const thinChars = "iljtfrI.,:;'|![]()/1-"

const (
	// strayShare is the widest gap of a stray space, in the line's median space between
	// two words. In a line without one it is strayGap of the mean step from one
	// character to the next, or strayEven in a fixed-width font and in a link's ://.
	strayShare = 0.6
	strayGap   = 0.25
	strayEven  = 0.7
	// evenThin is the least step to or from a thin character of a line in a
	// fixed-width font, in its other steps. evenMin is the least of each to tell.
	evenThin = 0.9
	evenMin  = 3
)

// straySpaces returns the steps of the spaces in read that split an address, a file
// name or a call, as in example. com, https: // and name (). The marks in these have
// room around them in a fixed-width font, though less than a space.
func straySpaces(read reading, blank []bool) map[int]bool {
	var chars []rune
	var at []int
	for j, ch := range read.chars {
		chars, at = append(chars, ch), append(at, j)
	}
	stride := read.by.net.Stride
	gap := func(i int) float64 {
		from, to := widestBlank(blank, at[i-1]*stride, (at[i+1]+1)*stride)
		if !blank[from] {
			return 0
		}
		return float64(to - from)
	}
	var stray map[int]bool
	for i := 1; i+1 < len(chars); i++ {
		if chars[i] != ' ' {
			continue
		}
		if name, link := splitsName(chars, i); !name || gap(i) >= widestStray(chars, at, stride, link, gap) {
			continue
		}
		if stray == nil {
			stray = map[int]bool{}
		}
		stray[at[i]] = true
	}
	return stray
}

// splitsName reports whether chars[i], a space, is where text seldom has one, and
// whether it is in the :// of a link.
func splitsName(chars []rune, i int) (name, link bool) {
	a, b := chars[i-1], chars[i+1]
	var c rune
	for _, r := range chars[i+2:] {
		if r != ' ' {
			c = r
			break
		}
	}
	word := func(r rune) bool { return unicode.Is(unicode.Latin, r) || isDigit(r) || r == '_' }
	switch {
	case a == ':' && b == '/' && c == '/':
		return endsScheme(chars[:i-1]), true
	case b == ':' && c == '/':
		return endsScheme(chars[:i]), true
	case a == '/' && b == '/':
		return i > 1 && chars[i-2] == ':' && endsScheme(chars[:i-2]), true
	case a == '.':
		return unicode.Is(unicode.Latin, b) && unicode.IsLower(b), false
	case b == '.' || b == '/':
		return word(a) && word(c), false
	}
	return word(a) && b == '(' && c == ')', false
}

// schemes are what comes before the :// of the links that text shows.
var schemes = []string{"http", "https", "file", "ftp", "ssh", "git", "ws", "wss"}

// endsScheme reports whether the last word of chars is the scheme of a link.
func endsScheme(chars []rune) bool {
	i := len(chars)
	for i > 0 && unicode.IsLetter(chars[i-1]) {
		i--
	}
	return slices.Contains(schemes, strings.ToLower(string(chars[i:])))
}

// widestStray returns the gap under which a space of the line may be stray, in columns.
func widestStray(chars []rune, at []int, stride int, link bool, gap func(int) float64) float64 {
	var words []float64
	for i := 1; i+1 < len(chars); i++ {
		if chars[i] == ' ' && unicode.IsLetter(chars[i-1]) && unicode.IsLetter(chars[i+1]) {
			words = append(words, gap(i))
		}
	}
	if len(words) > 0 {
		slices.Sort(words)
		return strayShare * words[len(words)/2]
	}
	step, even := pitch(chars, at)
	if even || link {
		return strayEven * step * float64(stride)
	}
	return strayGap * step * float64(stride)
}

// pitch returns the mean step between the characters of a line that no space parts,
// and whether thin ones are as far from their neighbours as others are.
func pitch(chars []rune, at []int) (step float64, even bool) {
	var sum, n [2]float64
	for i := 1; i < len(chars); i++ {
		if chars[i-1] == ' ' || chars[i] == ' ' {
			continue
		}
		k := 0
		if strings.ContainsRune(thinChars, chars[i-1]) || strings.ContainsRune(thinChars, chars[i]) {
			k = 1
		}
		sum[k], n[k] = sum[k]+float64(at[i]-at[i-1]), n[k]+1
	}
	if n[0]+n[1] == 0 {
		return 0, false
	}
	return (sum[0] + sum[1]) / (n[0] + n[1]), min(n[0], n[1]) >= evenMin && sum[1]/n[1] >= evenThin*sum[0]/n[0]
}

// joinHighlights joins the Han and kana words that only the side of a highlight keeps
// apart. The room inside it reads as a space, which Chinese and Japanese do not have.
func (p *page) joinHighlights(words []Word) []Word {
	if len(p.fills) == 0 {
		return words
	}
	out := words[:0]
	for _, w := range words {
		if len(out) == 0 || !p.highlightParts(out[len(out)-1], w) {
			out = append(out, w)
			continue
		}
		a := &out[len(out)-1]
		a.Text += w.Text
		a.Box = a.Box.Union(w.Box)
		a.Chars = append(a.Chars, w.Chars...)
		a.Confidence = min(a.Confidence, w.Confidence)
	}
	return out
}

// fullMarks are the punctuation of Chinese and Japanese. Half of each glyph is blank.
const fullMarks = "，。、；：？！（）《》「」『』【】"

// highlightParts reports whether a fill starts or ends between a and b, which are Han,
// kana or fullMarks there, with less room outside the fill than a space takes.
func (p *page) highlightParts(a, b Word) bool {
	last, _ := utf8.DecodeLastRuneInString(a.Text)
	first, _ := utf8.DecodeRuneInString(b.Text)
	mark := func(r rune) bool { return strings.ContainsRune(fullMarks, r) }
	glyph := func(r rune) bool { return isWide(r) && !unicode.Is(unicode.Hangul, r) || mark(r) }
	if !glyph(last) || !glyph(first) {
		return false
	}
	from, to := a.Box.Max.X, b.Box.Min.X
	return slices.ContainsFunc(p.fills, func(f linefind.Fill) bool {
		r, room := f.Rect, f.Rect.Dy()/8
		if mark(last) || mark(first) {
			room = r.Dy() / 2
		}
		starts := from >= r.Min.X-room && from <= r.Min.X+room && to >= r.Min.X-1
		ends := to >= r.Max.X-room && to <= r.Max.X+room && from <= r.Max.X+1
		return (starts || ends) && r.Min.Y < a.Box.Max.Y && a.Box.Min.Y < r.Max.Y
	})
}
