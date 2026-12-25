package yomi

import (
	"slices"
	"strings"
	"unicode"
)

// Latin, Cyrillic and Greek share letters that draw the same in most fonts
// (o, о and ο), so no recognizer can tell them apart from pixels. A word on
// screen is written in one script, so script.go settles each word's
// lookalikes on the script of its unambiguous letters, or failing that on the
// line's.

type script int

const (
	latinScript script = iota
	cyrillicScript
	greekScript
)

// lookalikes lists each group of letters that draw alike: Latin, Cyrillic,
// Greek, with 0 where a script has no such letter.
var lookalikes = [][3]rune{
	{'a', 'а', 0},
	{'c', 'с', 0},
	{'e', 'е', 0},
	{'o', 'о', 'ο'},
	{'p', 'р', 'ρ'},
	{'x', 'х', 'χ'},
	{'y', 'у', 0},
	{'i', 'і', 0},
	{'j', 'ј', 0},
	{'s', 'ѕ', 0},
	{'v', 0, 'ν'},
	{'A', 'А', 'Α'},
	{'B', 'В', 'Β'},
	{'C', 'С', 0},
	{'E', 'Е', 'Ε'},
	{'H', 'Н', 'Η'},
	{'I', 'І', 'Ι'},
	{'J', 'Ј', 0},
	{'K', 'К', 'Κ'},
	{'M', 'М', 'Μ'},
	{'N', 0, 'Ν'},
	{'O', 'О', 'Ο'},
	{'P', 'Р', 'Ρ'},
	{'S', 'Ѕ', 0},
	{'T', 'Т', 'Τ'},
	{'X', 'Х', 'Χ'},
	{'Y', 0, 'Υ'},
	{'Z', 0, 'Ζ'},
}

// phoneticAlike lists the phonetic letters that draw like a Greek or Cyrillic
// letter, in lookalikes' order. Only a line the phonetic recognizer read
// settles them.
var phoneticAlike = [][3]rune{
	{'ɑ', 0, 'α'},
	{'ɛ', 0, 'ε'},
	{'ɜ', 'з', 0},
}

var (
	lookalikeOf         = groupOf(lookalikes)
	phoneticLookalikeOf = groupOf(slices.Concat(lookalikes, phoneticAlike))
)

// groupOf maps each letter to its group.
func groupOf(groups [][3]rune) map[rune][3]rune {
	m := map[rune][3]rune{}
	for _, g := range groups {
		for _, r := range g {
			if r != 0 {
				m[r] = g
			}
		}
	}
	return m
}

func scriptOfLetter(r rune) (script, bool) {
	if _, ambiguous := lookalikeOf[r]; ambiguous {
		return 0, false
	}
	switch {
	case unicode.Is(unicode.Cyrillic, r):
		return cyrillicScript, true
	case unicode.Is(unicode.Greek, r):
		return greekScript, true
	case unicode.Is(unicode.Latin, r):
		return latinScript, true
	}
	return 0, false
}

// dominant returns the script most of text's unambiguous letters belong to.
func dominant(text string) (script, bool) {
	var n [3]int
	for _, r := range text {
		if s, ok := scriptOfLetter(r); ok {
			n[s]++
		}
	}
	best := latinScript
	for s := range n {
		if n[s] > n[best] {
			best = script(s)
		}
	}
	return best, n[best] > 0
}

// settleScripts rewrites the lookalike letters of each word in the script of
// the word's other letters, or of the line's when the word has none. alike is
// lookalikeOf or phoneticLookalikeOf.
func settleScripts(words []Word, alike map[rune][3]rune) {
	var all []rune
	for _, w := range words {
		all = append(all, []rune(w.Text)...)
	}
	line, _ := dominant(string(all))
	for i := range words {
		s, ok := dominant(words[i].Text)
		if !ok {
			s = line
		}
		rs := []rune(words[i].Text)
		changed := false
		for j, r := range rs {
			if g, ambiguous := alike[r]; ambiguous && g[s] != 0 && g[s] != r {
				rs[j], changed = g[s], true
			}
		}
		if changed {
			words[i].Text = string(rs)
		}
	}
}

// urduLetters are the letters of the right-to-left recognizer that Arabic and
// Persian do not use. It misreads some of their dotted letters as ٹ.
const urduLetters = "ٹڈڑںھہۂۃےۓ"

