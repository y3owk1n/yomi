package yomi

import (
	"math"
	"slices"
	"sort"

	"github.com/y3owk1n/yomi/internal/nn"
)

// WithModel adds a recognizer for more scripts. With a router (WithRouter),
// the recognizer of the family the router names reads each line. Without
// one, the model New was given reads every line. The model of models/phonetic
// needs no router. The engine rereads with it the Latin lines the other models
// are unsure of.
func WithModel(m *Model) Option {
	return func(e *Engine) { e.byFamily[m.net.Family] = m }
}

// WithRouter makes r, a router model, choose each line's recognizer. A line
// the router finds no text in reads as nothing, and a family no recognizer
// was added for falls back to the model New was given.
func WithRouter(r *Model) Option {
	return func(e *Engine) { e.router = r }
}

// secondReadMargin is how close, in mean log-probability per step, the
// router's runner-up family must come to its first choice for the line to be
// read by both recognizers, keeping the read the recognizer is surer of. At
// 2, about 4% of Western UI lines and 14% of held-out Southeast Asian lines
// take a second read.
const secondReadMargin = 2

// mainReadMargin is how close the router's runner-up comes, in mean
// log-probability per step, for a line at least pageWidth wide to read with
// the page's main family as well. Display type the router rarely saw, as a
// bold Thai headline or a short bold menu label, leads by 2 to 3 for the
// wrong family.
const mainReadMargin = 4

// route is the router's view of a line: each class's mean log-probability
// per step, best first.
type route struct {
	labels []string
	scores []float64
}

// routeLine runs the router over a prepared line.
func (e *Engine) routeLine(x []float32, w int, s *nn.Scratch) route {
	r := e.router.net
	logits, t, c := r.Forward(x, w, s)
	// Each class's log-probability, averaged over the line's steps. Softmax
	// per step first, so a step's scale does not weigh it.
	mean := make([]float64, c)
	for j := range t {
		row := logits[j*c : (j+1)*c]
		maxv := row[0]
		for _, v := range row {
			maxv = max(maxv, v)
		}
		var sum float64
		for _, v := range row {
			sum += math.Exp(float64(v - maxv))
		}
		lse := float64(maxv) + math.Log(sum)
		for k, v := range row {
			mean[k] += (float64(v) - lse) / float64(t)
		}
	}
	order := make([]int, c)
	for k := range order {
		order[k] = k
	}
	sort.Slice(order, func(a, b int) bool { return mean[order[a]] > mean[order[b]] })
	out := route{labels: make([]string, c), scores: make([]float64, c)}
	for i, k := range order {
		out.labels[i], out.scores[i] = r.Labels[k], mean[k]
	}
	return out
}

// pageMargin and pageWidth decide which families a page is written in: a
// family is on the page once the router picks it for a line at least
// pageWidth wide (prepared pixels, two em) ahead of its runner-up by at least
// pageMargin. Lines in a script the router knows lead by 20 to 35, while icons
// and the short tokens beside them lead by under 16, which is how an English
// page sent a third of its lines to CJK, Arabic and Indic recognizers.
const (
	pageMargin = 12
	pageWidth  = 64
)

// cjkHintMargin is how far the router must lead for CJK on some line of a
// page, of any width, for the page's short lines to get a CJK read
// (cjkLabel). Each of 70 pages of Chinese labels had such a line, and 5 of
// 174 English pages, so English pages do not pay for the read.
const cjkHintMargin = 10

// cjkHinted reports whether the router leads for CJK by cjkHintMargin on any
// of the lines of a page.
func cjkHinted(lines []prepared) bool {
	for _, l := range lines {
		r := l.route
		if len(r.labels) > 1 && r.labels[0] == "cjk" && r.scores[0]-r.scores[1] >= cjkHintMargin {
			return true
		}
	}
	return false
}

