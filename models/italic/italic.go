// Package italic is yomi's recognizer for italics, serif ones above all. It reads
// the characters the western package reads. It reads fewer words of upright text
// than western, so add it with yomi.WithModel and pass western to yomi.New. Its
// weights (0.5 MB) are embedded.
package italic

import (
	"embed"
	"sync"

	"github.com/y3owk1n/yomi"
)

//go:embed model.json weights.bin
var files embed.FS

// Model returns the italic recognizer, loaded once.
var Model = sync.OnceValues(func() (*yomi.Model, error) { return yomi.LoadModel(files) })
