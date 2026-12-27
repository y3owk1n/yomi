package yomi

import (
	"image"
	"slices"
	"strings"
	"unicode"

	"github.com/y3owk1n/yomi/internal/linefind"
	"github.com/y3owk1n/yomi/internal/nn"
)

// read reads l, line i of the page, with the recognizers pick chooses for it.
// Each step after the first reads the line again where the steps before it are
// known to misread.
func (p *page) read(i int, l prepared) []Word {
	if l.x == nil {
		return nil
	}
	r, leastSure := p.recognize(l)
	if leastSure < phoneticDoubt {
		r = p.readPhonetic(l, r)
	}
	if c := p.cjkLabel(l, r); c.by != nil {
		r = c
	}
	if c := p.cjkLine(l, r); c.by != nil {
		r = c
	}
	if r.by == nil {
		return nil
	}
	family := r.by.net.Family
	if family == "rtl" && !p.region {
		l, r = p.tallRead(i, l, r)
	}
	if !p.region && (family == "indic" || r.by == p.base) {
		l, r = p.shortRead(i, l, r)
	}
	latin := r.by == p.base
	if latin && !p.region {
		l, r = p.reread(i, p.boxes[i].Bold, 0, l, r)
		l, r = p.italicRead(l, r)
		l, r = twinRead(l, r)
	}
	if family == "cjk" && !p.region {
		l, r = p.reread(i, p.boxes[i].Glyph, glyphCropLead, l, r)
	}
	if family == "cjk" && r.by != p.base {
		r = p.latinRuns(l, r)
	}
	if family == "cjk" || family == "western" {
		r = endMark(l, r).oneStop()
	}
	words := p.words(i, l, r)
	if (latin || family == phoneticFamily) && !p.region {
		words = p.readSizes(p.boxes[i], words)
	}
	return words
}

// besideNothing is the sureness a family needs for a word where the router's
// family read nothing.
const besideNothing = 0.85

// A short line is read again from taller crops when its reading is under
// shortDoubt. The new reading stays when it is surer by over shortLead.
const (
	shortDoubt = 0.9
	shortLead  = 0.1
)

// A Latin line is read again up to wordWide prepared pixels wide and from wordDoubt,
// since photos hold many unsure scraps. Its new reading must be at least wordSure.
const (
	wordWide  = 64
	wordDoubt = 0.45
	wordSure  = 0.85
)

// shortRead returns the reading of Latin or Indic line i that stays, with the line it
// came from. The first crop can cut off the signs above bold Hindi letters, and
// makes a small Latin a read as @. A Latin word must not lose a character.
func (p *page) shortRead(i int, l prepared, r reading) (prepared, reading) {
	latin, sure := r.by == p.base, r.sureness()
	if sure >= shortDoubt || l.w > tallWide || latin && (l.w > wordWide || sure < wordDoubt) {
		return l, r
	}
	q, t := p.tallRead(i, l, r)
	if t.sureness() <= sure+shortLead {
		return l, r
	}
	if latin && (t.sureness() < wordSure || t.count(notSpace) < r.count(notSpace)) {
		return l, r
	}
	return q, t
}