// pageFamilies returns the families the lines of one page are written in,
// each with how many of its lines the router picked it for confidently. A menu
// of short words may have no such line. It is in the family whose lines lead by
// the most in total, when that comes to pageMargin.
func pageFamilies(lines []prepared) map[string]int {
	page, leads := map[string]int{}, map[string]float64{}
	for _, l := range lines {
		r := l.route
		if len(r.labels) < 2 || r.labels[0] == "none" {
			continue
		}
		lead := r.scores[0] - r.scores[1]
		leads[r.labels[0]] += lead
		if l.w >= pageWidth && lead >= pageMargin {
			page[r.labels[0]]++
		}
	}
	if len(page) > 0 {
		return page
	}
	main := ""
	for f, lead := range leads {
		if lead >= pageMargin && lead > leads[main] {
			main = f
		}
	}
	if main != "" {
		page[main] = 1
	}
	return page
}

// pick returns the recognizers to read a line w prepared pixels wide that
// the router saw as r: the router's family, then the runner-up when it comes
// within secondReadMargin, then the page's main family when the runner-up
// comes within mainReadMargin or the line is under pageWidth. A family not on
// page reads with the model New was given instead, and a nil page holds every
// family. It returns nil when the router finds no text in the line.
func (e *Engine) pick(r route, w int, page map[string]int) []*nn.Model {
	if e.router == nil {
		return []*nn.Model{e.model.net}
	}
	if r.labels[0] == "none" {
		return nil
	}
	onPage := func(family string) bool {
		return page == nil || page[family] > 0 || e.recognizer(family) == e.model.net
	}
	margin := r.scores[0] - r.scores[1]
	// A line the router is unsure of, as a heading in a display weight it
	// rarely saw, also reads with the family most of the page is in. So does
	// a line under pageWidth the router gives another family, as a two
	// character Chinese label it can lead by 10 for Western.
	withMain := func(nets []*nn.Model) []*nn.Model {
		main := mainFamily(page)
		unsure := margin < mainReadMargin && w >= pageWidth
		short := w < pageWidth && r.labels[0] != main
		if main != "" && (unsure || short) {
			if n := e.recognizer(main); !slices.Contains(nets, n) {
				nets = append(nets, n)
			}
		}
		return nets
	}
	if !onPage(r.labels[0]) {
		return withMain([]*nn.Model{e.model.net})
	}
	nets := []*nn.Model{e.recognizer(r.labels[0])}
	if second := r.labels[1]; second != "none" && onPage(second) && margin < secondReadMargin {
		if n := e.recognizer(second); n != nets[0] {
			nets = append(nets, n)
		}
	}
	return withMain(nets)
}

// mainFamily is the family the most lines of page are confidently in, or ""
// for none.
func mainFamily(page map[string]int) string {
	main, best := "", 0
	for f, n := range page {
		if n > best || n == best && f < main {
			main, best = f, n
		}
	}
	return main
}

// recognizer returns the recognizer added for family, or the model New was
// given when none was.
func (e *Engine) recognizer(family string) *nn.Model {
	if m, ok := e.byFamily[family]; ok {
		return m.net
	}
	return e.model.net
}

// sureness is the mean probability of the characters read in steps. Of two
// recognizers' reads of a line, readBox keeps the surer one.
func sureness(steps []nn.Step) float64 {
	var sum float64
	n, prev := 0, 0
	for _, st := range steps {
		if st.Class != prev && st.Class != 0 {
			sum += float64(st.Prob)
			n++
		}
		prev = st.Class
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// leastSure returns the probability of the least sure character of steps,
// spaces aside, or 1 when there is none.
func leastSure(steps []nn.Step, alpha []rune) float64 {
	low := 1.0
	for t := 0; t < len(steps); {
		c, prob := steps[t].Class, 0.0
		for ; t < len(steps) && steps[t].Class == c; t++ {
			prob = max(prob, float64(steps[t].Prob))
		}
		if c != 0 && alpha[c-1] != ' ' {
			low = min(low, prob)
		}
	}
	return low
}

// roundIcon is what the CJK recognizer reads a round icon as. Nearly every 〇
// standing alone on a screen is an icon rather than the ideographic zero, and
// on the layout scenes they are half of the stray words routing adds. Other
// symbols stay, since a ☆ or ✓ is as often text as an icon.
const roundIcon = "〇"
