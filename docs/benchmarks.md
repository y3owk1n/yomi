# Benchmarks

How yomi compares with the OCR each platform ships, and with PaddleOCR. yomi,
Vision, PaddleOCR, tesseract and Windows.Media.Ocr were run again on an idle
host on 2026-12-13. Each read the same text in the same boxes as in its last
run (yomi's on 2026-11-29, the others' on 2026-11-22), so only their timings
changed. The live captures were taken again the same day from the same apps
and pages, so their numbers moved with what the pages showed. yomi's Arabic,
Hebrew, Persian and Urdu rows under macOS were run again on 2026-12-23, with new
right-to-left weights. The Linux, Windows and fractional scale tables still show
the old ones. Results read as 1x / 2x.

## The sets

| Set | What it is | Who can run it |
| :-- | :--------- | :------------- |
| Open set | 127 interface pages in 42 languages, from Firefox's translations, drawn in fonts training never saw | anyone, on any platform |
| UI sets (`ui-*`) | Pages of the Mac's own interface strings in Apple's fonts, 11 to 16 px, light and dark | a Mac, not published |
| Held-out sets (`ho-*`) | Training-style lines from the fifth of each word list training never saw, in held-out fonts | a Mac |
| Code, Linux, layouts | English code and prose, the same rendered on Linux, and 11 app scenes (mail, chat, editor, Finder, settings, tables, a dashboard, an article) | a Mac |
| Websites | 43 development sites and 77 held out from all development, rendered at 1x and 2x | a Mac |
| Live captures | 28 captures of apps and web pages in 15 languages, scored against each element's accessibility text | private |

Western, right-to-left and Indic text is scored per word: a word counts when
a read word with exactly its text sits inside its box. CJK and Southeast Asian
scripts are scored per character: each character read goes to the
ground-truth word its box sits in, and each word scores by edit distance.
yomi gives a box per character. An engine that gives only word boxes gets an
even share of the word's box per character, so a box that spans two rows
costs it, as it would cost Neru's hints and cursor. Both sides are
NFKC-normalized, so full-width and ASCII punctuation count as the same. A
sentence that wraps counts line by line.

## On macOS

### Interface text, against Vision and PaddleOCR

| Set | yomi | Vision accurate | PaddleOCR |
| :-- | :--- | :-------------- | :-------- |
| Western, 17 languages | **95.4% / 95.8%** | 86.3% / 86.3% | 85.9% / 86.8% |
| CJK | 97.3% / 97.6% | 92.6% / 92.4% | **98.4% / 98.8%** |
| Arabic | **87.0% / 88.6%** | 81.6% / 87.3% | 64.1% / 78.9% |
| Hebrew | **87.4% / 87.9%** | 2.2% / 2.3% | no recognizer |
| Hindi | 90.2% / 91.0% | **92.1% / 92.4%** | 83.1% / 86.7% |
| Thai | **98.1% / 98.1%** | 93.3% / 92.6% | 97.1% / 92.7% |
| Lao, Khmer, Myanmar, held out, 1x | **92.3%, 91.3%, 91.1%** | 21.8%, 26.8%, 7.1% | no recognizer |
| Georgian, Armenian, Amharic, held out, 1x | **93.7%, 84.4%, 79.3%** | 15.2%, 12.4%, 19.9% | no recognizer |
| Bengali, Tamil, Telugu, held out, 1x | **82.3%, 71.7%, 71.3%** | 18.8%, 12.5%, 15.4% | not run |
| App layouts, 11 scenes | **94.5% / 94.9%** | 90.2% / 92.4% | not run |
| Code | **99.0% / 98.9%** | 97.2% / 96.9% | not run |

Vision accurate takes 71 to 563 ms a page on these sets and PaddleOCR 1.2 to
3.8 s, where yomi takes 14 to 52 ms. Vision's fast mode, which Neru's hints
used, reads Western interface text at 37% / 57% and the other scripts at
3 to 8%.

### The open set, against Vision

| Text | yomi | Vision accurate |
| :--- | :--- | :-------------- |
| 17 Western languages | **98.2% / 98.5%** | 89.6% / 90.2% |
| Chinese, Japanese, Korean | **98.4% / 98.6%** | 95.3% / 95.2% |
| Arabic | 78.2% / 78.3% | **82.6% / 86.3%** |
| Hebrew, Persian, Urdu, 1x | **93.2%, 71.4%, 82.9%** | 0.8%, 33.8%, 21.0% |
| Hindi, Marathi, Nepali, 1x | **89.7%, 93.8%, 86.7%** | 89.2%, 92.9%, 85.5% |
| Eight other Indic scripts | **48% to 83%** | 0% to 5% |
| Thai | **98.4% / 98.8%** | 96.7% / 96.2% |
| Lao, Khmer, Myanmar, 1x | **96.4%, 80.4%, 57.2%** | 3.3%, 1.3%, 0.2% |
| Georgian, Armenian, 1x | **96.1%, 78.1%** | 1.7%, 0.7% |

The held-out fonts for Bengali, Tamil, Telugu, Kannada, Malayalam, Sinhala,
Lao, Khmer and Myanmar are serifs, a style training does not render. Those
scripts score lowest.

### Websites and live captures

| | yomi | Vision accurate |
| :- | :--- | :-------------- |
| Held-out websites: share of Vision's text yomi also reads | 91.0% / 91.0% | |
| Held-out websites: the pages' own text | **82.2% / 82.6%** | 81.5% / 81.3% |
| Held-out websites: time per page | **22 to 24 ms** | 111 to 116 ms |
| Live captures, all 28 | **80.3%** | 67.1% |
| Live captures in scripts Vision reads, 23 | 83.1% | **83.4%** |
| Live captures in Bengali, Tamil, Hebrew, Georgian, Armenian | **72.9%** | 0.9% |

Most of what Vision reads on websites and yomi does not is text inside
pictures, text dimmed behind a cookie or sign-in dialog, and text a few
pixels tall.

### Through Neru

The 28 live captures read through Neru's own path, as its hints and vim mode
use the text. Neru without yomi reads with Vision, fast for hints and
accurate for vim.

| | Neru with Vision | Neru with yomi |
| :- | :--------------- | :------------- |
| Characters of the accessibility text read | 67.1% | **80.2%** |
| Clickable elements whose text was read | 30.3% | **48.3%** |
| Vim cursor at the right character | 66.9% | **86.5%** |
| Stray reads away from text, and on pictures | **133**, 80 | 172, **63** |
| Time per vim read, median | 592 ms | **38 to 42 ms** |

## On Linux, against tesseract

The same pages in a Linux VM. tesseract runs as Neru ran it, LSTM only and
sparse text, with each page's own language data, its best case. Both were
timed on 2026-12-13 in an idle VM on an idle host, each engine in a run of its
own. yomi's output there matched the Mac's word for word on every page.

| Set | yomi | tesseract | Time per page, yomi / tesseract |
| :-- | :--- | :-------- | :------------------------------ |
| English, 1x | **99.0%** | 93.0% | 23 / 299 ms |
| Western | **95.4% / 95.8%** | 85.9% / 91.0% | 26 to 28 / 575 to 839 ms |
| CJK | **97.3% / 97.6%** | 82.2% / 85.4% | 90 to 94 / 3,394 to 4,269 ms |
| Right-to-left | **84.0% / 85.6%** | 65.2% / 77.9% | 43 to 45 / 606 to 809 ms |
| Thai | **98.1% / 98.1%** | 90.6% / 92.1% | 73 / 2,585 to 3,353 ms |
| Hindi | **90.2% / 91.0%** | 85.0% / 90.6% | 48 to 52 / 824 to 1,147 ms |
| App layouts, stray words | **48 / 57** | 114 / 105 | 26 to 28 / 194 to 347 ms |

## On Windows, against Windows.Media.Ocr

The same pages in a Windows 11 arm64 VM, Windows.Media.Ocr with each page's
own language pack, its best case. Windows has no pack for Hebrew, Ukrainian
or Vietnamese, so those pages are left out. Both were timed in an idle VM on
an idle host, taking turns over three rounds, and the times are the median
round. yomi's output matched the Mac's word for word.

| Set | yomi | Windows.Media.Ocr | Time per page at 2x, yomi / Windows |
| :-- | :--- | :---------------- | :---------------------------------- |
| Code | **99.0% / 98.9%** | 88.9% / 98.1% | 26 / 56 ms |
| Western, 15 languages | **95.8% / 96.1%** | 86.8% / 93.5% | 29 / 66 ms |
| CJK | **97.3% / 97.6%** | 88.6% / 95.9% | 164 / 244 ms |
| Arabic | **81.8%** / 84.5% | 54.9% / **85.3%** | 72 / 460 ms |
| App layouts, stray words | **48 / 57** | 70 / 96 | 29 / 55 ms |

