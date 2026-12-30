package yomi_test

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"

	"github.com/y3owk1n/yomi"
	"github.com/y3owk1n/yomi/models/auto"
	"github.com/y3owk1n/yomi/models/cjk"
	"github.com/y3owk1n/yomi/models/italic"
	"github.com/y3owk1n/yomi/models/latin"
	"github.com/y3owk1n/yomi/models/phonetic"
	"github.com/y3owk1n/yomi/models/router"
	"github.com/y3owk1n/yomi/models/rtl"
	"github.com/y3owk1n/yomi/models/rtlmarks"
	"github.com/y3owk1n/yomi/models/western"
)

func loadFrame(t testing.TB, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	src, err := png.Decode(f)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Rect, src, image.Point{}, draw.Src)
	return img
}

func engine(t *testing.T) *yomi.Engine {
	t.Helper()
	m, err := latin.Model()
	if err != nil {
		t.Fatal(err)
	}
	return yomi.New(m)
}

// routedEngine reads with every recognizer and the router, as a program
// reading any script would.
func routedEngine(tb testing.TB, opts ...yomi.Option) *yomi.Engine {
	tb.Helper()
	e, err := auto.New(opts...)
	if err != nil {
		tb.Fatal(err)
	}
	return e
}

func text(lines []yomi.Line) string {
	var b strings.Builder
	for _, l := range lines {
		for _, w := range l.Words {
			b.WriteString(w.Text)
			b.WriteByte(' ')
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// TestEngine_Read_ReadsUIFixtures reads screen-sized frames of UI text in the
// macOS system font (Neru's OCR fixtures) and expects each phrase word for
// word, on one line. "CLI" at 11 pt still reads as "CLl", so those phrases
// are not listed yet.
func TestEngine_Read_ReadsUIFixtures(t *testing.T) {
	e := engine(t)
	tests := []struct {
		frame   string
		phrases []string
	}{
		{"1080p-13pt.png", []string{"denotes breaking CLI changes.", "Settings Downloads Help"}},
		{"4k-16.5pt.png", []string{"denotes breaking CLI changes.", "Settings Downloads Help"}},
		{"1080p-11pt.png", []string{"Settings Downloads Help"}},
		{"4k-11pt.png", []string{"Settings Downloads Help"}},
	}
	for _, tt := range tests {
		t.Run(tt.frame, func(t *testing.T) {
			lines, err := e.Read(context.Background(), loadFrame(t, "testdata/fixtures/"+tt.frame), 1)
			if err != nil {
				t.Fatal(err)
			}
			got := text(lines)
			for _, p := range tt.phrases {
				if !strings.Contains(got, p+" ") {
					t.Errorf("phrase %q not read; read:\n%s", p, got)
				}
			}
		})
	}
}

// TestEngine_Read_WordBoxesCoverTheirText checks that each read word's box
// lies inside the frame, in logical pixels, that its character boxes tile it
// left to right, one per character, and that confidence is a probability.
func TestEngine_Read_WordBoxesCoverTheirText(t *testing.T) {
	frame := loadFrame(t, "testdata/fixtures/4k-16.5pt.png")
	lines, err := engine(t).Read(context.Background(), frame, 2)
	if err != nil {
		t.Fatal(err)
	}
	logical := image.Rect(0, 0, frame.Rect.Dx()/2, frame.Rect.Dy()/2)
	words := 0
	for _, l := range lines {
		for _, w := range l.Words {
			words++
			if !w.Box.In(logical) || w.Box.Empty() {
				t.Errorf("word %q box %v outside %v", w.Text, w.Box, logical)
			}
			if w.Confidence <= 0 || w.Confidence > 1 {
				t.Errorf("word %q confidence %v", w.Text, w.Confidence)
			}
			if len(w.Chars) != len([]rune(w.Text)) {
				t.Fatalf("word %q has %d character boxes", w.Text, len(w.Chars))
			}
			x := w.Box.Min.X
			for i, c := range w.Chars {
				if c.Min.X != x || c.Empty() || !c.In(w.Box) {
					t.Errorf("word %q character %d box %v does not continue at x=%d inside %v", w.Text, i, c, x, w.Box)
				}
				x = c.Max.X
			}
			if x != w.Box.Max.X {
				t.Errorf("word %q character boxes end at %d, word at %d", w.Text, x, w.Box.Max.X)
			}
		}
	}
	if words == 0 {
		t.Fatal("read no words")
	}
}

// TestEngine_Read_BoxesPunctuationAfterAWideCharacter checks that the box of
// each comma and full stop in a Korean line covers the middle of the mark. The
// boxes once ended inside the syllable before it.
func TestEngine_Read_BoxesPunctuationAfterAWideCharacter(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/commas-korean@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	marks := []int{54, 88, 135, 169, 229} // where the browser drew them
	for _, l := range lines {
		for _, w := range l.Words {
			for i, r := range []rune(w.Text) {
				if r != ',' && r != '.' {
					continue
				}
				if len(marks) == 0 {
					t.Fatalf("read a mark too many in %q", w.Text)
				}
				if c := w.Chars[i]; marks[0] < c.Min.X || marks[0] >= c.Max.X {
					t.Errorf("box of %q in %q spans %d to %d, want it to cover %d", r, w.Text, c.Min.X, c.Max.X, marks[0])
				}
				marks = marks[1:]
			}
		}
	}
	if len(marks) > 0 {
		t.Errorf("did not read the marks at %v", marks)
	}
}

// TestEngine_Read_BoxesLettersInATable checks that the boxes of single letters
// in table cells sit on the letters, with the table's lines in the crop.
func TestEngine_Read_BoxesLettersInATable(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/table-hindi@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	centres := map[string]int{"त": 38, "थ": 85, "न": 223, "प": 266, "ब": 360, "भ": 404} // where the browser drew them
	for _, l := range lines {
		for _, w := range l.Words {
			want, ok := centres[w.Text]
			if !ok {
				continue
			}
			if got := (w.Box.Min.X + w.Box.Max.X) / 2; got < want-2 || got > want+2 {
				t.Errorf("box of %q is centred on %d, want %d", w.Text, got, want)
			}
			delete(centres, w.Text)
		}
	}
	if len(centres) > 0 {
		t.Errorf("did not read the letters at %v", centres)
	}
}

// TestEngine_Read_ReadsAStopAtTheEndOfALine checks that Korean sentences keep
// the full stop that ends their line.
func TestEngine_Read_ReadsAStopAtTheEndOfALine(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/stops-korean@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, w := range []string{"말한다.", "분야이다.", "있다.", "참고하십시오."} {
		if !strings.Contains(got, w) {
			t.Errorf("%q not read; read:\n%s", w, got)
		}
	}
}

// TestEngine_Read_ReadsRowsOfABoldHeadline reads a headline in Poppins Bold,
// whose letters touch or break into pieces in the finder. "Village" once read
// as Vllage and "explosives" as oxplosives.
func TestEngine_Read_ReadsRowsOfABoldHeadline(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/headline-bold@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"Village school", "as floods hit", "explosives", "all told"} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_KeepsWordsWithWideLettersWhole reads two rows in Poppins Bold,
// whose m and w are wide. "Summer" once read as three words, Su, m and mer.
func TestEngine_Read_KeepsWordsWithWideLettersWhole(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/wide-letters@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"Summer storms return", "Commuters welcome more trams"} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsAHeadwordBesideSmallerText reads dictionary headwords
// with smaller text on their row, the first at two sizes. The crop once fitted
// the smaller text and cut the headword's tops off, and Alzheimer's disease
// read as AlZheimeT"S diS@aSe. The phonetic model reads that row when it is
// loaded.
func TestEngine_Read_ReadsAHeadwordBesideSmallerText(t *testing.T) {
	m, err := phonetic.Model()
	if err != nil {
		t.Fatal(err)
	}
	for name, e := range map[string]*yomi.Engine{"plain": routedEngine(t), "phonetic": routedEngine(t, yomi.WithModel(m))} {
		lines, err := e.Read(context.Background(), loadFrame(t, "testdata/fixtures/headword-sizes@2x.png"), 2)
		if err != nil {
			t.Fatal(err)
		}
		got := text(lines)
		for want, n := range map[string]int{"Alzheimer's disease ": 2, "essence noun, usually singular": 1, "Messages 3 unread in this folder": 1, "Zoo access opens at nine every day": 1} {
			if c := strings.Count("\n"+got, "\n"+want); c != n {
				t.Errorf("%s: read %q %d times, want %d; read:\n%s", name, want, c, n, got)
			}
		}
	}
}

// TestEngine_Read_ReadsAHeadwordCloseToSmallerText reads headwords with smaller
// stars 5 px after them. The gap once measured a pixel short, so each row was
// read as one size and Boxing Day came out as BOXỈh DaV.
func TestEngine_Read_ReadsAHeadwordCloseToSmallerText(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/headword-near-stars@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"ozone layer ★", "Boxing Day ★"} {
		if !strings.Contains("\n"+got, "\n"+want) {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsHeadwordsInTheirOwnCase reads headwords beside smaller
// text. The finder is not sure where to cut these lines. The crop was too low for
// the headwords, and essence read as eSSenCe.
func TestEngine_Read_ReadsHeadwordsInTheirOwnCase(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/headword-case@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"essence", "wizard", "xylophone noun, singular", "music video", "zigzag noun, singular", "excuse me", "vexed"} {
		if !strings.Contains("\n"+got, "\n"+want+" ") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsHeadwordsOfTwoWords reads headwords of two words beside
// smaller text. yomi once cut them after the first word, and read "voice OVef"
// and "swimming pOOl".
func TestEngine_Read_ReadsHeadwordsOfTwoWords(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/headword-two-words@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := text(lines), "voice over B1 informal \nswimming pool AmE spoken \n"; got != want {
		t.Errorf("read:\n%s\nwant:\n%s", got, want)
	}
}

// TestEngine_Read_KeepsNamesInMixedCase reads names that have a capital after a
// small letter. Trade.Desk, Last.FM and Code.ORG once read with a space inside.
func TestEngine_Read_KeepsNamesInMixedCase(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/mixed-case-names@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	want := "Trade.Desk Preferences VB.NET \nKeePassXC help center WhatsApp and Last.FM \nSlideShare Forum DokuWiki write a review Code.ORG \n"
	if got := text(lines); got != want {
		t.Errorf("read:\n%s\nwant:\n%s", got, want)
	}
}

// TestEngine_Read_ReadsRowsTheEdgeCuts reads a list scrolled so that the top
// edge cuts 3 px off its first row and the bottom edge 3 px off its last. Both
// once misread or went unread.
func TestEngine_Read_ReadsRowsTheEdgeCuts(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/cut-rows@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := text(lines), "My documents \nShared with you \nArchived messages \nSearch the archives \n"; got != want {
		t.Errorf("read:\n%s\nwant:\n%s", got, want)
	}
}

// TestEngine_ReadLine_ReadsNothingInANarrowRegion reads a region far taller than
// it is wide, which once crashed.
func TestEngine_ReadLine_ReadsNothingInANarrowRegion(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 40, 400))
	if words := routedEngine(t).ReadLine(frame, image.Rect(0, 0, 1, 200), 2); len(words) != 0 {
		t.Errorf("read %v", words)
	}
}

// TestEngine_Read_SkipsIconsBesideLabels reads a sidebar with GitHub's Octicons
// (MIT), which training never drew. Three of them once read as E, [] and ?. The
// characters of its last row stand where an icon would, and are read.
func TestEngine_Read_SkipsIconsBesideLabels(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/icons-beside-labels@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(text(lines))
	slices.Sort(got)
	want := strings.Fields("# 3 8 89 Branches Discussions Inbox Notifications Packages Preferences Projects Releases Security Settings Storage files forks general issues policy")
	if !slices.Equal(got, want) {
		t.Errorf("read %q, want %q", got, want)
	}
}

// TestEngine_Read_ReadsHeadlineLettersInPieces reads two rows in Poppins
// ExtraBold at 30 px, whose m breaks into stems in the finder. "welcome more"
// once read as welcome nmore.
func TestEngine_Read_ReadsHeadlineLettersInPieces(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/headline-pieces@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"Summer storms return", "Commuters welcome more trams"} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsTextAsBrightAsItsBackground checks that blue links on a
// grey of the same brightness are read, where they are drawn.
func TestEngine_Read_ReadsTextAsBrightAsItsBackground(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/tinted@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]int{"Community": 26, "portal": 26, "Recent": 54, "changes": 54, "Main": 82, "page": 82} // the middle of each row
	for _, l := range lines {
		for _, w := range l.Words {
			if y, ok := rows[w.Text]; ok && (w.Box.Min.Y > y || w.Box.Max.Y < y) {
				t.Errorf("%q spans rows %d to %d, want it to cover %d", w.Text, w.Box.Min.Y, w.Box.Max.Y, y)
			}
			delete(rows, w.Text)
		}
	}
	if len(rows) > 0 {
		t.Errorf("did not read %v; read:\n%s", rows, text(lines))
	}
}

// TestEngine_Read_ReadsFootnoteMarks checks that raised marks such as [3] read
// as words of their own where they stand, and leave the text beside them whole.
func TestEngine_Read_ReadsFootnoteMarks(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/footnotes@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"letters. [1]", "1914, [27] then", "읽었다. [3]"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q not read; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsAFootnoteMarkAfterABoldHeadline checks that the mark
// after a bold Thai headline reads. The row's letters join, so the finder finds
// the row again from the region around it.
func TestEngine_Read_ReadsAFootnoteMarkAfterABoldHeadline(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/footnote-headline@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"[3]", "ภาพรวมตลาดการเงินไทย"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q not read; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_KeepsMarksWithTheirRow checks that the marks above large
// Myanmar letters read with their row and not as lines of their own, and that a
// row stays whole on both sides of a tall letter.
func TestEngine_Read_KeepsMarksWithTheirRow(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/marks-above@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	if len(lines) != 4 {
		t.Errorf("read %d lines, want 4; read:\n%s", len(lines), got)
	}
	if want := "ခုနှစ် မြို့နယ်"; !strings.Contains(got, want) {
		t.Errorf("%q not read; read:\n%s", want, got)
	}
}

// TestEngine_Read_FindsTheScriptOfSmallWindows reads small windows of Thai in a
// font without loops, whose letters look like Latin ones, and of Burmese labels.
func TestEngine_Read_FindsTheScriptOfSmallWindows(t *testing.T) {
	for file, want := range map[string]string{
		"thai-loopless@2x.png":  "ดอลลาร์สหรัฐฯ",
		"myanmar-labels@2x.png": "တရုတ်နိုင်ငံ",
	} {
		lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/"+file), 2)
		if err != nil {
			t.Fatal(err)
		}
		if got := text(lines); !strings.Contains(got, want) {
			t.Errorf("%s: %q not read; read:\n%s", file, want, got)
		}
	}
}

// TestEngine_Read_CanceledContextReadsNothing checks that a canceled read
// returns the context's error rather than partial lines.
func TestEngine_Read_CanceledContextReadsNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lines, err := engine(t).Read(ctx, loadFrame(t, "testdata/fixtures/1080p-13pt.png"), 1)
	if !errors.Is(err, context.Canceled) || lines != nil {
		t.Fatalf("Read = %d lines, %v; want nil, context.Canceled", len(lines), err)
	}
}

// TestEngine_Read_SkipsCheckboxesBesideLabels reads a table whose rows start
// with a checkbox, which the recognizer reads as a doubtful O.
func TestEngine_Read_SkipsCheckboxesBesideLabels(t *testing.T) {
	m, err := western.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := yomi.New(m).Read(context.Background(), loadFrame(t, "testdata/fixtures/checkboxes@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := text(lines), "release spam \nfilter publish \nfilter release \nspam rename \n"; got != want {
		t.Errorf("read %q, want %q", got, want)
	}
}

// TestEngine_Read_BreaksWordsAtWideGaps reads two labels set side by side, a
// gap wider than any space apart, which the recognizer reads with no space
// between them.
func TestEngine_Read_BreaksWordsAtWideGaps(t *testing.T) {
	m, err := western.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := yomi.New(m).Read(context.Background(), loadFrame(t, "testdata/fixtures/side-by-side@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := text(lines), "Attachment OpenUSD \n"; got != want {
		t.Errorf("read %q, want %q", got, want)
	}
}

// TestEngine_Read_ReadsStackedGlyphsOnce reads a line of Korean, whose
// syllables stack a final consonant under the rest, and expects no two words
// on top of one another, as a second read of the line along its bottom would
// leave.
func TestEngine_Read_ReadsStackedGlyphsOnce(t *testing.T) {
	m, err := cjk.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := yomi.New(m).Read(context.Background(), loadFrame(t, "testdata/fixtures/hangul-stacked.png"), 1)
	if err != nil {
		t.Fatal(err)
	}
	var words []yomi.Word
	for _, l := range lines {
		words = append(words, l.Words...)
	}
	if len(words) == 0 {
		t.Fatal("read no words")
	}
	for i, a := range words {
		for _, b := range words[i+1:] {
			in := a.Box.Intersect(b.Box)
			if in.Dx()*2 > min(a.Box.Dx(), b.Box.Dx()) && in.Dy()*2 > min(a.Box.Dy(), b.Box.Dy()) {
				t.Errorf("words %q %v and %q %v lie on top of one another", a.Text, a.Box, b.Text, b.Box)
			}
		}
	}
}

// TestEngine_Read_SettlesLookalikesOnTheWordsScript reads Russian, English
// and Greek lines made largely of letters that draw alike across the three
// scripts (С and C, о and o and ο) and expects every letter in its word's own
// script, compared as code points.
func TestEngine_Read_SettlesLookalikesOnTheWordsScript(t *testing.T) {
	m, err := western.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := yomi.New(m).Read(context.Background(), loadFrame(t, "testdata/fixtures/lookalikes@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Сохранить копию", "Copy screen", "Ελληνικά κείμενα"}
	if len(lines) != len(want) {
		t.Fatalf("read %d lines, want %d:\n%s", len(lines), len(want), text(lines))
	}
	for i, l := range lines {
		var words []string
		for _, w := range l.Words {
			words = append(words, w.Text)
		}
		if got := strings.Join(words, " "); got != want[i] {
			t.Errorf("line %d = %q (%U), want %q (%U)", i, got, []rune(got), want[i], []rune(want[i]))
		}
	}
}

// TestEngine_Read_KeepsTightlySetThaiRowsApart reads two rows of 11 px Thai
// set so close that the marks below the first touch those above the second,
// and expects the Latin words in each row, "16" in the first and "iPhone" in
// the second. Read as one line, the two rows yield nothing.
func TestEngine_Read_KeepsTightlySetThaiRowsApart(t *testing.T) {
	m, err := western.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := yomi.New(m).Read(context.Background(), loadFrame(t, "testdata/fixtures/thai-tight@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"16", "iPhone"} {
		if !strings.Contains(got, want) {
			t.Errorf("read %q, want it to hold %q", got, want)
		}
	}
}

// TestEngine_Read_ReadsTextOnAGradient reads white text on a dark gradient,
// as behind a video's title. The gradient spreads over many lumas while the
// text sits on one, and the text, read as the background, once inverted every
// line to nothing.
func TestEngine_Read_ReadsTextOnAGradient(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/gradient-title@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"挑戰世界經典馬拉松", "Weekly highlights from the marathon finish line"} {
		if !strings.Contains(got, want) {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsShortChineseLabels reads two character Simplified and
// Traditional labels on a page of Chinese at 14 points. The router can give
// such a label to Western, Indic or Southeast Asian by a wide margin, and it
// once read as Latin noise such as t8% for 檔案.
func TestEngine_Read_ReadsShortChineseLabels(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/short-chinese-labels@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	// Whole lines, since 文件 and 檔案 are also inside 打开文件夹 and 打開檔案夾.
	for _, want := range []string{"确定", "文件", "檔案", "編輯"} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsChineseLabelsOnAnEnglishPage reads two character
// Chinese labels between English sentences. No line of the page is wide
// Chinese, so CJK is not among the page's families, and the labels once read
// as Latin noise such as tz for 确定.
func TestEngine_Read_ReadsChineseLabelsOnAnEnglishPage(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/chinese-labels-english-page@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"确定", "文件", "編輯", "儲存", "取消", "Privacy and security settings for this account"} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsLatinInAChineseLine reads Apple at the end of a
// Simplified Chinese line, which the CJK recognizer once read as App1e.
func TestEngine_Read_ReadsLatinInAChineseLine(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/latin-in-chinese@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	if want := "输入密码锁定此Apple"; !strings.Contains("\n"+got, "\n"+want+" \n") {
		t.Errorf("did not read %q; read:\n%s", want, got)
	}
}

// TestEngine_Read_ReadsSidebarLabelsWithoutTheirIcons reads the sidebar of a
// macOS open panel in Traditional Chinese, a blue icon beside each label. The
// icons once read with their labels, as ）最近項目, and 下載項目 beside its
// download arrow as Cyrillic noise.
func TestEngine_Read_ReadsSidebarLabelsWithoutTheirIcons(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/sidebar-icons-zh-tw@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"最近項目", "應用程式", "桌面", "文件", "下載項目"} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsShortChineseLabelsAtTheirOwnHeight reads the
// favourites of a macOS open panel in Simplified and Traditional Chinese.
// Their glyphs stand at one height, no capital on the page matches it, and
// padded as lowercase 下载 once read as т8 and 下載項目 as 下戴項目.
func TestEngine_Read_ReadsShortChineseLabelsAtTheirOwnHeight(t *testing.T) {
	for file, want := range map[string][]string{
		"downloads-sidebar-zh-cn@2x.png": {"桌面", "文稿", "下载", "位置", "iCloud Drive"},
		"downloads-sidebar-zh-tw@2x.png": {"桌面", "文件", "下載項目", "位置", "iCloud Drive"},
	} {
		lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/"+file), 2)
		if err != nil {
			t.Fatal(err)
		}
		got := text(lines)
		for _, w := range want {
			if !strings.Contains("\n"+got, "\n"+w+" \n") {
				t.Errorf("%s: did not read %q; read:\n%s", file, w, got)
			}
		}
	}
}

// TestEngine_Read_KeepsChineseAfterLatin reads a Disk Utility sidebar in dark
// mode. 宗卷 after Macintosh HD once read as #₹#, the Western model's read of
// a line mostly Latin.
func TestEngine_Read_KeepsChineseAfterLatin(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/disk-sidebar-zh-cn@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"Macintosh HD 宗卷", "Macintosh HD", "Data"} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsAccentedLatinOnAChinesePage reads a dictionary entry
// in dark mode, speaker icons in its lines and Chinese below. The CJK
// recognizer has no æ, ö or û, and once read æ as @ or e and Björk as Bj6rk.
func TestEngine_Read_ReadsAccentedLatinOnAChinesePage(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/accents-chinese-page@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"BrE ælts", "'ælts", "Björk", "Sigur Rós", "crème brûlée", "这种疾病会使人的大脑逐渐停止正常工作。"} {
		if !strings.Contains(got, want) {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsTheDigitsOfTimesAndDates reads times and dates at six
// sizes. A zero there once read as the letter o, as in o0:30 and 1O월. The o
// of GPT-4o stays a letter.
func TestEngine_Read_ReadsTheDigitsOfTimesAndDates(t *testing.T) {
	expectEach(t, "testdata/fixtures/digit-lookalikes@2x.png", 6, []string{"09:30 開始", "00:30", "10월 31일", "GPT-4o"})
}

// TestEngine_Read_ReadsTheCapitalIOfNames reads names whose I draws like an l. The l of
// the German wechselnde stays.
func TestEngine_Read_ReadsTheCapitalIOfNames(t *testing.T) {
	expectEach(t, "testdata/fixtures/names@2x.png", 1, []string{"nodeIndex pageInfo", "userID", "imageInput maxInterval", "die wechselnde Woche"})
}

// TestEngine_Read_ReadsNoDottedCapitalInAHeadword reads scissors beside smaller text. It
// once read as SCİSSOTS.
func TestEngine_Read_ReadsNoDottedCapitalInAHeadword(t *testing.T) {
	expectEach(t, "testdata/fixtures/headword-scissors@2x.png", 1, []string{"scissors"})
}

// TestEngine_Read_ReadsNamesInFixedWidthFonts reads addresses, file names and a call in
// a font with room around its marks. They once came back as banshee. com and stands ().
// The spaces of ordinary text stay.
func TestEngine_Read_ReadsNamesInFixedWidthFonts(t *testing.T) {
	expectEach(t, "testdata/fixtures/fixed-width-names@2x.png", 1, []string{
		"ingate-hybodont.com", "https://banshee.com/seel/stardom", "provider-freedom.json", "stands()", "Dr. van Dyk came",
	})
}

// TestEngine_Read_KeepsLinesWholeAtCommas reads sentences in a font with wide room
// after its commas. First, once came back as a line of its own.
func TestEngine_Read_KeepsLinesWholeAtCommas(t *testing.T) {
	expectEach(t, "testdata/fixtures/fixed-width-text@2x.png", 1, []string{
		"First, open the settings page", "Copy it, then paste it here", "So far, so good. Next, please",
	})
}

// TestEngine_Read_KeepsTheLastComma reads lines that end in a comma tall enough to pass
// for a letter. It once went missing.
func TestEngine_Read_KeepsTheLastComma(t *testing.T) {
	expectEachAt(t, "testdata/fixtures/last-comma@1x.png", 1, 1, []string{"into,", "go,", "line,"})
}

// TestEngine_Read_ReadsLatinInChineseLines reads Chinese with a Latin name in it. The
// names once came back as Sofori, DOcker and mQcOS.
func TestEngine_Read_ReadsLatinInChineseLines(t *testing.T) {
	expectEachAt(t, "testdata/fixtures/latin-in-chinese@1x.png", 1, 1, []string{
		"请打开 Safari 浏览器", "Docker 容器正在运行", "关于 macOS 的更新",
	})
}

// TestEngine_Read_KeepsFullStopsInChineseLines reads file names and a version in Chinese.
// They once came back as reportpdf and 25.1.
func TestEngine_Read_KeepsFullStopsInChineseLines(t *testing.T) {
	expectEach(t, "testdata/fixtures/full-stops-in-chinese@2x.png", 1, []string{
		"文件 report.pdf 已保存", "版本 2.5.1 现已发布", "打开 config.toml 修改",
	})
}

// TestEngine_Read_KeepsChineseLinesInOneScript reads Simplified lines that once had a
// Traditional character in them, as 换 read as 換, and one that quotes Traditional.
func TestEngine_Read_KeepsChineseLinesInOneScript(t *testing.T) {
	expectEachAt(t, "testdata/fixtures/simplified-line@1x.png", 1, 1, []string{
		"更换头像后请重试", "系统检测到新设备", "唤醒后继续编辑", "语言设置：繁體中文",
	})
}

// TestEngine_Read_ReadsGermanAndTurkishLetters reads ß and İ. Größe once read as Grö8e
// and İstanbul as istanbul.
func TestEngine_Read_ReadsGermanAndTurkishLetters(t *testing.T) {
	expectEach(t, "testdata/fixtures/spelled@2x.png", 1, []string{"Größe der Straße", "schließen heißt", "İstanbul İzmir"})
}

// TestEngine_Read_ReadsAStopAfterR reads the full stops of words that end in r, and a
// comma. They once were lost under the arm of the r. A plain four gains none.
func TestEngine_Read_ReadsAStopAfterR(t *testing.T) {
	for _, tt := range []struct {
		frame string
		scale float64
		want  []string
	}{
		{"stop-after-r@1x.png", 1, []string{"after. number. user. never."}},
		{"stop-after-r@2x.png", 2, []string{"under or her four \n", "under. or. her. four."}},
		{"comma-after-r@2x.png", 2, []string{"cursor,"}},
	} {
		lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/"+tt.frame), tt.scale)
		if err != nil {
			t.Fatal(err)
		}
		got := text(lines)
		for _, want := range tt.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: read %q, want it to hold %q", tt.frame, got, want)
			}
		}
	}
}

// TestEngine_Read_ReadsSoAndS0 reads both, which once came back as sO.
func TestEngine_Read_ReadsSoAndS0(t *testing.T) {
	expectEach(t, "testdata/fixtures/so-and-s0@2x.png", 1, []string{"so it runs", "let s0 = 1"})
}

// TestEngine_Read_ReadsBothSlashesOfALink reads web addresses, which once lost a slash,
// and file:/etc/hosts, which has one.
func TestEngine_Read_ReadsBothSlashesOfALink(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/links@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://go.dev/doc", "http://localhost:8080", "https://example.com/a/b?id=42", "file:/etc/hosts"}
	if got := strings.Fields(text(lines)); !slices.Equal(got, want) {
		t.Errorf("read %q, want %q", got, want)
	}
	for _, l := range lines {
		for _, w := range l.Words {
			if len(w.Chars) != len(w.Text) {
				t.Errorf("%q has %d character boxes", w.Text, len(w.Chars))
			}
		}
	}
}

// TestEngine_Read_SettlesKanaAndHanLookalikes reads Japanese phrases in light
// and dark. へ, 力 and the カ of 数カ月 once read as ヘ, カ and 力, which draw
// the same.
func TestEngine_Read_SettlesKanaAndHanLookalikes(t *testing.T) {
	expectEach(t, "testdata/fixtures/kana-lookalikes@2x.png", 3,
		[]string{"前のページへ戻る", "パスワードを入力してください", "もう一度お試しください", "ヘルプとロゴ", "数カ月"})
}

// TestEngine_Read_ClosesChineseQuotes reads Chinese lines with curly quotes.
// The closing one once read as a straight quote after an opening curly one.
func TestEngine_Read_ClosesChineseQuotes(t *testing.T) {
	expectEach(t, "testdata/fixtures/quotes-chinese@2x.png", 4,
		[]string{"磁盘迁移已完成。“继续”以抹掉", "打开“iCloud照片”设置", "“最近删除”中的照片"})
}

// TestEngine_Read_KeepsCJKLabelsWhole reads Chinese, Japanese and Korean labels
// at six sizes, and a row of four with a small gap between them. 显示简介 once
// came back as 显 示简 介, and 首页 分类 as one word.
func TestEngine_Read_KeepsCJKLabelsWhole(t *testing.T) {
	expectEach(t, "testdata/fixtures/cjk-labels@2x.png", 6,
		[]string{"显示简介 \n", "全部移除 \n", "設定 \n", "个人收藏 \n", "首页 分类 购物车 我的 \n", "検索する \n", "휴지통 비우기 \n"})
}

// TestEngine_Read_ReadsShortArabicLabels reads an Arabic menu and a Persian one
// in light, dark and bold. مشاهدة and بشنوید once read as other letters in all
// three, from a crop too tight for a short word. سياسة needs a crop sized by the
// taller labels beside it.
func TestEngine_Read_ReadsShortArabicLabels(t *testing.T) {
	expectEach(t, "testdata/fixtures/menu-arabic@2x.png", 3, []string{"مشاهدة", "إعدادات", "سياسة", "رياضة", "الأخبار"})
	expectEach(t, "testdata/fixtures/menu-persian@2x.png", 3, []string{"بشنوید"})
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/menu-persian@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := text(lines); !strings.Contains(got, "دانلود") {
		t.Errorf("read %q, want it to hold دانلود", got)
	}
}

// TestEngine_Read_ReadsMenusOfShortWords reads a Hebrew menu and an Arabic one.
// No line of theirs is wide enough to name the page's script by itself, and
// both once read as Latin letters.
func TestEngine_Read_ReadsMenusOfShortWords(t *testing.T) {
	expectEach(t, "testdata/fixtures/menu-hebrew-short@2x.png", 1, []string{"פתח", "סגור", "העתק", "הדבק"})
	expectEach(t, "testdata/fixtures/menu-arabic-short@2x.png", 1, []string{"فتح", "حفظ", "نسخ", "لصق", "حذف"})
}

// TestEngine_Read_KeepsUrduLettersToUrduPages reads an Arabic page, where بحث
// once read as بحٹ, and an Urdu one, which has ٹ and ڈ of its own.
func TestEngine_Read_KeepsUrduLettersToUrduPages(t *testing.T) {
	expectEach(t, "testdata/fixtures/arabic-labels@2x.png", 3, []string{"بحث", "مشاهدة", "الأخبار"})
	expectEach(t, "testdata/fixtures/urdu-labels@2x.png", 3, []string{"ڈاؤن", "محفوظ", "رابطہ"})
}

// TestEngine_Read_KeepsLargeCJKHeadingsWhole reads headings at 28, 32 and 36 px.
// The upper and lower strokes of one row once read as two lines of noise.
func TestEngine_Read_KeepsLargeCJKHeadingsWhole(t *testing.T) {
	expectEach(t, "testdata/fixtures/cjk-headings@2x.png", 3, []string{"最新消息", "産品介紹", "東京都渋谷区", "시작하기"})
}

// TestEngine_Read_ReadsLightCJKHeadings reads headings at 48 px in thin strokes,
// whose glyphs the finder has in pieces. The crop once cut off the top of the row,
// and 光学文字認識 read as 形学プ字烈識.
func TestEngine_Read_ReadsLightCJKHeadings(t *testing.T) {
	expectEach(t, "testdata/fixtures/cjk-headings-light@2x.png", 1, []string{"系统设置", "机器学习概论", "光学文字認識"})
}

// TestEngine_Read_ReadsHeadingsWhole reads headings of 36 and 56 px, which the
// finder has in pieces. "iPhone" once read as Phone.
func TestEngine_Read_ReadsHeadingsWhole(t *testing.T) {
	expectEach(t, "testdata/fixtures/headings-dark@2x.png", 1, []string{"iPhone", "Settings", "Welcome back"})
	expectEach(t, "testdata/fixtures/headings-hindi@2x.png", 1, []string{"हिन्दी विकिपीडिया", "मुख्य पृष्ठ"})
}

// TestEngine_Read_ReadsTextBesideAPhoto reads four rows, two of them beside the
// foot of a photo, whose pieces once joined the row and made its crop too tall.
func TestEngine_Read_ReadsTextBesideAPhoto(t *testing.T) {
	expectEach(t, "testdata/fixtures/text-beside-photo@2x.png", 1, []string{
		"Crowds filled the square on", "Saturday as the rain eased and",
		"the band returned to play again", "until well after midnight.",
	})
}

// expectEach reads the 2x frame at path and expects each phrase n times.
func expectEach(t *testing.T, path string, n int, want []string) {
	t.Helper()
	expectEachAt(t, path, 2, n, want)
}

// expectEachAt is expectEach for a frame of any scale.
func expectEachAt(t *testing.T, path string, scale float64, n int, want []string) {
	t.Helper()
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, path), scale)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, w := range want {
		if c := strings.Count(got, w); c != n {
			t.Errorf("read %q %d times, want %d; read:\n%s", w, c, n, got)
		}
	}
}

// TestEngine_Read_ReadsPronunciationsWithThePhoneticModel reads dictionary
// entries with Chinese glosses. Without the phonetic model, ˈskedʒuːl reads as
// !skedgunl. A clock time and a ratio keep their colons.
func TestEngine_Read_ReadsPronunciationsWithThePhoneticModel(t *testing.T) {
	m, err := phonetic.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := routedEngine(t, yomi.WithModel(m)).Read(context.Background(), loadFrame(t, "testdata/fixtures/phonetic-chinese-page@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{
		"BrE ˈæltshaɪməz dɪziːz, AmE ˈɑltshaɪmərz dɪˌziz",
		"UK [ˈʃedjuːl] US [ˈskedʒuːl]",
		"thought /θɔːt/ noun",
		"阿尔茨海默病",
		"The time is 10:45 and the ratio is 3:2.",
	} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsAPronunciationTheCJKModelReadsAsLatin reads a line of a
// Chinese page that the CJK model reads as [bok], surer than the base model is.
func TestEngine_Read_ReadsAPronunciationTheCJKModelReadsAsLatin(t *testing.T) {
	m, err := phonetic.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := routedEngine(t, yomi.WithModel(m)).Read(context.Background(), loadFrame(t, "testdata/fixtures/phonetic-between-chinese@1x.png"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := text(lines), "UK [bʊk] US [bʊk]"; !strings.Contains(got, want) {
		t.Errorf("%q not read; read:\n%s", want, got)
	}
}

// TestEngine_Read_ReadsArabicVowelSignsWithTheMarksModel reads everyday Arabic
// phrases with vowel signs. Without the marks model, شكرًا جزيلًا reads as
// شكژا جزيلا.
func TestEngine_Read_ReadsArabicVowelSignsWithTheMarksModel(t *testing.T) {
	m, err := rtlmarks.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := routedEngine(t, yomi.WithModel(m)).Read(context.Background(), loadFrame(t, "testdata/fixtures/arabic-vowel-signs@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	// Words come in the order they sit on screen, left to right.
	for _, want := range []string{"أيضًا", "جزيلًا شكرًا", "الانتظار يُرجى", "تلقائيًا الحفظ سيتم", "جديد ملف فتح"} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsVowelSignsOnASureLine reads vowel signs in lines that the
// right-to-left model alone is sure of. مثلًا once came back as مثلا.
func TestEngine_Read_ReadsVowelSignsOnASureLine(t *testing.T) {
	m, err := rtlmarks.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := routedEngine(t, yomi.WithModel(m)).Read(context.Background(), loadFrame(t, "testdata/fixtures/arabic-tanwin@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(text(lines))
	for _, want := range []string{"مثلًا", "عفوًا"} {
		if !slices.Contains(got, want) {
			t.Errorf("did not read %q; read: %q", want, got)
		}
	}
}

// TestEngine_Read_ReadsArabicTakenForIcons reads نسخ and فتح, which once came back as
// nothing, as an icon does.
func TestEngine_Read_ReadsArabicTakenForIcons(t *testing.T) {
	expectEach(t, "testdata/fixtures/arabic-copy-open@2x.png", 1, []string{"نسخ", "فتح"})
}

// TestEngine_Read_AddsNoVowelSignToAPlainWord reads وبالإضافة, which has no vowel
// sign, with the recognizer for them. It once came back as وبالإِضافة.
func TestEngine_Read_AddsNoVowelSignToAPlainWord(t *testing.T) {
	m, err := rtlmarks.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := routedEngine(t, yomi.WithModel(m)).Read(context.Background(), loadFrame(t, "testdata/fixtures/arabic-plain@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Fields(text(lines)), "وبالإضافة"; !slices.Contains(got, want) {
		t.Errorf("did not read %q; read: %q", want, got)
	}
}

// TestEngine_Read_ReadsAWordWithManyVowelSigns reads two words with a sign on most
// letters. كِتَابٌ once came back as كثات.
func TestEngine_Read_ReadsAWordWithManyVowelSigns(t *testing.T) {
	m, err := rtlmarks.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := routedEngine(t, yomi.WithModel(m)).Read(context.Background(), loadFrame(t, "testdata/fixtures/arabic-signs@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(text(lines))
	for _, want := range []string{"كِتَابٌ", "شُكْرًا"} {
		if !slices.Contains(got, want) {
			t.Errorf("did not read %q; read: %q", want, got)
		}
	}
}

// TestEngine_Read_ReadsLatinAfterASpaceInAChineseLine reads 402.84 GB in a
// Traditional Chinese Disk Utility window. Its GB once read as SB.
func TestEngine_Read_ReadsLatinAfterASpaceInAChineseLine(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/disk-info-zh-tw@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := text(lines), "402.84 GB (可清除 15.65 GB)"; !strings.Contains("\n"+got, "\n"+want+" \n") {
		t.Errorf("did not read %q; read:\n%s", want, got)
	}
}

// TestEngine_Read_ReadsTouchingRowsOfTraditionalChinese reads labels that
// wrap to a second row in Heiti TC, which sets them with no leading, so the
// glyphs of one row run into those below. They once read as one line.
func TestEngine_Read_ReadsTouchingRowsOfTraditionalChinese(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/touching-rows-heiti-tc@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"刪除智慧型檔案夾 詳細程度重複", "的標點符號先行朗讀", "相對色階（媒體相對值）打開"} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsALoneChineseLabelOnAnEnglishPage reads one Traditional
// Chinese label under six English lines. The router leads for CJK on no line
// of the page, and 結束 once read as 6ж.
func TestEngine_Read_ReadsALoneChineseLabelOnAnEnglishPage(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/chinese-label-alone-english-page@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"結束", "Help", "Edit", "Show all"} {
		if !strings.Contains("\n"+got, "\n"+want+" \n") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsTightlySpacedLines reads three lines of Chinese set
// 18 points apart at 14 points, so each line's crop holds the bottom of the
// line above and the top of the one below, which once garbled the middle one.
func TestEngine_Read_ReadsTightlySpacedLines(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/tight-cjk@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"對夜貓子的我來說", "不過一到比賽現場", "大家都在路邊加油"} {
		if !strings.Contains(got, want) {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsLargeBoldHeadings reads a 48 point bold heading. Its
// strokes are wider than a background run, and the gaps between them can be
// too narrow to be one, which once split it into a dozen lines.
func TestEngine_Read_ReadsLargeBoldHeadings(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/bold-heading@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := text(lines); !strings.Contains(got, "Amazing price") {
		t.Errorf("did not read %q; read:\n%s", "Amazing price", got)
	}
}

// TestEngine_Read_ReadsFaintText reads grey text on an off-white page and
// pale labels on a light grey bar, under 40 luma levels from their
// background, as faded heroes and translucent navigation bars draw them.
func TestEngine_Read_ReadsFaintText(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/faint-text@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"Store", "Support", "Amazing price", "Meet the newest"} {
		if !strings.Contains(got, want) {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsGreyText reads labels at 12, 14 and 26 px in grey on a dark
// window, 48 luma levels from it, and on a page dimmed behind a dialog. The first
// pass finds only the middle of their strokes, and 最近使用的项目 once lost its end.
func TestEngine_Read_ReadsGreyText(t *testing.T) {
	want := []string{"Recently used", "Show all windows", "Nothing to preview yet", "最近使用的项目", "隐私与安全性"}
	expectEach(t, "testdata/fixtures/grey-on-dark@2x.png", 1, want)
	expectEach(t, "testdata/fixtures/dimmed@2x.png", 1, want)
}

// TestEngine_Read_ReadsFractionalScales reads the tight Thai rows captured at
// 1.25 and 1.5 pixels per point, as a display scaled to 125% or 150% draws
// them. Read as a whole 2x frame, the text comes out at 0.625 or 0.75 of its
// size and yields nothing. It also reads an Arabic page downsampled from 2x
// to 1.5x with a Lanczos filter, as a scaled display is. The filter leaves a
// halo beside every stroke, and measured against it the gaps between letters
// read as ink and the words come out as other letters.
func TestEngine_Read_ReadsFractionalScales(t *testing.T) {
	e := routedEngine(t)
	for _, tt := range []struct {
		frame string
		scale float64
		want  []string
	}{
		{"thai-tight@1.25x.png", 1.25, []string{"ค้นหาของฉัน", "iPhone"}},
		{"thai-tight@1.5x.png", 1.5, []string{"ค้นหาของฉัน", "iPhone"}},
		{"arabic-yeh@1.5x.png", 1.5, []string{"مغلق", "سيارة", "تعديل"}},
	} {
		t.Run(tt.frame, func(t *testing.T) {
			lines, err := e.Read(context.Background(), loadFrame(t, "testdata/fixtures/"+tt.frame), tt.scale)
			if err != nil {
				t.Fatal(err)
			}
			got := text(lines)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("did not read %q; read:\n%s", want, got)
				}
			}
		})
	}
}

// TestEngine_Read_KeepsTightlySetMyanmarRowsApart reads two rows of 11 px
// Myanmar whose marks touch across the rows, and expects the Latin words in
// each row, "pfizer" in the first and "Choice" in the second. Grouped from a
// blob spanning both, the rows read as one line and yield nothing.
func TestEngine_Read_KeepsTightlySetMyanmarRowsApart(t *testing.T) {
	m, err := western.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := yomi.New(m).Read(context.Background(), loadFrame(t, "testdata/fixtures/myanmar-tight@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"pfizer", "Choice"} {
		if !strings.Contains(got, want) {
			t.Errorf("read %q, want it to hold %q", got, want)
		}
	}
}

// TestEngine_Read_GivesRightToLeftWordsInLogicalOrder reads Arabic labels
// beside Latin ones and expects each Arabic word as it is written, first
// letter first, though the recognizer scans it from its last letter, and the
// Latin words left to right.
func TestEngine_Read_GivesRightToLeftWordsInLogicalOrder(t *testing.T) {
	m, err := rtl.Model()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := yomi.New(m).Read(context.Background(), loadFrame(t, "testdata/fixtures/arabic@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	read := map[string]bool{}
	for _, l := range lines {
		for _, w := range l.Words {
			read[w.Text] = true
		}
	}
	for _, want := range []string{"حذف", "متابعة", "OK", "SSH", "تسجيل", "مراقب"} {
		if !read[want] {
			t.Errorf("did not read %q; read:\n%s", want, text(lines))
		}
	}
}

// TestEngine_Read_RoutesEachLineToItsScriptsRecognizer gives one engine the
// Western and CJK recognizers and the router, and expects Korean read by CJK
// and Russian, English and Greek read by Western, without being told which.
func TestEngine_Read_RoutesEachLineToItsScriptsRecognizer(t *testing.T) {
	w, err := western.Model()
	if err != nil {
		t.Fatal(err)
	}
	c, err := cjk.Model()
	if err != nil {
		t.Fatal(err)
	}
	r, err := router.Model()
	if err != nil {
		t.Fatal(err)
	}
	e := yomi.New(w, yomi.WithModel(c), yomi.WithRouter(r))
	tests := []struct {
		frame string
		scale float64
		want  []string
	}{
		{"hangul-stacked.png", 1, []string{"진단", "켜면"}},
		{"lookalikes@2x.png", 2, []string{"Сохранить копию", "Copy screen", "Ελληνικά κείμενα"}},
	}
	for _, tt := range tests {
		t.Run(tt.frame, func(t *testing.T) {
			lines, err := e.Read(context.Background(), loadFrame(t, "testdata/fixtures/"+tt.frame), tt.scale)
			if err != nil {
				t.Fatal(err)
			}
			got := text(lines)
			for _, want := range tt.want {
				if !strings.Contains(got, want+" ") {
					t.Errorf("did not read %q; read:\n%s", want, got)
				}
			}
		})
	}
}

// TestEngine_Read_SkipsRoundIconsOnRoutedLines reads mail rows whose unread
// dots the CJK recognizer would read as 〇, through the routed engine, and
// expects the rows' text without them.
func TestEngine_Read_SkipsRoundIconsOnRoutedLines(t *testing.T) {
	w, err := western.Model()
	if err != nil {
		t.Fatal(err)
	}
	c, err := cjk.Model()
	if err != nil {
		t.Fatal(err)
	}
	r, err := router.Model()
	if err != nil {
		t.Fatal(err)
	}
	e := yomi.New(w, yomi.WithModel(c), yomi.WithRouter(r))
	lines, err := e.Read(context.Background(), loadFrame(t, "testdata/fixtures/mail-rows@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	if !strings.Contains(got, "profile review") {
		t.Errorf("did not read the row's subject; read:\n%s", got)
	}
	if strings.Contains(got, "〇") {
		t.Errorf("read a round icon as 〇; read:\n%s", got)
	}
}

// TestEngine_Read_ReadsOnlyThePagesScripts reads tightly set Myanmar and
// English rows with every recognizer and the router. A short line the router
// is unsure of, a clipped mark or an icon, once went to the Indic recognizer
// and read as Telugu. A script no confident line of the page is written in
// must not appear.
func TestEngine_Read_ReadsOnlyThePagesScripts(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/myanmar-tight@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	if strings.ContainsFunc(got, func(r rune) bool { return unicode.Is(unicode.Telugu, r) }) {
		t.Errorf("read Telugu on a Myanmar and English page:\n%s", got)
	}
	if !strings.Contains(got, "pfizer") {
		t.Errorf("did not read the English on the page:\n%s", got)
	}
}

// TestEngine_Read_ReadsLargeFigures reads three dashboard cards, each a label,
// a 26 px bold figure and a caption set close together, and expects every
// figure whole. The figures' strokes are wider than the background runs the
// line finder looks for, and their commas hang into the caption below.
func TestEngine_Read_ReadsLargeFigures(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/figures@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"61,606", "21,780", "62,824"} {
		if !strings.Contains(got, want+" ") {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsLatinBesideAnArrowAsLatin reads dashboard captions, a
// word and an arrow, which the router sends to the Indic recognizer, and
// expects them in Latin. A recognizer for another script that reads a line as
// mostly ASCII hands it to the base recognizer.
func TestEngine_Read_ReadsLatinBesideAnArrowAsLatin(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/figures@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	if strings.ContainsFunc(got, func(r rune) bool { return unicode.Is(unicode.Malayalam, r) }) {
		t.Errorf("read a Latin caption as Malayalam:\n%s", got)
	}
	if !strings.Contains(got, "gamma →") {
		t.Errorf("did not read the caption %q:\n%s", "gamma →", got)
	}
}

// TestEngine_Read_ReadsLargeType reads a web page's 26 px bold heading and a
// 34 px bold figure at 1x, whose stems are as tall as the field borders the
// line finder clears and whose letters touch.
func TestEngine_Read_ReadsLargeType(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/heading-links.png"), 1)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"Repository settings", "21,780"} {
		if !strings.Contains(got, want) {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsUnderlinedLinksAsWords reads underlined links, whose
// underline fills the gaps between words, and expects the spaces: a row of
// links, a link in serif body text whose underline falls across two pixel
// rows at 1x and once read "commit move" as "commit_oxg", and links of a few
// characters inside Chinese sentences, which once read 文件夹 as 文往夹.
func TestEngine_Read_ReadsUnderlinedLinksAsWords(t *testing.T) {
	e := routedEngine(t)
	for _, tt := range []struct {
		frame string
		scale float64
		want  []string
	}{
		{"heading-links.png", 1, []string{"Pull requests", "Security and quality"}},
		{"serif-links.png", 1, []string{"share commit move rename"}},
		{"serif-links@2x.png", 2, []string{"share commit move rename"}},
		{"links-in-chinese@2x.png", 2, []string{"选择需要同步的文件夹 删除的文件会保留三十天 按下回车键重新命名"}},
	} {
		t.Run(tt.frame, func(t *testing.T) {
			lines, err := e.Read(context.Background(), loadFrame(t, "testdata/fixtures/"+tt.frame), tt.scale)
			if err != nil {
				t.Fatal(err)
			}
			got := text(lines)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("did not read %q; read:\n%s", want, got)
				}
			}
		})
	}
}

// TestEngine_Read_ReadsStruckThroughText reads two lines with a line drawn
// through some of their words. "hour while the" once read as "hetr włłe the".
func TestEngine_Read_ReadsStruckThroughText(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/struck@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{
		"hour while the computer is awake Open the settings",
		"which folders to sync. Files you delete here stay",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsLabelsOnATightFill reads labels in a thin border and on
// a fill hardly larger than the text, as a tag or selected text has. The border
// once read as brackets, and the text on a fill as dark on light.
func TestEngine_Read_ReadsLabelsOnATightFill(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/framed-labels@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(text(lines))
	for _, want := range []string{"Display", "Downloads", "Notifications", "Rename", "Help", "Account", "Billing", "Settings", "Keyboard"} {
		if !slices.Contains(got, want) {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_ReadsSelectedText reads text with some of it selected, over
// several lines on a dark page and within a line on a light one. Selected words
// once went unread or came out garbled.
func TestEngine_Read_ReadsSelectedText(t *testing.T) {
	for name, want := range map[string][]string{
		"selected-dark@2x.png": {
			"Files that you remove",
			"settings window and choose which",
			"folders to keep in sync. Files",
			"next update. Press the button again to",
			"that you remove here stay",
			"folders to keep in sync. Files",
			"window and choose which",
			"and choose which folders to keep",
			"folders to keep in sync. Files",
			"which folders to keep in sync. Files",
			"settings window and choose which",
			"in sync. Files that you",
			"and choose which folders to keep in",
			"you remove here stay on the",
			"choose which folders to keep in sync.",
			"window and choose which folders",
			"other computers until the next update. Press",
		},
		"selected-light@2x.png": {
			"keep in sync. Files that you remove here",
			"settings window and choose which folders to keep",
			"settings window and choose which folders to keep",
			"sync. Files that you remove here stay on",
			"choose which folders to keep in sync. Files",
			"in sync. Files that you remove here stay",
		},
	} {
		lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/"+name), 2)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := text(lines), strings.Join(want, " \n")+" \n"; got != want {
			t.Errorf("%s read:\n%s\nwant:\n%s", name, got, want)
		}
	}
}

// TestEngine_Read_ReadsAFrameTheSameEachTime reads marks with round corners again and
// again. Two fills found for one mark once tied, and the first to be found won.
func TestEngine_Read_ReadsAFrameTheSameEachTime(t *testing.T) {
	e, frame := routedEngine(t), loadFrame(t, "testdata/fixtures/rounded-marks@2x.png")
	var first []yomi.Line
	for i := range 20 {
		lines, err := e.Read(context.Background(), frame, 2)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = lines
		} else if !reflect.DeepEqual(lines, first) {
			t.Fatalf("read %d:\n%s\nthe first was:\n%s", i+1, text(lines), text(first))
		}
	}
}

// TestEngine_Read_ReadsAMarkWithRoundCorners reads a word in white on a gold mark
// with round corners. It once came back as seem.
func TestEngine_Read_ReadsAMarkWithRoundCorners(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/rounded-mark@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := text(lines), "slowly while seven yellow birds waited"; !strings.HasPrefix(got, want) {
		t.Errorf("read:\n%s\nwant it to start with:\n%s", got, want)
	}
}

// TestEngine_Read_ReadsHeadingsOnBanners reads white headings on banners on a white
// page. The stem of an l or a k once passed for the page beside selected text, and
// Summer sale is on came back as Summer satsto.
func TestEngine_Read_ReadsHeadingsOnBanners(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/headings-on-banners.png"), 1)
	if err != nil {
		t.Fatal(err)
	}
	want := "Summer sale is on\nNew season, new looks\nCook something great\nFinish your profile\nSummer sale is on"
	if got := strings.ReplaceAll(strings.TrimSpace(text(lines)), " \n", "\n"); got != want {
		t.Errorf("read:\n%s\nwant:\n%s", got, want)
	}
}

// TestEngine_Read_ReadsHeadingsCutInWords reads two headings that once came back as pieces
// with a letter in common, as "Smmer", "sale", "e is om" and "mmer sa".
func TestEngine_Read_ReadsHeadingsCutInWords(t *testing.T) {
	expectEachAt(t, "testdata/fixtures/headings-in-pieces.png", 1, 1, []string{"Summer sale is on", "Listen without ads"})
}

// TestEngine_Read_ReadsWordsInCells reads an Arabic word that once came back as J, and
// a bold Hindi one that once lost the signs above it.
func TestEngine_Read_ReadsWordsInCells(t *testing.T) {
	expectEach(t, "testdata/fixtures/arabic-cells@2x.png", 1, []string{"جزر"})
	expectEach(t, "testdata/fixtures/hindi-bold-cells@2x.png", 1, []string{"मुखपृष्ठ"})
}

// TestEngine_Read_ReadsArabicLinesInOnePiece reads a line whose left end is a ر, which
// hangs low. It once came back as two lines, cut after the ر.
func TestEngine_Read_ReadsArabicLinesInOnePiece(t *testing.T) {
	expectEach(t, "testdata/fixtures/arabic-pieces@2x.png", 1, []string{"رسالتك"})
}

// TestEngine_Read_ReadsNoSignsAlone reads four Arabic lines with signs on tall letters.
// Three of the signs once came back as lines of a ✔ each.
func TestEngine_Read_ReadsNoSignsAlone(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/arabic-signs-on-tall@1x.png"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 4 {
		t.Errorf("read %d lines, want 4:\n%s", len(lines), text(lines))
	}
}

// TestEngine_Read_ReadsVeryLargeHeadings reads headings of 72 and 96 px, one beside
// smaller text. They once came back as pieces, as "faste" and "apps".
func TestEngine_Read_ReadsVeryLargeHeadings(t *testing.T) {
	expectEach(t, "testdata/fixtures/heading-96@2x.png", 1, []string{"Build apps faster"})
	expectEach(t, "testdata/fixtures/heading-72@2x.png", 1, []string{"Work from anywhere"})
}

// TestEngine_Read_ReadsAnEllipsisOnce reads a line that ends in an ellipsis after a
// space. It once came back with a full stop too, as .….
func TestEngine_Read_ReadsAnEllipsisOnce(t *testing.T) {
	expectEach(t, "testdata/fixtures/ellipsis@2x.png", 1, []string{"Rename every window …"})
}

// TestEngine_Read_ReadsShortWordsAlone reads words that stand alone in their cells. Two
// of them, both so, once came back as SO.
func TestEngine_Read_ReadsShortWordsAlone(t *testing.T) {
	expectEach(t, "testdata/fixtures/short-words@2x.png", 2, []string{"so"})
}

// TestEngine_Read_KeepsArabicTailsWithTheirWord reads twelve words that
// end in ن. The tails of two once came back as ان, each on a line of its own.
func TestEngine_Read_KeepsArabicTailsWithTheirWord(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/arabic-tails@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 12 {
		t.Errorf("read %d lines, want 12:\n%s", len(lines), text(lines))
	}
}

// TestEngine_Read_ReadsMarksWithRoom reads words in the page's own colour on marks with
// room beside the word, two of them with fully round ends. They once were missed.
func TestEngine_Read_ReadsMarksWithRoom(t *testing.T) {
	expectEach(t, "testdata/fixtures/padded-marks@2x.png", 1, []string{
		"Look for Violet in the garden", "Open the Invoice from your", "Pack a yellow suitcase",
	})
}

// TestEngine_Read_ReadsAHeadingOnAGradient reads a bold heading on a gradient. It
// once came back as ee and ie.
func TestEngine_Read_ReadsAHeadingOnAGradient(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/gradient-heading@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := text(lines), "Mountain Weekend Guide"; !strings.HasPrefix(got, want) {
		t.Errorf("read:\n%s\nwant it to start with:\n%s", got, want)
	}
}

// TestEngine_Read_ReadsAHeadingInABanner reads a bold heading in a gradient banner on
// a dark page, sharp and enlarged from 1x. It once read as "Me eo ne oae voe" and as
// "Velcome" beside "back, Violet".
func TestEngine_Read_ReadsAHeadingInABanner(t *testing.T) {
	for _, path := range []string{"testdata/fixtures/gradient-banner@2x.png", "testdata/fixtures/gradient-banner-soft@2x.png"} {
		expectEach(t, path, 1, []string{"Welcome back, Violet"})
	}
}

// TestEngine_Read_ReadsAHeadingOnAGradientLikeThePage reads a heading on a gradient
// that starts darker than its dark page and ends lighter. It once read as lei eee.
func TestEngine_Read_ReadsAHeadingOnAGradientLikeThePage(t *testing.T) {
	expectEachAt(t, "testdata/fixtures/gradient-like-the-page.png", 1, 1, []string{"Bank with confidence"})
}

// TestEngine_Read_ReadsACJKHeadingOnAnEnglishPage reads a large heading that is the
// only CJK text on its page. It once read as Latin noise or as nothing.
func TestEngine_Read_ReadsACJKHeadingOnAnEnglishPage(t *testing.T) {
	expectEach(t, "testdata/fixtures/japanese-heading-english-page@2x.png", 1, []string{"今日のおすすめ"})
	expectEach(t, "testdata/fixtures/chinese-heading-english-page@2x.png", 1, []string{"關於我們的產品"})
}

// TestEngine_Read_ReadsAMixedLineOnAnEnglishPage reads a line that has the only CJK
// text on its page, after Latin. 王小明 once read as Έ:J\R.
func TestEngine_Read_ReadsAMixedLineOnAnEnglishPage(t *testing.T) {
	expectEach(t, "testdata/fixtures/mixed-line-english-page@2x.png", 1, []string{"Meeting with 王小明", "Meeting notes from Monday"})
}

// TestEngine_Read_ReadsTwinLetters reads labels with two narrow letters side by side.
// They once read as Al messages, Al accounts, Ilustrations and Al files.
func TestEngine_Read_ReadsTwinLetters(t *testing.T) {
	expectEach(t, "testdata/fixtures/twin-letters@2x.png", 1, []string{"All messages", "All accounts", "Illustrations", "All files"})
}

// TestEngine_Read_ReadsAMixedHeading reads large headings with more Latin letters than
// CJK characters. The finder has them in pieces, and they read as noise.
func TestEngine_Read_ReadsAMixedHeading(t *testing.T) {
	expectEach(t, "testdata/fixtures/mixed-heading@2x.png", 1, []string{"新版 Safari 发布"})
	expectEach(t, "testdata/fixtures/mixed-heading-english-page@2x.png", 1, []string{"下载 Chrome 浏览器"})
}

// TestEngine_Read_ReadsALongVowelMarkInAHeading reads headings with a ー as long as a
// drawn rule. They once read as 最新ニュ and ムペ.
func TestEngine_Read_ReadsALongVowelMarkInAHeading(t *testing.T) {
	expectEachAt(t, "testdata/fixtures/long-vowel-heading.png", 1, 1, []string{"最新ニュース"})
	expectEachAt(t, "testdata/fixtures/long-vowel-heading-english-page.png", 1, 1, []string{"ホームページ"})
}

// TestEngine_Read_ReadsSerifItalics reads titles in the italics of a serif font.
func TestEngine_Read_ReadsSerifItalics(t *testing.T) {
	expectEach(t, "testdata/fixtures/serif-italic@2x.png", 1, []string{
		"The Old Man and the Sea",
		"The history of the printing press",
		"First published in spring by a small house",
		"Letters from the northern islands",
	})
}

// TestEngine_Read_ReadsItalicWords reads italic lines, and italic words in upright
// lines, in Palatino, whose italic letters differ most from its upright ones. The
// phonetic model takes an italic v for a ʊ.
func TestEngine_Read_ReadsItalicWords(t *testing.T) {
	p, err := phonetic.Model()
	if err != nil {
		t.Fatal(err)
	}
	w, err := western.Model()
	if err != nil {
		t.Fatal(err)
	}
	m, err := italic.Model()
	if err != nil {
		t.Fatal(err)
	}
	for name, e := range map[string]*yomi.Engine{"auto": routedEngine(t), "phonetic": routedEngine(t, yomi.WithModel(p)), "western": yomi.New(w, yomi.WithModel(m))} {
		lines, err := e.Read(context.Background(), loadFrame(t, "testdata/fixtures/italic-words@2x.png"), 2)
		if err != nil {
			t.Fatal(err)
		}
		got := text(lines)
		for _, want := range []string{
			"The old lighthouse keeper kept a careful diary",
			"She called it a perfectly ordinary morning",
			"The word beautiful appears on every page",
			"First published in the autumn of that year",
			"Read The Quiet Harbour before the winter",
			"A small village beside the northern river",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: want %q, read:\n%s", name, want, got)
			}
		}
	}
}

// TestEngine_Read_ReadsASearchMatch reads a word on the yellow of a search match,
// which is about as light as the text beside it. It once read as maA.
func TestEngine_Read_ReadsASearchMatch(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/search-match@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := text(lines), "The download was 48.2 MB"; !strings.HasPrefix(got, want) {
		t.Errorf("read:\n%s\nwant it to start with:\n%s", got, want)
	}
}

// TestEngine_Read_ReadsHighlightsInChineseLines reads highlighted words with a glyph
// right beside them, where a Latin line has a space. 天气 once read as 預 and 音乐 as 哥隱.
func TestEngine_Read_ReadsHighlightsInChineseLines(t *testing.T) {
	expectEach(t, "testdata/fixtures/chinese-highlights@2x.png", 1, []string{"请先打开", "天气", "再继续", "图书", "会議", "音乐"})
}

// TestEngine_Read_ReadsHighlightsWithSmallCorners reads words on fills that are a little
// narrower in their first rows. Quality was once missing, and 文件 read as 図》.
func TestEngine_Read_ReadsHighlightsWithSmallCorners(t *testing.T) {
	expectEach(t, "testdata/fixtures/small-corners@2x.png", 1, []string{"Every Quality was on time", "我们用 文件 写 API 文档", "点击设置查看更多内容", "この資料を開いてください"})
}

// TestEngine_Read_ReadsHighlightsOnAnEnlargedScreen reads a capture that macOS doubled
// to 2x, where the sides of a fill are soft. The highlighted words were once missing.
func TestEngine_Read_ReadsHighlightsOnAnEnlargedScreen(t *testing.T) {
	expectEach(t, "testdata/fixtures/highlights-soft@2x.png", 1, []string{"Every folder was on time", "Check your kernel again tonight", "Every kernel was on time", "使用 设置 打开项目 README", "我们今天讨论文件的问题", "明日の天気について話します"})
}

// TestEngine_Read_ReadsTightHighlightsOnAnEnlargedScreen reads a capture that macOS
// doubled to 2x, with text that starts where the soft top of its fill ends.
func TestEngine_Read_ReadsTightHighlightsOnAnEnlargedScreen(t *testing.T) {
	expectEach(t, "testdata/fixtures/tight-highlights-soft@2x.png", 1, []string{"Check your folder again tonight", "Check your deadline again tonight", "使用 iPhone 打开项目 README", "关于图书的说明在这里"})
}

// TestEngine_Read_ReadsAWindowBesideAWiderPage reads a window whose background is a few
// pixels narrower than the page beside it. The second link once read as _earn more.
func TestEngine_Read_ReadsAWindowBesideAWiderPage(t *testing.T) {
	expectEachAt(t, "testdata/fixtures/window-beside-page.png", 1, 2, []string{"Learn more"})
}

// TestEngine_Read_ReadsNoSpacesAroundAHighlight reads highlights with room beside their
// text, which once read as a space, as in 请先打开 天气 再继续. The spaces beside 设置 are
// in the text.
func TestEngine_Read_ReadsNoSpacesAroundAHighlight(t *testing.T) {
	expectEach(t, "testdata/fixtures/chinese-highlights@2x.png", 1, []string{"请先打开天气再继续", "我们今天讨论图书的问题", "明日の会議について話します", "点击音乐查看更多内容"})
	expectEach(t, "testdata/fixtures/highlight-spaces@2x.png", 1, []string{"昨天下雨，天气很冷", "这是天气。明天再说", "使用 设置 打开项目"})
}

// TestEngine_Read_FitsWordBoxesToTheInk expects a word's box to span its
// line's ink, not the padded crop the recognizer read, so a short word in
// large type keeps a word's shape: "21,780" in 34 px bold is wider than twice
// its height.
func TestEngine_Read_FitsWordBoxesToTheInk(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/heading-links.png"), 1)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range lines {
		for _, w := range l.Words {
			if !w.Box.In(l.Box) {
				t.Errorf("word %q box %v is outside its line's box %v", w.Text, w.Box, l.Box)
			}
			if w.Text == "21,780" {
				found = true
				if w.Box.Dx() <= 2*w.Box.Dy() {
					t.Errorf("box of %q is %v, no wider than twice its height", w.Text, w.Box)
				}
			}
		}
	}
	if !found {
		t.Fatalf("did not read %q:\n%s", "21,780", text(lines))
	}
}

// TestEngine_Read_ReadsTextOnAButtonItsCropOverruns reads white text on a blue
// button at 2x, where the line's crop runs past the button's bottom and right
// edges so that most of the crop's border is the page, not the button.
func TestEngine_Read_ReadsTextOnAButtonItsCropOverruns(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/button-overrun@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	got := text(lines)
	for _, want := range []string{"Apple Watch連接充電器，", "iPhone和Apple"} {
		if !strings.Contains(got, want) {
			t.Errorf("did not read %q; read:\n%s", want, got)
		}
	}
}

// TestEngine_Read_EndsArabicWordsInTheArabicYeh reads an Arabic page in small
// Arial. Its words that end in ى once read with the Persian ی, which draws the
// same.
func TestEngine_Read_EndsArabicWordsInTheArabicYeh(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/arabic-final-yeh@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := text(lines), "الأولى الى ترقى"; !strings.Contains("\n"+got, "\n"+want+" \n") {
		t.Errorf("did not read %q; read:\n%s", want, got)
	}
}

// TestEngine_Read_SpellsThePersianHehWithHamza reads a Persian page. Its words
// that end in هٔ once read with the one letter ۀ, or in type this small with the
// Arabic ة. العربية, in a list of languages, keeps its ة.
func TestEngine_Read_SpellsThePersianHehWithHamza(t *testing.T) {
	lines, err := routedEngine(t).Read(context.Background(), loadFrame(t, "testdata/fixtures/persian-heh-hamza@2x.png"), 2)
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	for _, l := range lines {
		for _, w := range l.Words {
			words = append(words, w.Text)
			if n := len([]rune(w.Text)); len(w.Chars) != n {
				t.Errorf("%q has %d character boxes, want %d", w.Text, len(w.Chars), n)
			}
		}
	}
	for _, want := range []string{"شمارهٔ", "همهٔ", "دربارهٔ", "نتیجهٔ", "صفحهٔ", "صفحه", "العربیة"} {
		if !slices.Contains(words, want) {
			t.Errorf("did not read %q; read %q", want, words)
		}
	}
}

// TestEngine_Read_SettlesYehAndKafOnThePagesLanguage reads an Arabic page and
// a Persian one. Yeh and kaf draw alike in the two at the start and in the
// middle of a word, and each page should keep its own language's letters
// there: ي and ك in Arabic, ی and ک in Persian.
func TestEngine_Read_SettlesYehAndKafOnThePagesLanguage(t *testing.T) {
	e := routedEngine(t)
	tests := []struct {
		frame      string
		want, lose []string
	}{
		{"arabic-yeh@2x.png", []string{"تعديل", "خلايا"}, []string{"ی", "ک"}},
		{"persian-yeh@2x.png", []string{"جنایتکار", "فیلتر", "کارهایی"}, []string{"ي", "ك"}},
	}
	for _, tt := range tests {
		t.Run(tt.frame, func(t *testing.T) {
			lines, err := e.Read(context.Background(), loadFrame(t, "testdata/fixtures/"+tt.frame), 2)
			if err != nil {
				t.Fatal(err)
			}
			got := text(lines)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("did not read %q; read:\n%s", want, got)
				}
			}
			for _, lose := range tt.lose {
				if strings.Contains(got, lose) {
					t.Errorf("read %q, the other language's letter; read:\n%s", lose, got)
				}
			}
		})
	}
}

// TestLoadModel_RefusesModelsThatDoNotFit damages one thing in a model file at
// a time. The vector kernels do not check the sizes in it, so a bad one that
// loads can crash a read or make it read past its memory.
func TestLoadModel_RefusesModelsThatDoNotFit(t *testing.T) {
	type object = map[string]any
	layer := func(m object, i int) object { return m["layers"].([]any)[i].(object) }
	for _, tt := range []struct {
		name, model string
		damage      func(object)
	}{
		{"no layers", "western", func(m object) { m["layers"] = []any{} }},
		{"a missing layer", "western", func(m object) { m["layers"] = slices.Delete(m["layers"].([]any), 3, 5) }},
		{"too many channels", "western", func(m object) { layer(m, 2)["cin"] = 1 << 40 }},
		{"no channels", "western", func(m object) { layer(m, 2)["cout"] = 0 }},
		{"weights before file", "western", func(m object) { layer(m, 0)["w"] = -8 }},
		{"weights past file", "western", func(m object) { layer(m, 0)["w"] = 1 << 40 }},
		{"a stride of zero", "western", func(m object) { layer(m, 0)["sw"] = 0 }},
		{"another stride", "western", func(m object) { m["stride"] = 2 }},
		{"another height", "western", func(m object) { m["height"] = 48 }},
		{"a short alphabet", "western", func(m object) { m["alphabet"] = "ab" }},
		{"another rank", "cjk", func(m object) { layer(m, len(m["layers"].([]any))-1)["rank"] = 1 << 40 }},
		{"labels on characters", "router", func(m object) { m["alphabet"] = "ab" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := os.ReadFile("models/" + tt.model + "/model.json")
			if err != nil {
				t.Fatal(err)
			}
			weights, err := os.ReadFile("models/" + tt.model + "/weights.bin")
			if err != nil {
				t.Fatal(err)
			}
			var m object
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatal(err)
			}
			tt.damage(m)
			b, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := yomi.LoadModel(fstest.MapFS{"model.json": {Data: b}, "weights.bin": {Data: weights}}); err == nil {
				t.Error("loaded")
			}
		})
	}
}

// TestEngine_Read_ReadsAnyFrame reads cuts of the fixture frames, some of them
// noise, at sizes and scales no screen has. A crash in a read ends the program
// that called it.
func TestEngine_Read_ReadsAnyFrame(t *testing.T) {
	var models []yomi.Option
	for _, load := range []func() (*yomi.Model, error){phonetic.Model, rtlmarks.Model} {
		m, err := load()
		if err != nil {
			t.Fatal(err)
		}
		models = append(models, yomi.WithModel(m))
	}
	e := routedEngine(t, models...)
	paths, err := filepath.Glob("testdata/fixtures/*.png")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixture frames: %v", err)
	}
	r := rand.New(rand.NewPCG(1, 2))
	scales := []float64{-1, 0, 0.4, 1, 1.25, 1.5, 2, 3, 7.3, 40, math.Inf(1), math.NaN()}
	for _, path := range paths {
		src := loadFrame(t, path)
		for range 4 {
			w, h := 1+r.IntN(500), 1+r.IntN(300)
			switch r.IntN(4) {
			case 0:
				w = 1 + r.IntN(8)
			case 1:
				h = 1 + r.IntN(8)
			}
			at := image.Pt(r.IntN(src.Rect.Dx()), r.IntN(src.Rect.Dy()))
			frame := src.SubImage(image.Rectangle{at, at.Add(image.Pt(w, h))}).(*image.RGBA)
			if r.IntN(4) == 0 {
				frame = image.NewRGBA(frame.Rect)
				for i := range frame.Pix {
					frame.Pix[i] = uint8(r.Uint32())
				}
			}
			scale := scales[r.IntN(len(scales))]
			if _, err := e.Read(context.Background(), frame, scale); err != nil {
				t.Fatalf("%s %v at %v: %v", path, frame.Rect, scale, err)
			}
			from := image.Pt(r.IntN(600)-100, r.IntN(400)-100)
			e.ReadLine(frame, image.Rectangle{from, from.Add(image.Pt(r.IntN(400), r.IntN(60)))}, scale)
		}
	}
}
