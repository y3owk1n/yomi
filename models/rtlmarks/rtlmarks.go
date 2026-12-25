// Package rtlmarks is yomi's recognizer for Arabic with its vowel signs, such
// as the double fatha of أيضًا. Add it with yomi.WithModel beside the rtl
// package, which reads words without signs better. Its weights (0.4 MB) are
// embedded.
package rtlmarks

import (
	"embed"
	"sync"

	"github.com/y3owk1n/yomi"
)

//go:embed model.json weights.bin
var files embed.FS

// Model returns the recognizer, loaded once.
var Model = sync.OnceValues(func() (*yomi.Model, error) { return yomi.LoadModel(files) })
