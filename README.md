<div align="center">

<img src="assets/icon.png" alt="The yomi icon, the kana よ in white on a red seal" width="128">

# yomi

OCR for screens. Pure Go, models built in, every major script, the same words on macOS, Linux and Windows.

[![Go Reference](https://pkg.go.dev/badge/github.com/y3owk1n/yomi.svg)](https://pkg.go.dev/github.com/y3owk1n/yomi)
[![CI](https://img.shields.io/github/actions/workflow/status/y3owk1n/yomi/ci.yml?branch=main&style=flat-square&label=ci)](https://github.com/y3owk1n/yomi/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/y3owk1n/yomi?style=flat-square)](LICENSE)
[![Status](https://img.shields.io/badge/status-alpha-orange?style=flat-square)](#status)

|  macOS  |  Linux  |  Windows  |
| :-----: | :-----: | :-------: |
| arm64, amd64 | arm64, amd64 | arm64, amd64 |

</div>

---

![yomi reading an interface in six scripts, each word boxed](assets/demo.png)

yomi reads the text on a screen. Give it a capture of an app window, a menu,
a terminal or a web page, and it returns every line with its words, a box for
each word and each character, and how sure it is of each word. It was built
for [Neru](https://github.com/y3owk1n/neru), which puts a hint on anything you
can click and moves a cursor through any window's text.

## Why yomi

- **Reads what screens draw.** Interface text at 11 to 30 pixels, light and
  dark, on flat colour, gradients, bars and the plain parts of pictures, at
  1x, 2x and the scales between.
- **Every script, no language setting.** Latin, Cyrillic, Greek, Chinese,
  Japanese, Korean, Arabic, Hebrew, nine Indic scripts, Thai, Lao, Khmer,
  Myanmar, Georgian, Armenian and Ethiopic. A small router picks each line's
  script, so a page that mixes them reads in one call.
- **Fast.** 30 to 40 ms for a window on a laptop CPU. The hot loops run in
  NEON on arm64 and AVX2 on amd64.
- **Small.** One Go package per script family, 0.1 to 3.6 MB each, 7.6 MB
  for all of them. A program links only the scripts it imports.
- **The same everywhere.** No cgo, no inference runtime, no system library,
  and nothing downloads. The same pixels read to the same words on every
  platform.
- **Private.** No network calls, no logs. Frames and the text read from them
  exist only for the call.

## Install

```sh
go get github.com/y3owk1n/yomi
```

Go 1.27 or later. It builds for every target Go supports with
`CGO_ENABLED=0`.

## Quick start

```go
m, err := western.Model() // github.com/y3owk1n/yomi/models/western
if err != nil {
	return err
}
e := yomi.New(m)
lines, err := e.Read(ctx, frame, 2) // frame is an *image.RGBA, 2 on a Retina display
if err != nil {
	return err
}
for _, l := range lines {
	for _, w := range l.Words {
		fmt.Println(w.Text, w.Box, w.Confidence)
	}
}
```

To read any script, use the engine with every recognizer and the router:

```go
e, err := auto.New() // github.com/y3owk1n/yomi/models/auto
```

The [guide](docs/guide.md) covers scale, results, single lines, concurrency
and what yomi does not read.

## Models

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

Every recognizer also reads ASCII, so an interface that mixes English into
Russian or Thai reads with one model.

## How well it reads

Against Apple Vision's accurate mode, the best OCR macOS ships. 1x / 2x.

| Text | yomi | Vision accurate |
| :--- | :--- | :-------------- |
| Interface text, 17 Western languages | **95.4% / 95.8%** | 86.3% / 86.3% |
| Interface text, Chinese, Japanese, Korean (characters) | **97.3% / 97.6%** | 92.6% / 92.4% |
| Interface text, Thai (characters) | **98.1% / 98.1%** | 93.3% / 92.6% |
| Interface text, Hebrew | **87.4% / 87.9%** | 2.2% / 2.3% |
| Interface text, Arabic | **87.0% / 88.6%** | 81.6% / 87.3% |
| Interface text, Hindi | 90.2% / 91.0% | **92.1% / 92.4%** |
| 28 live captures of apps and web pages, 15 languages | **80.3%** | 67.1% |
| Time per page, interface text | **14 to 52 ms** | 71 to 563 ms |

On Linux and Windows yomi reads more than tesseract and Windows.Media.Ocr on
nearly every set. It reads 8 to 46 times faster than tesseract, and 1.5 to
6.4 times faster than Windows.Media.Ocr at 2x.
[Benchmarks](docs/benchmarks.md) has every comparison, including PaddleOCR,
and how to run them yourself.

## Command line

```sh
go install github.com/y3owk1n/yomi/cmd/yomi@latest
yomi read -model auto -scale 2 shot.png     # every recognizer, routed
yomi read -model western -scale 1 shot.png
yomi bench -model auto DIR                  # times and reads an evaluation set
```

## Build on yomi

Neru reads with yomi for its hints and its vim mode. Anything that needs the
text on screen and where it sits can do the same: keyboard navigation,
screen search, automation where an app has no accessibility tree, or
reading an interface in a language you do not know.

## Status

yomi is alpha. Releases are 0.x, and any of them may change:

- the Go API
- the models, so the same frame can read to different words after an upgrade
- the flags of `cmd/yomi` and the JSON `yomi bench` writes

A release that breaks the API moves the minor version, 0.1 to 0.2. Any
release can ship a new model. Read the [CHANGELOG](CHANGELOG.md) before you
upgrade.

## Documentation

Start at [docs/](docs/README.md): the guide, how it works, benchmarks,
training, and the record of design decisions.

## Contributing

[Reports of text yomi reads wrong](https://github.com/y3owk1n/yomi/issues/new?template=misread.yml)
help most. You can send one from an app that reads with yomi, such as Neru.
Fonts, word lists and trained models are welcome too, and anyone can score a
model on the open evaluation set, on any platform. Start with
[CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT. See [LICENSE](LICENSE). The models are MIT too, trained only on open
fonts and open word lists.

<div align="center">
<br/>

Made by <a href="https://github.com/y3owk1n">y3owk1n</a>

</div>
