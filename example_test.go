package yomi_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"os"

	"github.com/y3owk1n/yomi"
	"github.com/y3owk1n/yomi/models/cjk"
	"github.com/y3owk1n/yomi/models/router"
	"github.com/y3owk1n/yomi/models/western"
)

// A screenshot of a Retina display, read with the Western recognizer.
func ExampleEngine_Read() {
	b, err := os.ReadFile("shot.png")
	if err != nil {
		log.Fatal(err)
	}
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		log.Fatal(err)
	}
	frame := image.NewRGBA(src.Bounds())
	draw.Draw(frame, frame.Rect, src, src.Bounds().Min, draw.Src)

	m, err := western.Model()
	if err != nil {
		log.Fatal(err)
	}
	e := yomi.New(m)
	lines, err := e.Read(context.Background(), frame, 2)
	if err != nil {
		log.Fatal(err)
	}
	for _, l := range lines {
		for _, w := range l.Words {
			fmt.Println(w.Text, w.Box, w.Confidence)
		}
	}
}

// An engine for Western and Chinese, Japanese and Korean text, with the router
// to pick a recognizer for each line. models/auto builds the one for any script.
func ExampleWithRouter() {
	base, err := western.Model()
	if err != nil {
		log.Fatal(err)
	}
	c, err := cjk.Model()
	if err != nil {
		log.Fatal(err)
	}
	r, err := router.Model()
	if err != nil {
		log.Fatal(err)
	}
	e := yomi.New(base, yomi.WithModel(c), yomi.WithRouter(r))
	_ = e
}

// A word's box in physical screen pixels, for a frame captured at origin on a
// display at scale. Boxes are in logical pixels from the frame's top-left, so
// a system whose coordinates are logical, such as macOS points, adds the
// origin without scaling.
func ExampleWord() {
	var (
		w      yomi.Word // from Engine.Read
		origin = image.Pt(1440, 0)
		scale  = 1.5
	)
	at := func(v int) int { return int(float64(v) * scale) }
	screen := image.Rect(at(w.Box.Min.X), at(w.Box.Min.Y), at(w.Box.Max.X), at(w.Box.Max.Y)).Add(origin)
	fmt.Println(screen)
}