At 1x yomi is also the faster on every set but app layouts, which
Windows.Media.Ocr reads in 23 ms a page against 27.

## Fractional scales

Displays scaled to 125%, 150% or 175% draw text at 1.25, 1.5 or 1.75 pixels
per point. These pages are the 2x pages downsampled with a Lanczos filter,
as macOS and GNOME downsample a scaled display, and read at their own scale.

| Set | 1x / 2x | 1.25x | 1.5x | 1.75x |
| :-- | :------ | :---- | :--- | :---- |
| Western | 95.4% / 95.8% | 95.3% | 95.5% | 95.5% |
| CJK | 97.3% / 97.6% | 96.7% | 97.4% | 97.2% |
| Right-to-left | 84.0% / 85.6% | 85.0% | 85.0% | 85.9% |
| Hindi | 90.2% / 91.0% | 90.9% | 92.0% | 89.6% |
| Thai | 98.1% / 98.1% | 98.1% | 98.1% | 98.1% |
| Code | 99.0% / 98.9% | 98.4% | 99.1% | 98.9% |
| App layouts | 94.5% / 94.9% | 94.3% | 94.7% | 94.2% |

## Speed on x86 and arm64

CI's `bench` job reads five frames with every recognizer and the router on
GitHub's hosted runners, on all of each runner's cores. Median of five, in
ms per frame, measured 2026-12-13. The Zen 3 runner was a Windows one and the
Zen 5 runner a Linux one.

| Frame | Apple M1, 3 vCPU | Linux arm64, 4 vCPU | EPYC 7763 (Zen 3), 4 vCPU | EPYC 9V45 (Zen 5), 4 vCPU |
| :---- | ---: | ---: | ---: | ---: |
| 1080p window, 11 pt | 29 | 15 | 23 | 16 |
| 4K window, 11 pt | 83 | 63 | 87 | 70 |
| Thai, dense, 2x | 26 | 22 | 19 | 15 |
| Myanmar, dense, 2x | 15 | 9 | 11 | 7 |
| Korean, 1x | 10 | 9 | 7 | 5 |

## Size

The weights ship as half floats. The six family recognizers, the italic
one and the router come to 7.6 MB, and each package is 0.1 to 3.6 MB. Half precision reads every set
within 0.2 points of float32.

## Where yomi is behind

- **Arabic** trails Vision by 4 to 8 points on the open set.
- **App layouts on Windows at 1x** read in 27 ms a page, where
  Windows.Media.Ocr takes 23.
- **Hindi** trails Vision by 1.4 to 1.9 points.
- **CJK** trails PaddleOCR by 1.1 to 1.2 points on interface text, most of
  it Simplified Chinese (97% against 99%). Japanese reads ブ as プ at small
  sizes.
- **Traditional Chinese in the Mac's older faces** reads 90% to 93% in LiHei
  Pro, Heiti TC, Apple LiGothic and LiSong Pro, and 84% / 90% in Kaiti TC,
  against 97% in the system font.
- **Live pages in scripts Vision reads** average 0.3 points behind, worst on
  apple.com and Arabic Wikipedia, 5 points each.
- **Armenian and Amharic** read 79% to 84%, and Kannada, Telugu, Tamil,
  Malayalam and Sinhala 55% to 77% at 1x. Urdu in Nastaliq reads about 37%.

## Run them yourself

Anyone can score the open set:

```sh
cd train
uv run python fetch_evals.py           # downloads the open set into data/
./evalall.sh mine ../bin/yomi          # scores every set in data/
```

On a Mac, `evalgen.py` and `render.swift` build the UI, held-out, code,
Linux and layout sets from the Mac's own strings. `vision.swift`,
`paddle.py`, `tesseract.c` and `winocr.ps1` read the pages with each engine,
and `pagescore.py` scores every run the same way. `urlrender.swift` renders
the sites in `urls-dev.txt` and `urls-heldout.txt`, and `webscore.py` scores
them. [Training](training.md) covers the pipeline.
