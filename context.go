package yomi

import (
	"strings"
	"unicode"
)

// Some characters draw the same and only their neighbours tell them apart, as
// the letter o and the digit 0, or hiragana へ and katakana ヘ. context.go
// settles those, as script.go does for Latin, Cyrillic and Greek. A rule is
// here only if ordinary text does not break it.

// digitOf gives the digit each letter in it draws like.
var digitOf = map[rune]rune{
	'o': '0', 'O': '0', 'о': '0', 'О': '0',
	'з': '3', 'З': '3', 'l': '1', 'I': '1',
}

// settleDigits rewrites the letters of a number as the digits they draw like,
// as 0з:з0 to 03:30 and 201l년 to 2011년. A number is a run of digits, such
// letters and the marks between them, with a digit in it and no other Latin,
// Cyrillic or Greek letter beside it.
func settleDigits(words []Word) {
	for i := range words {
		rs := []rune(words[i].Text)
		changed := false
		for a := 0; a < len(rs); a++ {
			b := a
			for b < len(rs) && (isDigit(rs[b]) || digitOf[rs[b]] != 0 || strings.ContainsRune(":.,/", rs[b])) {
				b++
			}
			if b > a && settleNumber(rs, a, b) {
				changed = true
			}
			a = b
		}
		if changed {
			words[i].Text = string(rs)
		}
	}
}

// settleNumber settles the run rs[a:b] and reports whether it changed.
func settleNumber(rs []rune, a, b int) bool {
	letter := func(r rune) bool { return unicode.In(r, unicode.Latin, unicode.Cyrillic, unicode.Greek) }
	if a > 0 && letter(rs[a-1]) || b < len(rs) && letter(rs[b]) {
		return false
	}
	digits, time := false, false
	for _, r := range rs[a:b] {
		digits = digits || isDigit(r)
		time = time || r == ':'
	}
	if !digits {
		return false
	}
	changed := false
	for k := a; k < b; k++ {
		after := k > a && isDigit(rs[k-1])
		before := k+1 < b && (isDigit(rs[k+1]) || digitOf[rs[k+1]] != 0)
		ok := false
		switch digitOf[rs[k]] {
		case '0':
			// A small o may end a number, as in GPT-4o and the ordinal 1o.
			ok = time || after && (before || unicode.IsUpper(rs[k]))
		case '3':
			ok = time || after && before
		case '1':
			// 2l is two litres, so an l at the end needs a date or time after it.
			ok = after && (before || k+1 == b && b < len(rs) && strings.ContainsRune("年月日时時分년월일시분", rs[b]))
		}
		if ok {
			rs[k], changed = digitOf[rs[k]], true
		}
	}
	return changed
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }
