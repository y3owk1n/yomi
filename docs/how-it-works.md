# How it works

A read goes through five stages. Each section below says what its stage does
and the reasons behind the choices that are not obvious.
[decisions.md](decisions.md) has the measurements behind each one.

```
frame (RGBA) and scale
  -> find lines     luma at one pixel per point, ink by flat runs, blobs, lines,
                    a crop per line from its baseline and x-height
  -> prepare        an ink map 32 rows tall, measured against the background
                    under each pixel
  -> route          each line's script family, then the families the page is in
  -> recognize      that family's network, CTC over its alphabet
  -> words          words split at spaces and wide gaps, a box per character,
                    logical order for right-to-left text
```

In the code, `Read` in `yomi.go` runs the stages. `internal/linefind` finds lines,
`page.go` and `internal/prep` prepare them, and `route.go` picks recognizers. `read.go` reads a
line and has every case in which it is read again. `words.go` makes words of a reading, and
`context.go`, `script.go` and `bidi.go` settle their letters. `internal/nn` runs the networks.

## Find lines

`internal/linefind` works in grey at one pixel per logical pixel. A whole
scale box-filters the frame down. A fractional scale such as 1.25
resamples it by area.

**Fills.** Selected text sits on a fill that ends at its first and last letter, so
its rows have no run of plain background to compare a letter with. Before anything
else the finder looks for such fills, and for tags and small buttons. A fill is a band
of one luma, 11 to 64 pixels tall, with the page past both sides and text across it. A
selection of several lines is a band for each line. Every pixel of a fill gets the luma
that is as far from the page's as it was from the fill's, so the line looks as it
would unselected. A fill with round corners counts when it is wider than tall and its
text is within 9 pixels of both ends, as on a marked word. A button has more room.
Smaller corners narrow only its first rows, and the finder widens the fill past them.
In a 1x screen enlarged to 2x the sides are blended over two pixels, and the finder
allows for that.
In a Chinese or Japanese line the next glyph starts right after the fill, so for a fill
1.5 times as wide as it is high a pixel of page beside it is enough. Text of the page's
luma can be the hole of a letter. It counts when the page is around the fill, the
fill's own luma is not, and a row crosses two strokes or more.

**Gradients.** A gradient has no one background luma for a row to compare with. The
finder measures the backgrounds in blocks of 8 pixels, follows each gradient behind
the text on it, and gives it one luma. A dark gradient can cross the luma of a dark
page and join it. The finder then takes the page out of the two and looks for a gradient
in the rest. The reader's crops keep the gradient.

**Ink.** Each row splits into runs: six or more pixels within six luma levels
of each other. A run is background when it is at the level of the row's
longest run or too long to be the inside of a stroke. A level whose own longest
run is at least three quarters as long counts too, as in a window beside a page
a little wider than it. A pixel that is not
background and differs by more than 40 levels from the background on each
side is ink. A short run that differs from the background runs on both sides
of it, which agree with each other, is the inside of a wide stroke, as in
large bold text, and counts as ink too. Straight runs of ink at least 24
pixels long across, or 16 down, are rules, borders and outlines, and get
cleared, except a vertical run that sits in ink three or more pixels wide,
as a bold stem does. A one-pixel cut through a glyph, where a crossbar sits
at the text's own level, gets bridged.

**Blobs and lines.** Ink joins into 8-connected blobs. Blobs taller than 48
pixels are pictures or panels. Blobs from 5 to 48 pixels tall seed lines,
and smaller marks (dots, commas, quotes) only join them. A blob joins the
line whose core band it overlaps most, within a gap of 1.6 times the line's
height. The core is the mean top and bottom of the line's big members, so a
row of descenders cannot drag it down. Small text cut beside a stop or comma
joins again within a gap of 2.5 cores, as fixed-width fonts leave wide room there.
A comma tall enough to seed a line of its own goes to the end of the line before it.

Before grouping, a blob of rows that touch is cut apart. Faces set with no
leading run one row's glyphs into the next, which makes a paragraph one wide
blob. A blob over 1.6 times the median glyph height and at least as wide as
it is tall is cut at the rows where its ink thins to half its median row,
when the pieces are of even height and filled across their width, and no
uncut glyph beside them spans the cut.

The marks above and below large Myanmar, Thai or Hindi letters are tall enough
to start lines of their own. A line of up to four glyphs, no taller than the
letters of a row and right above or below it, joins the nearest such row. It
widens the row's crop and does not count in the size of its letters.

