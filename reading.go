package yomi

import (
	"slices"
	"unicode"

	"github.com/y3owk1n/yomi/internal/nn"
)

// reading is what one recognizer read in a line: its most likely class at each
// step, before the steps are made words. The zero reading is of no recognizer.
type reading struct {
	by    *Model
	steps []nn.Step
}

// chars yields each character read, spaces included, with the step it starts
// at. As CTC has it, a class repeated from the step before is one character,
// and class 0 is none.
func (r reading) chars(yield func(int, rune) bool) {
	prev := 0
	for j, st := range r.steps {
		if st.Class != prev && st.Class != 0 && !yield(j, r.by.alpha[st.Class-1]) {
			return
		}
		prev = st.Class
	}
}

// count returns how many of the characters read ok reports true for.
func (r reading) count(ok func(rune) bool) int {
	n := 0
	for _, c := range r.chars {
		if ok(c) {
			n++
		}
	}
	return n
}

// text returns the characters read.
func (r reading) text() []rune {
	var s []rune
	for _, c := range r.chars {
		s = append(s, c)
	}
	return s
}

// sureness is the mean probability of the characters read, each at its first
// step. Of two recognizers' readings of a line, the surer one stays.
func (r reading) sureness() float64 {
	var sum float64
	n := 0
	for j := range r.chars {
		sum += float64(r.steps[j].Prob)
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// leastSure returns the probability of the least sure character read, spaces
// aside, each at its surest step, or 1 when there is none.
func (r reading) leastSure() float64 { return r.leastSureOf(notSpace) }

// leastSureOf is leastSure of the characters that ok reports true for.
func (r reading) leastSureOf(ok func(rune) bool) float64 {
	low := 1.0
	for t := 0; t < len(r.steps); {
		c, prob := r.steps[t].Class, 0.0
		for ; t < len(r.steps) && r.steps[t].Class == c; t++ {
			prob = max(prob, float64(r.steps[t].Prob))
		}
		if c != 0 && ok(r.by.alpha[c-1]) {
			low = min(low, prob)
		}
	}
	return low
}

// last returns the last step that is not blank, or -1.
func (r reading) last() int {
	last := len(r.steps) - 1
	for last >= 0 && r.steps[last].Class == 0 {
		last--
	}
	return last
}

// oneStop returns r with one mark where a full stop and an ellipsis were read side by
// side. After a space that is the ellipsis, else the surer of the two. Its probability
// is the surer one's, since both say that there are dots.
func (r reading) oneStop() reading {
	var steps []nn.Step
	at, prior, before := 0, ' ', ' ' // before is the last character, prior the one before it
	for j, c := range r.chars {
		if c != '.' && c != '…' || before != '.' && before != '…' || c == before {
			at, prior, before = j, before, c
			continue
		}
		if steps == nil {
			steps = slices.Clone(r.steps)
		}
		prob := max(steps[at].Prob, steps[j].Prob)
		if prior == ' ' && before == '…' || prior != ' ' && steps[at].Prob >= steps[j].Prob {
			clearRun(steps, j)
		} else {
			clearRun(steps, at)
			at, before = j, c
		}
		steps[at].Prob = prob
	}
	if steps == nil {
		return r
	}
	return reading{r.by, steps}
}

// clearRun makes the steps of the character that starts at step j blank.
func clearRun(steps []nn.Step, j int) {
	for class := steps[j].Class; j < len(steps) && steps[j].Class == class; j++ {
		steps[j].Class = 0
	}
}

// plainLatin reports whether only ASCII letters, digits and spaces were read,
// at a sureness of 0.8 or more.
func (r reading) plainLatin() bool {
	for _, c := range r.chars {
		if !isAlnum(c) && c != ' ' {
			return false
		}
	}
	return r.sureness() >= 0.8
}

// mostlyASCII reports whether at least half the characters read are ASCII
// letters or digits.
func (r reading) mostlyASCII() bool {
	n := r.count(notSpace)
	return n > 0 && r.count(isAlnum)*2 >= n
}

// strayCJK and beyondSure decide when the base model's reading replaces a mostly
// ASCII one of the CJK recognizer, for a letter such as æ. Icons read as
// Han or Hangul came at 0.95 or less, and real characters beside Latin at 1.0.
// The base model read æ and é at 0.98 or more.
const (
	strayCJK   = 0.98
	beyondSure = 0.95
)

// sureCJK reports whether a Han, kana or Hangul character was read at strayCJK
// or more.
func (r reading) sureCJK() bool {
	return slices.ContainsFunc(r.steps, func(st nn.Step) bool {
		return st.Class != 0 && st.Prob >= strayCJK && isCJK(r.by.alpha[st.Class-1])
	})
}

// latinBeyond reports whether a Latin letter that m has no class for was read,
// at beyondSure or more. The letter must be beside another letter, since the
// base model can read a lone icon as ề.
func (r reading) latinBeyond(m *Model) bool {
	letter, beyond := false, false // of the character before
	for j, c := range r.chars {
		l := unicode.IsLetter(c)
		b := r.steps[j].Prob >= beyondSure && unicode.Is(unicode.Latin, c) && !slices.Contains(m.alpha, c)
		if l && letter && (b || beyond) {
			return true
		}
		letter, beyond = l, b
	}
	return false
}

// The base recognizer can be sure of the q it reads in a word of another script. Such
// a read has over sparseWidth prepared pixels for each letter, where Latin has about
// 16. Another family's read of twice the letters or more takes its place, when it is
// at least sparseSure.
const (
	sparseWidth = 40
	sparseSure  = 0.6
)

// sparse reports whether r has a letter or more, but few for its line w wide, and o
// at least twice as many.
func (r reading) sparse(w int, o reading) bool {
	n := r.count(unicode.IsLetter)
	return n > 0 && w > sparseWidth*n && o.count(unicode.IsLetter) >= 2*n
}

func notSpace(r rune) bool { return r != ' ' }

// isAlnum reports whether r is an ASCII letter or digit.
func isAlnum(r rune) bool {
	return r < 0x80 && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}
