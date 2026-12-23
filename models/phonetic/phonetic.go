// Package phonetic is yomi's recognizer for dictionary pronunciations. It
// reads letters of the International Phonetic Alphabet, such as ə and ʃ, and
// everything the western package reads. It reads up to 0.6 points fewer words
// of ordinary text than western, so add it with yomi.WithModel and pass
// western to yomi.New. Its weights (0.5 MB) are embedded.
package phonetic

import (
	"embed"
	"sync"

	"github.com/y3owk1n/yomi"
)

//go:embed model.json weights.bin
var files embed.FS

// Model returns the phonetic recognizer, loaded once.
var Model = sync.OnceValues(func() (*yomi.Model, error) { return yomi.LoadModel(files) })
