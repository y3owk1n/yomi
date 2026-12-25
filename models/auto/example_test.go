package auto_test

import (
	"log"

	"github.com/y3owk1n/yomi"
	"github.com/y3owk1n/yomi/models/auto"
	"github.com/y3owk1n/yomi/models/phonetic"
)

// An engine for text in any script that also reads the pronunciations in a
// dictionary.
func ExampleNew() {
	m, err := phonetic.Model()
	if err != nil {
		log.Fatal(err)
	}
	e, err := auto.New(yomi.WithModel(m))
	if err != nil {
		log.Fatal(err)
	}
	_ = e
}
