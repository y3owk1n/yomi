package yomi

import "unicode"

const (
	// hanSure is the least lead over its twin of a character that shows the script of
	// its line.
	hanSure = 5
	// hanDoubt is the lead a character of the other script must be under to change.
	hanDoubt = 3
)

// pairHan tells the network which Simplified and Traditional characters are twins, so
// each step says how far the character read leads its twin.
func (m *Model) pairHan() {
	class := make(map[rune]uint16, len(m.alpha))
	for i, r := range m.alpha {
		class[r] = uint16(i + 1)
	}
	m.net.Twin = make([]uint16, len(m.alpha)+1)
	m.simplified = make([]bool, len(m.alpha)+1)
	pairs := []rune(hanPairs)
	for i := 0; i < len(pairs); i += 2 {
		s, t := class[pairs[i]], class[pairs[i+1]]
		if s == 0 || t == 0 {
			continue
		}
		m.net.Twin[s], m.net.Twin[t] = t, s
		m.simplified[s] = true
	}
}

// settleHan rewrites the doubtful characters of a Chinese line in the script of its sure
// ones, as 裝 to 装 in 安裝应用. A line sure of both scripts stays as read, since it may
// quote one in the other. So does a line with kana or hangul.
func (r reading) settleHan() {
	twin := r.by.net.Twin
	var simplified, traditional bool
	for j, c := range r.chars {
		if isCJK(c) && !unicode.Is(unicode.Han, c) {
			return
		}
		st := r.steps[j]
		if twin[st.Class] == 0 || st.Lead < hanSure {
			continue
		}
		if r.by.simplified[st.Class] {
			simplified = true
		} else {
			traditional = true
		}
	}
	if simplified == traditional {
		return
	}
	for j := range r.chars {
		c := r.steps[j].Class
		if twin[c] == 0 || r.by.simplified[c] == simplified || r.steps[j].Lead >= hanDoubt {
			continue
		}
		for k := j; k < len(r.steps) && r.steps[k].Class == c; k++ {
			r.steps[k].Class = int(twin[c])
		}
	}
}
