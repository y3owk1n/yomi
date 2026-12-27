# Guide

yomi is a Go library. You give it a screen capture and the scale it was
taken at, and it gives back the capture's lines, each line's words, and a box
for every word and every character.

## Install

```sh
go get github.com/y3owk1n/yomi
```

yomi needs Go 1.27 or later. It has no cgo and no dependencies outside the
standard library, so it builds for every target Go supports with
`CGO_ENABLED=0`. The models are Go packages with their weights embedded, and
nothing downloads at build or run time.

## Read a frame

```go
m, err := western.Model() // github.com/y3owk1n/yomi/models/western
if err != nil {
	return err
}
e := yomi.New(m)

lines, err := e.Read(ctx, frame, 2)
if err != nil {
	return err // only ever ctx's error
}
for _, l := range lines {
	for _, w := range l.Words {
		fmt.Println(w.Text, w.Box, w.Confidence)
	}
}
```

`frame` is an `*image.RGBA`. `png.Decode` returns one for some files and an
`*image.NRGBA` or another type for others. Convert any `image.Image` with
`draw.Draw`, as `ExampleEngine_Read` in `example_test.go` does. A sub-image
from `SubImage` works too, and its boxes come back relative to its own
top-left corner.

## Choose models

Each script family is its own package, and a program links only the
packages it imports.

| Package | Scripts | Size |
| :------ | :------ | ---: |
| `models/western` | Latin with European, Turkish and Vietnamese letters, Cyrillic, Greek | 0.5 MB |
| `models/cjk` | Simplified and Traditional Chinese, Japanese, Korean | 3.6 MB |
| `models/rtl` | Arabic with Persian and Urdu letters, Hebrew | 0.8 MB |
| `models/indic` | Devanagari, Bengali, Gurmukhi, Gujarati, Tamil, Telugu, Kannada, Malayalam, Sinhala | 1.1 MB |
| `models/sea` | Thai, Lao, Khmer, Myanmar | 0.5 MB |
| `models/caucasian` | Georgian, Armenian, Ethiopic | 0.5 MB |
| `models/router` | names each line's script family | 0.1 MB |
| `models/italic` | the letters of western in italics, beside `models/western` | 0.5 MB |
| `models/phonetic` | everything in western, plus the phonetic letters of dictionary pronunciations | 0.5 MB |
| `models/rtlmarks` | Arabic with its vowel signs, beside `models/rtl` | 0.4 MB |
| `models/latin` | printable ASCII only | 0.6 MB |

Every recognizer also reads ASCII, so a Russian or Thai interface with
English words in it reads with one model.

**One script.** If you know the script, pass its recognizer to `New` and
nothing else. This is the fastest engine.

**Any script.** `auto.New` returns an engine with the six script recognizers, the
italic one and the router. Importing `models/auto` links them all, 7.6 MB.

```go
e, err := auto.New() // github.com/y3owk1n/yomi/models/auto
```

**Some scripts.** Pass a base recognizer to `yomi.New`, add the others with
`yomi.WithModel`, and add the router with `yomi.WithRouter`. `ExampleWithRouter`
builds one for Western and Chinese, Japanese and Korean text.

`Read` routes every line of a frame before it reads any. A script counts as
on the page only once a line of real length is written in it, so an icon on
an English page reads with the Western recognizer rather than the Chinese or
Arabic one. A menu of short words may have no such line. Its script then comes
from all of its lines added up. A line in a family the engine has no recognizer
for reads with the model passed to `yomi.New`, and a line the router finds no text
in reads as nothing. Without a router, that model reads every line.

**Italics.** The Western recognizer misreads many italic letters, serif ones above all.
Add the italic recognizer to read them. `auto.New` has it already.

```go
yomi.WithModel(italicModel) // github.com/y3owk1n/yomi/models/italic
```

It needs the Western recognizer as the one passed to `yomi.New`, and works with or without
a router. It reads only the Latin lines that slant somewhere and that the engine is unsure of.

You can add the next two recognizers to any of these engines.

**Dictionaries.** Add the phonetic recognizer to read pronunciations such as
/ˈskedʒuːl/. It works with or without a router.

```go
yomi.WithModel(phoneticModel) // github.com/y3owk1n/yomi/models/phonetic
```

The engine rereads with it the Latin lines the other recognizers are unsure
of. It keeps the new read when that has a phonetic letter such as ʃ or ə. The
marks ˈ, ˌ and ː do not count, since the model can read a colon as ː. A line
with no other phonetic sign stays as it was.

On our dictionary pages the engine reads 77.6 / 79.7% of words (1x / 2x), up
from 50.5 / 50.9%. English and French read at about 80%, German at about 60%
and Spanish at about 50%. `ɡ` reads as `g`, and French nasal vowels, as in
/bɔ̃/, do not read. The reread adds up to 10% CPU time on Western interface
pages.

**Arabic vowel signs.** The right-to-left recognizer misreads a letter with a
vowel sign on it, as in أيضًا. Add the marks recognizer to read such words. It
needs the right-to-left recognizer, and works with or without a router.

