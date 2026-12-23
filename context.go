package yomi

import (
	"slices"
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
		for a := 0; a < len(rs); a++ {
			b := a
			for b < len(rs) && (isDigit(rs[b]) || digitOf[rs[b]] != 0 || strings.ContainsRune(":.,/", rs[b])) {
				b++
			}
			settleNumber(rs, a, b)
			a = b
		}
		words[i].Text = string(rs)
	}
}

// settleNumber settles the run rs[a:b].
func settleNumber(rs []rune, a, b int) {
	letter := func(r rune) bool { return unicode.In(r, unicode.Latin, unicode.Cyrillic, unicode.Greek) }
	if a > 0 && letter(rs[a-1]) || b < len(rs) && letter(rs[b]) {
		return
	}
	if !slices.ContainsFunc(rs[a:b], isDigit) {
		return
	}
	time := slices.Contains(rs[a:b], ':')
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
			rs[k] = digitOf[rs[k]]
		}
	}
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// settleKana settles the kana and Han characters that draw alike:
//   - ヘ with no katakana after it is the particle へ.
//   - ー beside a Han character and after no kana is 一. After hiragana it is 一
//     only in a common word, as in 一度, since すげー人 is written too.
//   - カ and エ after a Han character and before no katakana are 力 and 工, as in
//     入力. After a number and before a counter, 力 is カ, as in 数カ月.
//
// 口 and ロ stay as read, since 口コミ and 米ロ are both common.
func settleKana(words []Word) {
	kata := func(r rune) bool { return unicode.Is(unicode.Katakana, r) || r == 'ー' }
	for i := range words {
		rs := []rune(words[i].Text)
		for k, r := range rs {
			var p, n rune
			if k > 0 {
				p = rs[k-1]
			}
			if k+1 < len(rs) {
				n = rs[k+1]
			}
			if kata(n) {
				continue
			}
			han := unicode.Is(unicode.Han, p)
			switch {
			case r == 'ヘ':
				rs[k] = 'へ'
			case r == 'ー' && unicode.Is(unicode.Hiragana, p):
				if strings.ContainsRune("度致般緒覧定", n) {
					rs[k] = '一'
				}
			case r == 'ー' && !kata(p) && (han || unicode.Is(unicode.Han, n)):
				rs[k] = '一'
			case (r == 'カ' || r == '力') && strings.ContainsRune("国國月所年条", n) &&
				(isDigit(p) || strings.ContainsRune("一二三四五六七八九十百数何", p)):
				rs[k] = 'カ'
			case r == 'カ' && han:
				rs[k] = '力'
			case r == 'エ' && han:
				rs[k] = '工'
			}
		}
		words[i].Text = string(rs)
	}
}

// settleQuotes makes the quote that follows an opening “ on a line of Chinese,
// Japanese or Korean the closing ”, where it was read as " or as a second “. A “
// after a space opens a quote of its own.
func settleQuotes(words []Word) {
	if !slices.ContainsFunc(words, func(w Word) bool { return strings.ContainsFunc(w.Text, isCJK) }) {
		return
	}
	open := false
	for i := range words {
		rs := []rune(words[i].Text)
		for k, r := range rs {
			switch {
			case r == '”':
				open = false
			case open && (r == '"' || r == '“' && k > 0):
				rs[k], open = '”', false
			case r == '“':
				open = true
			}
		}
		words[i].Text = string(rs)
	}
}