Blobs over 2.2 times the page's median glyph height wait for a second pass.
At small sizes the marks of tightly set Thai or Myanmar touch across rows,
and grouped with the rest such a blob would merge two rows. In the second
pass a tall blob joins the line it overlaps most. It merges lines on one row
that it spans, as the halves of a large heading split at a wide gap. Where
it overlaps two rows, it widens one row without growing it, and the pieces of
each row on either side of it merge when they are level. Lines that lie
inside the blob's own bounds, such as the dots and detached tail of a large
Arabic word, count as its pieces, not as rows.

Marks are folded in once more at the end, when the tall letters are in their rows. There
a small one can also sit right on the top of the row, as a vowel sign on an Arabic alef
does.

Then lines that lie mostly over one another merge, as the parts of a Hangul
syllable or the upper strokes of a heading do. Two lines of three or more
glyphs whose cores are of similar height and share no row stay apart, since
those are two rows of tight type.

The bowl of a last ن reaches past the letters before it and can start a line of its
own. Such a piece joins the line it hangs in when over half its width lies under that
line, a third of its rows are shared, and it is at most two thirds as high.

An Arabic line can start at its left end with a letter that hangs low, as ر does, and the
next one then starts a line of its own. A line of up to six glyphs joins the line beside it
when they are at most half a line height apart, share two thirds of the lower one's rows,
and sit on plain ground. Pieces of large type are left to the search described below.

**Faint text.** A second pass at an edge of 15 levels runs alongside the
first, for grey text on white or white text on a light bar. It keeps a line
only where the first pass found nothing and the ground around the line is
plain: four fifths of the ring around it, leaving out every line's ink,
within 8 levels of the ring's commonest luma. A photograph's texture fails
that test.

**Tinted text.** A third pass looks at how much bluer than red each pixel is,
at an edge of 45 levels, and finds coloured text as bright as its background,
as a blue link on a grey picture is. It keeps a line where the tint around it
is plain and the luma passes found less than half of it. yomi reads the line
from its tint, and leaves out a word that the luma read covers half of.

**Fused rows.** In bold text set without spaces, as in Thai headlines, the
flat tops of the glyphs can be taken for background, which turns the gaps
between letters into ink and joins a whole row into one blob. A line with a
member at least 16 pixels tall and ten times as wide is found again from the
region around it. In that pass a short run that does not persist 12 rows
down its column counts as ink, since background persists and a stroke does
not. Rows stacked on such a line, of the same size, are found again with it.
The pass runs only where the ground is plain, since a photograph's flat
patches do not persist either.

**Large type.** The finder can take the wide strokes of large type for background, and
return a heading as lines that overlap, or with strokes of a letter beside a line. Where
lines at least 20 pixels tall do that, the row they are on is shrunk 2, 3 and 4 times and
its line found again. The same is done for each single line at least 30 pixels tall, and
for one with a flat stroke after it at half its height. That is the Japanese ー or a dash,
which the finder takes for a drawn rule when it is 24 pixels long. The
longest one stays, since a letter can be in no piece at all. It is read whole, from a crop
at least 1.5 times as high as its ink, unless a single line had all of that ink already.
That read stays unless the pieces read surer by 0.1 or it has under three quarters of their
characters. When two pieces share a letter, it stays if its confidence is at least 0.7. The
ground must be plain for a quarter of the height around the pieces.

**Large Han, kana and Hangul.** A heading can be the only Chinese, Japanese or Korean text
on its page. yomi makes a second crop, sized for glyphs of full height, for each line found
again as above and for each line at least 20 pixels tall that the router takes for CJK. When
the router leads for CJK there by 6, the CJK recognizer reads it. That read stays when it is
at least 0.7 sure, surer than the first, and has two or more CJK characters. yomi skips the
second crop when the ink is too narrow for two glyphs, when the first read is at least 0.95
sure and has no CJK, and when the first read is empty and the router leads by under 1. On a
page of another script it also skips a line found again when the router took neither the line
nor a piece of it for CJK.

**Mixed lines.** The router can pick CJK for a line such as "Meeting with 王小明" by too little
to put CJK on the page. When the Western read of that line is unsure, the CJK recognizer reads
it too. Its read stays when it is at least 0.8 sure, surer than the first, and has two or more
CJK characters.

**The crop.** The baseline is the lower median of the members' bottoms.
Fragments under half the median height that stand beside the glyphs, not
over or under one as a dot or a vowel sign does, do not vote. The x-height
is the lower quartile of the heights on the baseline when the line has both
short letters and tall ones. A line of one height takes the x-height or cap
height of the other lines on the page it comes nearest. The crop runs 1.95
x-heights above the baseline, 0.85 below and 0.5 to each side, which matches
how training pads its lines.