// recognize returns the surest reading of l, and for a line it reads as Latin
// the probability of its least sure character, else 1. The reading is of no
// recognizer when none was tried.
func (p *page) recognize(l prepared) (r reading, leastSure float64) {
	var (
		sure float64
		base reading // the base model's, if it was tried
		// other is the surest reading of the other models.
		other     reading
		otherSure float64
		// nothing is whether the router's family read a short line as nothing.
		nothing bool
	)
	tried := p.pick(l.route, l.w, p.families)
	for k, m := range tried {
		// cjkLabel reads such a line with the CJK recognizer.
		if nothing && (m.net.Family == "cjk" || !l.route.maybe(m.net.Family)) {
			continue
		}
		c := m.read(l.x, l.w)
		v := c.sureness()
		if m == p.base {
			base = c
		}
		// A short line the router's family reads as nothing is mostly an icon or a
		// mark, and the page's main family would read it as characters. That family
		// must be sure of a word there.
		if k == 0 && v == 0 && l.w < pageWidth {
			nothing = true
			continue
		}
		if nothing && (v < besideNothing || c.count(unicode.IsLetter) < 2) {
			continue
		}
		if m.net.Family == "cjk" && c.count(isCJK) >= 2 {
			v += cjkLead
		}
		if m != p.base && v > otherSure {
			other, otherSure = c, v
		}
		if r.by == nil || v > sure {
			r, sure = c, v
		}
	}
	if r.by == p.base && otherSure >= sparseSure && r.sparse(l.w, other) {
		return other, 1
	}
	if r.by == p.base {
		return r, r.leastSure()
	}
	if r.by == nil || !r.mostlyASCII() {
		return r, 1
	}
	// A line another script's recognizer reads as mostly ASCII is Latin it was
	// sent away from, often for an arrow or icon beside a word, and the base
	// recognizer reads it too. The surer read stays. A read with CJK in it
	// stays as it is, since the base recognizer reads the CJK as noise, as 宗卷
	// after Macintosh HD, and latinRuns rereads its Latin.
	if !slices.Contains(tried, p.base) && r.count(isCJK) == 0 {
		base = p.base.read(l.x, l.w)
		if base.sureness() >= sure {
			return base, base.leastSure()
		}
	}
	// The CJK recognizer has no æ or é, and can be surer of the @ or 6 it reads
	// instead than the base recognizer is of the right letter.
	if r.by.net.Family == "cjk" && !r.sureCJK() {
		if base.by == nil {
			base = p.base.read(l.x, l.w)
		}
		if base.latinBeyond(r.by) {
			return base, base.leastSure()
		}
		// It can also be sure of the o it reads for a ʊ, which the base
		// recognizer doubts.
		return r, min(r.leastSure(), base.leastSure())
	}
	return r, 1
}

// readPhonetic reads l, a line of Latin read as r, again with the phonetic
// recognizer. The new reading stays when it has a phonetic letter, unless l is in
// italics, whose v it reads as ʊ.
func (p *page) readPhonetic(l prepared, r reading) reading {
	m, ok := p.byFamily[phoneticFamily]
	if !ok || r.by == m {
		return r
	}
	if q := m.read(l.x, l.w); q.latinBeyond(p.base) && !p.surerItalic(l, q) {
		return q
	}
	return r
}

// glyphCropLead is how much surer the read from a line's Glyph crop must be.
const glyphCropLead = 0.1

// reread reads line i, a headline, again from crop, its Bold or Glyph, when it has
// one. The new reading stays when it is surer by over lead. It returns the reading
// that stays with the line it came from. Lines of other scripts have these crops
// too, wrong ones.
func (p *page) reread(i int, crop image.Rectangle, lead float64, l prepared, r reading) (prepared, reading) {
	if crop.Empty() {
		return l, r
	}
	q := p.prepare(i, crop)
	if q.x == nil {
		return l, r
	}
	if b := r.by.read(q.x, q.w); b.sureness() > r.sureness()+lead {
		return q, b
	}
	return l, r
}

// twinWide is the most prepared pixels wide a line can be for twinRead, twinDoubt the
// probability its least sure narrow letter must be under, and twinStretch how much wider
// the line is made.
const (
	twinWide    = 160
	twinDoubt   = 0.98
	twinStretch = 1.1
)