func isArabicLetter(r rune) bool { return unicode.Is(unicode.Arabic, r) && unicode.IsLetter(r) }

// isVowelSign reports whether r is a vowel sign of Arabic. unicode.Arabic has
// none of them.
func isVowelSign(r rune) bool { return r >= '\u064b' && r <= '\u0652' || r == '\u0670' }

func hasUrdu(w Word) bool { return strings.ContainsAny(w.Text, urduLetters) }

// arabicOrPersian reports whether lines are a page of Arabic or Persian, where
// fewer than one word in twelve reads with an Urdu letter. On an Urdu page about
// two in five do, and fewer in Nastaliq. A page under 30 words has too few to
// tell, and counts as Urdu.
func arabicOrPersian(lines []Line) bool {
	n, urdu := 0, 0
	for _, l := range lines {
		for _, w := range l.Words {
			if !strings.ContainsFunc(w.Text, isArabicLetter) {
				continue
			}
			n++
			if hasUrdu(w) {
				urdu++
			}
		}
	}
	return n >= 30 && urdu*12 < n
}

// Arabic and Persian write yeh and kaf with different letters, ي and ی, ك and
// ک, that draw alike at the start and in the middle of a word and differ only
// at its end. A recognizer reads the end, so settleYehKaf settles the rest on
// the page's word endings: Persian and Urdu when more words end in ی or ک
// than in ي or ك, Arabic otherwise. Letters only Persian and Urdu use are no
// evidence, since the recognizer reads Arabic's dots as them now and then.
var (
	toArabic  = map[rune]rune{'ی': 'ي', 'ک': 'ك'}
	toPersian = map[rune]rune{'ي': 'ی', 'ك': 'ک'}
)

// settleYehKaf reports whether the page's letters settled on Persian's. At the
// end of a word on an Arabic page, ی is the dotless ى, which draws the same.
func settleYehKaf(lines []Line) bool {
	votes := 0
	for _, l := range lines {
		for _, w := range l.Words {
			// The word's last Arabic letter, past any punctuation after it.
			rs := []rune(w.Text)
			end := len(rs) - 1
			for end >= 0 && !isArabicLetter(rs[end]) {
				end--
			}
			if end < 0 {
				continue
			}
			switch rs[end] {
			case 'ی', 'ک':
				votes++
			case 'ي', 'ك':
				votes--
			}
		}
	}
	to := toArabic
	if votes > 0 {
		to = toPersian
	}
	for i := range lines {
		for j := range lines[i].Words {
			w := &lines[i].Words[j]
			if !strings.ContainsAny(w.Text, "یکيك") {
				continue
			}
			rs := []rune(w.Text)
			for k, r := range rs {
				c, ok := to[r]
				rest := rs[k+1:]
				next := slices.IndexFunc(rest, func(r rune) bool { return !isVowelSign(r) })
				switch {
				case ok && next >= 0 && unicode.Is(unicode.Arabic, rest[next]):
					rs[k] = c
				case r == 'ی' && votes < 0:
					rs[k] = 'ى'
				}
			}
			w.Text = string(rs)
		}
	}
	return votes > 0
}

// settleTehMarbuta reads ة at the end of a word of a Persian page as هٔ. The
// two draw nearly alike in small type, and Persian ends almost no word in ة. A
// word with the article ال is Arabic, as العربية is in a list of languages.
func settleTehMarbuta(lines []Line) {
	for _, l := range lines {
		for i := range l.Words {
			if w := &l.Words[i]; !strings.Contains(w.Text, "ال") {
				splitHehHamza(w, 'ة')
			}
		}
	}
}

// splitHehHamza writes each letter in w that ends a run of Arabic letters as
// ه and the hamza above it, which share the letter's box. Persian spells هٔ
// so, and the recognizer reads it as the one letter ۀ.
func splitHehHamza(w *Word, letter rune) {
	if !strings.ContainsRune(w.Text, letter) {
		return
	}
	rs := []rune(w.Text)
	for i := len(rs) - 1; i >= 0; i-- {
		if rs[i] == letter && (i+1 == len(rs) || !isArabicLetter(rs[i+1])) {
			rs = slices.Replace(rs, i, i+1, 'ه', '\u0654')
			w.Chars = slices.Insert(w.Chars, i, w.Chars[i])
		}
	}
	w.Text = string(rs)
}