In a bold headline, letters touch and join into one blob, or break into
pieces, and the blobs give the wrong x-height. The finder measures a line at
least 16 pixels tall another way when no blob sits on its baseline, or when
most of it is over twice as tall as its x-height. The baseline is then the
row after which the ink shrinks most, and the x-height starts at the row
where it grows most. The line keeps its first crop when that x-height is
under 0.45 or over 0.85 of its height.

Bold letters can also break into stems that outnumber the whole letters. When
the rows of ink give a line of that size a taller x-height than its blobs do,
the line gets a second crop. yomi reads it from both if it is Western, and
keeps the surer read.

One crop does not fit a line of two type sizes, such as a dictionary headword
beside its pronunciation. The crop fits the smaller type and cuts the tops off
the larger. The finder looks for a gap where the type size changes and the
baseline does not, and crops each side to its own size. When the western or the
phonetic model reads the line, yomi reads the larger side from its own crop too,
and keeps the split if that read is surer.

In a crop too low for the larger side, small letters read as capitals, as in
eSSenCe. When a line has such a word, yomi reads the larger side at every gap
where the size may change. Of the reads with no such word, it keeps the one that
has the most letters read surely. A word read at 0.99 or surer is a name such as
DocuSign, and does not count.

## Prepare

`internal/prep` turns a crop into the recognizer's input. `train/prep.py`
does the same in training, and the two must stay in step.

- **Background.** The busiest band of 17 luma levels, then its commonest
  luma. A gradient behind a title spreads over many levels, while solid text
  sits on one, so the band picks the gradient. The polarity, light ink or
  dark, comes from which extreme lies further from the background.
- **Neighbours.** The marks of the lines above and below that reach into the
  crop are set to the background, so the recognizer sees one line as it
  trained on.
- **The frame's edge.** A crop can run past the top or bottom of the frame, and
  its pixels out there are background. The letters of a row that a scrolled
  window cuts then keep their size. When such a row reads under a mean confidence
  of 0.7, the engine keeps only its words at 0.97 or more.
- **Background under each pixel.** The crop opened, for light ink, or closed,
  for dark, by a rectangle half the crop tall and twice as wide. No stroke is
  thick enough and no icon wide enough to hold the rectangle, so both stay
  ink, while a bar or a gradient under the text becomes background. In a
  frame read at a fractional scale, which was downsampled and so has a faint
  halo beside every stroke, a background up to 32 levels past the crop's own
  on the side away from the ink counts as the crop's own.
- **Fills behind part of a line.** The fills the finder found are taken out of the
  crop, and their text gets the contrast of the text beside them. Training lines have
  none, so only the reader does this.
- **Fill.** When a border or the end of a colour closes around the line on all
  four sides, as around a tag or selected text, everything past it counts as
  background. Without this a border reads as brackets, and text on a tight fill
  comes out inverted. Training lines have no such fill, so only the reader does this.
- **Ink map.** Each pixel's distance from its background toward the ink
  extreme, from 0 to 1. Underlines are erased, since browsers draw them under
  the spaces between words and against the feet of Chinese, Japanese and
  Korean characters. So are strikethroughs, except where a letter's stroke
  crosses them. The map is box-filtered and then resampled to 32 rows.

## Route

With a router, every line of a frame is routed before any is read. The
router is a recognizer network with one class per script family plus "no
text". Each step of a line votes, and the line goes to the family with the
best mean.

A family counts as on the page once the router picks it for a line at least
two em wide, ahead of its runner-up by a clear margin. Lines in a script the
router knows lead by a wide margin, and icons and short tokens by a small
one. A line routed to a family not on the page reads with the base
recognizer instead. That rule keeps an English page's icons out of the
Chinese and Arabic recognizers, which would read them as characters.

A menu of short words may have no line that wide. When no family is on the
page that way, yomi adds up the leads of each family's lines. The family with
the largest total is on the page if that total reaches the margin one wide line
needs.

When the runner-up comes close, the line is read by both recognizers and the
surer read kept. A CJK read with two or more CJK characters gets a lead of 0.1,
since the western model reads those characters as nothing. A western read with
over 40 pixels of line per letter gives way to one with twice the letters. Wide lines also read
with the page's main family when the margin is small, which catches display type
the router rarely saw.

A short Indic line read at under 0.9 is read again from taller crops, as Arabic is,
and the new read stays when it is surer by 0.1. So is a Latin word up to 64 pixels
wide read at 0.45 to 0.9, when its new read is at least 0.85 and drops no character.

A short line that its first recognizer reads as nothing is mostly an icon. The other
recognizer's read is kept only if it has two letters and is at least 0.85 sure.

## Recognize

Each recognizer is a small convolutional network with CTC decoding, from 0.2
to 1.8 million parameters:

- a 3x3 convolution, then depthwise-separable blocks that bring the 32 rows
  down to 4
- a collapse of those rows to one feature per column
- context along the line: a depthwise convolution, a layer that adds the
  line's mean to every step (which gives a lone letter the line's x-height
  to compare against), and a dilated convolution that reaches 13 steps
- a head with one output per character, plus blank

Each output step covers four input columns, or two for scripts with narrow
letters or stacked marks, where four would give some characters less than
two steps and CTC would drop them. The CJK recognizer has 12,098 characters,
so its head is gated: a one-output layer gives each step's blank score, and a
low-rank pair of layers gives character scores only at the steps where a
character can win.

Weights ship as half floats, widened once at load, which halves the files
and changes no read. On arm64 the convolutions, ReLU and the CJK head run in
NEON assembly. On amd64 they run in AVX2 with FMA when the CPU has it,
chosen at run time, and in plain Go otherwise.

## Words

Decoding is greedy CTC. A word ends at a space or at a gap wider than 0.75 of
the line's height. A wide letter such as m can pass that limit with no gap
beside it, so between two letters the word also needs a blank 4 columns wide
to end. Two Chinese, Japanese or Korean characters do not need one, and
neither does a letter read below 0.5. Each character's box reaches halfway to
the characters drawn on either side, so the boxes tile the word. The network
can read a comma while it is still over the character before it, so a word
does not end where its last character was read. It ends at the widest blank
before the next word, or on a line's last word at the end of the ink. A row
of ink across the whole crop, as a table's line is, does not count as ink
there. A word's confidence is its least sure character's probability, and a
lone character under 0.5 is dropped, since that is nearly always an icon read
as a letter.
In a Chinese or Japanese line the room inside a highlight can read as a space. The words
on both sides of a fill's edge are joined when there is no room for a space outside it.

The Western recognizer trained on few italic letters with serifs. When a Latin line is
unsure, yomi moves its rows sideways to set the letters upright. In italics that makes the
stems sharp. yomi measures this over stretches of about seven letters, to find one italic
word in an upright line. The italic recognizer reads a line with such a stretch. When the
whole line is italic, it also reads the line set upright. The surest read stays. An engine
without the italic recognizer has the Western one read the line set upright. An italic v
looks like the phonetic ʊ, so the phonetic recognizer's read of a line that slants must be
surer than the italic one's, unless it has a pronunciation's slashes, brackets or bars.

The Western recognizer can take two narrow letters for one, as in "Al" for "All". When a
narrow letter of a short line is under 0.98, yomi stretches the line sideways by a tenth and
reads it again. The new read stays when all it adds is narrow letters beside their twins.

The Western and CJK recognizers often leave out a full stop or comma with
nothing after it. When a line reads as ending in a letter but its ink ends in
a small low mark, yomi reads its last ten steps again with a blank step after
them. It adds the mark if the second read has the same letter before it.

yomi reads a raised footnote mark such as [3] from a crop of its own, as
digits between two brackets, and blanks it in its line's crop. The mark is a
word of its own, at its place in the line.

Some fixes settle characters that look alike or restore marks:

- Right-to-left words come back in logical order.
- Latin, Cyrillic and Greek letters that draw alike take the script of the
  rest of their word, or of their line.
- A doubtful character in a line of Chinese takes the script of the sure ones, as 換
  becomes 换 in a Simplified line. `han.go` does this before decoding.
- An l inside a name becomes the I it draws like when the letters after it are ones
  that follow an I, as in nodeIndex.
- A web address that lost one of its two slashes gets it back.
- A word that ends in r gets back a full stop or comma hidden under the arm of the r.
- An o or a 0 that ends a two letter word, as in so and s0, is settled by its height.
- Latin in a line of Chinese, Japanese or Korean is read again by the Western
  recognizer, cut out and cropped as a line of its own.
- A space inside an address, a file name or a call is dropped when its gap is narrow, as
  in example. com and name (). Fixed-width fonts leave room around their marks.
- A full stop and an ellipsis read side by side become one. After a space that is the
  ellipsis, else the surer of the two.
- Arabic ي and ك draw like Persian ی and ک at the start and middle of a
  word. Read settles those positions on the page's word endings, where the
  two languages' letters differ. On an Arabic page a final ی becomes ى, which
  draws the same.
- The Persian ending هٔ is two characters, ه and a hamza, as Persian text spells
  it. The recognizer reads it as ۀ, or in small type as the Arabic ة. Read
  changes the ة only on a Persian page.
- A lone 〇 read by a recognizer other than the base is dropped, since the
  CJK recognizer reads round icons as it.