// twinRead reads l again a little wider when r, its reading, may have taken two narrow
// letters for one, as in Al for All. The new reading stays, with its line, when all it
// adds is narrow letters beside their twins.
func twinRead(l prepared, r reading) (prepared, reading) {
	narrow := func(c rune) bool { return strings.ContainsRune("fIijlrt;", c) }
	if l.w > twinWide || r.leastSureOf(narrow) >= twinDoubt {
		return l, r
	}
	q := l.widen(twinStretch)
	t := r.by.read(q.x, q.w)
	was, now := r.text(), t.text()
	added := len(now) - len(was)
	if added > 0 && t.count(narrow)-r.count(narrow) == added && slices.Equal(slices.Compact(now), slices.Compact(was)) {
		return q, t
	}
	return l, r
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

// cjkLabel reads l, a line under pageWidth, with the CJK recognizer when the
// model New was given read it without a CJK character, or nothing read it.
// The router can send a label of two to four Han characters to Western,
// Indic or Southeast Asian by a wide margin, and a family not on the page
// falls back to that model, so the label reads as Latin noise. A line another
// family's recognizer read stays, since the CJK recognizer can read a short
// Hindi word as Han. The CJK read stands when it is two or more characters,
// all Han, kana or Hangul, at cjkLabelSure. It returns no reading otherwise.
//
// On a page with no CJK hint it reads only a line the base model read as
// noise (not plainLatin). That is 801 of 4,629 short lines on English pages,
// and 702 of 761 Chinese labels.
func (p *page) cjkLabel(l prepared, r reading) reading {
	m, ok := p.byFamily["cjk"]
	if p.router == nil || !ok || l.w >= pageWidth || r.by != nil && r.by != p.base {
		return reading{}
	}
	if r.count(isCJK) > 0 {
		return reading{}
	}
	if !p.hinted && (r.by == nil || r.plainLatin()) {
		return reading{}
	}
	c := m.read(l.x, l.w)
	if n := c.count(isCJK); n >= 2 && n == c.count(notSpace) && c.sureness() >= cjkLabelSure {
		return c
	}
	return reading{}
}

// lineDoubt is the probability of its least sure character under which cjkLine reads a
// line again, and lineSure the sureness that the new reading needs. A grid of coloured
// squares read as 国安2 at 0.72.
const (
	lineDoubt = 0.95
	lineSure  = 0.8
)

// cjkLine reads l, a line of at least pageWidth, with the CJK recognizer when the
// router picked it and CJK is not on the page. The base model reads such a line, as
// 会议纪要 2026.pdf in an English list of files, and can read only the Latin in it.
// The CJK read stands when it is the surer one, at lineSure, with two or more
// CJK characters. It returns no reading otherwise.
func (p *page) cjkLine(l prepared, r reading) reading {
	m, ok := p.byFamily["cjk"]
	if p.router == nil || !ok || l.w < pageWidth || r.by != p.base || l.route.labels[0] != "cjk" ||
		p.families == nil || p.families["cjk"] > 0 || r.leastSure() >= lineDoubt {
		return reading{}
	}
	if c := m.read(l.x, l.w); c.count(isCJK) >= 2 && c.sureness() >= max(lineSure, r.sureness()) {
		return c
	}
	return reading{}
}

// tallRead reads line i again from taller crops while r, its reading, is unsure,
// and returns the surest with the line it came from. The finder sizes a crop by the
// height of the glyphs. The joined letters of a short Arabic word are low for their
// font's line, so the crop is tighter than the ones r.by trained on. r.by makes
// every read, so their sureness compares.
func (p *page) tallRead(i int, l prepared, r reading) (prepared, reading) {
	doubt := tallDoubt
	if l.w > tallWide {
		doubt = tallWideDoubt
	}
	sure := r.sureness()
	for _, crop := range tallCrops(p.boxes, i) {
		if sure >= doubt {
			break
		}
		q := p.prepare(i, crop)
		if q.x == nil {
			continue
		}
		if t := r.by.read(q.x, q.w); t.sureness() > sure {
			l, r, sure = q, t, t.sureness()
		}
	}
	return l, r
}

// readNoUrdu reads right-to-left line i, prepared as l, without urduLetters.
func (p *page) readNoUrdu(i int, l prepared) []Word {
	l, r := p.tallRead(i, l, p.noUrdu.read(l.x, l.w))
	return p.words(i, l, r)
}

const (
	// marksFamily is the family of models/rtlmarks. The router has no class for it.
	marksFamily = "rtl-marks"
	// marksSure is the least confidence of a word that its recognizer reads with a
	// vowel sign.
	marksSure = 0.4
	// marksSureUrdu is marksSure in a line that it reads Urdu letters in. Urdu seldom
	// has signs.
	marksSureUrdu = 0.8
	// marksSureAlone is marksSure for a word whose letters the right-to-left recognizer
	// reads the same, without the sign.
	marksSureAlone = 0.6
	// marksDoubt is the sureness under which it reads a line from marksCrop too.
	marksDoubt = 0.98
	// marksWide is the width over which it reads only the parts of that crop with signs.
	marksWide = 200
	// plainDoubt is the sureness of the right-to-left recognizer under which a line
	// may have signs that marksFamily missed.
	plainDoubt = 0.95
)

// withoutSigns returns s without its vowel signs.
func withoutSigns(s string) string {
	return strings.Map(func(r rune) rune {
		if isVowelSign(r) {
			return -1
		}
		return r
	}, s)
}

// marksCrop returns a second crop for the recognizer of marksFamily, sized by all of
// the ink. The finder sizes a line by the height of its letters, which the signs hide.
func marksCrop(ink image.Rectangle) image.Rectangle {
	h := ink.Dy()
	return image.Rect(ink.Min.X-h/4, ink.Min.Y-max(1, h/5), ink.Max.X+h/4, ink.Max.Y+max(1, h/10))
}

// withMarks returns words, which r read in line i, prepared as l, with those that
// have vowel signs as the recognizer of marksFamily reads them. It rereads every line
// of Arabic letters, since the right-to-left recognizer is often sure of the wrong
// letter it reads for one with a sign.
func (p *page) withMarks(i int, l prepared, r reading, words []Word) []Word {
	m, ok := p.byFamily[marksFamily]
	if !ok || r.by.net.Family != "rtl" || r.count(isArabicLetter) == 0 {
		return words
	}
	marks := m.read(l.x, l.w)
	signed := p.decode(l, marks)
	sure := marks.sureness()
	switch {
	case sure >= marksDoubt:
	case l.w > marksWide:
		signed = p.signedParts(i, m, signed)
	case marks.count(isVowelSign) > 0 || r.sureness() < plainDoubt:
		if q := p.inkMap(i, marksCrop(p.boxes[i].Ink)); q.x != nil {
			if t := m.read(q.x, q.w); t.sureness() > sure {
				signed = p.decode(q, t)
			}
		}
	}
	least := float32(marksSure)
	if slices.ContainsFunc(signed, hasUrdu) {
		least = marksSureUrdu
	}
	for _, w := range signed {
		if w.Confidence < least || !strings.ContainsFunc(w.Text, isVowelSign) {
			continue
		}
		// The words whose middle is in w.
		from, to := 0, 0
		for _, o := range words {
			mid := (o.Box.Min.X + o.Box.Max.X) / 2
			if mid < w.Box.Min.X {
				from++
			}
			if mid < w.Box.Max.X {
				to++
			}
		}
		if to-from == 1 && w.Confidence < marksSureAlone && withoutSigns(w.Text) == words[from].Text {
			continue
		}
		words = slices.Replace(words, from, to, w)
	}
	return words
}

// signedParts returns words, which m read in line i, with each run of words that have
// vowel signs read again from marksCrop, where that read is surer. The part it reads
// goes a crop's height past the run on each side.
func (p *page) signedParts(i int, m *Model, words []Word) []Word {
	signed := func(w Word) bool { return strings.ContainsFunc(w.Text, isVowelSign) }
	crop := marksCrop(p.boxes[i].Ink)
	var out []Word
	for len(words) > 0 {
		n := 0
		for n < len(words) && signed(words[n]) == signed(words[0]) {
			n++
		}
		run := words[:n]
		words = words[n:]
		if signed(run[0]) {
			run = p.readPart(i, m, crop, run)
		}
		out = append(out, run...)
	}
	return out
}

// readPart returns run, words of line i, as m reads them in the part of crop around
// them, if that is surer.
func (p *page) readPart(i int, m *Model, crop image.Rectangle, run []Word) []Word {
	from, to := run[0].Box.Min.X, run[len(run)-1].Box.Max.X
	part := crop.Intersect(image.Rect(from-crop.Dy(), crop.Min.Y, to+crop.Dy(), crop.Max.Y))
	q := p.inkMap(i, part)
	if q.x == nil {
		return run
	}
	again := slices.DeleteFunc(p.decode(q, m.read(q.x, q.w)), func(w Word) bool {
		mid := (w.Box.Min.X + w.Box.Max.X) / 2
		return mid < from || mid >= to
	})
	if confidence(again) > confidence(run) {
		return again
	}
	return run
}

const (
	// partsMargin is how much surer the read of a line's larger side must be.
	partsMargin = 0.03
	// cutSlack is how much less sure that read may be when it has no mixedCase
	// word and the line's read has.
	cutSlack = 0.1
	// sureCase is the sureness from which a mixedCase word is a name. In test
	// rows, half of the names were as sure, and 2% of the misreads.
	sureCase = 0.99
	// sureLetters is the sureness over which a letter adds to a read's weight.
	sureLetters = 0.8
)

// readSizes reads a line of two type sizes as its two sides. words is its read
// as one line. That crop fits the smaller side, so only the larger is in doubt.
// Where the finder is sure of the cut, the two sides replace words if the larger
// side's own read is surer. On a line of one size the two reads are about as sure.
//
// In a crop too low for the larger side, s, c, o and z read as their capitals, as
// in eSSenCe. If words still has such a word, readSizes reads the larger side at
// every cut and keeps the read with the most weight that has none. A word read at
// sureCase or over is a name in mixed case, such as DocuSign.
func (p *page) readSizes(box linefind.Box, words []Word) []Word {
	if box.Parts != nil {
		s := p.cutAt(box.Parts)
		if alone := s.read(s.large); confidence(alone) > confidence(s.within(words))+partsMargin {
			words = s.with(alone)
		}
	}
	misread := func(w Word) bool { return w.Confidence < sureCase && mixedCase(w) }
	if !slices.ContainsFunc(words, misread) {
		return words
	}
	var (
		best  sides
		clean []Word
	)
	for _, parts := range box.Cuts {
		s := p.cutAt(parts)
		within := s.within(words)
		if !slices.ContainsFunc(within, misread) {
			continue
		}
		alone := s.read(s.large)
		// A Turkish word in capitals, as İZMİR, has İ too. It stays in capitals.
		dotted := slices.ContainsFunc(within, func(w Word) bool { return strings.ContainsRune(w.Text, 'İ') })
		if dotted && slices.ContainsFunc(alone, func(w Word) bool { return w.Text == strings.ToUpper(w.Text) }) {
			continue
		}
		if slices.ContainsFunc(alone, mixedCase) || confidence(alone) <= confidence(within)-cutSlack {
			continue
		}
		if clean == nil || weight(alone) > weight(clean) {
			best, clean = s, alone
		}
	}
	if clean == nil {
		return words
	}
	return best.with(clean)
}

// sides is a line cut in two, whose boxes are its left and right side.
type sides struct {
	page
	large int // the side of the larger type
}

func (p *page) cutAt(parts []linefind.Box) sides {
	s := sides{page: *p}
	s.boxes = parts
	if parts[1].Crop.Dy() > parts[0].Crop.Dy() {
		s.large = 1
	}
	return s
}

func (s *sides) read(i int) []Word { return s.page.read(i, s.prepare(i, s.boxes[i].Crop)) }

// within returns those of words that are on the larger side.
func (s *sides) within(words []Word) []Word {
	side := s.boxes[s.large].Crop
	var in []Word
	for _, w := range words {
		if x := (w.Box.Min.X + w.Box.Max.X) / 2; x >= side.Min.X && x < side.Max.X {
			in = append(in, w)
		}
	}
	return in
}

// weight adds up how far over sureLetters each letter of words was read. By mean
// sureness, "voice" beat "voice over" and left "over" with the smaller text.
func weight(words []Word) float64 {
	sum := 0.0
	for _, w := range words {
		sum += float64(len(w.Chars)) * (float64(w.Confidence) - sureLetters)
	}
	return sum
}

// with returns the line with large as its larger side.
func (s *sides) with(large []Word) []Word {
	if s.large == 0 {
		return append(large, s.read(1)...)
	}
	return append(s.read(0), large...)
}

// mixedCase reports whether w has a capital after a small letter, or two
// capitals and a small letter. An @ or İ counts as a small letter, since a, e and i
// read as them in a crop too low, as in @XCUS@ and KİOSK.
func mixedCase(w Word) bool {
	upper, lower := 0, false
	for _, r := range w.Text {
		if unicode.IsUpper(r) {
			if lower {
				return true
			}
			upper++
		}
		lower = lower || unicode.IsLower(r) || r == '@' || r == 'İ'
	}
	return upper > 1 && lower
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

// latinDoubt and latinContext bound latinRuns. A run is reread when it holds
// a digit or a character under latinDoubt, which kept 19 of the 20 runs the
// reread changed on the CJK sets and skipped half the rest. The base model
// reads latinContext steps past the run's ends.
const (
	latinDoubt   = 0.9
	latinContext = 6
)

// latinRuns rereads with the base model the runs of Latin the CJK recognizer
// read in l, as Apple or macOS in a Chinese sentence, where it reads l as 1
// and O as 0. A run is ASCII letters and digits, two letters or more, and is
// reread when it holds a digit or a character under latinDoubt. The base
// model's characters from two steps before the run's first to two after its
// last, short of the characters around it, replace the run's when they are
// as many, all ASCII letters and digits and as sure. A read of another length
// or with other characters took in part of a character beside the run, as J
// for the edge of 到 or ( for （.
func (p *page) latinRuns(l prepared, r reading) reading {
	var (
		at   []int // the step each character was read at
		text []rune
	)
	for j, c := range r.chars {
		at, text = append(at, j), append(text, c)
	}
	base, steps := p.base, r.steps
	stride := base.net.Stride
	out := steps
	for i := 0; i < len(at); {
		if !isAlnum(text[i]) {
			i++
			continue
		}
		first, letters, doubt := i, 0, false
		for ; i < len(at) && isAlnum(text[i]); i++ {
			if unicode.IsLetter(text[i]) {
				letters++
			}
			doubt = doubt || unicode.IsDigit(text[i]) || steps[at[i]].Prob < latinDoubt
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
		b := base.read(l.columns(wlo*stride, whi*stride))
		b.steps = b.steps[lo-wlo : hi-wlo]
		ws := b.steps
		// The window starts past the space the CJK recognizer read before the
		// run, and the base model can read that space a step later, as before
		// GB in 402.84 GB. A space at either end of its read is dropped.
		k0 := slices.IndexFunc(ws, func(st nn.Step) bool { return st.Class != 0 && base.alpha[st.Class-1] != ' ' })
		k1 := len(ws) - 1
		for k1 > k0 && (ws[k1].Class == 0 || base.alpha[ws[k1].Class-1] == ' ') {
			k1--
		}
		if b.sureness() < (reading{r.by, steps[lo:hi]}).sureness() {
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
				c := base.alpha[st.Class-1]
				if !isAlnum(c) || r.by.alnum[c] == 0 {
					n = -1
					break
				}
				run[k].Class = r.by.alnum[c]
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
	return reading{r.by, out}
}

// endContext is how many steps endMark reads again.
const endContext = 10

// endMark adds the full stop or comma that r, a reading of l, missed at its
// end. A mark with nothing after it is often left out, so when the line's
// ink ends in one its last endContext steps are read again with a blank step
// after them. The mark stands when it follows the letter the line ended on.
func endMark(l prepared, r reading) reading {
	steps, alpha := r.steps, r.by.alpha
	last := r.last()
	if last < 0 || !unicode.IsLetter(alpha[steps[last].Class-1]) || !endsLow(l.x, l.w) {
		return r
	}
	stride := r.by.net.Stride
	lo := max(0, len(steps)-endContext)
	again := r.by.read(l.columns(lo*stride, (len(steps)+1)*stride))
	ws, mark := again.steps, again.last()
	if mark < 1 || !strings.ContainsRune(".,。、", alpha[ws[mark].Class-1]) {
		return r
	}
	k := mark - 1
	for k >= 0 && (ws[k].Class == 0 || ws[k].Class == ws[mark].Class) {
		k--
	}
	if k < 0 || ws[k].Class != steps[last].Class {
		return r
	}
	out := append(slices.Clone(steps), nn.Step{Prob: 1})
	out[max(last+1, min(lo+mark, len(steps)))] = ws[mark]
	return reading{r.by, out}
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

func (p *page) decode(l prepared, r reading) []Word {
	return decode(r, l.x, l.r.Sub(p.frame.Rect.Min), l.w, p.scale)
}

// words returns the words of r, a reading of l, with their lookalikes settled.
func (p *page) words(i int, l prepared, r reading) []Word {
	if r.by.net.Family == "cjk" {
		r.settleHan()
	}
	words := p.decode(l, r)
	if r.by.net.Family == "cjk" && r.by != p.base {
		words = p.latinStrips(l, r, words)
	}
	words = p.withMarks(i, l, r, words)
	if r.by != p.base {
		words = slices.DeleteFunc(words, func(w Word) bool { return w.Text == roundIcon })
	}
	words = p.joinHighlights(words)
	alike := lookalikeOf
	if r.by.net.Family == phoneticFamily {
		alike = phoneticLookalikeOf
	}
	settleDigits(words)
	settleScripts(words, alike)
	settleCapitalI(words)
	settleKana(words)
	settleQuotes(words)
	for i := range words {
		logicalOrder(&words[i])
		splitHehHamza(&words[i], 'ۀ')
		settleLink(&words[i])
		p.settleZero(l, &words[i])
		next := p.frame.Rect.Max.X
		if i+1 < len(words) {
			next = words[i+1].Box.Min.X
		}
		p.settleStop(l, &words[i], next)
	}
	return words
}
