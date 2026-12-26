package yomi

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Some characters draw the same and only their neighbours tell them apart, as
// the letter o and the digit 0, or hiragana へ and katakana ヘ. context.go
// settles those, as script.go does for Latin, Cyrillic and Greek. Keep a rule
// here only if it leaves ordinary text alone.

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

// What follows the I in names such as nodeIndex. No common word has afterI after an l.
// A few have afterInnerI, as German wechselnde does.
var (
	afterI = []string{
		"dentif", "dentit", "dx", "mages", "mpor", "ndex", "ndi", "npu", "nstal", "nstan",
		"nte", "nts", "nval", "tems",
	}
	afterInnerI = []string{"nt", "nf", "np", "nd", "nv", "ns", "nc", "nit", "tem", "dent", "mag", "mp", "mm"}
)

// settleCapitalI rewrites an l inside a name as the I it draws like, as nodelndex to
// nodeIndex.
func settleCapitalI(words []Word) {
	for i := range words {
		if !strings.Contains(words[i].Text, "l") {
			continue
		}
		rs := []rune(words[i].Text)
		changed := false
		for k := 1; k < len(rs); k++ {
			if rs[k] == 'l' && isCapitalI(rs, k) {
				rs[k], changed = 'I', true
			}
		}
		if changed {
			words[i].Text = string(rs)
		}
	}
}

// isCapitalI reports whether the l at rs[k] stands where a name has an I.
func isCapitalI(rs []rune, k int) bool {
	a, b := k, k+1
	for a > 0 && unicode.IsLetter(rs[a-1]) {
		a--
	}
	for b < len(rs) && unicode.IsLetter(rs[b]) {
		b++
	}
	if a == k {
		return false
	}
	next := rs[k+1 : b]
	if unicode.IsUpper(rs[k-1]) {
		return len(next) > 1 && unicode.IsUpper(next[0]) && unicode.IsUpper(next[1])
	}
	tail := string(next)
	follows := func(s string) bool { return strings.HasPrefix(tail, s) }
	if tail == "nfo" || tail == "nt" || slices.ContainsFunc(afterI, follows) {
		return true
	}
	if follows("D") {
		// An ID ends a name or a part of it, as in nodeID, nodeIDs and nodeIDFrom.
		return tail == "D" || tail == "Ds" || len(next) > 2 && unicode.IsUpper(next[1]) && unicode.IsLower(next[2])
	}
	return slices.ContainsFunc(rs[a+1:b], unicode.IsUpper) && slices.ContainsFunc(afterInnerI, follows)
}

const (
	// zeroDoubt is the confidence from which settleZero leaves a word as read.
	zeroDoubt = 0.98
	// zeroRise is how many rows the top of a 0 is above that of a small letter.
	zeroRise = 2
)

// settleZero settles the last character of a two letter word such as so and s0. An o is
// as tall as the small letter before it, and a 0 is taller.
func (p *page) settleZero(l prepared, w *Word) {
	rs := []rune(w.Text)
	if w.Confidence >= zeroDoubt || len(rs) != 2 || !strings.ContainsRune("acegmnopqrsuvwxyz", rs[0]) || !strings.ContainsRune("0oO", rs[1]) {
		return
	}
	from, mid, to := p.column(l, w.Chars[0].Min.X), p.column(l, w.Chars[1].Min.X), p.column(l, w.Chars[1].Max.X)
	if mid-from < 2 || to-mid < 2 {
		return
	}
	if inkTop(l, from, mid)-inkTop(l, mid, to) >= zeroRise {
		rs[1] = '0'
	} else {
		rs[1] = 'o'
	}
	w.Text = string(rs)
}

// column returns the column of l at x, in logical pixels.
func (p *page) column(l prepared, x int) int {
	at := float64(x)*p.scale + float64(p.frame.Rect.Min.X-l.r.Min.X)
	return min(max(int(at*float64(l.w)/float64(l.r.Dx())), 0), l.w)
}