```go
yomi.WithModel(rtlmarksModel) // github.com/y3owk1n/yomi/models/rtlmarks
```

The marks recognizer rereads the Arabic, Persian and Urdu lines. The engine takes only the words with a sign from it.

| Words with signs, read exactly | Without | With |
| :- | -: | -: |
| App text in open fonts | 0% | 73% |
| Wikipedia words in Mac fonts | 0% | 55% |

It reads 61% of the Wikipedia words with one sign and 36% of those with two. It also
puts a sign on a few plain words, which loses up to 2 words a set in our tests. Pages
in Arabic script take about a third longer, or up to 24 ms on our test pages. Other pages
take no longer.

Each `Model` function loads its weights once and returns the same
`*yomi.Model` after that. The only error it can return is a corrupt embedded
model, and yomi's tests load every one.

## Scale

`scale` is frame pixels per logical pixel, the factor the display draws at.

| Display | scale |
| :------ | :---- |
| Standard density | 1 |
| macOS Retina, at any "looks like" resolution | 2 |
| Windows at 125%, 150%, 175% | 1.25, 1.5, 1.75 |
| Linux at an output scale of 1.5 | 1.5 |

When you know the region you captured in logical units, the scale is the
frame's height divided by the region's height. On Windows a per-monitor DPI
aware process captures in physical pixels, and the scale is the monitor's
DPI scale.

The line finder uses the scale to know how big the text is meant to be. A
1.25x frame read at 2 puts the text at 0.625 of its size, and small text
reads as nothing. Fractional scales read within 2 points of 1x and 2x.

## Results

`Read` returns `[]yomi.Line` top to bottom, and each line's words left to
right as they sit on screen.

- `Line.Box` is the region the line was read from.
- `Word.Text` is in logical order, so an Arabic or Hebrew word reads as
  written, not as drawn.
- `Word.Box` spans the word from its first character to its last, and from
  the top to the bottom of its line's ink, as an app's own text bounds do.
- `Word.Chars` holds one box per character of `Text`, in `Text`'s order.
  Each reaches halfway to its neighbours, and the first and last reach the
  ends of their ink, so together they tile `Box`. A cursor between two
  characters goes at their shared edge.
- `Word.Confidence` is 0 to 1, the lowest probability the recognizer gave
  any of the word's characters. A lone character under 0.5 is dropped before
  you see it, since that is nearly always an icon read as a letter.

Every box is in logical pixels from the frame's top-left corner. Multiply by
the scale for frame pixels. Add the capture's origin, in pixels or logical
units as your platform uses, for screen coordinates. `ExampleWord` shows both.

## Read one line

`ReadLine(frame, box, scale)` reads a region you already know holds one
line, with no line finding. `box` is in logical pixels from the frame's
top-left. With a router it routes the line on its own, without the page-wide
vote `Read` takes, and its word boxes span the region you gave rather than
the line's ink.

## Concurrency and cancellation

An `Engine` is safe for concurrent use. Build one and keep it, since it pools
its scratch memory between reads. `Read` reads lines on one goroutine per CPU
by default, and `WithWorkers(n)` caps that.

Cancelling `ctx` stops the lines not yet started, and `Read` returns
`ctx.Err()`. That is the only error `Read` returns. `ReadLine` reads one line
and takes no context.

## Speed

A window reads in 30 to 40 ms on an M5 with every recognizer and the router,
and a 4K window in about 85 ms on GitHub's 3-core M1 runners. A single-script engine is faster,
and so is a smaller frame, so crop to the region you need before calling
`Read`. [Benchmarks](benchmarks.md) has the timings on x86 and in the
platform comparisons.

## What yomi does not read

- Photos, scanned documents, handwriting, and rotated or curved text. It is
  trained on screen text only.
- Text inside pictures, and text dimmed behind a dialog, often goes unread.
  A heading over a plain part of a picture reads, and one across a busy
  part may not.
- Text only a few pixels tall often goes unread.
- Paragraphs, columns and reading order across a page. yomi returns lines
  and leaves layout to you.
- The language of a line. The router picks a recognizer and does not report
  its choice.

## Privacy

yomi makes no network calls and writes nothing. Frames and the text read from
them exist only for the call. Anything your program logs or stores from the
results is screen content.

## Command line

`cmd/yomi` reads PNG files from the terminal:

```sh
go install github.com/y3owk1n/yomi/cmd/yomi@latest
yomi read -model auto -scale 2 shot.png    # every recognizer but phonetic and rtlmarks, routed
yomi read -model auto+phonetic -scale 2 dictionary.png
yomi read -model auto+rtlmarks -scale 2 arabic.png
yomi read -model western -scale 1.5 shot.png
yomi bench -model auto DIR                 # times and reads an evaluation set
```

`-model` takes `latin`, `western`, `cjk`, `rtl`, `indic`, `sea`, `caucasian`
or `auto`, and `-model-dir` loads a model directory instead.

## Your own model

`yomi.LoadModel(fsys)` loads any directory holding `model.json` and
`weights.bin`, such as `os.DirFS("path/to/model")`. [Training](training.md)
covers training and exporting one.
