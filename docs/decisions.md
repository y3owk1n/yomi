# Design decisions

What yomi chose, what it tried and dropped, and the measurement behind each.
Entries run oldest first within each part. The commit history has the full
numbers for every change, and [benchmarks.md](benchmarks.md) has where yomi
stands now.

## Why yomi exists

Neru, a keyboard tool, puts hints on what you can click and moves a cursor
through any window's text, so it needs every word on screen with its box,
in every script, within a keystroke, on macOS, Linux and Windows. In
November 2026 it read with each platform's own OCR, and each fell short:

- Vision's fast mode, which hints used, misread most non-English interface
  text. Its accurate mode took up to 0.7 s a frame and compiled its models
  for up to a minute the first time it met a script.
- tesseract on Linux was several times slower, needed a language package per
  script, and made the user choose languages.
- Windows.Media.Ocr needed an OCR pack per language.
- PaddleOCR was the most accurate on Chinese, but needs ONNX Runtime or ncnn
  through cgo and took seconds a page. ocrs read Latin only. No pure-Go
  engine existed, and vision-language models have hundreds of millions of
  parameters.

A first ASCII model already read fresh interface text at 97.7%, ahead of
every native engine at 1x and level at 2x, in 22 to 36 ms a page.

## Scope

- Read interface text, word for word, with boxes and a confidence, in every
  script Neru reads.
- Faster than each platform's own OCR, on the CPU alone.
- A few MB per script family, nothing to install or download.
- One code path everywhere, so a fix on one platform holds on the others.
- Not documents, photos, handwriting, or rotated or curved text, and no
  layout beyond lines.

## How models were judged

Each model family had its pass criteria fixed before it trained, on text no
training source draws from: the Mac's own interface strings, and later the
open set. A family had to read at least as well as Vision accurate where
Vision reads its script, and at least 85% or 90% where Vision does not.
Before yomi replaced a platform's OCR in Neru, it had to pass Neru's tests
there, read every set at least as well as that engine at 1x and 2x, make no
more stray words, read no slower, and read fractional scales within 2 points
of whole ones. On 2026-11-26 it met that bar everywhere except Arabic at 2x
(Vision and Windows.Media.Ocr), Hindi (Vision), and held-out Southeast Asian
text at 2x, 0.2 points short of tesseract.

## The engine

**Pure Go, small convolutional recognizers with CTC (2026-11-21).** A network
built from 3x3, depthwise and 1x1 convolutions is simple to write by hand in
Go and small enough to run per line on every core. The Go forward pass reads
the same text as the PyTorch model on every test crop, and a reference test
pins the outputs.

**One recognizer per script family, and a router (2026-11-21).** One model
per family keeps each small and lets a program link only the scripts it
needs. A router network names each line's family, so no one configures a
language.

**A gated head for CJK (2026-11-22).** 12,098 characters in a full output
layer would cost more than the rest of the network. A one-output layer gives
each step's blank score, and a low-rank pair gives character scores only
where a character can win, so inference skips most steps.

**Width 1.25 for Indic and right-to-left (2026-11-22).** At width 0.8 Indic
validated at 74.5% of words, at 1.25 at 81.5%, and Hindi interface text rose
from 84 to 89%. The weights grew from 0.6 to 1.1 MB and Indic pages take 20
ms longer. The wider right-to-left model read Arabic 2.7 to 5.1 points
better.

**Half-precision weights (2026-11-22).** Every script together went from 13
MB to 6.5 MB, and every set reads within 0.2 points of float32.

**Hand-written kernels (2026-11-22).** NEON on arm64 and AVX2 with FMA on
amd64, chosen at run time, with plain Go for the tails and older CPUs. A
line reads 2.2 to 3.2 times as fast as in plain Go. amd64 has half arm64's vector
registers, so its pointwise tile is four by two instead of four by four,
which reads 1.22 times as fast there and would slow arm64.

**A word's box ends at its ink (2026-12-23).** A word's box ended at the step its
last character was read at. The network often reads a comma or full stop while it is
still over a wide character before it, so the comma's box sat on that character. A
word now ends at the widest run of blank columns before the next word's first step,
and that word starts at the end of the run. A line's first and last words reach the
ends of their ink. No box moves more than 12 columns of the 32 row crop from its
step, or a label in a button would reach the button's border.

It was measured on text in 14 languages against the browser's own character
positions. Of 1,783 / 1,787 commas and full stops at 1x / 2x, the middle of the box
was off the mark on 207 / 207, and now is on 41 / 45. Of about 14,000 letters it was
off on 191 / 180, and now is on 144 / 123. The real captures gained 32 characters.
The held-out websites won 22 words and lost 3 at each scale, with 52 / 43 more
strays on about 12,300. The other sets won 12 words and lost 18 over both scales,
and the development websites won 26 and lost 5. No text reads differently, and CPU
time did not change.

A table cell's lines above and below are in the crop of its text, so no column was
blank and the box of a lone letter sat too far right. yomi now ignores a row of ink
that spans the whole crop when it looks for blank columns. Where the ink still runs
on past the 12 columns, as in a button, a line's first character starts four columns
before its step. In bordered tables of Hindi letters the middle of the boxes went
from 6 to 8 px off to 0.2 to 2.1 px. The real captures hit 1,067 of 1,079 clickable
labels, up from 1,065. The rendered sets won 3 words and the held-out websites 2,
and none was lost.

Rejected: ending a word at the first gap wider than two columns. Indic lines shrink
more, so a space can be that narrow, and open Indic text lost 498 / 419 words.
Moving the edge between two characters to a blank column near halfway put letters
about a quarter closer to their true middle at 2x, but lost about three times as many
words on the rendered sets.

**Footnote marks are read on their own (2026-12-24).** A raised [3] stands small and
high in its line's crop. yomi read 2 of the 45 characters of such marks on the real
captures, and often misread the full stop before one. The finder now looks for a run
of glyphs that starts and ends at a bracket's height, with its bottom 2 px or more
above the text beside it. yomi blanks the mark's brackets and reads it from a crop
of its own, with the Western recognizer limited to digits. When every digit reads at
0.9 or more, the mark becomes a word and is blanked in the line's crop.

That reads 42 of the 45 characters, and the real captures gained 47. The rule was
made on those windows, so it was also run on new renders of 1,792 marks in eight
languages, four fonts and four sizes. It reads 54% of them, up from 3%, and 12 reads
were wrong or extra. Where a bracket touches a digit or the next mark, the run is
read with every letter allowed, and stands only when the read is exactly marks, as
[12][88]. Many of those are still missed. CPU time rises by about 1% on a page with
seven marks.

Rejected: reading touching marks with digits and brackets alone. The recognizer then
read runs of plain letters as digits, and the real captures lost 269 characters.
Trying every run beside a descender for touching marks cost 30% more CPU on Korean
Wikipedia, so such a run must also end above the baseline and start above the top of
the text beside it.

**A line's last full stop is read again (2026-12-23).** yomi dropped the full stop
that ends a Korean sentence. The mark was inside the crop, but it was the last thing
in it. With a word after it, 331 of 336 stops read, and at the end of a line 275. A
line whose read ends in a letter and whose ink ends in a run of columns with nothing
in the upper half now has its last ten steps read again with a blank step after them.
The mark stands when the reread has the same letter before it. That reads 325 of the
336. The rendered sets won 7 words and lost 1, the held-out websites won 3 and lost
none, the real captures gained 2 characters, and the CPU time of four of them rose 0
to 2%. Rereading every line that ends in a letter read 331 but cost 8 to 25%.

Rejected: a blank step after every line. It moved the read of the whole line and not
only its end. The Indic, Southeast Asian, right-to-left and Caucasian recognizers
lost more words than they won. With only Western and CJK it won 271 words and lost
135 on the rendered sets, but the held-out websites won 55 and lost 56, and a real
Chinese Wikipedia window lost 11 characters, among them the whole title 光學字元辨識.

The stops and commas still missed on Korean pages are in the middle of a line.
Training text sets two thirds of its Korean full stops after a space, which Korean
never does.

**One read reuses what the last one allocated (2026-12-24).** Each read made new
buffers, 196 MB for a 4K frame at 1x. The line finder, the preparation and the networks now
keep theirs in pools. Three passes also changed, with the same results. The finder joins runs
of ink into blobs, where it had joined pixels. It bridges cuts row by row. The background
under a line is opened and closed eight pixels at a time. Medians on an M-series Mac with
every recognizer, as Neru runs it:

| Frame | Time before | after | CPU time before | after | Allocated before | after |
|---|---|---|---|---|---|---|
| 1080p at 1x | 12.4 ms | 8.5 ms | 65 ms | 46 ms | 52 MB | 5 MB |
| 4K at 1x | 39 ms | 23 ms | 246 ms | 153 ms | 196 MB | 15 MB |
| GitHub page at 2x | 39 ms | 34 ms | 277 ms | 258 ms | 51 MB | 18 MB |
| Chinese Wikipedia at 2x | 85 ms | 72 ms | 636 ms | 568 ms | 160 MB | 24 MB |
| YouTube at 2x | 101 ms | 79 ms | 771 ms | 621 ms | 181 MB | 38 MB |

The text, boxes and confidence of 1,230 reads stayed the same to the last bit, in shuffled
order and three at a time. They are of the evaluation sets, the development websites and
real captures.

**Not adopted: keeping the reads of a line (2026-12-24).** Some steps read a line again with a
network that read it before. On 28 real captures that was 1.7% of the width the networks
read, too little for a cache.

**Not adopted: keeping the reads of a line between frames (2026-12-25).** Neru reads a window
again after each scroll in vim mode, and many lines are the same as before. A trial kept what
each network read, under a hash of its input. A later line with the same input took that read.
The views are cuts of 43 development websites at 2x, five eighths of the page tall. The trial
read the top of a page, then a second view. These are the means of the second read on an M5,
with every recognizer Neru loads:

| Second view | Width not read again | Time before | after | CPU time before | after |
|---|---|---|---|---|---|
| Scrolled by half its height | 35% | 32.1 ms | 25.6 ms | 200 ms | 151 ms |
| Scrolled by 40 points | 74% | 27.7 ms | 15.9 ms | 178 ms | 84 ms |
| Scrolled by 37.5 points | 1% | 28.3 ms | 28.1 ms | 181 ms | 180 ms |
| A box drawn over part of it | 81% | 25.8 ms | 13.7 ms | 164 ms | 71 ms |
| Another page | 1% | 27.3 ms | 27.5 ms | 173 ms | 172 ms |

The text, boxes and confidence did not change. The reads of a whole page took a median of
124 KB. Cuts of one screenshot are the best case, since a real scroll can also redraw other
parts of the page.

A scroll of half a page in Neru would gain about 6 ms, and Neru waits at least 150 ms between
scrolls. yomi would have to keep the text of the last frame in memory, and its package
documentation says it keeps nothing past the call. Neru already skips the read after a scroll
when no pixel changed.

**One copy of the weights (2026-12-25).** The models Neru loads took 22.3 MB of memory between
reads, and now take 15.8. yomi kept most weights twice, in the order of the file and in the
order the kernels read. Each layer now decodes its own weights and keeps the second only.

A read also leaves less garbage. yomi had the scores of 12,098 characters in memory for every
step of a CJK line. It now has them for 16 steps at a time. Each network sizes its buffers
once per line, where they grew layer by layer. The finder keeps its runs of ink in a pool.

Two steps take less time. The line-context step uses the vector kernel. When a row of pixels
is the same as the row above, the finder copies that row's marks. These are medians of five
runs on an M5, with every recognizer Neru loads:

| Frame at 2x | CPU time | Garbage a read before | after | Peak process memory before | after |
|---|---|---|---|---|---|
| GitHub Explore | -4.8% | 14.7 MB | 9.9 MB | 172 MB | 154 MB |
| Chinese Wikipedia | -2.6% | 23.7 MB | 12.5 MB | 207 MB | 172 MB |
| Al Jazeera | -5.1% | 30.0 MB | 22.3 MB | 241 MB | 231 MB |
| Russian Wikipedia | -3.5% | 29.6 MB | 19.9 MB | 191 MB | 190 MB |

Peak memory includes the decoded screenshot and the test program. The text, boxes and
confidence of 902 reads stayed the same to the last bit.

Rejected: a kernel that adds four weights of a depthwise convolution in one pass. The four
frames took 1 to 3% more CPU time with it. The ends of each row need a slower loop, and that
took longer than the shared pass saved.

**A model file is checked when it loads (2026-12-25).** The vector kernels take their sizes from
model.json and do not check them. One test file had a layer taken out and the next one edited. A
kernel would have read 38,272 floats from an input of 19,136. yomi now compares each layer with
the one before it, with the weights and with the alphabet, and returns an error when they do not
fit. It also refuses a height other than 32 rows, and padding that drops or adds steps at the
ends of a line. Every model in yomi passes.

A test made 8,184 damaged files from six of the models, each with one or two random changes. The
check refused 6,855 of them. yomi read a frame with each of the other 1,329, and no kernel went
out of bounds.
The text, boxes and confidence of the development sets and the real captures stayed the same.

**One kernel call for a row of a depthwise layer (2026-12-25).** A depthwise layer called a kernel
once for each weight of each output row, and the calls took longer than the arithmetic. yomi now
copies each channel into rows padded with zeros, and one call adds all the weights of an output
row. With the padding, the ends of a row need no slower loop, as the kernel of four weights did.

A line under sixteen steps used to go through a kernel of eight steps or scalar code. It is now
padded to sixteen, and the kernel of eight steps is removed. These are medians on an M5 with other
programs running, of nine runs with reads back to back and six with reads 400 ms apart:

| Frame at 2x | CPU time, back to back | CPU time, 400 ms apart |
|---|---|---|
| GitHub Explore | -24% | -17% |
| Chinese Wikipedia | -15% | -14% |
| Al Jazeera | -22% | -16% |
| Russian Wikipedia | -15% | -10% |

The time to read a frame fell by 18% back to back and by 11% with reads 400 ms apart. On arm64 the
text, boxes and confidence stayed the same to the last bit. They were not compared on x86. There,
the last columns of a row and lines under sixteen steps now use fused multiply-adds, so the last
bits of a score can differ.

**Memory reused for prepared lines (2026-12-25).** The ink maps of a read's lines were a quarter of
what it allocated, and nothing needs them after the read. The next read now writes over them. The
networks and the line finder also reuse more small buffers. With reads back to back, a read leaves
18 to 30% less garbage on the four frames above. With reads 400 ms apart, three of the frames leave
6 to 20% less and Russian Wikipedia leaves 4% more. CPU time falls by 1 to 2%. yomi still holds
18 MB between reads after Go has collected garbage twice, and peak memory did not change.

Rejected: having the goroutine that starts the workers do a share of the work. It changed nothing.
Rejected: splitting each pass of the line finder into four parts, where it has one for each CPU.
CPU time fell by 1.6%, but the time to read a frame rose by 1.5%.

**Two rereads of the wrong pixels (2026-12-24).** At the end of a CJK line, the crop for
reading a Latin run again ran past the last column and copied pixels of the next row. Those
columns are now blank. The confidence changed in 7 of 1,230 reads, and in 1 of 154 on the
held-out websites. No text or box changed. The finder looks for the rows of a bold headline
again in a region around it. It moved the rows it found back to the frame, but not their
footnote marks, so yomi missed the [3] after a bold Thai headline. It now reads the mark.

**Marks go with the nearest row (2026-12-24).** The vowel signs above large Myanmar, Thai or
Hindi letters are tall enough to start lines of their own. They read as stray characters, and
the crop of their row cut through them. A tall letter beside one looked like marks fused
across two rows, so the row stayed in two pieces. The finder now folds a line of up to four
small marks into the nearest row. Where a glyph touches the next row, the finder also joins
the pieces of its own row on both sides, when their tops and bottoms agree. Folded marks widen
the crop and do not count in the size of the row's letters.

On pages of training words in the Mac's fonts, Burmese went from 81.2 to 85.4% of characters
and Khmer from 93.3 to 93.5%. The evaluation sets and development websites won 95 words and
lost 46. Kannada in the Mac's font lost 10 of 515 words. In 28 real captures 17 more
characters are right, there are 15 fewer strays, and one of 1,071 labels is lost. That is a ञ
in a table of letters, which had read only as part of ञ]ट. Reads take as long as before.

The held-out websites lost 0.9 points at 1x and gained 0.1 at 2x. One Thai page is nearly all
of the loss. It fell from 70 to 12% at 1x, since the router no longer finds Thai on it. The
page is mostly short menu words. Only one of its lines, a bold heading, passed `pageMargin`
before. The new crop still holds the whole heading but is five rows shorter, and the router's
lead on it went from 13 to 7. On the development sets the router is as sure of Thai lines as
before. Its fonts were the cause, not its short words. See "Thai without loops, and
Burmese" under Routing.

Rejected: putting a script on the page by the sum of its lines' leads. On development pages,
scripts that are not there sum to up to twice what Thai has on that page. Rejected: falling
back to the best script other than Western. English pages would go to the CJK model.

Rejected: giving marks to the first row in reach. The parts below one Kannada row went to the
next, and 13 of 649 words were lost. Rejected: joining pieces of any height. A row of tight
Burmese took in the row above. Rejected: counting the marks in the row's bounds before its
letters are measured. On 725 pages that made the crops of 22 rows smaller, against 10 now.

## Routing

**Route every line before reading any (2026-11-22).** The router sent icons
and the short tokens beside them on English pages to the CJK and Arabic
recognizers, which read them as characters. A family now counts as on the
page only once it leads a line two em wide by a clear margin. The layout
scenes went from 58 stray words to 42 and 33, as few as Western alone gives.

**A script from short lines alone (2026-12-23).** A menu of short words
has no line two em wide, so its script never counted as on the page and every
line read as Western. A Hebrew menu of Open, Close, Copy and Paste read as пл5,
ID, плwn and ат. When no line is wide and clear enough, yomi now adds up the leads
of each family's lines. The family with the largest total is on the page if that
total is at least 12, the lead one wide line needs.

On 264 menus of three to eight lines in 22 languages, 892 of 1,353 labels read
exactly, up from 847. On 264 menus of other words 891 of 1,346 did, up from 832,
and no menu read worse. Urdu, Amharic, Persian and Arabic gained the most. Seven
of 90 Nastaliq pages had read as Latin and now read as Urdu. No evaluation set,
website or real capture changed.

Without the limit of 12, some windows of a few symbols went to other scripts. ⌃A
read as へ and a lone ✓ as nothing. With the limit, 5 of 324 small windows of
numbers, shortcuts, symbols and short Western words changed. They gained 3 labels
and lost none. Two now read a ☰ icon as 三, and one reads two 🔍 icons as և.

Burmese and Lao menus still read poorly, at 48 of 144 and 16 of 128 labels. With
the Southeast Asian recognizer reading every line, Burmese reaches 70, so the
router costs it 22. Lao reaches only 18, so most of its loss is in the recognizer.

**Not adopted: other ways to name the script of a short menu (2026-12-23).** Of 103
menus with no line clear enough, in scripts other than Western, the rule above names
the right one on 76. It names a wrong one on 5 of 318 small Western windows of
numbers, shortcuts, symbols and short words. Two other rules were tried on both.

Adding up the router's score for every family, not only each line's lead, named 82
menus right with no margin and 43 windows wrong. With a margin of 4 it named
74 or fewer right. Reading every line with the two likeliest recognizers and taking
the surer one named 81 right and 20 windows wrong when it had to be surer by 0.2, and
88 right and 48 wrong by 0.1. A recognizer can be sure of a symbol it never trained
on.

Burmese loses the most. Its router is unsure of short words even in Noto Sans
Myanmar, which it trained on. There 31 of 116 labels read exactly, and 65 with the
Southeast Asian recognizer reading every line. Hindi loses almost nothing on real
labels. Most of its loss in the menus was a danda after a Latin word, as unsecured।,
which the random words made.

**Thai without loops, and Burmese (2026-12-25).** Many Thai fonts for the web, such as
Prompt, Kanit and Mitr, draw the letters without their loops, so they look like Latin
letters. The router led by `pageMargin` on 0 to 20% of five-word lines in those three, and
on 85 to 100% in fonts with loops. It did so on almost no Burmese line in most fonts. The
length of the line mattered less. The router now also trains on 70,000 such lines, from
open fonts.

The fine-tunes of 2026-12-15 made Indic lines read worse. In this one the new lines and
the older Southeast Asian ones learn their label, and every other line learns the scores
the router before gave it. On lines it did not train on, its leads for the other scripts
are the same as before. Its leads for Southeast Asian ones are 27% larger.

| | Before | After |
| :- | :----- | :---- |
| Small windows of Burmese that find the script | 144 of 240 | 224 of 240 |
| Small windows of Thai without loops | 184 of 240 | 232 of 240 |
| Small windows of Indic scripts | 374 of 400 | 375 of 400 |
| Small Western windows that let another script on, of 600 | 19 | 15 |
| Burmese, open set, characters | 55.5% / 55.6% | 57.2% / 56.5% |
| Burmese, held-out words, characters | 90.1% / 89.0% | 91.1% / 90.3% |
| Held-out websites, share of Vision's text | 90.0% / 91.0% | 91.0% / 91.0% |

The evaluation sets and development websites won 12 words and lost 6. No language lost
more than one at either scale. The held-out words of the other scripts read the same or up
to 0.2 points better. Real captures have 3 more characters right of 24,700.

One Thai page is nearly all of the gain on the websites. It went from 12 to 72% at 1x. The
problem was found on that page, so it is no longer a blind test of this. A Czech page lost
1.2 points at 2x, and there are 5 more strays at 1x.

Rejected: training the other scripts to the old scores with a KL divergence. It weighs each
score by its probability, so it gives the runner-up almost no weight, and the engine goes by
the lead over the runner-up. The Southeast Asian score rose by 3 nats on Indic lines and 9
on CJK ones. The leads shrank to 0.8 to 0.9 of their size, and the script was found in 285
of 320 Indic windows, down from 297. With four times the weight on the divergence it was
289. Rejected: scaling the last layer up to restore the leads. It found the script in two
more of those windows and let more wrong scripts on.

**A pronunciation the CJK model is sure of (2026-12-25).** With the new router, a few
pronunciations on Chinese pages read with the CJK model, which gave [bʊk] as [bok] with
every character above `phoneticDoubt`. The phonetic model then never read the line. The base
model reads such a line too and is under `phoneticDoubt` on the o. Either model under it is
now enough. Eight words of the phonetic set came back. With the router before, no set read
differently.

**Second reads (2026-11-22).** A line whose runner-up family comes within 2
nats per step is read by both recognizers and the surer read kept. Rejected:
a second read whenever confidence is low, since a recognizer reading a script
it never trained on can still be sure of its characters.

**Short lines also read with the page's main family (2026-12-15).** The
router gave two to four character Chinese labels such as 确定, 檔案 and
总计 to Western, Indic or Southeast Asian by up to 10 nats per step, and
they read as Latin noise like t8%. A line under two em that the router gives
a family other than the page's main one now also reads with the main family,
and the surer read wins. A short line the router's own family reads as
nothing stays empty, or icons became strays. Of 264 of the Mac's two to four
character Chinese interface strings set one to a row, Simplified went from
204 / 208 to 219 / 224 and Traditional from 245 / 247 to 247 / 249.
Right-to-left sets rose 0.8 to 1.1 points, held-out Southeast Asian and
Indic 0.4 to 0.5, CJK 0.1 to 0.2, and Western, code and layout sets stayed
the same.
On the held-out websites recall of Vision accurate went 89.6 / 89.6% to
89.8 / 89.7% and DOM accuracy 81.2 / 81.6% to 81.4 / 81.8%, with strays 719
/ 591 to 720 / 597.

**A CJK read for short labels on pages with CJK (2026-12-15).** Chinese
labels between English lines never put CJK on the page, so they fell back to
Western whatever the router said. A short line Western reads without a CJK
character, or that reads as nothing, now also reads with CJK, and that read
stands when it is two or more Han, kana or Hangul characters at a mean
probability of 0.7. Chinese labels read at 0.7 to 1.0, and of 4,629 short
lines on English pages the few CJK reads as CJK came under 0.66. Eight
Chinese labels between English sentences went from none read to six, and
the interface strings above to 220 / 225 and 247 / 249, what CJK alone
reads. Every evaluation set read the same. Reading every short line of an
English page with CJK cost 5 to 7 ms a page, so the read runs only on a page
where the router leads for CJK by 10 on some line, as each of 70 pages of
Chinese labels did and 5 of 174 English pages.

**A lone Chinese label on an English page reads with CJK too (2026-12-16).**
A page with one short label has no line the router leads for CJK by 10, so
the read above never ran, and 80 English pages with one label each read 14
to 17 of 40 a locale. Without that lead the CJK read now runs on a short line
Western reads as noise, any character but an ASCII letter, digit or space, or
a mean probability under 0.8 (an empty read stays empty, as most icons read
that way). That is 801 of the 4,629 short lines on English pages, and 702 of
761 Chinese labels. The 80 pages read 29 to 30 of 40, against 30 to 31 for
CJK alone, and every evaluation set and both website sets read the same.
English pages read 2 to 7 more short lines with CJK, and timed taking
turns on each page they read in the same time, within 2 ms.

**Latin in a CJK line is reread with Western (2026-12-16).** CJK reads the
Latin of a Chinese sentence with Latin's look-alikes: App1e, mac0S, i0S,
AizPort, sRSB. A run of ASCII letters and digits in a CJK read, two letters
or more, holding a digit or a character under 0.9, is now read again by
Western from six steps either side, and Western's characters within two
steps of the run, short of its neighbours, replace it when they are as
many, all letters and digits and as sure. Taking any count let Western read
the edge of 到 as J, and any character the edge of （ as (. Of the texts
mixing Latin and CJK on the CJK sets, 215 / 223 of 269 and 34 / 33 of 40
read exactly, up from 213 / 220 and 33 / 32. ui-cjk rose from 97.4 to 97.5%
at 1x, five Traditional faces 0.1 each, and web-dev's DOM score at 2x from
91.6 to 91.7%, with every other set level. Reading the whole line with
Western instead read as well but cost CJK pages 15 to 19%, and the window
costs them 1 to 7% of CPU time.

**A CJK read with CJK in it stays (2026-12-16).** A line another family
read as mostly ASCII was read again by Western, and the surer read kept. On
a Chinese Disk Utility window CJK read Macintosh HD 宗卷 right, Western was
surer and read 宗卷 as #₹#. A read holding a Han, kana or Hangul character
now stays, and the Latin reread above mends its Latin. On 22 windows of
eleven Mac apps Simplified rose from 101 to 102 of 105 labels. Interface CJK
rose from 97.523 to 97.550% at 1x, open CJK 0.02 / 0.01, two of the
font sets 0.1 and web-dev's DOM score at 2x from 91.8 to 91.9%, with 2
fewer strays at 1x and 6 more at 2x. Every other set read the same.

**Spaces at the ends of a Latin reread are dropped (2026-12-16).** The
reread's window starts past the space CJK read before the run, and Western
can read that space a step later, inside the window. Its read then held a
space and was thrown away, so 402.84 GB kept CJK's SB. Spaces at either end
of Western's read are now dropped. Traditional rose from 102 to 103 of 104
labels on the windows above, interface CJK from 97.712 to 97.735% at 2x and
open CJK 0.02 / 0.01, and every other set and both website sets read the
same.

**Accented Latin on a CJK page reads with Western (2026-12-22).** On a
Chinese dictionary page, a line with æ was read by both Western and CJK. CJK
has no æ, é or ö, but it was the surer of the two, so æ came out as @ and
Björk as Bj6rk. When the router chose CJK alone, an icon read as Han also
kept Western from reading the line. Western's read now replaces a mostly
ASCII CJK read when Western reads a Latin letter CJK lacks at 0.95 or more.
That letter must be beside another letter. Without that rule, one of 224
rendered lines with no accent changed, because Western read an icon as ề.
The CJK read stays when it holds a Han, kana or Hangul character at 0.98 or
more. On rendered pages, icons read as Han came at 0.95 or less and real
characters beside Latin at 1.0. Every evaluation set and both website sets
scored the same. Café 店 still reads as Cafe 店, since Western cannot read 店.

**Phonetic letters read with a model of their own (2026-12-23).** Western has
no ə, ʃ or ˈ, so ˈskedʒuːl read as !skedgunl. `models/phonetic` is Western
fine-tuned with 41 more letters. It trained on 100,000 lines of made-up
syllables and on Western's own lines. In Western's place it read 87 / 88% of
the words on dictionary pages with real pronunciations, up from 50.5 / 50.9%.
It also lost ordinary text. The Mac interface set fell from 95.4 / 95.8 to
95.0 / 95.2% and code from 99.0 / 98.9 to 98.7 / 98.8%. Averaging the two
models' weights cut accuracy on phonetic lines from 0.90 to 0.61. So Western
stays as it was, and an app that reads dictionaries adds the phonetic model.

The phonetic model rereads a line of Latin read under 0.97. Its read stands
when it has a phonetic letter at 0.95 or more beside another letter, the rule
Western's æ follows on a CJK page. The marks ˈ, ˌ and ː do not count, since
the model read the colon of an https: as ː. With the reread, the dictionary
pages read 77.6 / 79.7%.

| Pages | 1x / 2x |
| :---- | ------: |
| English | 79.7 / 82.6% |
| English with Chinese | 82.1 / 82.6% |
| French | 78.6 / 80.4% |
| German | 59.8 / 65.2% |
| Spanish | 47.2 / 50.0% |

Of 852 other frames, 3 changed, each in a word already misread. With the bar
at 0.9, words on two held-out sites changed, as Le to Lɕ. Requiring the
phonetic read to be as sure as the read it replaces cost 2 points on the
dictionary pages and changed no other set. The reread adds up to 10% CPU time
on Western interface pages. ɡ reads as g, since many fonts draw them the same.
The nasal vowels of French need a combining mark, and the model has none.

**Not adopted: a router fine-tuned on short lines (2026-12-15).** Four
fine-tunes from the shipped router, with 120,000 lines of one or two words
from every family, recovered at most 10 of the 17 Simplified labels routing
lost, broke a routing test in two rounds, and cost held-out Indic 1.1 to 2.5
points in every round, a control without the short lines included. The
data behind the shipped router was not recorded, so the rounds used a
rebuilt mix.

**Arabic vowel signs read with a model of their own (2026-12-25).** wordfreq
strips the vowel signs, so the right-to-left model never trained on one. The open
set has 109 Arabic words with signs, and the model read none of them exactly at
either scale. It also misread the letter under the sign, as سّ read as ش. Vision
reads 62%.

Five runs trained the model itself on signs, with marked words from Arabic Wikipedia
and signs drawn at random. Every run read fewer words of Arabic interface text.

| Words read exactly, 1x / 2x | With signs | Arabic interface text | Urdu |
| :- | -: | -: | -: |
| Shipped model | 0 / 0 of 109 | 872 / 887 of 983 | 618 / 631 of 743 |
| One round at 1e-3 | 67 / 69 | 849 / 872 | 621 / 618 |
| The same with two more rounds at 3e-4 | 72 / 73 | 858 / 880 | 620 / 622 |
| One round at 3e-4 | 39 / 45 | 850 / 872 | 607 / 618 |
| One round at 1e-3, plain lines trained on the old model's scores | 51 / 58 | 852 / 880 | 617 / 631 |

Averaged with the shipped weights, the new weights stopped reading the signs before
they read the plain words again. The first two rows also trained on 661 held-out words
with signs added. The words now split by their spelling without signs.

`models/rtlmarks` is a second, smaller model. It rereads a line of Arabic letters when
the least sure character is under 0.99. A word it reads with a sign, at 0.4 or more,
replaces the shipped model's read of that word. Every other word stays. It reads
65 / 67 of the 109 words. It adds a sign to a few plain words, which loses up to 2 words
a set. In the real captures Arabic Wikipedia went from 974 to 988 of 1,063 characters,
and the others read the same.

The held-out check ran once. Its pages have held-out Wikipedia words with their real
signs, in eight Mac fonts at 12 to 22 px. Words with signs went from none to 40.7% read
exactly, and their letters from 34 to 63%. Plain words on those pages fell from 86.4 to
86.0%. The held-out rendered set lost 1 / 2 words, all Urdu. The held-out websites read
the same.

An app has to add this model, as it does the phonetic one, because pages in Arabic
script take about 20% longer. The shipped model has a character under 0.99 on most
Arabic lines, so most are read twice.

Rejected, each to save time or plain words:

- A threshold of 0.97 read 61 / 61 of the 109 words and saved little time.
- Rereading only the unsure part of a line read 59 / 65 and saved no time on most pages.
- Keeping every word the shipped model was sure of lost 20 of 161 words with signs. The
  shipped model is often sure of the wrong letter under a sign.

**Every Arabic line is read for vowel signs (2026-12-26).** `models/rtlmarks` skipped a
line when the shipped model had every character at 0.99 or more. That model can be that sure
of مثلا where the page has مثلًا. Without the limit, 150 of 226 words with signs in the open
set read exactly, up from 137. On eight pages of everyday phrases in eight Mac fonts it was
412 of 928, up from 372. Plain words fell by 3 of 3,990, 4 of 1,818 and 2 of 608. The
held-out rendered set and the real captures read the same. Pages in Arabic script take 3%
more CPU time.

Rejected: also taking a word without signs where `models/rtlmarks` is surer. It fixed
letters in Arabic, but lost 6 to 12 words in 700 to 1,300 of Persian and Urdu, and 26 of
1,758 in the held-out rendered set.

**Arabic lines have a second crop for vowel signs (2026-12-26).** On crops cut from the true
line boxes `models/rtlmarks` read 576 of 956 signed words, and on the finder's crops 482. The
finder sizes a crop by the height of the letters, which the signs hide. The engine now also
reads the ink with a margin of a fifth of its height above and a tenth below, and keeps the
surer read. It does so when the first read is under 0.98 and has a sign, or the main read is
under 0.95.

| Words with signs, read exactly | Before | After |
| --- | --- | --- |
| New pages in six Mac fonts, words from the held-out split | 449 of 956 | 504 |
| Everyday phrases in eight Mac fonts | 412 of 928 | 439 |
| The open set | 150 of 226 | 158 |

Words without signs gained 15 of 8,356. The held-out rendered set, the real captures and
the other sets read the same. Ordinary Arabic pages take 3 to 6% more CPU time, and pages
where half the words have signs 15%. Other scripts do not run this.

Rejected:

- The second crop in place of the finder's. It lost 12 of 49 words in Al Nile.
- The second read on every line under 0.98. It read 21 more signed words, and ordinary
  Arabic pages took 19% more CPU time.
- A limit of 0.5 in place of 0.4 on a signed word. It lost 20 to 33 of about 500 on the new
  pages.

**Less is read twice on Arabic pages (2026-12-26).** From 0.1.3 to 0.1.4 three pages in Arabic
script came to take 14% more CPU, a few percent from each of several changes. Most of it was
two kinds of second read.

- A line with one unsure sign was read whole again for vowel signs. A line over 200 prepared
  pixels wide now reads again only the words with signs, with a crop's height of the line on
  each side, and keeps each part that is surer.
- A line that the router's family read as nothing was read again in the page's main family. On
  the real captures none of 480 such reads was kept. The router must now rank the family above
  its class for no text. It does for all 33 such words that read right on the Arabic sets, and
  not for a third of the scraps.

| | Before | After |
| --- | --- | --- |
| CPU over 0.1.3, three Arabic and Persian pages | 14% | 8% |
| Pixels read on the Arabic Wikipedia page | 58,332 | 51,370 |
| Words with signs, new pages | 524 of 956 | 522 |
| Arabic script development sets | 8,656 of 9,948 | 8,658 |
| Real captures | 23,462 | 23,470 |

One Punjabi word was lost and no other set changed. The 8% that stays is the first read for
signs of more lines, and the reads of lines that 0.1.3 did not find.

Rejected:

- A family that must lead the class for no text by 2. فتح in a menu, which leads by 1.8, was
  lost.
- No second read when the first found no sign. 518 of the 956 words with signs read right.
- A second read only for a sign under 0.95. The open Arabic set lost 5 words and won 1.
- Half a crop's height on each side read 520 of the 956, and parts of every line, however
  short, 509.

**The vowel sign model trained on the double fatha (2026-12-26).** شكرًا has the sign before
its last alef. The generator only ever put it on the alef, as in شكراً, which a third of Arabic
Wikipedia does. It now does both in that share. Half of the new lines also have the second
crop. Two more rounds, of 4,000 and 10,000 steps, gave:

| Read exactly | Before | After |
| --- | --- | --- |
| Words with signs, new pages | 504 of 956 | 539 |
| Words with signs, everyday phrases | 439 of 928 | 469 |
| Words with signs, open set | 158 of 226 | 175 |
| Words without signs, all of our sets | 9,148 of 10,831 | 9,155 |

The model put signs on some plain Urdu words, so a line that it reads Urdu letters in now
needs 0.8 for a sign. Plain Urdu then read 774 of 1,171 words, against 778 before. The
letters of the shipped model are no guide here, as it read شُكْرًا as شٹزا. The held-out rendered set
went from 1,346 to 1,348 of 1,758. The real captures lost 1 character of 24,700. The size of
the model and the time per read did not change.

In Arial, Times, Al Bayan and Baghdad, أهلًا and أهلاً are the same pixels, so no model can
read both right there.

**A read with too few letters for its line (2026-12-26).** The western model of #67 read q
in the Hindi परिमार्जित at 0.87 and gh in half a line at 0.68, and won over the Indic model's
longer read at 0.76 and 0.68. The mean sureness of a read says nothing about what it left
out. Now a western read with over 40 prepared pixels per letter gives way to another
family's read of twice the letters, at 0.6 or more. Latin has about 16 pixels per letter.
It changed 5 of 1,772 lines read by two families on the development pages and captures, all
for the better. One is the Arabic جزر, which read as J.

**Short Indic lines are read again (2026-12-26).** On a page of table cells, bold Hindi read
79% of words right and regular Hindi 97%. The finder loses some of the signs above bold
letters, and the crop cuts them off. A line up to 192 prepared pixels wide, read at under 0.9,
is now read again from the taller crops that Arabic uses, and the new read stays when it is
surer by 0.1. The Indic development sets won 61 words and lost 11, and no other set changed.
The cells won 22 of 1,152 and lost 4. A Hindi page takes 7% more CPU, 3 to 4 ms.

Rejected:

- Any gain in sureness. At 0.9 it won 122 words and lost 99.
- Lines of any width. It won one more word for up to 14% more CPU.
- The same for Southeast Asian scripts, which won 7 and lost 7, and for Armenian and
  Georgian, which won 6 and lost 3.

**Short Latin words are read again (2026-12-26).** A word alone in small type often read
unsurely, so as SO, us as uS and a as @. The taller crops that Arabic and Hindi use read
most of them right. A Latin word up to 64 prepared pixels wide, read at 0.45 to 0.9, is now
read from them too. The new read stays when it is surer by 0.1, at 0.85 or more, and has as
many characters. The Latin, code and Linux development sets won 17 words and lost 1, a V in
11 px type, and no other set changed. The real captures read the same characters. On 48 pages
of short words rendered after the limits were set, 34 more of 576 read right. An English page
takes 1 to 3% more CPU.

Rejected:

- Words up to 192 pixels wide at any sureness. They won 1 more and took 34% more CPU on pages
  with photos, whose scraps read as unsure Latin.
- No floor at 0.85. OK in 11 px type then read as Cyrillic.
- The same limits for Indic scripts. They lost 21 words there and won 10, since a wrong first
  read often has a sign too many.

**Not adopted: mending the bar of bold Hindi (2026-12-26).** The bar over a bold Hindi word is
two or three rows of one luma, which the finder takes for background, so the signs above come
apart from their word. Marking a flat run of 24 to 120 pixels between strokes as ink read 14 to
17 more of the 1,152 cells. It removed scraps on a Hindi news page, but the real captures lost
8 to 10 characters, and परिमार्जित read as q again. Without the limits on length and luma it
joined Chinese and Korean lines, which lost 61 words. Folding the signs into the row by the
row's full height, not its core, lost 303 Thai words.

**A sign alone needs more certainty (2026-12-26).** The new model put false signs on an Arabic
news site, as in وِإتاحة. The website check had not loaded `models/rtlmarks`, so it missed this.
Where both models read the same letters, the sign now needs 0.6 in place of 0.4.

| Read exactly | Before training | After | With this limit |
| --- | --- | --- | --- |
| Arabic website in the development set | 182 of 246 | 177 | 181 |
| Plain words in eight web fonts | 3,020 of 3,196 | 3,019 | 3,024 |
| Plain words, all of our other sets | 9,148 of 10,831 | 9,155 | 9,160 |
| Words with signs, three sets | 1,101 of 2,110 | 1,183 | 1,152 |

Rejected: 0.6 for every sign. It lost 79 of 539 signed words on the new pages, where this
loses 16.

**A lone 〇 from the CJK recognizer is dropped (2026-11-22).** It reads round
icons as 〇. Dropping every lone symbol went further but lost the ☆ that
mail apps draw as text.

**Not adopted: a Western model fine-tuned on dimmed text (2026-11-22).** It
read every set the same and doubled the stray words. The dimmed banner it
aimed at read right once routing stopped sending it to other recognizers.

## Settling look-alikes from their neighbours

Characters that draw the same cannot be told apart from their pixels, so the
characters beside them decide. Each rule was also run over 1.7 million correct
interface strings in 51 languages, and narrowed or dropped where it changed
good text.

**Letters in a number are digits (2026-12-23).** Times and dates read as
0з:з0, O9:30, 1O월 and 201l년. The letters o, O, з, l and I inside a number are
now the digits they draw like. The o of GPT-4o and the l of 2l stay, since a
number may end in those. The rule fixed 7 words on the development sites and
broke none.

**An l inside a name is an I (2026-12-26).** Interface fonts draw I and l almost the same, and
nodeIndex read as nodelndex. An l now becomes I before letters such as ndex, nte and nfo,
which no common word has after an l. Before letters that a few words have, as the nd of
German wechselnde, the name needs another capital too. The endings come from the names in Go,
Python and Apple's headers.

| | Before | After |
| --- | --- | --- |
| New pages of names from Go modules, in Mac fonts at 1x and 2x | 2,698 of 3,240 | 2,897 |
| Development sets of code and interface text, words wrong | 829 of 38,715 | 801 |

The endings were narrowed until the rule changed none of 456,634 common words in 27 Latin
languages and none of 343,133 words in the Mac's own interface text. It breaks 144 of the
293,036 names. The held-out websites did not change.

Rejected:

- A table of 344 weights learned from the same names. At a limit that broke 4 names it fixed
  104 where the first list fixed 81, and at one that broke none it fixed 52.
- Weighing that table against how sure the recognizer was. It fixed fewer names for the same
  number broken.
- An l at the end of capitals, as in APl. HCl ends so too.

**A headword with a false İ is read again (2026-12-26).** The model that learned İ reads an i
in a crop too low as İ, as in KİOSK for kiosk. The word then looks like plain capitals, so
`readSizes` did not read it from a taller crop. Now an İ counts as a small letter there, and
the new read is kept only if it is not in capitals.

The dictionary headword pages won 15 words and lost none, and no other set changed. Of 1,476
reads of Turkish words with İ, 1,126 are right, down from 1,130. Without the check for
capitals it was 1,114. İ still appears in words that no crop reads well, such as concise.

**A full stop after an r (2026-12-26).** On the Linux pages at 1x, 15 of 35 full stops and
commas after an r were lost, as in error., and 1 of 340 after other letters. The mark sits
under the arm of the r with no blank column before it. `settleStop` looks at the foot of a
last r. It adds the mark when there is ink apart from the stem with a blank row above it.
The mark is a comma when its ink goes on below the foot. The ink there under the stem is
taken off first, so an underline does not count.

The Linux pages won 15 words and lost none, and the other development sets and the real
captures did not change. On new pages in ten fonts the stops read went from 2,627 to 2,637
of 2,640, and the commas from 2,634 to 2,637. None of the 3,000 words there that end in a
plain r gained one.

A first version compared the ink above the mark over several rows. In small type that was
one row, so the r passed for a mark after the u of four, and 12 words gained a stop. A
second looked for the foot from the bottom of the crop. In a big heading it found the line
below, and for became for. there.

**so and s0 differ in height (2026-12-26).** 17 of the 19 words on the development sets with
a false 0 were so read as s0. Its confidence was 0.42 to 0.78, and that of a real s0 goes as
low as 0.36, so confidence cannot tell them apart. The height can. An o is as tall as the
small letter before it, and a 0 is at least two rows taller in the 32 row crop.

`settleZero` checks two letter words read with a confidence under 0.98. The development sets
won 17 words and lost none. The real captures did not change. On new pages in seven fonts,
519 of 525 words such as so read right, up from 509, and 469 of 525 such as s0, up from 422.

The top of a letter is the first row with half the ink of its own darkest row. A fixed half
of full ink missed the thin strokes of small type, and turned a no into n0. Georgia draws
its 0 as tall as an o, so there s0 reads as so. After a capital or a t the rule does not
run, since those are tall too.

**A full stop or an ellipsis, not both (2026-12-26).** The dots at the end of a line could
read as both, as in "uniquely .…". No page of the development sets has the two side by side,
and yomi read them so on 4 lines there. Now one stays. After a space that is the ellipsis,
since a full stop follows a letter, else it is the surer of the two. The development sets won
3 words and lost none, and the real captures did not change. On 60 pages of lines that end in
one of the marks, 7 of 540 lines had both, and all 7 now read right. Keeping the surer mark
after a space too got 3 of the 7 wrong.

**A web address has two slashes (2026-12-26).** https://go.dev often read as https:/go.dev, as
the training text has no links. The missing slash now goes in after http: and https:. On
new pages in eight Mac fonts, 467 of 594 links read exactly, up from 241. The development
sets gained 10 words and lost none. An address such as file:/etc/hosts keeps its one slash.

**Kana and Han that draw alike (2026-12-23).** In the Mac's Japanese font 入力
often read as 入カ, and the particle へ as ヘ. The rules turn ヘ with no katakana
after it into へ, カ and エ after a Han character into 力 and 工, and ー beside a
Han character into 一. After a number 力 becomes カ, as in 数カ月. 口 and ロ are
left alone. A rule for them would break 口コミ or 米ロ, which are both common.

**An opening curly quote gets a closing one (2026-12-23).** Chinese lines read
“继续" for “继续”. The quote after an opening “ is now ”, on lines with Chinese,
Japanese or Korean in them. Applied to every line, the rule changed some 70
correct strings in other languages. Limited to these lines it changes five, and
most of those have mismatched quotes in the source. About two thirds of the 126
words these three rules fixed were quotes. Chinese, Japanese and Korean
characters went from 98.0% to 98.2% on interface text, and from 99.1% to 99.2%
on the open set. CPU time did not change.

**Gaps between wide characters go by the line's own pitch (2026-12-23).** A
word broke at a gap over 0.75 of the line's height. Han, kana and Hangul are
nearly that wide, so 显示简介 could come back in pieces, each one a word of its
own. Two labels set close together could come back as one. Between two such
characters, yomi now compares the gap with the line's median step from one to
the next. The idea comes from how Tesseract finds spaces. A word breaks at 1.3
times that step. Korean keeps the old limit where that is the wider one, since
short Korean labels split below it.

The held-out sites hold 3,592 such phrases. Those read whole and exact went
from 2,346 to 2,458, split ones from 230 to 163, and joined ones from 129 to
103. On the open set exact ones went from 3,951 to 4,132 of 5,332. The
character scores ignore spaces, so they never showed the problem. The limits
were chosen on the interface, open and development sets, where close values
scored about the same. The held-out sites were only a check. A limit two steps
past the pitch split fewer words, but joined more labels than the old rule.

**Wide letters do not break a word (2026-12-24).** In Poppins and Montserrat, "Commuters
welcome more trams" read as Co m muters w elco me more tra ms. A word broke where two
characters were read over 0.75 of the line's height apart, and the letter m alone can be
that wide. Between two letters a word now also needs a blank at least 4 columns wide in
the 32-row ink map to break. Pairs of Chinese, Japanese and Korean characters keep their
own rule. A letter read below 0.5 keeps the old one, since it may be part of a picture.

The character scores ignore spaces, so a new score counts the words read whole. The
rendered sets and the development websites won 789 words and lost 2, and most of those
won were in Indic scripts. The held-out websites won 8 / 2 and lost none. In headlines
drawn in Poppins, Montserrat and three more fonts, 1,071 of 1,120 words read whole, up
from 991. Strays and CPU time did not change.

Rejected: the same rule for every pair of characters, however unsure. It joined an icon
to the word beside it, as in 広告⇧, and added 119 strays. With a blank of 6 or 8 columns
in place of 4, that version also joined Chinese and Japanese phrases.

**Not adopted: telling ブ from プ by the kana around them (2026-12-23).** ブ reads
as プ, and バ as パ, far more often than the reverse. On training lines the two
directions err about equally, so shifting the output bias would trade one error
for the other. A table of neighbouring kana, built from word frequencies, chose
the wrong one in 1.5% of correct interface text. To be safe it would also need
the network's score for both kana, and the table has 12,000 entries.

## Finding lines

**Ink against flat runs, not a global threshold (2026-11-21).** Screen
backgrounds are flat runs of colour, so runs of even luma mark background and
anything that stands out from the runs on both sides is ink. That works on
any theme without a threshold per page.

**A row can have two backgrounds (2026-12-30).** A browser window on a black desktop was
5 pixels narrower, right of its text, than the desktop beside it, so each row took black
for its background. The short white gap after the foot of an L then was no background,
the foot became one, and Learn more read as _earn more. A level whose longest run is at
least three quarters of the row's longest is now a background too. No evaluation set
changed. At half, four sets moved by a tenth of a point or one false word, three of them
down. Taking any short run between two long runs of its level as background made
held-out Southeast Asian and Caucasian lines worse by 0.1 to 0.3 points, and lost a
comma in a banner.

**Wide strokes are ink (2026-11-22).** A stroke wider than six pixels, in
bold figures or Han characters, counted as background and broke glyphs, so
不 read as 个. A short run that differs from agreeing background on both
sides now counts as ink. Every set gained, by 0.1 to 1.6 points.

**Large type (2026-11-22, 2026-11-25).** Bold stems no longer count as
borders, a heading split at a wide gap merges back, and pieces inside a
larger glyph do not set the x-height. Held-out websites rose from 84.8 to
86.7% at 1x.

**Underlines (2026-11-22).** Browsers draw an underline under the spaces
between linked words, which joined them. The eraser now takes faint but even
runs below the baseline. An article page rose 2.4 to 3.1 points.

**Underlined links in every script (2026-12-26).** The eraser looked only in the bottom
quarter of a crop, for lines at least as long as the crop is tall. Chinese, Japanese and
Korean crops are taller, so their underlines sit above that quarter, and a link of a few
words is shorter. A second pass now takes any thin line in the lower half that is at least
0.8 of the crop's height long, with text above it and nearly nothing below. Letters can
stand on a flat stroke too, as in 工 or a joined Arabic word. A line that letters touch must
be of one strength.

The test is 54 pages of links in nine languages, rendered in WebKit with and without
underlines, at 2x and box-filtered to 1x. Characters read right at 2x:

| | No underline | Before | Now |
| --- | --- | --- | --- |
| Simplified Chinese | 98.2% | 83.1% | 97.7% |
| Traditional Chinese | 99.0% | 80.1% | 98.6% |
| Japanese | 99.0% | 85.8% | 99.0% |
| Korean | 99.1% | 86.4% | 98.9% |
| Thai | 99.5% | 96.7% | 99.4% |
| Hindi | 99.0% | 91.6% | 95.8% |
| English | 99.6% | 98.8% | 99.1% |

Russian gained 0.3 points and Arabic stayed level. No language lost at 1x, where Chinese,
Japanese and Korean gained 7 to 10. The held-out websites won 13 words and lost 1. The
rendered sets and the development websites won 11 and lost 3. The real captures and CPU
time did not change. The pass changed none of 6,000 crops from the rendered sets, so the
models still see what they were trained on.

Rejected: a least length of 0.5, which erased the strokes of 工 and 크 and lost 498 words.
Allowing a faint edge below the line erased Arabic strokes in a real capture, and running
the new pass before the old one cost English 3 points of words at 1x.

**Struck-through text (2026-12-26).** A line through a word joined its letters, and "hour
while the" read as "hetr włłe the". The pass that erases underlines now finds these lines
too. A strikethrough has text above and below it, and at least a quarter of its length has
no ink beside it. Each pixel of the line takes the stronger ink of the two pixels just above
and below the line. Strokes that cross the line stay whole, and the rest of it goes.

The test is the same 54 pages with the links struck through. Characters read right at 2x:

| | No line | Before | Now |
| --- | --- | --- | --- |
| English | 99.6% | 76.1% | 95.7% |
| Russian | 100.0% | 74.4% | 96.2% |
| Korean | 99.1% | 71.9% | 94.0% |
| Hindi | 99.0% | 72.5% | 91.5% |
| Arabic | 96.8% | 83.4% | 92.7% |
| Thai | 99.5% | 82.8% | 92.9% |
| Simplified Chinese | 98.2% | 85.8% | 93.5% |
| Traditional Chinese | 99.0% | 83.4% | 91.7% |
| Japanese | 99.0% | 82.4% | 97.5% |

The rendered sets and the development websites did not change by a word. The held-out
websites lost one Korean label of three words at 1x. The real captures gained one character
and lost one. CPU time did not change. The pass changed none of 7,655 crops from the
rendered sets.

Rejected: a search from 0.3 of the crop's height, which took the headline of Devanagari
letters for a strikethrough and lost 33 words. Clearing the whole line read up to 10 points
fewer characters, and keeping only the strokes with ink on both sides up to 3.
The finder still boxes some struck-through lines too short, since the line cuts small
letters in two. Joining the halves across a line two rows deep read up to 6 points more of
these characters, but the held-out websites won 7 words and lost 19, and it cost CPU time.

**Faint text (2026-11-25, 2026-11-26).** A second pass at a lower edge finds
grey text, kept only on plain ground. A lower edge everywhere cost held-out
websites 1.5 points. The plain-ground test first required the whole ring to
spread over 8 levels, which text beside a line failed. It now leaves out
every line's ink and needs four fifths of the rest within 8 levels.
apple.com rose from 74.5 to 84.2%.

**Text as bright as its background (2026-12-24).** The blue links over the grey globe
on Wikipedia's front pages have the globe's luma, so the finder did not find them. A
third pass, alongside the first two, finds lines in the frame's tint, which is how much
bluer than red each pixel is. The pass keeps a line that is at least 1.5 times as wide
as tall and has plain tint around it. It drops a line when luma lines of about its
height cover half of it. yomi reads the line from its tint, and leaves out each word
that the luma read covers half of.

The real captures gained 48 characters, and 1,071 of 1,079 clickable labels are hit, up
from 1,067, with no more strays. The held-out websites won 2 words at each scale and
lost none, and their strays rose by 57 / 56 on about 12,400. The rendered sets won 1
word and lost 1. On one core it costs 4 to 6% more CPU. Green text on a grey of its own
luma is still not seen, since its blue and red are near equal.

Rejected: leaving out a tinted line that any luma line touches. The luma passes find
pieces of a picture as lines, and those touch the text over it, so no label was gained.
Also rejected: keeping a word that the luma read has too. It made doubled words such as
cchhiillddhhoooodd.

**Headlines measured by their rows of ink (2026-12-24).** In a BBC headline, "explosives
factory blast as locals told" read as epiostss and s oca s told. Bold letters touch, so
"explosives" was one blob 28 px tall, and the finder took that height as the x-height.
In "as locals told" it took the height of a 6 px piece of the letter a. Both read right
from a crop of the right height. The finder now measures some lines at least 16 px tall
by how much ink each row has. These are the lines whose blobs give no x-height, and the
lines where most of the ink is over twice as tall as the x-height.

The real captures gained 14 characters, with 2 more strays. The held-out websites won 13
words and lost 3 at each scale, with 5 / 9 more strays on about 12,400. The rendered
sets and the development websites won 17 words and lost 2. CPU time rose by 1% at most.
Of 2,376 headline rows drawn in 11 bold and display fonts from 24 to 34 px, 1,638 read
exactly, up from 1,594.

Rejected: more padding around every line, by 8 to 25% of its height, which gained 3
characters on the real captures at best and lost up to 63. Also rejected: taking the
measure when the x-height comes out near the line's height. There no row stands out, and
the development websites lost 6 words and read 40 / 57 more strays. Counting inked pixels
in place of their strength lost 9 characters on Arabic Wikipedia.

**Headlines whose letters break into stems (2026-12-24).** In 30 px Poppins ExtraBold,
"welcome more" read as welcome nmore. The finder's edge map cut each m into stems 13 px
tall, and the finder took that as the x-height of letters 18 px tall, so the crop was
0.7 times the right height. The rows of ink gave the right x-height for these lines, but
the finder used it only when most of a line was over twice as tall as its x-height. The
line now gets a second crop when the rows give an x-height at least 1.15 times that of
the blobs. The tallest glyph must also be at least 1.25 times as tall as that x-height.
yomi reads a Western line from both crops and keeps the surer read.

Of 280 headline rows drawn in five font families from 12 to 40 px, 255 read exactly, up
from 242. The rendered sets and the development websites won no word and lost none. The
held-out websites won one word at each scale and lost none. The real captures gained 1
character. Strays did not change on the real captures, and rose by 4 / 1 on about 9,400
on the development websites. CPU time rose by 1% on interface pages and 2% on websites.

Rejected: the same crop for lines of every script, where the rendered sets and the
development websites won 28 whole words and lost 28. That version without the test of
the tallest glyph lost 72 characters on the real captures, most on a Vietnamese and a
Korean page.

**A western model trained on headlines (2026-12-24).** The training lines had few
headlines, none in display fonts and none with the joined fi and fl that browsers draw.
A new family draws 16 to 44 px lines in the finder's crop, with 30 more open fonts. The
model trained 10,000 steps on 300,000 of them and the western family's own lines. The
shipped weights are 60% of that model and 40% of the one before.

| | Before | After |
|---|---|---|
| Headline rows read exactly, ten fonts not in training | 881 of 1,568 | 1,065 |
| Characters right in the real captures | 23,351 of 24,700 | 23,362 |
| Strays in the real captures | 2,119 | 2,069 |
| Labels read in the real captures | 1,071 of 1,079 | 1,070 |

The rendered sets and the development websites won 291 whole words and lost 177, with
99 more strays. The held-out websites won 56 words and lost 31 at 1x, and won 51 and
lost 21 at 2x, with 140 and 125 more strays. That check ran before the cutoff below and
the split of lines of two type sizes, and was not repeated. The network and its file are
the same size.

The new model is surer that an empty checkbox is an O and a disk icon is 品. A lone
character drawn as a box or a ring now needs a confidence of 0.75, up from 0.5. With the
old model that cost two words in the rendered sets and dropped 8 strays. Without it, the
40, 60 and 80% blends each failed a test.

Rejected: 80,000 lines of controls alone, labelled as no text, added in two more rounds
of training. The model learned the drawn ones and still read the real checkbox as O.
Those rounds also misread dates and pronunciations that the tests cover.

**A western model that skips icons (2026-12-24).** In a sidebar, an icon beside a label
often read as a letter, as E, [ or $. The western model made 91% of these reads. The new
`western-icons` family draws 45% of its lines beside one of 1,309 icons from Lucide and
Bootstrap, with a label that leaves the icon out. Icons that are a character or look like
one, as ✓ or ★, are not drawn.

The model trained 16,000 steps in three rounds. The lines of the first had no real
characters at an icon's distance, so the model learned that a wide gap means no space and
read 3 Issues as 3Issues. The next two rounds drew such characters in 45% of their lines
too. The shipped weights are 75% of the third round's model and 25% of the model before.
The network and its file are the same size.

The test is 24 pages of GitHub's Octicons, which training never drew, beside interface
labels. A second test has real single characters where the icons would stand. Scores are
at 2x.

| | Before | After |
|---|---|---|
| Icons before a label read as characters | 661 of 1,677 | 188 |
| Icons after a label read as characters | 170 of 368 | 67 |
| Icons alone read as characters | 364 of 1,224 | 221 |
| Words of the labels read exactly | 3,314 of 3,346 | 3,303 |
| Real single characters read exactly | 1,970 of 2,184 | 2,016 |
| Characters right in the real captures | 23,383 of 24,700 | 23,402 |
| Strays in the real captures | 2,160 | 2,142 |
| Headline rows read exactly, ten fonts not in training | 1,065 of 1,568 | 1,112 |

The rendered sets and the development websites won 286 words and lost 202, with 7 fewer
strays. The held-out websites won 29 and lost 23 at 1x, and won 35 and lost 22 at 2x, with
261 and 40 fewer strays. That check ran before the phonetic change below and was not
repeated. An icon of two people still reads as `A\`.

Three rules changed with the model.

- It is surer of its reads, so fewer pronunciations fell under the mean of 0.97 that sent
  a line to the phonetic model. A line now goes there when any character is under 0.9.
  That catches 741 of 808 lines with a phonetic letter, up from 653, and rereads 16% of
  the line width on the development websites, down from 27%. A mean of 0.99 caught 775 and
  reread 45%, which cost 6 to 10% more CPU time.
- It reads a Hangul or Han character as nothing, as it does an icon, and can then be surer
  than the CJK model. A CJK read with two or more such characters now gets a lead of 0.1.
- It reads an empty checkbox as O at 0.77. A lone character drawn as a box or a ring now
  needs 0.85, up from 0.75. That cost five lone O and 0 in the sets it was tested on.

CPU time with the phonetic model did not rise on the layout scenes or the development
websites.

**Lines of two type sizes (2026-12-24).** In a dictionary app, the headword Alzheimer's
disease read as AlZheimeT"S diS@aSe. Smaller text on its row, the stars and the
pronunciation, outnumbered its letters and set the crop, which cut the headword's tops
off. The finder now looks for a gap where the type size changes and the baseline does
not, and crops each side to its own size. yomi reads the larger side from its own crop.
It keeps the split if that read is surer by 0.03.

Of 105 headwords drawn beside smaller text, in three font families from 18 to 32 px, 84
read exactly, up from 0. The rendered sets, the development websites and the held-out
websites won no word and lost none. The real captures did not change. Strays fell by 6
on about 9,400 on the development websites. The finder took no measurable extra time.

Rejected: splitting every line that looks like two sizes, without the second read. The
rendered sets and the development websites won 48 whole words and lost 78, mostly in
scripts whose letters vary in height. Also rejected: comparing the reads of the whole
line, which read 81 headwords. The smaller side reads the same both ways and hid the
headword's gain.

**Headwords beside a pronunciation (2026-12-24).** The split above skipped lines that the
phonetic model reads, since it had misread two pronunciations there. That was measured
without the phonetic model in the engine, and Neru runs yomi with it. The phonetic model
took the reported row at all five sizes tried, so Alzheimer's disease still misread. Lines
that the phonetic model reads now split too.

With the phonetic model on, 85 of the 105 headwords read exactly, up from 83. The rendered
sets, the development websites and the real captures did not change. The test now runs
with and without that model.

**A headword close to smaller text (2026-12-25).** On a Retina screen Alzheimer's disease
still misread in the dictionary app. Its stars stand about 5.5 px after it, and the split
needs a gap of 5.4. The finder counted only the 5 blank columns, since the blurred edges of
the letters take up part of the gap. It now counts one more. The reported screenshot reads
right at scales 1, 1.5 and 2.

The test is new dictionary rows in four fonts, from 18 to 28 px, with gaps of 4 to 10 px.
Of their 540 headword words, 329 / 315 read exactly at 1x / 2x, up from 307 / 297. With
nothing beside them, 537 do. No word changed on the development sets or in the 28 real
captures. One word changed on the held-out websites, and it misread before too.

Rejected: a least gap of 0.2 with a least ratio of the capitals of 1.15. That read 352 /
340 of the headword words and changed no development set. On the held-out websites it cut
Edicola in two at both scales, so those pages were scored a second time for the change
above. Also rejected: looser limits for the baselines, the x-heights and the fewest
letters. They read 406 / 401 but lost 57 words on the development sets, 34 of them on
dictionary pages. A larger margin for the second read lost fewer words, and most of the
gain with them.

**Headwords in mixed case (2026-12-25).** Most of the headwords that still misread had small
letters read as capitals, as in eSSenCe and WiZard. The crop was too low for them. The
finder had not cut those lines, or had cut them after the stars. When a line has such a
word, yomi now reads the larger side at every gap where the size may change. It keeps the
surest read that has no such word, even if that read is up to 0.1 less sure.

On the rows of the entry above, 452 / 450 of 540 headword words read exactly at 1x / 2x, up
from 329 / 315. A second set of rows was made after the rule was final. It has other words,
three other fonts and a dark page. There 370 / 375 of 448 read exactly, up from 295 / 300.

The development sets won 4 words and lost none. The held-out websites won 6 and lost 1. One
line changed in the 28 real captures. It is Russian, its III misread before too, and it now
has one letter fewer. CPU time rose 2% on websites and 5% on dictionary pages.

Rejected: a second, looser set of limits for the finder's own cut. yomi kept that cut only
if the larger side read at 0.97 and the smaller side no worse than before. That read 350 /
338 of the headword words and lost 2 words on the development sets.

**Names in mixed case (2026-12-25).** The rule above also reread real names. It read
Trade.Desk as Trade. Desk, and DocuSign as Docu$ign. The development sets have few such names
and did not show it. Three new sets of rows have them, with 5,660 words in 24 fonts. Over both
scales, the rule lost 20 words that read correctly before it, and won 5.

yomi now rereads such a word only if its sureness is under 0.99. In the test rows, half of
the names in mixed case were at least that sure. Only 2% of the misreads were. The rule now
loses 11 words and still wins 5. The third set was made after the threshold was chosen, and
its losses went from 7 to 5.

No word changed on the development sets, the held-out websites or the 28 real captures. The
headword rows of the two entries above read the same. Rows in four more fonts read 253 / 251
of 368 headword words at 1x / 2x, down from 256 / 253.

Rejected: a check that drops a reread if it only adds a space beside a mark, as in Trade.
Desk. With the threshold in place it saved 2 more words and took 30 lines of code.

**Not adopted: a full margin where a line is cut (2026-12-25).** yomi cuts a line of two type
sizes in the middle of the gap. Each side's crop ends there, so the letter beside the cut has
little margin. Two versions gave each side its full margin and read the other side's letters
there as background. The second version also offered more cuts. It allowed gaps down to 0.2
of the capitals' height, and a larger side whose x-height measured smaller.

The third set of rows was made to check both versions. It has new words and four other fonts.
These are the headword words that read exactly, at 1x / 2x:

| Version | First rows, of 540 | Second rows, of 448 | Third rows, of 368 |
| --- | --- | --- | --- |
| Shipped | 452 / 450 | 370 / 375 | 256 / 253 |
| Full margin | 459 / 454 | 376 / 381 | 263 / 260 |
| Full margin, more cuts | 475 / 471 | 381 / 387 | 276 / 270 |

No word changed on the development sets. On the held-out websites both versions lost words
and won none. The full margin lost DIM.RIA and a dash at 2x. More cuts also lost
Granular.Build at 1x and 2x, and one other word. Each version was scored once on those
websites, so they cannot judge a third. Another try needs development pages with names like
these, which have a capital after a small letter or a dot.

Other ways to choose among the cuts were tried, such as the surest whole line or the most
letters read surely. The best gained 6 words on the first rows, and the worst lost 43 / 57.
Another rule read every line under 0.97 sureness again, not only those with a mixed-case
word. It won 19 words on the development sets and lost 44.

**Headwords of two words (2026-12-25).** yomi cuts a line of two type sizes at each gap where
the size may change, and kept the surest read. In "voice over B1 informal", the surest read was
"voice" alone. That cut left "over" with the smaller text, and it read as OVef. yomi now adds
up the sureness over 0.8 of every letter in a read, and keeps the read with the largest sum. It
reads the same cuts as before, so a read takes no longer.

The three sets of headword rows have 2,712 headword words over both scales. The new rule reads
24 more of them and loses 5. It also wins 9 smaller words and loses 10. After the rule was
final, it was tested on new rows with other words and mostly other fonts. It won 4 of 1,008
headword words and lost none. No word was won or lost on four sets of names in mixed case,
the development sets or the held-out websites.

Not adopted:

- The full margin with more cuts, with this rule and a check for an added space. The two
  entries above describe both. It won 169 headword words and lost 22. It also lost 14 words on
  three sets of names, and 7 on the fourth.
- Keeping the line's own read of the smaller side when it is surer. It lost more small words
  than it won.
- Dropping a reread that changes a word read at 0.99 or over. It lost headword words, and the
  names read the same.

**A western model that reads ß and İ (2026-12-26).** The model had an output for both and
never read either. wordfreq writes ß as ss and İ as i, so neither was in 250,000 training
lines. Its words also have ' for ’, and no line had a link. A new family, `western-spelled`,
draws all of these, with German words from Wikipedia.

The model trained 19,000 steps in four rounds. The shipped weights are 20, 25 and 50% of
rounds three, two and four, and 5% of the model before. The network and its file are the
same size.

| Read exactly at 2x, words not in training | Before | After |
|---|---|---|
| German words with ß | 0 of 378 | 369 |
| Turkish words with İ | 0 of 738 | 567 |
| Words with ’ inside | 88 of 646 | 541 |
| Words with ' or in quotes | 201 of 245 | 211 |
| Links | 244 of 297 | 274 |

| | Before | After |
|---|---|---|
| Characters right in the real captures | 23,477 of 24,700 | 23,452 |
| Strays in the real captures | 2,134 | 2,071 |
| Icons read as characters | 51 | 41 |

Of the 25 characters lost, 9 are in a line that the edge of the window cuts and 11 are in
Hindi, most of them over a picture. The development sets won 405 words and lost 227. Code won 9
and lost 12. On the Western sets and in the captures no word without a ß or İ was read with
one. On the Western sets 27 words without a ’ were read with one, up from 8.

The dictionary headword pages won 481 words and lost 523. The large headwords won 118 and
lost 118. Words joined to a neighbour, as in ·noun, won 81 and lost 135. Lone signs such as
/ won 79 and lost 106. Misread words won 321 and lost 282. These pages also read İ in 89
words that have none, as in COnCİSe for concise. The old model misread 77 of them too.

The new model is surer that a short Arabic word is nothing, as it reads an icon, and a short
line that the router's first family read as nothing was not read again. Now the runner-up's
read stays if it has two letters and is at least 0.85 sure. CJK is left out, since cjkLabel
reads those lines. On the Arabic, Persian, Hebrew and Urdu sets the model alone won 5 words
and lost 18. With the rule they won 18 and lost 8, and strays in the captures did not
change. A floor of 0.95 won 4 fewer.

Time per read rose 5% on an Arabic news page, which now reads those lines twice. It stayed
within 3% on an English and a Chinese page. Memory did not rise.

The held-out websites and rendered sets were scored twice, with the model alone and with
this rule. The model alone won 116 words and lost 120, and the final version won 117 and
lost 120. The websites won 93 and lost 83. The rendered sets of other scripts won 24 and
lost 37, so the rule's gain did not show there. It was chosen on the development sets.

In a crop too low, the model reads e and a as @, as in @XCUS@ for excuse. That now counts as
mixed case, so the line is read again.

Rejected:

- The first round alone. In small type it read is as iS and İs.
- The second round alone. It had no page sets, and read the edge of a button as [ or |.
- More of the old model. At 40% no ß or İ was left, even with the new output rows for the
  two letters. At 10% a repository test failed.

Known gaps:

- In the Mac's system font ’ still reads as ' in some words. ẞ is not in the alphabet.
- A short Arabic word can read as one Latin letter with a sureness of 0.99, as جزر does as J.
- In code at 11 px, a lone a read as @ twice.

**Not adopted: a western model trained on lines of two type sizes (2026-12-25).** The finder
sizes the crop of such a line by its smaller text. In that crop the o of a headword stands as
tall as an O does in other lines. The western model's first read was right on 207 of 2,655
headword rows, and the cuts described above fix most of the others. The training families
draw each line in one type size.

A new family drew 500,000 lines of large text beside smaller text, in the finder's crop and in
open fonts. The shipped model read 67% of their first words in small letters right, and 99% on
headlines. It was fine-tuned on them for 6,000 steps. On its old lines a second loss held it to
the scores of the shipped model. The rule was written before the run. No set could lose more
words than it won, counted by set and language. The development sets could gain no strays.

Each column is the share of the new weights in an average with the shipped ones. The four sets
of headword rows have 1,860 headword words at each scale. A new set has 528 words with
capitals beside smaller text, as in Zoo access and COVID.

| | Shipped | 25% | 50% | 75% | 100% |
| --- | --- | --- | --- | --- | --- |
| Headword words read, 1x / 2x | 1,376 / 1,367 | 1,406 / 1,396 | 1,427 / 1,421 | 1,460 / 1,445 | 1,488 / 1,473 |
| Words in capitals read, 1x / 2x | 439 / 425 | 442 / 437 | 453 / 453 | 465 / 460 | 466 / 463 |
| Four sets of names, won / lost | | 69 / 15 | 99 / 35 | 146 / 71 | 183 / 108 |
| The fourth set of names, won / lost | | 11 / 3 | 16 / 7 | 25 / 29 | 34 / 42 |
| Development sets, won / lost | | 30 / 32 | 43 / 61 | not run | not run |
| Strays on the development sets | 3,695 | 3,709 | 3,706 | not run | not run |

At 75 and 100% the fourth set of names lost more words than it won. At 25 and 50% the
development sets lost more than they won and gained strays. The real captures gained 4
characters at both. The held-out websites were not scored.

Nine of the 32 words lost at 25% are on the pronunciation pages. The phonetic model rereads a
line when its least sure character is under 0.9. The new weights read eight more of those lines
at 0.9 or over, and the phonetic model no longer rereads them. /hɒt/ came back as /hot/. That
accounts for six of the nine. A new phonetic model would not bring them back, since the western
model decides which lines it reads. Another try has to keep the western model's doubt on those
lines, or measure that limit again.

A second run trained on the same new lines for 12,000 steps, under the same rule. A stronger
loss held the old lines to the shipped model's scores, and held 100,000 pronunciation lines too.
The run did not learn from the labels of those lines. At 25%, 0.76% of the old lines read as
other text. In the first run 1.89% did.

| | Shipped | 25% | 50% | 75% | 100% |
| --- | --- | --- | --- | --- | --- |
| Headword words read, 1x / 2x | 1,376 / 1,367 | 1,389 / 1,383 | 1,403 / 1,391 | 1,413 / 1,404 | 1,427 / 1,419 |
| Words in capitals read, 1x / 2x | 439 / 425 | 442 / 432 | 443 / 433 | 446 / 437 | 449 / 448 |
| Four sets of names, won / lost | | 35 / 5 | 54 / 8 | 73 / 15 | 79 / 22 |
| Development sets, won / lost | | 8 / 9 | 12 / 13 | 23 / 19 | 28 / 32 |
| Development sets by language that lost more than they won | | 6 | 8 | 10 | 17 |
| Strays on the development sets | 3,695 | 3,704 | 3,707 | 3,718 | 3,714 |

At 100% this run read 2 fewer headword words than the first did at 50%. It lost 32 words on the
development sets, where the first lost 61. No set of names lost more than it won. At 75% the
English pronunciations won 3 words and lost 2, and those in other languages did not change. The
real captures gained nothing at 25% and 2 or 3 characters at the other shares.

All four fail the rule. Most of the sets that lost more words than they won lost one word.
Strays rose at every share. The two runs gave six averages that were scored on the development
sets, and three words were lost in all six. One is the word "still", read as stil1 at 11 px. The
lost words and the headwords both grew with the share of new weights, so the shipped model
stays. The held-out websites and two new sets, one of headwords and one of names, were not
scored.

**Rows that the frame's edge cuts (2026-12-24).** A scrolled window often cuts its first
or last row. The crop stopped at the edge, so the letters filled it and came out too large
for the model. On Wikipedia, a last row cut at its baseline read as nothing. Crops now run
past the edge at their full height, and `internal/prep` counts the rows out there as
background.

A row with most of its height cut off then reads as noise. When a row at the edge reads
under a mean confidence of 0.7, yomi now keeps only its words at 0.97 or more.

The test for this is 91 development pages cut at a random height through a row of text. Of
the 1,796 words in the cut rows, 503 read exactly, up from 242, and 340 read wrong, down
from 388. The real captures gained 21 characters and 1 label. Their strays rose by 91.
The Wikipedia row has 92, since the accessibility tree has only the row's link. The link
reads right there, and several words after it do not, as "optical" read as nntiral. The
rendered sets and the development websites won 3 whole words and lost 5, with 178
more strays. The held-out websites won 1 and lost none at each scale. Their strays rose by
112 and 99. At 2x, two thirds of the new characters there are in rows at the edge. Most of
the 16 such rows looked at hold text that the page data leaves out. CPU time did not
change.

Rejected: no floor on confidence, which read 534 of the words exactly and 749 wrong. Also
rejected: dropping a whole row under 0.7, which lost a word read at 0.99 beside Burmese.

**Fragments beside a line do not vote on its baseline (2026-11-26).** Where
large type crosses the edge of a picture, the picture leaves 5 px fragments
that outvoted the glyphs. Hindi, Armenian and Chinese Wikipedia gained 0.4
to 0.8 points. Rejected: refusing tall blobs that would grow a line, which
broke large headings whose core is lowercase.

**Tight rows stay apart (2026-11-26).** A photo's texture stretched one row
of a bold headline over the next until the two merged. Lines of three or more
glyphs with similar cores that share no row now stay apart. BBC News rose
from 94.4 to 98.8%. Rejected: a minimum x-height for lines with little
evidence (no net gain, more missed lines), and widening every row a fused
blob touches (40 more strays on held-out websites).

**A large word's own pieces are not rows (2026-11-26).** The detached tail
and dots of a large Arabic word seeded lines of their own, so the word's row
kept a short crop. BBC Arabic rose from 85.0 to 86.6%.

**Fused bold rows are found again (2026-11-26).** Thai sets words without
spaces, so the flat tops of a bold headline's glyphs read as background and
joined the row into one blob. Counting runs that do not persist down their
column as ink fixes it, but applied everywhere it cost held-out websites 0.2
to 0.5 points at every setting tried, since a photo's flat patches do not
persist either. So it runs only on lines with a member ten times as wide as
it is tall, and the rows stacked on them, on plain ground. BBC Thai rose
from 72.0 to 78.6%.

**Touching rows are cut apart (2026-11-29).** LiHei Pro, Heiti TC and Apple
LiGothic set CJK lines with no leading, so one row's glyphs run into the
next and a paragraph became one blob. The second pass took it for marks
fused across rows and widened one row with it, and the glyphs of the other
rows went unread. A wide blob over 1.6 times the median glyph height is now
cut where its ink thins to half its median row, when the pieces are of even
height, filled across their width, and no uncut glyph beside them spans the
cut. LiHei Pro rose from 87.7 / 87.7% to 92.5 / 92.3%, Apple LiGothic from
84.9 / 85.4% to 89.8 / 90.7%, and Heiti TC from 88.9 / 89.6% to 90.6 /
91.2%, with every other set and the websites level. Measuring the profile
with the edge map cut bold headings through the middle of their letters,
whose strokes the edge map draws hollow, and cost held-out websites a point
at 1x. The pass costs the line finder about half a millisecond a page.

**Touching rows one glyph wide are cut too (2026-12-16).** Heiti TC and
LiSong Pro join only some glyphs of a wrapped label to the glyph below, so
the blob is one or two glyphs wide and taller than wide, which the cut
skipped. Its uncut neighbour then spanned the cut of any wide blob beside it,
and both rows read as one line, or not at all. A narrow blob is now cut when
each piece is a glyph tall, within a fifth of the median, and a glyph beside
it has the piece's top and bottom. Heiti TC rose from 90.7 / 91.3% to 92.4 /
92.9%, LiSong Pro from 92.0 / 93.1% to 92.8 / 94.2%, LiHei Pro from 92.5 /
92.4% to 92.8 / 92.9%, with every other set, the websites and the live
captures level. Without the piece height a Myanmar glyph split from its
medial, and without the matching neighbour shapes in photos were cut.
Asking two neighbours per piece kept Thai glyphs whole but lost a third of
the gain, and no read on the Thai sets changed either way.

**Not adopted: cutting rows where the ink dips locally (2026-12-16).** Apple
LiGothic sets three-row paragraphs whose short last row pulls the median
row down, so the seam between the first two rows is not under half of it.
Taking a row under half the fullest row within a piece's height cut that
seam, but also cut through glyphs, and took LiSong Pro from 92.8 / 94.2% to
91.7 / 92.9% for 0.1 in Apple LiGothic. Kept to blobs three rows tall, it
gained Apple LiGothic 0.1 at 2x and cost LiSong Pro 0.1 to 0.3. Most of
what Apple LiGothic misses is its narrow Latin, as t, r and i, which the CJK
recognizer drops.

**An icon at the start of a line is dropped (2026-12-16).** The macOS
sidebar sets a blue icon beside each label, and the icon read with it, as
）最近項目, or the router went unsure and 下載項目 beside its download arrow
read as Cyrillic noise. A line's first members, touching one another, now
leave the line when they are at least 10 px tall, 1.15 times the height of
the rest, about as wide as tall (0.75 to 1.35), no wider than the rest, 0.4
of their height before it and 40 luma from its ink. Sidebar icons sit 0.41
to 0.8 of their height before their label, and a Korean word space 0.31.
Without the colour test an Urdu word as tall and wide as an icon, at the left
end of its line, went too, and held-out right-to-left lost 0.1. On 22
windows of eleven Mac apps in Traditional and Simplified Chinese, 98 and 94
of 113 labels read exactly, up from 92 and 95 (the one lost in Simplified
is a mixed line, Macintosh HD 宗卷, the router now sends to Western whole).
Every evaluation set reads the same, layout extras fall from 48 / 57 to 43 /
52 and website strays by 4 to 9 a set. Held-out recall holds, and the DOM
score at 2x falls from 81.8 to 81.7%, mostly a Simplified 减 read as 減 on
one page once its icon went.

**A Han crop for lines of one height (2026-12-16).** A line whose glyphs all
stand at one height takes it as an x-height unless a capital height on the
page matches, and is padded as lowercase. Han glyphs stand about as tall as
capitals, so a short Chinese label on a page with no capitals of its height,
as 下载 beside an icon in the open panel's sidebar, sat small in a crop 2.8
times its height. It read as т8, or as a look-alike such as 下戴項目. Such a
line now also gets a Han crop, padded as capitals of 0.7 x-heights its
height, and on a page with a CJK hint it reads from that crop when the router
leads for CJK there by 6. Chinese labels lead by 6 to 35, and the lines
under 6 are icons and Latin. On 22 windows of eleven Mac apps 101 of 105
Simplified and 102 of 104 Traditional labels read exactly, up from 94 and 98.
Every non-CJK evaluation set reads the same. Interface CJK rose 18 / 4
characters, open CJK from 98.6 / 98.7% to 98.9 / 99.0%, each of the eleven
Traditional faces 0.02 to 1.05 points (Songti TC 94.0 / 94.6% to 95.0 /
95.7%) and the held-out DOM score from 81.4 / 81.7% to 81.7 / 82.1%, with
Korean ones such as Gmarket up 32 to 35 points. Strays rise by 17 on the dev
websites at 2x. Rejected: reading every such line as capitals (Thai lines are
one height too, and a held-out Thai page went to Latin), and matching Han to
1.2 capital heights on the page (Western interface text lost 0.03).

**Not adopted: a faint line in place of its pieces (2026-12-16).** Dim
grey Chinese on a dark window, as 详细信息 in Font Book, edges at the first
pass's threshold only in parts, and the line found is a strip of its glyphs
that reads as Korean noise. The faint pass finds the whole line but adds
only lines the first pass missed. Letting it replace first pass lines that
lie inside it, at most four fifths its height and on one row, read 详姻信息
and cut character errors on the Simplified windows from 9 to 5, but cost a
Traditional label. It replaced many more lines than expected, and Heiti TC
fell 2.2 / 2.4 points, Apple LiGothic, Li Song and LiHei 0.9 to 1.8,
Western interface text 0.2 and layout 0.2 / 0.3. Without the one row test
it merged four toolbar items into one box.

**A taller second crop for right-to-left lines (2026-12-23).** The finder sizes
a crop by the height of the glyphs. The joined letters of a short Arabic word
are low for their font's line, so the crop was tighter than the ones the
recognizer trained on. مشاهدة and بشنوید in a menu read as other letters. When
the right-to-left recognizer reads a line with a sureness under 0.97, it now
reads it again from a crop 1.3 times as tall, and the surer read stays. The same
recognizer makes both reads, so their sureness compares. It does not compare
across recognizers. A line over 192 prepared pixels costs more, so it is read
again only under 0.9.

At 1x / 2x Arabic and Hebrew interface text rose from 94.3 / 94.6% to 95.0 /
95.0% of characters, open-font text from 93.9 / 94.2% to 94.2 / 94.4% and the
held-out words from 89.8 / 90.2% to 90.6 / 90.9%. In menus rendered in Geeza Pro
at 14 to 18 px, 89 of 135 Arabic labels read exactly, up from 76, and 33 of 105
Persian ones, up from 13. The four right-to-left windows of the real captures
gained 30 characters. They take 3 to 15% more CPU.

Rejected: the taller crop for every line, where interface text at 1.5 times won
67 / 48 words and lost 143 / 158. The same second read for the other scripts,
where open Indic text lost 0.4 points and interface CJK, Western and Southeast
Asian text did not gain. No second read over 192 pixels, where interface text
rose only 0.2 points.

**Not adopted: leaving icons to the model (2026-12-24).** The line finder drops an
icon-shaped mark at the start of a line, and with it the @ in "@ neru". The western model
now skips most icons, so two ways to let it decide were tried. The test is the pages of
real characters and of Octicons above, at 2x.

| | Rule kept | No rule | The mark as its own line |
|---|---|---|---|
| Real single characters read exactly, of 2,184 | 2,016 | 2,025 | 2,024 |
| Icons before a label read as characters, of 1,677 | 188 | 207 | 269 |
| Simplified Chinese app labels read exactly, of 105 | 103 | 101 | 103 |

Without the rule, two tests of Chinese sidebar labels also fail.

**Not adopted: a higher cutoff for lines of one or two characters (2026-12-24).** An icon
with no label reads as one or two characters, often unsure ones. Dropping such a line under
a confidence of 0.6 left 165 of 1,224 Octicons read as characters, down from 221, and 71
fewer strays in the real captures. It also dropped 66 right words in the rendered sets and
the development websites, as "a" and "so" alone on a line. At 0.7 it dropped 126, and at
0.8 it dropped 246.

**Not adopted: more icon sets in training (2026-12-24).** A fourth round of 6,000 steps drew
4,659 icon drawings in place of 1,309, with Phosphor in five weights and Tabler outlined and
filled. The scores are of 60% of that model and 40% of the one that ships.

| At 2x | Ships | Fourth round |
|---|---|---|
| Icons before a label read as characters, of 1,677 | 188 | 148 |
| Icons alone read as characters, of 1,224 | 221 | 185 |
| Real single characters read exactly, of 2,184 | 2,016 | 2,022 |
| Characters right in the real captures, of 24,700 | 23,402 | 23,402 |
| Strays in the real captures | 2,142 | 2,167 |

The rendered sets and the development websites won 96 whole words and lost 151. At 80% they
won 125 and lost 178. A test of tightly set Burmese rows failed at 40, 60 and 80%. Remix
Icon was left out. Its package says Apache-2.0, but the licence inside it restricts use.

**Not adopted: a second crop for unsure headlines (2026-12-24).** In large type, m can
read as nm and e as c, and most such rows read right from a crop 1.1 to 1.35 times as
tall. In a trial, yomi read an unsure Western line again at 1.1 and 1.2 times and kept
the surest read. For lines at least 16 px tall, 1,908 of 2,224 headline rows drawn in
nine fonts read exactly, up from 1,806. But the development websites won 10 whole words
and lost 20, and interface text won 4 and lost 14. For lines at least 24 px tall, six
sets together won 4 words and lost 2, and 1,878 rows read exactly. The real captures
gained no characters at that limit and 6 at 16 px.

**A third crop sized by the row (2026-12-23).** The labels of a menu share a
font, and some have the tall letters the others lack. When a right-to-left line
still reads with a sureness under the limit from the crop 1.3 times as tall, yomi
reads it once more. This crop is padded around the ink of every label on the row,
with 0.7 of that ink's height above and 0.3 below. The row must be at least 1.2
times as tall as the label. yomi keeps the surest of the reads.

In the Geeza Pro menus of the entry above, 95 of 135 Arabic labels read exactly,
up from 89, and 46 of 105 Persian ones, up from 33. In menus of other words 101 of
135 Arabic labels did, up from 96, and 61 of 105 Persian ones, up from 53. The
held-out words won 6 at each scale and lost 1 / 0. Interface and open-font text
won and lost two words or fewer at each scale. The real captures gained 2
characters and no window lost any. The dev websites kept every word. Right-to-left
windows take about 3% more CPU.

Rejected: a row of any height, with 12 more Persian labels, where three labels on
an Arabic Wikipedia page read worse. Their rows were at most 1.12 times as tall as
the labels. A padding of 0.6 above, where بشنوید in the Persian menu read as other
letters with a higher sureness. The row's crop before the taller one, where
rendered text lost 18 words instead of 9, both without the 1.2 rule. A crop 1.5 or
1.7 times as tall in place of 1.3, which read more menu labels. Over both scales
of open-font text the 1.5 crop won 20 words and lost 36, and the 1.7 crop won 21
and lost 54.

**Urdu letters only on Urdu pages (2026-12-23).** EasyOCR ignores the characters
outside the languages it is given, and Tesseract's Arabic and Persian models do
not have the letters of Urdu. The right-to-left recognizer reads all three
languages with one alphabet, so بحث on an Arabic page could read as بحٹ. When a
page has at least 30 words in Arabic script and fewer than one in twelve has a
letter of ٹڈڑںھہۂۃےۓ, the lines with such a letter are read again without them.

Rendered text won 15 words over the interface, open and held-out sets at both
scales and lost none. Their 6 Urdu pages did not change at either scale. The real
captures gained 3 characters, on the Arabic Wikipedia and BBC Persian windows, and
CPU time did not change. The menus above have about 30 words each, and 309 of
their 480 labels read exactly, up from 303.

The limits were set on menus and on pages of random Urdu words. On those of 30
words or more, at least 12% of the words on an Urdu page read with such a letter,
and at most 7% on an Arabic or Persian one. On the real captures it was 2%. The
rule was then run on 180 new Urdu pages of 30 to 60 words. None of the 90 in Geeza
Pro changed. 3 of the 90 in Noto Nastaliq did. The 180 pages have 8,148 words, and
3 that had read right were lost.

An Urdu word on an Arabic page loses its Urdu letters. ReadLine reads one line
without its page, so it blocks no letters.

Rejected: only ں, ے and ہ as evidence, on pages from 20 words, where 5 of 100 Urdu
pages changed. From 40 words 2 still did. Leaving the blocked letters in the
softmax, so that more lines are read from a taller crop, with 2 more characters on
the real captures and one rendered word lost.

**Rows of large CJK type are joined by their read (2026-12-23).** From 28 px
the strokes of a Han, kana or Hangul glyph are far enough apart that the finder
takes the upper and lower parts of one row for two lines. Both read as noise.
Their boxes alone do not tell them from two rows of small text, and the shrunken
frame below failed for that reason. The recognizer does tell them apart.

On a page mainly in CJK, yomi takes each line read with a confidence under 0.9
and the boxes that touch or nearly touch it, up to 56 px tall. When the router
leads for CJK on them by the margin of a Han crop, they are read again as one
row. The row stands when it is mostly CJK, has at least one character for every
two heights of its width, reaches 0.7 and is surer than its pieces.

Of 960 headings in four faces at 14 to 40 px, 815 read exactly, up from 656. The
gain is at 28 px and over. Of 960 headings in phrases the rule was not tuned on,
830 did, up from 717. The real captures gained 15 characters. The Simplified
Chinese Mac windows went from 7 character errors to 2, and the Traditional ones
stayed at 3. Open CJK rose 0.02 points and interface CJK stayed. Of eleven
Traditional faces five gained up to 0.02 points and none lost any. With this
change and the taller crop, the dev websites won a word at each scale and lost
none, with 16 / 22 more strays. The held-out websites won 9 and lost 2 at each.
They were run once, on a build before the CPU limits. Chinese and Korean windows
take 6 to 9% more CPU, and two pages full of thumbnails 17 to 20%.

Rejected: any page with a CJK hint, where photos made two Arabic pages and a
Persian one take 35 to 90% more CPU. A confidence of 0.9, with 10 fewer headings,
or 0.5, with one word lost on the dev websites. No floor on characters, where two
rows on Yahoo Japan became one sure 習. Only groups with a piece read as CJK, with
27 fewer headings. Joining small pieces side by side, where a Korean row of 13 px
words lost one.

**A line is cut where a picture starts (2026-12-25).** The finder takes the edge of a
photo for glyphs. Those at the height of the text beside the photo joined the text's
line and made its crop too tall, so yomi misread the row at the foot of a photo. yomi
now cuts a line at a gap as wide as its text is tall, when the line is at least 1.5
times as tall as that text and only the text is on plain ground. Text that overlaps
another line is half of a row of large type, and yomi does not cut it.

The real captures gained 8 characters and no strays. The development sets won 24 words
and lost 5. Of 240 rendered rows beside a photo, 237 read right, up from 233. yomi can
take a filled button for a picture, which lost 4 of those 5 words.

Rejected: cutting at every such gap whatever the background, which lost characters.
Cutting text that overlaps another line, where 東京都渋谷区 lost its last glyph to a line of
its own. A limit of 1.25 times, which cut plain rows at an accent or a tail and lost 5
more words. A limit of 1.75, with 3 fewer rows beside a photo.

**Large Han, kana and Hangul lines get a second crop (2026-12-25).** In thin type of
20 px and up the finder has the strokes of a glyph as separate blobs, and takes their
height for the x-height. The crop then cuts off the top of the row, and 光学文字認識 read as
形学プ字烈識. When the x-height is at most half the height of such a line, yomi reads it
again from a crop sized as Han. The new reading stays when it is surer by over 0.1. A
line that overlaps another is half of a row. The join above puts the halves together,
so they get no second crop.

The real captures gained 4 characters and no strays. The development sets won a word
and lost none. Of 864 rendered headings in the three scripts, 481 read exactly, up
from 418.

Rejected: that crop as the only one, which lost Korean characters. That crop for half
rows too, where each half of 東京都渋谷区 read as the whole row. Leaving half rows out costs
5 of the 864 headings.

**Large type in pieces is found again on a smaller frame (2026-12-25).** The finder
took the wide strokes of large headings for background. It found "iPhone" as "i", "P"
and "hone", and bold Hindi headlines as halves of words. The ink of such pieces
overlaps, and that of rows of text does not. yomi shrinks only the region around the
pieces, by 2, 3 and then 4 times, until one line covers them. It reads both the pieces
and that line. The line stays when it is surer and has at least four fifths of their
characters. On pages mainly in CJK, the rule above joins the pieces instead.

The real captures gained 14 characters and no strays. The development sets won 12
words and lost 2.

With all three changes yomi reads 23,458 of the 24,700 characters of the real
captures, up from 23,432, with the same 2,122 strays. It hits the same number of
clickable labels. The development sets won 37 words and lost 7. Of 1,440 headings of
22 to 48 px in Chinese, Japanese, Korean, English and Hindi, 773 read exactly, up from
692. Of 252 English and Hindi headings at 32 to 64 px that the rules were not tuned
on, 204 did, up from 173.

The held-out websites and words won 78 and lost 8, with 1 more stray word. They were
run once, on an earlier build. That build cut lines at 1.25 times, treated half rows
of large type as whole ones, and read up to three crops of each large line.

A page takes 0 to 4% more CPU time, and one of large Hindi headlines 5 to 7%. GitHub's
page takes about 2 ms longer.

Rejected: the joined line without a floor on characters, where tight Tamil and Thai
rows became one line. Reading every size that covers the pieces, with 2 more headings
of the 1,440, 5 more of the 252, and 8% more CPU time on the Hindi page. Joining the
pieces after all lines are read, where that page took 14 ms longer.

**Serif italics are set upright (2026-12-27).** The western model read 99.8% of upright words and half
of those in Times New Roman italics. The fonts it trained on have two italics, both without serifs.
An unsure Latin line is now sheared by 0.2 and read again, when that makes its columns of ink about
as sharp as before or sharper. Upright lines get at most half as sharp. The surer read stays.

| Italic words read right, 13 to 18 px | Before | After |
|---|---|---|
| Times New Roman | 50.3% | 93.2% |
| Georgia | 71.5% | 76.0% |
| Helvetica | 93.3% | 95.2% |
| Didot | 17.8% | 72.7% |
| Palatino | 34.3% | 51.8% |
| Baskerville | 26.0% | 45.3% |
| Hoefler Text | 9.0% | 33.3% |

Didot and the fonts under it were not used to choose the numbers. Upright words read the same. The
rendered sets lost one word, Takvim as Takvi. The real captures read 23,480 characters, up from 23,479, with
5 fewer strays. The development websites won 3 lines and lost 1. CPU time does not rise on
ordinary pages, and rises by 22% on a page of only Georgia italics.

What is left needs a model trained on serif italics, and the next entry adds one. Upright, the
letters still have their italic shapes, and in Times New Roman an A can read as 4 and first as
frst.

Rejected:

- Any line at least 0.7 as sharp. The real captures lost 12 characters.
- Lines of any width. In short ones an A read as 4.

**Italics read with a model of their own (2026-12-27).** `models/italic` is the western model
fine-tuned on 800,000 italic lines in 54 open fonts, most with serifs. It reads an unsure Latin
line when some stretch of about seven letters slants, by the test above. A line that slants
from end to end is also set upright, and the italic model reads that too. The surest read stays.

| Italic words read right | Before | After |
|---|---|---|
| Lines in six fonts used to choose the design | 93.7% | 98.6% |
| Georgia | 76.0% | 99.2% |
| Times New Roman | 93.2% | 99.7% |
| Single words | 81.7% | 95.3% |
| Upright lines with one or two italic words, all words | 86.6% | 95.7% |
| Palatino | 51.8% | 98.8% |
| Didot | 72.7% | 98.0% |
| Baskerville | 45.3% | 79.5% |
| Hoefler Text | 33.3% | 63.2% |
| Six fonts at other sizes, scored once | 57.8% | 81.7% |

Didot, Baskerville and Hoefler Text were scored once before the last change to the rules, and
their scores chose nothing. Upright words read the same.
The 14 rendered sets won 3 words and lost 2, and the pronunciation pages none. The development
websites won 3 lines and lost 4. The real captures read the same 23,480 characters with 2 more
strays.

CPU time on ordinary pages stays within 2%. On a page of only Georgia italics at 2x it rises by 35%,
from 16 to 24 ms a page. Peak memory rises by 0 to 6 MB, about as much as it varies from run to
run, and the weights add 0.5 MB.

Training lines in the finder's crop no longer clip a letter that leans out of its line, as an
italic f does. The same seeds now render slightly different `western-headline` lines.

The phonetic model reads an italic v as ʊ, and used to take these lines first. Now the italic
model also reads a slanting line that the phonetic model would take, and keeps it when it is as
sure. A line with the slashes, brackets or bars of a pronunciation stays with the phonetic model.
Before that rule 18 of 2,454 words on the pronunciation pages were lost, as /aʊr/ read as /avr/.

Rejected:

- One western model for both, trained 8,000 steps with 300,000 italic lines. With 75% of the new
  weights the rendered sets won 96 words and lost 171. Labels with twin letters fell from 4,008
  to 3,906 of 4,320, and strays in the captures rose by 105.
- The same with a second loss that held upright lines to the shipped model's scores. The sets won
  13 and lost 27, and single italic words rose only to 86.5%.
- The italic model on every unsure line. The sets won 44 and lost 60.
- Keeping the italic read when it is less sure. Italic lines gained 0.2 points at most and lines
  with an italic word 1.2, and the Latin sets lost 1 to 4 more words.

**A heading cut at its ー (2026-12-27).** 最新ニュース in 28 px type read as 最新ニュ, and ダウンロード as
ダウンロ. The finder drops a horizontal stroke of 24 px or more as a drawn rule, and in type of that
size a ー is as long. A large line with such a stroke right after it, at half its height, is now
found again as a whole, with the piece that follows.

| Headings read exactly | Before | After |
|---|---|---|
| 180 Japanese with ー, 20 to 60 px | 143 | 155 |
| 30 of those, at 28 px | 17 | 27 |
| 60 Japanese without ー | 53 | 53 |
| 280 mixed Latin and CJK | 254 | 256 |
| 64 Latin with a dash or minus sign | 27 | 31 |

No Japanese or mixed heading was lost. A short line drawn right after a large Latin heading, at half
its height, now reads as a dash. Of 32 such headings, 7 read right before and 2 do now. The rendered
sets, the real captures and the development websites read the same. CPU time does not rise on
ordinary pages.

**A heading with more Latin than CJK (2026-12-27).** "下载 Chrome 浏览器" in large type read as
"载 Chrome 浏览" and "览器". The finder has such a heading in pieces, and the CJK recognizer read the
whole row right. But a row stayed only when most of its characters were CJK, and here 5 of 11 are.
Two are enough now.

| Headings read exactly | Before | After |
|---|---|---|
| 140 mixed headings of 20 to 60 px on English pages | 102 | 121 |
| 140 on pages in their own language | 100 | 133 |
| 56 of 24 to 72 px, half on English pages | 38 | 50 |

Of the 280, 2 headings were lost, as iPad read as iFad. The rendered sets, the real captures and the 320
CJK headings read the same. The development websites fixed the logo 豆瓣do.ba, and a QR code
that read as 鱷 now reads as 回回. The rows were read before too, so CPU time does not rise.

Rejected: keeping a whole row that is less sure than its pieces but has more characters. It read
1 more heading of the 280.

**Two narrow letters read as one (2026-12-27).** "All messages" read as "Al messages" and
"Settings" as "Setings". The recognizer needs a blank step between two equal letters, and narrow
ones can sit too close for it. A Latin line up to 160 prepared pixels wide, with a narrow letter
under 0.98, is now read again from its ink map stretched by 1.1. The new read stays when all it adds
is narrow letters beside their twins.

| Lines read exactly | Before | After |
|---|---|---|
| 2,160 labels with such letters, as "All files", in 3 fonts, 11 to 20 px | 1,953 | 2,047 |
| 4,800 labels of common English words in 6 fonts, 11 to 18 px | 4,685 | 4,696 |

No line was lost, and 1,920 labels such as "Al Gore", "Item 1" and "10:11" read the same. The
rendered sets won 2 words and lost none, and the captures and development websites read the
same. CPU time rose by about 2% at most on ordinary pages. A small page of only such labels took 27% more,
about 7 ms.

Rejected:

- Stretching everything. A screenshot stretched by 1.15 won 117 of 1,440 labels and lost 78.
- Keeping the new read only when it is surer. It won 29 labels where any sureness won 69.
- Any doubled character. `_spatial_track` read as `_spatial__track`.
- Lines of any width. That is up to 20% more reading on the development websites, against 3%.

**A mixed line on a page of another script (2026-12-27).** "Meeting with 王小明" in an English list
read as "Meeting with Έ:J\R", and "iPhone 新功能" as "iPhone fJjệě". The router picked CJK for
them, but by less than the 12 that puts a family on the page, so only the Western recognizer read
them. The CJK recognizer now reads such a line too when the Western read is unsure.

| Lines read exactly | Before | After |
|---|---|---|
| 160 mixed lines of 12 to 18 px on English pages | 140 | 147 |
| 140 mixed headings of 20 to 60 px on English pages | 64 | 102 |
| 140 on pages in their own language | 100 | 100 |
| 160 CJK headings on English pages | 129 | 133 |

No line was lost, and the 945 of 960 English lines on the first pages stayed right. The rendered
sets, the real captures and the development websites read the same. CPU time did not change.

Rejected:

- Reading a line too when CJK is a close second for the router. It read 2 more of the 280 headings.
- A least confidence of 0.7. A grid of coloured squares on a website read as 国安2.

**A CJK heading on a page of another script (2026-12-27).** 今日のおすすめ in large type on an
English page read as nothing, and 關於我們的產品 as "mkяЯbZä". The CJK recognizer read most such
headings right from a crop sized for full height glyphs. But yomi made that crop, and joined the
pieces of a row, only on pages with other lines that are surely CJK. It now tries the crop for large
lines on any page, when the router first took the line for CJK or the finder had it in pieces.

| Headings read exactly | Before | After |
|---|---|---|
| 160 Chinese, Japanese and Korean on English pages, 24 to 72 px | 56 | 129 |
| 160 on pages in their own language | 96 | 142 |
| 56 with Latin and CJK in one heading | 19 | 23 |
| 160 in 8 fonts, 36 to 96 px, 20 of them not Latin | 137 | 146 |

Of the first two rows 6 headings were lost, as 묻는 read as 물는. The rendered sets read the same, and
so did headings in eight other scripts. The real captures read 23,479 characters, up from 23,478,
with the same strays. The development websites fixed the logo 豆瓣网 and lost 四千頭身, which
reads as 不頭身. CPU time rose by about 4%, and by 10% on a page of large Japanese headlines.

Rejected:

- Trying every large line. It read 2 more headings of the 320, and took 9% more CPU time on
  average, since photographs leave many large scraps.
- Leaving lines that were 0.9 sure as they are. It read 6 fewer headings and saved 1% of CPU time.

**Fewer lines are tried as a large CJK heading (2026-12-27).** The change above was two thirds of
what v0.1.6 cost over v0.1.5. The second crop is prepared and routed before the router can reject
it. On the 28 real windows it rejected 282 of 316, with those for stacked pieces. In System
Settings they were labels in the sidebar, which with their icon are 20 pixels tall. yomi now
decides from the first read and its route, as How it works says, and joins stacked pieces only
when one of them looks like CJK.

| 28 real windows | v0.1.5 | v0.1.6 | Now |
|---|---|---|---|
| CPU instructions for a read of each, billion | 108.1 | 113.3 | 109.0 |
| Highest peak memory, MB | 142 | 155 | 144 |

This includes the plain backgrounds under Preparing lines. 880 headings in Chinese, Japanese and
Korean, 480 of them not used to choose the rules, read the same. So did the rendered sets, the
real captures and the development websites.

Rejected:

- A router lead of at least 1 for every line. 天气预报 in 64 px Songti led by 0.4 and was lost.
- The same rule for a line found again on a page of CJK. Windows 用アプリ lost its Japanese.

**Headings in a banner read whole (2026-12-27).** "Welcome back, Violet" in 44 px bold white on a
gradient read as "Me eo ne oae voe" in a window 723 points wide. The gradient was found and taken
out correctly. The finder then took the wide strokes for background, as it can on any plain colour.
The search on a smaller frame finds such headings, but four things kept it from this one.

- It started only from pieces that overlap. Here one line had the whole heading with a crop as tight
  as its ink, and on a softer copy two lines stood side by side. It now also starts from each single
  line of 30 px or more.
- It read a line again only when it had two pieces. It now reads a single line again when some of
  its ink was missing or its blobs are pieces of glyphs.
- The ground had to be plain for half a letter around the heading, which is past the edge of most
  banners. A quarter is now enough too.
- The first line it found won over a wider one. The widest now does.

| Headings read exactly | Before | After |
|---|---|---|
| 216 on gradients, 28 to 56 px, windows 700 to 1000 points wide | 161 | 181 |
| 72 on one flat colour | 59 | 62 |
| 72 on the page | 61 | 65 |
| 160 in 8 fonts, 36 to 96 px | 132 | 137 |

The first three rows lost no heading, and the last lost one, a j read as įj. The rendered sets read
the same, and yomi reads 23,478 characters of the real captures,
up from 23,477. Pages with a large heading to read again
took 4 to 8% more CPU time. Others did not change beyond the noise of the timing.

Rejected: asking only for the quarter ring. Next to 80 px type it holds strokes that the finder
missed, and 22 of 100 pages with a heading that read right before lost it.

**A letter's stem is not the page beside a fill (2026-12-27).** "Summer sale is on" in white on a
banner read as "Summer satsto" on a white page. The finder took the stem of the l for the page and
the banner from there on for selected text. It swapped the colours of that part, so half of the
letters came out dark on white. Past a stem the banner's own luma comes back. A fill with its own
luma above and below it, and again within 20 pixels of one side, is now left alone. So is one with
it above or below, and past both sides.

| Headings read exactly | Before | After |
|---|---|---|
| 357 of 28 to 56 px, 285 of them on banners | 320 | 328 |
| 359 more, scored once | 321 | 325 |
| 160 in 8 fonts, 36 to 96 px | 146 | 150 |

No heading was lost. The rendered sets, the development websites and the real captures read the
same, and so did the pages with selected text and marked words.

This takes the place of a check for the fill's luma past the ends of the rows above and below it.
With that check gone too, nothing changed.

**Not adopted: Kai and Fangsong faces for the CJK model (2026-12-27).** Lines in Kaiti SC, Kaiti
TC and STFangsong read far worse than in other Chinese fonts. Three rounds of 3,000 steps from the
shipped model each added 150,000 lines in brush faces. All three read those fonts better and
lost something in ordinary text.

| Lines read exactly | Kaiti SC | Kaiti TC | STFangsong | PingFang SC | Apple SD Gothic Neo |
|---|---|---|---|---|---|
| Shipped model | 34.4% | 40.6% | 53.1% | 84.2% | 90.8% |
| 1. TW-Kai, Zhuque Fangsong and cwTeX Kai | 54.0% | 55.6% | 61.0% | 83.3% | 89.6% |
| 2. Their Han characters, with marks and Latin from other fonts | 52.1% | 54.8% | 63.3% | 84.0% | 89.6% |
| 3. As 2, with a loss for moving from the shipped model on other lines | 46.7% | 47.5% | 60.4% | 83.8% | 91.0% |
| 25% of round 3 and 75% of the shipped model | 37.5% | 41.0% | 55.2% | 84.4% | 91.0% |

TW-Kai centres its commas and full stops and sets Latin wide, which round 1 learned. Round 3 was the
best. It read the CJK sets 0 to 0.1 points better by character and the Chinese app windows the same.
But in one of six sizes it read 10월 31일 as 10 31일, and in another 购物车 as 胸物车. The tests cover
both, and blends of 40% or more still failed one of them. It also ran 1,227 phrases into a neighbour
one space away, against 1,150 now, probably since the new lines had few spaces between Chinese words.
The 25% blend passed every test and gained too little to change the model for.

LXGW WenKai is no help here. The shipped model reads 99.5% of its characters, against 85.0% for
Kaiti SC. Splitting words at thin gaps in code is no help either, since the gap of a space
between two Chinese characters is as wide as many gaps inside a word.

**One script in a Chinese line (2026-12-26).** The CJK model reads some Simplified characters as
their Traditional forms, as 换 as 換, and a few the other way. The two forms look alike in small
text, and the model's score for the right one was mostly close behind.

A character now changes to its other form when it leads that form by less than 3 and the characters
that lead theirs by 5 or more are all in the other script. Lines with kana or hangul stay as read.
So do lines sure of both scripts, since 语言设置：繁體中文 quotes one in the other. The rule covers
1,520 pairs from OpenCC that stand for each other alone, without the Simplified forms Japanese
writes too.

| | Before | After | Won | Lost |
|---|---|---|---|---|
| Interface strings in ten Chinese, Japanese and Korean fonts | 4,263 of 5,760 | 4,283 | 20 | 0 |
| New Simplified lines in four fonts | 288 of 400 | 330 | 42 | 0 |
| Mixed Latin and CJK lines | 3,882 of 4,704 | 3,890 | 8 | 0 |
| CJK development sets | 9,220 of 11,746 | 9,236 | 16 | 0 |
| Lines that mix both scripts on purpose | 468 of 540 | 467 | 1 | 2 |

The first and last rows set the rule. The real captures gained 1 character, and the other sets read
the same. Loading the model allocates 0.2 MB more, and
CPU time per page did not change.

Rejected: changing every character by the count of each script in the line, which spoiled 11 of 18
lines that quote the other script. Also rejected: a wider lead of 5 to 8, which spoiled 6 to 17 of
the 540, and settling a line without evidence by the rest of its page, which fixed 3 more letters.

**Full stops inside names in a CJK line (2026-12-26).** After the change below, report.pdf still came
back as reportpdf and 2.5.1 as 25.1. Western read most of them right from their own crop, but CJK
was surer of its read without the stop. Numbers were never read again at all.

A second read that has all of the first one and more now stands at a sureness of 0.93. A second
read may not lose a full stop. Every run of two letters or more is read again, however sure, and
so is every number. The gap beside a run is also looked for a step to either side, since a
character's step can come just before its ink.

| Mixed lines read exactly, spaces too | Before | After | Won | Lost |
|---|---|---|---|---|
| Pages used to set the rules | 3,058 of 3,840 | 3,098 | 42 | 2 |
| New pages of names and numbers with full stops | 767 of 864 | 784 | 17 | 0 |

One CJK development set won 7 words and lost 2, and the others read the same. The real captures
gained 1 character. Chinese and Japanese websites take 1 to 4% more CPU, and pages with Latin in
every line 8 to 9%.

Rejected: reading only the numbers whose digits are unevenly spaced. It saved 8 of 61 reads on four
real pages.

**Latin in a CJK line is read from its own crop (2026-12-26).** On pages of Chinese, Japanese and
Korean with Latin in every line, 17% of the lines had a wrong character, mostly in the Latin. Safari
read as Sofori, macOS as mQcOS and Docker as DOcker. The same Latin alone in the same fonts read
right 1,876 times of 1,920, and 1,707 inside its line. The crop of such a line is sized for its
CJK.

yomi now cuts each doubtful run of Latin out of the line, finds and crops it as a line of its own
and reads it with Western. The new read stands when it is as sure, about as long, and starts and
ends on the same characters. The reread from 2026-12-16 still runs first. Without it the first
pages below read 28 lines fewer, spaces aside.

| Mixed lines read exactly, spaces too | Before | After | Won | Lost |
|---|---|---|---|---|
| Pages used to set the limits, 11 fonts | 1,517 of 1,920 | 1,578 | 65 | 4 |
| Pages with other text, 11 of 12 fonts new | 1,439 of 1,920 | 1,480 | 46 | 5 |

The CJK development sets won 12 words and lost none. The other sets, the real captures and 22
windows of Mac apps in Chinese read the same. Chinese, Japanese and Korean websites have up to 3
such runs a page. They take as long as before, with 1% more CPU at most. A page with Latin in
every line takes 9 to 11% longer, or under 1 ms.

Rejected: reading every run again, whatever its sureness, which changed no line until the rules
above. Also rejected: a wider search for the gap beside a run, and another first or last letter in a very sure read.
Together they won 21 lines and lost 8.

**Commas lost at the end of a line (2026-12-26).** A comma 5 px tall or more counts as a glyph. It
hangs too low to join the line, so it became a line of its own and went missing. On two sets of
English pages that was all 30 of the final commas lost. Such a comma now goes to the end of the
line before it.

Lines with a wrong letter on those pages fell from 538 to 510. Two more pages won 18 lines and
lost none, the development sets won 7 words and lost none, and the real captures gained 5
characters. 1,920 lines of Chinese, Japanese and Korean with Latin words in them did not change.

Rejected: joining the comma while lines are grouped. That won 73 lines on the two pages, but the
comma also carried a Chinese sentence into the next cell. One Chinese and Japanese set won 15
words and lost 21.

**Lines cut at commas (2026-12-26).** In a fixed-width font a comma fills little of its cell. With
a space after it the gap passes 1.6 line heights, and "First, open the settings page" came back
as two lines. yomi now joins two pieces on one row when a stop or comma is between them and the
gap is at most 2.5 cores. It does this for cores of up to 9 px.

| Lines read exactly | Before | After |
|---|---|---|
| Page used to set the limits, 14 fonts | 1,360 of 1,680 | 1,423 |
| Page of other sentences, 8 fonts | 623 of 960 | 708 |

No line on either page got worse. The development sets won 8 words and lost 4. Three of those are
Chinese or Japanese. The real captures lost 1 character of 23,471 and kept every link. Time and
memory did not change.

Rejected: a wider gap beside any small mark. At 1.9 to 2.7 line heights it joined icons and menu
items on the real captures, which lost 17 to 71 characters. Also rejected: no limit on the core.
One Chinese and Japanese set then won 29 words and lost 23, and the fixed-width pages gained
nothing more.

**Stray spaces in addresses and file names (2026-12-26).** The marks of a fixed-width font have
room around them, and the recognizer read a space there. example.com came back as example. com,
https:// as https: //, and name() as name (). Of 8,640 lines of English text, addresses, file
names and code in 10 fonts, 469 read wrong, and 115 of those were right but for a space.

yomi now drops a space where text seldom has one when its gap is narrow. The places are after a
full stop before a small letter, before a full stop or slash inside a name, before (), and in the
:// of a known kind of link. The gap must be under 0.6 of the line's median space between words.
In a line with no other space it must be under a quarter of the mean step between characters, or
0.7 of it in a fixed-width font. In such a font a thin letter is as far from its neighbours as a
wide one.

| Words read wrong on new pages, 8 of their 10 fonts new | Before | After |
|---|---|---|
| Addresses | 71 of 723 | 40 |
| File names | 33 of 517 | 15 |
| Code | 81 of 1,083 | 77 |

Those pages won 53 words and lost none. A page of 1,680 lines with real spaces in the same
places, as in "Dr. van Dyk" and "lists etc. and more", did not change. Neither did the
development sets or the real captures.

Rejected: a limit from the width of the letters alone. Lines of Georgia and Times passed for
fixed-width ones, and "Dr. van Dyk" lost its space.

**Vowel signs on tall letters (2026-12-26).** In Arabic text of about 20 px, a sign on an alef
or lam is tall enough to start a line, and came back as a ✔ of its own. yomi folds such marks
into the row they are next to, but measured from the middle of its letters, before the tall
ones had joined it. It now does this a second time at the end. There a mark of up to a third
of the row's height can also sit right on the top of the row, in rows under 30 px.

Of 1,152 Arabic lines on the 288 pages, 550 read exactly, up from 537. The development sets
did not change, and the real captures won 1 character. Reading time did not change.

Rejected:

- The new rule in the first pass too. Thai and Khmer marks of one row then joined the next,
  and the sets lost 23 words to win 7.
- The new rule in large type. Pieces of letters were taken for signs, and 5 of 132 headings
  were lost.
- Marks of any height. Bold Hindi cells read better, 491 of 576 up from 477, but मुखपृष्ठ lost
  a letter in a cell that had read right.

**Arabic lines that came in two pieces (2026-12-26).** The finder takes the glyphs of a line
from left to right, and each must share half its rows with the line so far. An Arabic line can
start at its left end with a ر or ج that hangs low. The next glyph then started a line of its
own, and رسالتك came back as two lines, cut after the ر.

yomi now joins a line of up to six glyphs to the line beside it. The two are at most half a
line height apart, and share two thirds of the lower one's rows. The ground around both must
be plain.

| | Before | After |
|---|---|---|
| Pages of four Arabic lines with a line in pieces, 288 pages | 72 | 14 |
| Words read right on them | 3,333 of 4,320 | 3,433 |
| 2,880 new labels in seven languages | 1,985 | 2,022 |
| Development sets | | 17 words won, 1 lost |
| Real captures | 23,469 of 24,700 characters | 23,470 |

Reading time and memory did not change.

Rejected:

- Joining on any ground. Scraps of photos joined each other, and the captures lost 34
  characters and two links.
- Pieces of any length. Long lines side by side joined, and the sets lost 9 words.
- Joining pieces of large type that overlap. The search on a smaller frame joins those
  already, and Apple's home page took 7 ms longer for the same text.

**Headings up to 96 px read whole (2026-12-26).** "Move without mouse" in 80 px bold read as
"MS YYhout mouse", and changed with the width of the window. The search on a smaller frame
found such headings only in part. Six things were wrong.

- It looked only around the pieces, and a letter such as the M can be in none. It now looks
  along the row for 16 times the height of the pieces on each side.
- It took the first smaller frame that covered the pieces. It now tries all and keeps the
  longest line.
- The strokes of an E can stand beside the line without overlapping it. They now count as
  pieces.
- The read of the whole line had to be surer than its pieces and have 80% of their
  characters. It now has a lead of 0.1 and needs 75%.
- The space between the stems of an M and a t was taken for a marked word, and drawn
  inverted. A band with its own luma above and below it now needs the page to go on beside it
  for 11 pixels, as beside the middle row of a selection.
- A smaller frame can miss the tail of a g, and the crop then cut it off. The crop is now at
  least 1.5 times as high as the ink.

| Headings read exactly | Before | After |
|---|---|---|
| Three headings of the report's page, 44 to 80 px, in 72 layouts | 114 of 216 | 215 |
| 160 new headings in 8 fonts, 36 to 96 px | 79 | 131 |
| Of those, 72 to 96 px | 8 of 61 | 46 |
| Lines with two marked words | 1,043 of 1,080 | 1,047 |

No new heading was lost, and the text under each still read right. The development sets won 2
words and lost none. The real captures lost 1 of 23,470 characters. Reading took the same time
on eight of nine pages. The Arabic Wikipedia page took 2% more CPU time and allocated 40 MB,
up from 32 MB, for the same text. yomi reads two rows of it whole there and drops that read.
The peak memory of the process did not change.

Rejected:

- Joining pieces up to one height apart on a row, without the wider search. It read 143 of the
  216, as it cannot add a letter that is in no piece.
- Keeping the smaller frame whose line has the largest area. It fixed the cut tail and read 119
  of the 160.

**Grey text is read from the faint pass (2026-12-26).** The first pass marks pixels
that differ from their background by over 40 luma levels. In text 45 to 80 levels from
its background, it marked only the middle of each stroke and found lines in pieces.
The faint pass found the whole line. yomi dropped that line, because the first pass
had found something in the same place. Text at 45 levels therefore read worse than
text at 40.

The faint line now replaces those pieces. Its ink must be at most 100 levels from a
plain background, and it must hold at least half of each piece. yomi keeps the first
pass's line when the two have the same bounds to a pixel.

Of 120 labels of 13 to 18 px in five languages, 45 levels from their background, 111
read exactly, up from 60. Of 360 headings of 22 to 48 px in dark grey, 204 did, up
from 30.

The rendered sets were also dimmed, as a dialog dims the page behind it. At a fifth of
their contrast 20,023 of 22,478 words at 2x read right, up from 12,101. At three
tenths 20,434 did, up from 17,985. At full contrast 20,528 do.

The real captures gained 3 characters and no strays. The development sets won 5 words
and lost 1. The Chinese Mac windows won a label and lost one. The held-out websites
and words were run once. They won 17 and lost 8 at full contrast, and won 1,458 and
lost 259 at three tenths of it. CPU time did not change.

The earlier trial of a faint line in place of its pieces had no limit on contrast, so
it also replaced lines of clear text.

Rejected: a limit of 130 levels, where the development sets lost 157 words and won
116. Replacing the first pass's line even when the bounds are the same to a pixel.
That read 57 more dimmed words, but misread labels in a small Chinese window. Keeping
the first pass's line when it covers 80% of the faint one, which read 211 fewer dimmed
words. Splitting touching rows in the faint pass too, which changed nothing on the
dimmed sets.

**Fills behind text are taken out first (2026-12-26).** On text with a selection yomi
read about 7 of 10 selected words. In a row that crosses the letters there is no run of
the fill long enough to be background, so the whole row was ink, and was cleared as a
rule. A line with only some of it selected has two backgrounds, and one half came out
garbled. The finder now finds each fill and gives it the page's luma, keeping how far each
pixel was from the fill. The reader does the same to its crop.

The test is 32 pages in WebKit with text in four languages, two fonts and 11 pairs of
selection colours, as macOS, VS Code and Vim themes have, on light and dark. Selected
words read right:

| | Before | After |
| --- | --- | --- |
| Part of a line, or a whole one | 68.9% | 91.1% |
| Several lines | 73.4% | 94.8% |

On the same pages halved to 1x they went from 61.9 to 90.4% and from 72.0 to 92.3%. The
words beside a selection went from 95.0 to 95.7% and from 85.0 to 93.4%. Tags and small
buttons gain too.

The held-out websites won 28 words and lost 10. The rendered sets did not change, and the
development websites lost one word. The real captures gained 2 characters, and 7 more where
there is no text. Most of those are the W of Wikipedia's icon, beside a selected address.
Time and memory per read did not change.

A short selected word of the page's own colour, as "Files" in white on blue on a white
page, can still be garbled. It crosses its rows too few times to be told from the hole of
a letter. A selection inside a region that the caller passes to ReadLine is not taken out.

Rejected on the way:

- Clearing a long run of ink except the pixels that stand out from its commonest luma. It
  took joined letters for a fill, and won 119 words and lost 82.
- The same with a plain row of the fill above and below. The tail of a g or a p fills the
  row below, so most selections were missed.
- Looser limits for a fill. The bar of a large 7, the inside of 國 and the gap between
  two tall letters all passed, which lost up to 577 words. A fill must be at least as
  wide as it is tall, with no more of it within 20 pixels of its sides.

**Search matches (2026-12-26).** On eight pages with a word marked in yellow, 92.4% of
the words on those lines read right. On a dark page the yellow is about as light as the
text, so the words beside a match passed for more of its fill. yomi now measures how much of
that luma is beside a fill, not whether there is any. Close lines also hid the bottom of a
fill, and the page above and below it, behind the letters of the next line. Now 95.7% read
right, and selected words went from 91.1 to 92.8% and from 94.8 to 95.2%. The development
websites won 2 words and lost none, and the 7 characters that the captures had gained where
there is no text are gone.

Rejected: a fill down to two thirds as wide as it is tall, for a match as short as "or". It
read one more word, and 3 more characters where there is no text.

**Gradients are taken out before lines are found (2026-12-26).** "Mountain Weekend Guide"
in bold on a gradient read as "ee ie". The finder takes the longest even run of a row for
the page. On a gradient that can be the white page beside it, which is the colour of the
letters, so the inside of each wide stroke counted as page too. The finder now measures the
frame in blocks of 8 pixels, joins the plain blocks whose lumas change slowly, follows them
behind text, and gives each gradient one luma. It skips a flat page with a shadow on it.

| Words read right | Before | After | On one flat colour |
| --- | --- | --- | --- |
| English headings of 24 to 56 px, nine gradients | 74.5% | 83.3% | 90.2% |
| Eight languages, eight gradients, over 20 px | 72.3% | 81.7% | 86.5% |
| The same, 13 to 18 px | 95.5% | 96.1% | 95.2% |

At 1x the large text gained 8 points and the small text lost 0.8. That loss was chance. On 40
new pages at 1x the small text went from 7,583 to 7,596 of 7,996 words, and the large text
from 3,140 to 3,408 of 3,997. The held-out websites won 25 words and lost 22, so they are level. The development websites won 3 and lost 2. The real
captures read the same characters. Time per read did not change.

Rejected:

- Telling a stroke from the page by the nearest page run in the row. Every limit fixed some
  sizes and broke others, since the bar of a large letter is as long as a piece of the page.
- Taking the gradient out of the reader's crop too. It read English headings better and the
  eight languages slightly worse, 91.1 against 91.3%.
- A higher limit on how flat a page may be. It read 15 fewer characters where the captures
  have no text, but lost 4 more words on the development websites.
- Levelling the blocks at the edge of a gradient, which have some of the page in them. Left
  alone they are a step under the text, and one English line read wrong for it. On the 40
  new pages at both scales 97 lines read better and 91 worse.

**Pieces of a heading that share a letter (2026-12-27).** "Summer sale is on" in 56 px bold read as
"Smmer", "sale", "e is om" and "mmer sa". The heading read whole was right, but the pieces read
surer and stayed. Pieces cut inside a word can be sure, as "Listen without ads" and "ads" are. Two
pieces that overlap by half the height of the shorter one are now taken for a bad cut. The whole
read then stays when its confidence is at least 0.7, the limit for a joined row.

| Headings read exactly | Before | After |
|---|---|---|
| 357 on dark and light pages | 337 | 340 |
| 358 more, scored once | 338 | 344 |

No heading was lost. Of 323 other pages one changed, where "P in 5 minutes" and "HTP" became
"HTTP in 5 minutes". Without the half, "neru Public" on GitHub became "neru Puic", since the badge
beside the name overlaps it by a third.

**A gradient that crosses the page's luma (2026-12-27).** "Bank with confidence" in white on a
gradient from near black to purple read as "lei eee" on a dark page. The gradient ran from luma 23
to 79, and the page was 31. The two joined where they were alike. Most of that area was the page, so
it passed for a flat page with a shadow, and the gradient stayed in. The finder now takes the page's
luma out of such an area and looks for a gradient in the rest. It follows the gradient over the
strip that has the page's luma. A gradient found so has blocks darker and lighter than the page,
and no more than 15% of its box is page.

| Headings read exactly | Before | After |
|---|---|---|
| 357 on dark and light pages | 320 | 329 |
| 359 more, scored once | 315 | 324 |

No heading was lost. The rendered sets and the development websites read the same, and the real
captures lost one false read. CPU time and memory did not change.

Without the limit on the page in its box, the dark parts all over a BBC page passed for a gradient,
and a Hindi label there lost a letter. The page fills 20% of that box, and 0 to 11% of a banner's.
A gradient that only touches the page's luma at one end is still missed, since a shadow does too.

**Marks with round corners (2026-12-26).** White "violet" on a gold mark read as "Wiolet".
A fill had to start at a full-width row, and round corners narrow the first few. yomi now
follows the rows above up to 6 pixels of narrowing, measures the width at the middle row,
and gives the corners the fill's luma. On two dark pages of white words on eight golds,
half of them rounded, 47 of 64 marked words read right before and all 64 do now. On a white
page it stays at 27 of 32, since text of the page's own colour is hard to tell from a hole.

The selected text, the rendered sets and the icon drawings read as before. The development
websites won 2 words and lost 2, and the held-out websites won 10 and lost 5. The real
captures lost 1 character and gained 3 where there is no text. Time per read rose by 1%.

A round fill counts only when its text is within 6 pixels of both ends. Without that, yomi
also took out buttons and selected rows, which read fine. That changed the crops of other
lines on the page, and the rendered sets won 227 words and lost 181.

**A frame reads the same each time (2026-12-27).** A page of eight marked words came back in two
ways, one of them on a third of the reads. The finder looks for fills in bands of rows, all at
once. It found a mark with round corners twice, with lumas 1 or 2 apart, and kept the one whose
band ended first. It now keeps the one further from the page's luma, since the other took its luma
from the blend at a corner, and no other two can tie. Of 184 pages read 6 times each, 1 varied
before and none do now. Headings, marked words and selected text score the same.

**Marks with room and rounder corners (2026-12-26).** Neru's test page has "Violet" in the
page's dark on a gold mark, with 7 pixels of room beside the word, and yomi missed the word.
Five checks each failed some marks, on a page of 300 of them in eight colours:

- The page was looked for 2 pixels past the fill. A round corner blends up to 3.
- A fill's sides were those of its first clean row, which is still in the corner. It ended
  where the mark got wider. The sides now follow the corners out.
- The corners counted as text, and the outermost column had to be mostly fill.
- The feet of letters in the page's luma could end a fill halfway down.
- The page between two marks on a line could pass as a fill. The marks now come first.

The reader also left the corners in when a line's crop is shorter than its mark. Text can now
have 9 pixels of room, not 6. At both scales 500 of 600 marked words read right, from 356. Of the
120 roundest, 96 do, from 35. On lines with two marks, 1,043 of 1,080 words read
right, from 926. Most of the misses left are white words on pale yellow.

No word changed on the 14 development sets. The selected text pages read 2,992 words, from
2,953, and the real captures lost one stray character. The time per read did not change.

Rejected: 10 pixels of room. It read 515 marked words, but took toolbar buttons for marks,
which lost 3 characters on the Finder capture and added 6 strays.

**The tail of an Arabic word joins its word (2026-12-26).** On an Arabic page طيران read right
and then again as ان. The bowl of the ن reaches past the letters before it, so it started a
line of its own. The word's line grows over it only when loose marks join, after
`mergeStacked` has run. Before #67 the reader read such a piece as nothing. On 120 pages of
words that end in ن, 1,440 words came back on 1,530 lines. Folding the piece into the line it
hangs in leaves 1,471, and one fewer word reads right. The Arabic and Hebrew interface set won
2 words, and no other set changed. The real captures lost 1 of 23,463 characters, in a Persian
headline, and gained 3 stray ones, inside pictures.

Rejected:

- Pieces of more than one blob, or as high as the word. They left 1,460 to 1,467 lines, and
  the loosest rule pulled a round icon into the heading beside it.
- Running `mergeStacked` after the loose marks join. It pulled in the same icon.

**Highlights in Chinese and Japanese lines (2026-12-27).** "天气" in white on blue read as "預". The
finder looked for the page 4 pixels past both ends of a fill. A Latin line has a space there. In a
Chinese line the next glyph has started, so real fills failed. A row now also counts when the page
is 1 or 2 pixels past the end and the fill's luma is not 4 pixels past it. White text on a white
page had to cross each row many times, or it could be the hole of a letter. Two Han glyphs do not.
Such a fill now also counts when the page is around it and its own luma is not. Both rules need a
fill 1.5 times as wide as it is high, which few icons are.

| Lines with a highlighted word, scored once | Before | After |
|---|---|---|
| Chinese, of 192 | 22 | 152 |
| Japanese, of 96 | 14 | 70 |
| Chinese with Latin words, of 192 | 158 | 158 |
| Latin, of 288 | 272 | 276 |

One line was lost, where 装 read as 裝. The scores ignore spaces. A highlight with room beside its
text often reads with a space on each side, which Chinese does not have. Selected Chinese phrases
went from 75 to 81% on dark pages and from 65 to 72% on light ones, and no kind of selection or
search match read worse. A highlight whose text touches its edges is often still missed.

Two letters passed for such a fill at first. The m at the end of "Upgrade to Premium" did, so half of
a fill's first and last rows must be one run of its luma. The 口 in 品 did too, as a dark fill with
a light word, and 12 of 320 large headings were lost. A 口 has one gap to a row and the highlighted
words had 2.2 or more, so the fill needs 2.

**Tight highlights on enlarged screens (2026-12-27).** The top of a fill fades in over up to three
rows there. The finder took the luma of the first, a blend, and rejected the fill. When the text
starts right below them no row is both plain and of the fill's own luma. The finder now takes the
place of the fill from its first row and its luma from the commonest of the two rows below. Blurred
text can also reach the sides of a round fill. The finder took such rows for uneven corners and
skipped them, and now counts them in the middle third of the fill.

| Lines with a highlighted word, scored once on captures | Before | After |
|---|---|---|
| Latin, of 144 | 98 | 117 |
| Chinese, of 96 | 42 | 48 |
| Japanese, of 48 | 26 | 28 |
| Chinese with Latin words, of 96 | 61 | 75 |

Ten lines were lost of 384. Of 768 words on tags 12 were won and one lost, and of 40,636 ordinary
words 4 were won and one lost. Sharp frames read the same. Counting the middle rows in sharp frames
too found some buttons and changed the lines beside them, so it is for enlarged frames only.

**Highlights on enlarged screens (2026-12-27).** macOS hands over a 1x screen doubled to 2x, with
every edge blended over a few pixels. The finder allows one blended pixel at the side of a fill, so
it found few there and the highlighted words were lost. It now allows two in an enlarged frame.

Along a row macOS gives each pixel 3/4 of the nearest one drawn and 1/4 of the next. Both pixels of
one drawn then give its value, each with the pixel past it, and the finder counts the places where
the two values differ. No more than one place in 1000 may. All of 387 enlarged frames passed, and none of
228 sharp pages or 474 real captures. The check takes 0.7 ms on an enlarged frame of 2560 by 1600.

The scores are from captures that macOS enlarged.

| Lines with a highlighted word, scored once | Before | After |
|---|---|---|
| Latin, of 144 | 25 | 116 |
| Chinese, of 96 | 12 | 39 |
| Japanese, of 48 | 3 | 17 |
| Chinese with Latin words, of 96 | 12 | 65 |

Two of those lines were lost. Of 768 words on tags and buttons 646 read right before and 696 after,
with 17 lost. On the rendered sets and the development websites 5 words were won and 5 lost of
40,636. Sharp frames read the same.

Undoing the enlargement was tried and not adopted. It works on frames doubled by the rule above.
macOS moves the rows a little too, by a part of a pixel that changes down the page, and on its
captures the reader lost 101 words of 6,326 in one Latin set.

**Fills with small round corners (2026-12-27).** "Every Quality was on time" with Quality highlighted
lost the word. The corner narrowed only the first rows of the fill, too few to count as round, so
the finder kept the width of the first row. The rows below were wider and passed for another fill.
A fill whose first row has blended ends now grows with its corners. Its two sides may grow unevenly
on one row, as they do when it starts between two pixels, but by no more than a pixel in all.

| Lines with a highlighted word, scored once | Before | After |
|---|---|---|
| Latin, of 288 | 272 | 280 |
| Chinese, of 192 | 140 | 166 |
| Japanese, of 96 | 81 | 86 |
| Chinese with Latin words, of 192 | 172 | 172 |

One line was lost. Of 326 other pages one changed, where small tags on Yahoo Japan read as other
noise.

A grown fill must have its text close to both ends and be 1.5 times as wide as it is high, as one
with round corners must. Without that, square parts of 里 and of a Tamil letter passed for fills.
Buttons did too, and taking those out changed the crops of the other lines on their pages. The
rendered sets then won 248 words and lost 210, against none now.

**No spaces around a highlight in Chinese and Japanese (2026-12-27).** "请先打开天气再继续" with 天气
highlighted read as "请先打开 天气 再继续". The recognizer read the room inside the highlight as a
space. Two words of Han or kana are now joined when only the side of a fill is between them. The
room outside the fill must be under an eighth of its height, since a space in the text is there. A
full-width comma or full stop is blank for half its width, so beside one the limit is half.

| Lines with a highlighted word, exact with their spaces | Before | After |
|---|---|---|
| Chinese, of 192 | 37 | 152 |
| Japanese, of 96 | 11 | 66 |
| Chinese with Latin words, of 192 | 155 | 155 |
| Latin, of 288 | 276 | 276 |

A first rule took the whole gap, not the room outside the fill. It also joined "使用 设置 打开项目",
which has spaces in the text, and lost 28 of 192 mixed lines on the tuning set.

**Not adopted: looser limits for long fills (2026-12-26).** Chinese text is dense and has
no spaces, so the text beside a selection hides the page past that end of it, and yomi can
miss the fill. A limit of 55% of the ends, not 70%, and 35% of the pixels, not 40%, for
fills five times as wide as they are tall read more. Selected Chinese phrases read exactly
went from 62 to 68% on dark pages and from 57 to 67% on light ones. The rendered sets, the
development websites and the real captures did not change, but the held-out websites won 4
words and lost 18.

**Not adopted: a vote on the height of capitals (2026-12-26).** A line whose letters are
all of one height takes them as lowercase or capitals from the nearest line with two
heights, so one line can change the crops of a whole page. Letting every line on the page
vote read 46 more words of 3,000 on pages of short labels. It won 565 words and lost 528
on the development sets, and the real captures lost 9 characters.

**Not adopted: joining a word by its headline or baseline bar (2026-12-23).**
The headline of a bold Hindi word is as long and even as a rule, so the row
pass clears it, and the line can lose the marks above it. Finding such bars
again and joining the pieces they touch gained 13 characters on the real
captures, all in Hindi, Arabic and Persian. On rendered buttons Hindi labels
rose from 62 to 65 of 70 while Bengali ones fell from 27 to 25 of 40, and the
Indic sets stayed flat. That is too little for 160 lines of code. Marking the
bars as ink instead makes each word one tall blob, whose crop is too large. It
lost 0.1 points of open Indic text.

**Not adopted: a second pass on a smaller frame for large type (2026-12-23).**
Detectors with an image pyramid find large type on a shrunken frame. Finding
lines again at half and quarter size picked up headlines over 48 px, but it
also joined rows of ordinary text into one large line. The development sites
won 6 words and lost 14. Captures of real Mac apps fell from 80.3% to 79.2%,
and one page from 98% to 73%.

**Not adopted: dropping lines the recognizer is unsure of (2026-12-23).**
PaddleOCR drops a line whose mean probability is under 0.5. In captures of real
Mac apps that removed 5% of the characters read where there is no text, but
also a label. On the interface set it removed an OK button. A garbled label
still marks where to click. yomi returns a confidence for each word, so a
program that wants only sure text can filter on it.

## Preparing lines

**The background is the busiest band of lumas (2026-11-22).** The median of
the crop's border took a button's fill for text when the crop ran past the
button. The commonest luma took the text for background on a gradient. The
busiest band of 17 levels, then its commonest luma, handles both.

**A label is read on its own fill (2026-12-26).** A crop runs a little past its text.
Around a tag with a thin border it took in the border, and "Display" read as "[Display]".
Around selected text or a small filled tag it took in the page, which covered more of the
crop than the fill did. The page then counted as the background, and the text came out
dark on a white block. yomi now looks for an edge above, below, left and right of the text,
each at most the text's height away, with about one luma past all of them. When it finds
all four, everything past them is background.

The test is 12 pages in WebKit of short labels in 35 interface styles, in four languages,
light and dark. Words read right, of all styles, went from 64.5% to 71.6%:

| | English | Chinese | Korean | Russian |
| --- | --- | --- | --- | --- |
| Thin square border | 35 to 93% | 25 to 91% | 13 to 93% | 32 to 100% |
| Thin round border | 18 to 85% | 62 to 83% | 40 to 81% | 15 to 100% |
| Selected text | 23 to 88% | 0 to 70% | 11 to 76% | 38 to 80% |
| Bold white on a red tag | 61 to 100% | 45 to 79% | 33 to 100% | 69 to 92% |

The rendered sets and the development websites won 6 words and lost none. The held-out
sets won 7 and lost none. The real captures read the same. CPU time rose by 0.7%, and the
search allocates nothing. English text filled with a gradient fell from 86 to 82%.

An icon can also be a box with a mark in it. On 216 drawings of 12 such icons, wider than
tall, yomi read 38 marks as characters before and 50 now. It was 72 before a fill's content
had to be half its height.

Rejected: a fill with no clear margin inside its top and bottom. Heavy letters cover more
than their background does, so they passed for a fill, and extra bold Chinese fell from 66
to 16%. A fill about as wide as it is tall let a square icon read as I. Refusing one whose
content touches both sides cost selected text 19 points in English and 24 in Korean, and
removed no more icons. A badge or a key inside a longer line is not found.

**Arabic ي and ك settle on the page's word endings (2026-11-22).** They draw
like Persian ی and ک at the start and middle of a word, and the recognizer
often chose the Persian letter. Arabic interface text rose about 2 points.

**A final ی on an Arabic page is ى (2026-12-25).** The two draw the same at the end of a
word, and the rule above left that letter as it was read. On 15 pages of common Arabic
words in five Mac fonts, 20 of 4,700 reads were wrong only in it, and all 20 are now
right. No word changed on any development set, in the real captures or in the held-out
sets. The Persian name فارسی, as in a list of languages, already read with ى there.

**Not adopted: training the right-to-left model on moved crops (2026-12-25).** yomi reads
Arabic worse than Vision does in Arial, Times New Roman and Geeza Pro. On pages of common
words at 12 to 17 px it reads 2,202 / 2,377 of 2,773 Arabic and Persian words in those
fonts. A small move of the crop's top and bottom edges changes the read of 65 to 70% of
lines in Arial and Times. It changes 52% in Amiri, a font the model trained on.

The model was fine-tuned for 4,000 steps on its old lines and 500,000 short labels. The
labels had those edges moved at random, and most were in seven traditional Naskh fonts. On
the old lines a second loss held it to the shipped model's scores. The pages rose to 2,219
/ 2,393, about 0.6 points.

The development sets won 32 words and lost 21, but Persian open-font text won 1 and lost
6. Averages with the shipped weights, at 25, 50 and 75%, gained less and also lost Persian
words. The rule written before the run allowed no set to lose more words than it won.

Reading each line from seven crops and taking a vote gained 6 points in those fonts. It
would read about two thirds of their lines seven times, since the model is unsure of them.

**The Persian ending هٔ is spelled as two characters (2026-12-25).** Persian text spells
it as ه and a hamza above, U+0654. Firefox's Persian strings have it 26 times and four
Persian string files of Mac apps 152 times. None has the one letter ۀ. The recognizer
reads ۀ, so none of the 26 words matched at either scale. Now ۀ comes back as the two
characters, which share its box.

In small type the recognizer also reads the ending as the Arabic ة. On a page that
settles on Persian letters, a final ة is now هٔ. Words with the article ال stay, since
a Persian page can list العربية among its languages. A page of under 30 words is too
short to tell Persian from Urdu, so there ة stays too.

Of 52 reads of those words 47 are now right, up from none. No other word changed on any
development set, in the real captures or in the held-out sets.

**Neighbouring lines are blanked (2026-11-25).** The bottom of the line above
and the top of the one below, inside a tight crop, made the recognizer
misread the line. Held-out websites reached 88.4%.

**The background under each pixel (2026-11-26).** Arabic Wikipedia sets
headings in white on a grey bar that fades into the page, so the whole bar
read as ink. The crop is now opened or closed by a rectangle half its height
and twice as wide, which no stroke or icon can hold. Stray characters on the
live captures fell from 341 to 279. Rejected: a square element, which fits
inside icons and left outlines that read as letters.

**Fractional frames keep their ringing out of the background (2026-11-26).**
A scaled display is downsampled with a filter that leaves a halo beside every
stroke, and the opening moved a whole line's background by it. Arabic and
Hebrew at 1.25 to 1.75x fell from 85% to 67% before anyone noticed, since
every benchmark then read whole scales. Fractional frames now count a
background up to 32 levels past the crop's own, away from the ink, as the
crop's own. At whole scales that added 25 to 50 stray characters, so it
applies to fractional frames only.

**Not adopted: a second read by colour (2026-11-26).** Text that differs
from its ground in colour more than in brightness, such as blue on grey,
is invisible in luma. Reading each frame a second time with each pixel at its
brightest channel gained 0.1 to 0.4 points of recall for 35% more CPU, and the
gain came from reading lines twice, not from colour. The finder now looks for such
lines alone, as Finding lines says.

**A plain background is found without a window (2026-12-27).** v0.1.6 runs 5.2% more CPU
instructions than v0.1.5 over the 28 real windows. The smallest or largest pixel in a
window around every pixel is the costliest step of preparing a crop, and on a plain
background it gives one luma everywhere. Prepare now checks three rows of the crop for
that, which covers 40% of the pixels it prepares. Bilinear also reads each row of the crop
across once. A read runs 2.1% fewer instructions, and 622 frames read the same to the last
bit of every confidence and box.

## Training

**Synthetic lines from open fonts (2026-11-21).** Every training line is
rendered from open fonts and open word lists, so anyone can rebuild the set
and the weights can ship under MIT. No system or app fonts, and the Mac's own
interface strings only ever score.

**Rendered pages (2026-11-25).** Single lines never taught the models
headlines, text over pictures or crowded layouts. Web-like pages, cut into
lines by yomi's own line finder and labelled from the page's text, became
about a sixth of each fine-tune. Western, CJK, the router, Southeast Asian,
Caucasian and Indic adopted them. Rejected: page fine-tunes of the
right-to-left model (Arabic interface text fell about a point each time), a
second CJK round (flat), and routers that broke the routing tests.

**Hindi interface weights (2026-11-26).** Hindi's gap to Vision was one-letter
misreads, such as ड read as ङ. Fine-tuning on Devanagari interface sans at
the weights interfaces use took Hindi from 90.6 / 90.0% to 90.2 / 91.0% and
fixed most of that swap. Rejected: oversampling words with the confused
letters, which made both scales worse, and drawing training words without
the usual bias toward frequent ones, so rare conjuncts such as the half ग of
सेटिंग्स appear more. That read सेटिंग्स but broke other words, and Hindi at
2x fell from 91.0 to 89.1%.

**CJK punctuation (2026-11-27).** Simplified Chinese trailed PaddleOCR by
three points, and most of it was curly quotes read as straight ones, which
training drew far less often. A fine-tune from the shipped model with extra
lines at twice the punctuation, nearly all of it CJK forms, took open CJK
from 98.2 / 98.5% to 98.4 / 98.6% and Korean on the open set from 96.8 / 97.3%
to 97.3 / 97.9%, with held-out website recall up 0.1 / 0.3 points and every
other set unchanged. It fixed only 15 of the 108 quote swaps, and Japanese ブ
read as プ did not move.

The quotes were a rendering difference, not a frequency one. macOS sets curly
quotes in Chinese text with Latin metrics, narrow and tight against the Han,
while Noto Sans SC, the main Simplified Chinese training font, draws them
full width. Training now sets the curly quotes of half its CJK lines in a
Latin font. A second round with such lines took interface CJK from 97.0 /
97.1% to 97.2 / 97.4% and Simplified Chinese from 96.1% to 97.0% at 2x, and
curly quotes read as straight ones fell from 93 to 27.

**Traditional Chinese faces (2026-11-29).** Training drew Traditional
Chinese mostly in Noto Sans TC. It read 97% in the system font but worse in
the other faces of Taiwan and Hong Kong. The Mac's Traditional interface
strings read 76.7 / 82.7% in Kaiti TC and 93.4 / 94.1% in Songti TC.
Training now also renders twelve open Traditional faces in Ming, older Hei,
Kai, rounded and Fangsong styles, from `fonts/cjk-hant`. A fine-tune from the
shipped model with 200,000 Traditional lines in those faces took Kaiti TC to
84.1 / 90.1% and raised every other Traditional face 0.1 to 0.6 points.
Interface CJK went from 97.2 / 97.4% to 97.3 / 97.6%, and every other set and
the held-out websites stayed the same. A first round with twice those lines
read Kaiti TC a point better but cost Korean interface text 0.4 points at 2x.

**Not adopted: Japanese curly quotes and the ⋯ ellipsis (2026-11-27).**
Apple's Japanese interfaces quote names with curly marks, which Japanese
training lines never drew, and its Traditional Chinese ones set the ellipsis
as ⋯. A third round with both took interface CJK to 97.4 / 97.5% and cut
Japanese quote swaps from 43 to 26, but the open CJK set read 11 characters
worse at 2x, most of them Korean, and the ⋯ misreads did not move.

**Not adopted: tighter crops below the baseline (2026-11-27).** Japanese ブ
read as プ flips with a pixel or two of vertical crop and with the line's
width, so it is a close call for the recognizer, not a framing mismatch:
training lines sit at the same ink height as the line finder's crops.
Cutting the padding below the baseline from 0.85 to 0.6 x-heights took
interface CJK to 97.5 / 97.8% but cost Western 0.7 points, Thai 0.9 to 1.0
and Korean on the open set 0.5 to 1.1.

**Not adopted: small CJK lines on dark backgrounds (2026-12-16).** Real
Chinese Mac windows misread look-alikes, such as 载 as 載 and 稿 as 痛, and
nearly all their misses on the interface set were on dark pages. Most of
those in the windows turned out to be crops, which the Han crop fixed. A round with 200,000 extra lines at 10 to 16 px, six in ten of them
light on dark and with thinner strokes than usual, took Kaiti TC from 84.1 /
90.1% to 86.8 / 91.8% and interface CJK up 18 / 5 characters. But Korean
interface text fell 0.4 / 0.2 points, held-out websites gained 4% more stray
words, and the real windows read worse (Traditional labels 98 to 96 of 104,
Simplified 94 to 93 of 105). 桌面 became 氣面 in four apps, and of the
look-alikes it aimed at only 稿 was fixed.

**Not adopted: Korean sentence endings (2026-12-23).** Two thirds of the Korean full
stops in training follow a space, which Korean never writes, and under 1 in 200
Korean lines end in a tight one. A round of 3,000 steps added 150,000 Korean lines
with the marks set tight, a third of them ending as a sentence. On rendered Korean
lines that hold a full stop it read the stop in 665 of 672, up from 656. The shipped
model misses 13 stops and commas on the Korean Wikipedia window, and the new one read
4 of them. It lost one clickable label there.

Korean words did not gain. Interface text won 9 and lost 8 over both scales, and
open-font text won 11 and lost 15. Chinese interface text won 52 and lost 66. The
Chinese Wikipedia window fell from 525 to 515 of 615 characters, and its title
光學字元辨識 read as 光學字元辦識. The real windows together lost 10 characters and gained 33
strays.

**Not adopted: Arabic interface fonts (2026-11-26).** A fine-tune on Arabic
interface sans left Arabic interface text flat and did not fix ح read as ج
in Safari's Arabic font.

**Right-to-left lines in the finder's own crops (2026-12-23).** Training lines
were cropped by their font's height plus a margin. The line finder sizes a crop
by the ink, so the crop of a short word of low letters was tighter than those of
the training lines. The `rtl-tight` family renders one to three words in the finder's crop.

The shipped model was fine-tuned on it in three rounds of 4,000 steps, beside the
rtl and Urdu lines. The rounds added 200,000, 200,000 and 300,000 tight lines, the
last with more Persian. The weights that ship are the mean of the second and third
rounds. The third alone read fewer words that end in د.

At 1x / 2x interface text rose from 95.0 / 95.1% to 95.4 / 95.8% of characters,
open-font text from 94.2 / 94.4% to 94.6 / 94.8% and the held-out words from 90.9
/ 91.1% to 92.9 / 93.5%. Most of the held-out gain is Urdu. By whole words, Arabic
interface text rose from 84.2 / 86.6% to 87.0 / 88.6%, above Vision's 81.6 / 87.3%.
In Geeza Pro menus 350 of 480 labels read exactly, up from 309. The rounds were
compared on those menus and on 36 Persian words at six sizes. The four right-to-left windows of the real captures
gained 10 characters. The held-out websites won and lost no word. CPU time is
within 3%, and the weights are the same size.

Some words the old model read are lost. Open-font text won 59 / 49 words and lost
36 / 34. Strays rose by up to 10 on each rendered set and by 16 / 18 on the
held-out websites, which have about 12,300. The BBC Arabic window lost one
character. The Persian test menu has دانلود in light, dark and bold. The old model
read all three, and the new one reads one, so the test now asks for one. Over six
sizes the new model reads it 11 times in 18, up from 7.

The gain comes from the tight lines. The first round without them won 26 open-font
words, lost 67, and lost 27 characters on the real captures.

A label whose own crop is at least 1.1 times as tall as its row's crop is now read
from the row's crop too. The finder had taken the whole height of a bold دانلود
for a lowercase letter and cut a crop almost three times as tall. With the
second round's weights that read 7 more menu labels and 7 more open-font words, and
lost none. The old weights gained nothing from it in the menus.

On the 180 Urdu pages of the Urdu letter rule, 4,782 of 8,148 words read right, up
from 3,537. The rule now removes the Urdu letters from none of the pages, down
from 3.

Rejected: the mean of the old weights and the second round's, at 60, 75 and 90%
of the new. It lost fewer words and gained fewer.

**Fine-tuning from the shipped models (2026-11-26).** The checkpoints behind
the shipped models were never published. `train.py --init` now loads an
exported model directly, rebuilding the network from its weights with the
folded batch norms frozen, so anyone can fine-tune what ships.

**Lao with curved stems (2026-12-24).** The Lao font macOS uses, Lao Sangam MN, has curved
stems. The old model read 6 or 7 of 63 າ in it, and all 63 in the open fonts, which have
straight stems. The new model reads 31 to 35 in Lao Sangam MN. We found no open font with
curved stems, so `bend.py` bends the outlines of four open Lao families. Apple's fonts stay
out of training and are only the test.

The `sea-tight` family draws the bent fonts, seven more open Lao and Khmer fonts, and the
older ones, all in the line finder's crops. The run trained on 120,000 of its lines, counted
twice, with the `sea` family's 600,000 and 105,000 from pages. It took 4,000 steps from the
old model. The new model is 75% of that run and 25% of the old one.

Characters read at 2x in the Mac's fonts, with the new line finding in both columns:

| | Old model | New model |
| :- | :- | :- |
| Lao | 81.3% | 90.4% |
| Burmese | 82.3% | 83.0% |
| Khmer | 83.9% | 84.0% |

In held-out serif fonts Lao went from 84.8 to 91.9% at 1x. The Southeast Asian evaluation
sets won 357 words and lost 197. Thai is up 0.1 points on the interface set. The real
captures gained 12 characters. The other scripts and the held-out websites read the same with
either model, and the model is the same size.

Rejected: the run by itself, and half of each model. They made 3 and 21 more mistakes over
the development sets.

## Evaluation

**Wrapped sentences count line by line (2026-11-22).** The answer keys
dropped any word that wrapped, which in CJK and Thai is a whole sentence, so
a quarter of the CJK text went unscored.

**Each character scores at the box yomi gives it (2026-11-26).** The scorers
split a word's box evenly across its characters, while Neru places them at
yomi's own character boxes. Most of what looked like misreads on Chinese
Wikipedia was that.

**CJK and Thai score each character where it sits (2026-11-26).** The
character scorer grouped ground-truth words into whole rows and charged each
read word to the row its centre fell in. Where a layout's rows ran into each
other, as a sidebar item that wraps beside a heading, a correct word counted
against the wrong row. Characters now go to the ground-truth word their box
sits in, as on the websites. Japanese on the open set went from 90.7% to
98.7%, and yomi went from 1.4 points behind Vision on open CJK to 3 ahead.

**An open evaluation set (2026-11-26).** Every set was built on a Mac from
Apple's strings and fonts, so nobody else could score a model. The open set
draws on Firefox's translations (MPL-2.0) in held-out open fonts, renders in
headless Chromium on any platform, and is published so everyone scores the
same pixels.

## Open problems

- Arabic trails Vision by 4 to 8 points on the open set.
- Arabic words with two or more vowel signs mostly misread, even with
  `models/rtlmarks`.
- Short Persian labels still misread often, as دانلود does at some sizes.
- Lao in Lao Sangam MN, the font macOS draws it in, reads 90% of characters. It
  still loses about half of the letter າ. Dhyana and Souliyo read 95 to 97%.
- Burmese at 22 px and above reads far worse than at 12 to 17 px.
- In a small window of Burmese, or of Thai in a font without loops, the router may
  not find the script, and then no line reads in it. This happened in 16 of 240
  Burmese windows and 8 of 240 Thai ones.
- Hindi trails Vision by 1.4 to 1.9 points, mostly इ after a vowel sign read
  as another letter.
- Serif faces of the Indic and Southeast Asian scripts read far worse than
  sans, since training renders no serifs there.
- Text inside pictures goes unread.