const (
	// stopRows is how many rows a full stop is tall in small type.
	stopRows = 3
	// stopInk is the least ink of a stop, as a share of the stem's in the same rows.
	stopInk = 0.3
	// commaInk is the least ink of a comma below the foot, as a share of the ink above it.
	commaInk = 0.1
)

// settleStop adds the full stop or comma that hides under the arm of a last r, as in
// error. at 1x. The mark is ink at the foot of the r, with a gap before it and above it.
// The next word starts at next.
func (p *page) settleStop(l prepared, w *Word, next int) {
	if !strings.HasSuffix(w.Text, "r") {
		return
	}
	last, rows := w.Chars[len(w.Chars)-1], len(l.x)/l.w
	from, to := p.column(l, last.Min.X), min(p.column(l, last.Max.X)+stopRows, p.column(l, next))
	// ink is the ink of column x in the rows a to b.
	ink := func(x, a, b int) (sum float32) {
		for y := max(a, 0); y < min(b, rows); y++ {
			sum += l.x[y*l.w+x]
		}
		return sum
	}
	stem := from
	for x := from; x < to; x++ {
		if ink(x, 0, rows) > ink(stem, 0, rows) {
			stem = x
		}
	}
	if stem+1 >= to {
		return
	}
	// The foot is the first row under the stem. The crop can hold the line below too.
	top := inkTop(l, stem, stem+1)
	foot := top + 1
	for foot < rows && ink(stem, foot, foot+1) > ink(stem, top, foot)/float32(2*(foot-top)) {
		foot++
	}
	low := func(x int) float32 { return ink(x, foot-stopRows, foot) }
	gap := stem + 1
	for gap+1 < to && low(gap+1) <= low(gap) {
		gap++
	}
	mark := gap
	for x := gap; x < to; x++ {
		if low(x) > low(mark) {
			mark = x
		}
	}
	if low(mark) < stopInk*low(stem) || low(gap) > low(mark)/2 {
		return
	}
	// The row above the mark is blank, or the mark is a letter's stem.
	above := foot - stopRows - 1
	if ink(mark, above-1, above) > low(mark)/(2*stopRows) {
		return
	}
	// A comma goes on below the stem. An underline is below both.
	if ink(mark, foot+1, foot+2)-ink(stem, foot+1, foot+2) > commaInk*low(mark) {
		w.Text += ","
	} else {
		w.Text += "."
	}
	mid := (last.Min.X + last.Max.X) / 2
	w.Chars[len(w.Chars)-1].Max.X = mid
	last.Min.X = mid
	w.Chars = append(w.Chars, last)
}

// inkTop returns the first row of l with half the ink of the darkest one, between
// columns a and b.
func inkTop(l prepared, a, b int) int {
	var darkest []float32
	for row := range slices.Chunk(l.x, l.w) {
		darkest = append(darkest, slices.Max(row[a:b]))
	}
	half := slices.Max(darkest) / 2
	return slices.IndexFunc(darkest, func(v float32) bool { return v >= half })
}

// settleLink gives a web address the second slash that the recognizer dropped, as in
// https:/go.dev. Both slashes share the box.
func settleLink(w *Word) {
	at := strings.Index(w.Text, ":/")
	if at < 0 || strings.HasPrefix(w.Text[at:], "://") || at+2 == len(w.Text) {
		return
	}
	if s := w.Text[:at]; !strings.HasSuffix(s, "http") && !strings.HasSuffix(s, "https") {
		return
	}
	i := utf8.RuneCountInString(w.Text[:at]) + 1
	w.Text = w.Text[:at+1] + "/" + w.Text[at+1:]
	w.Chars = slices.Insert(w.Chars, i, w.Chars[i])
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

// settleQuotes closes an opening “ on a line of Chinese, Japanese or Korean. The
// next " or “ becomes ”, but a “ after a space opens a quote of its own.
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
