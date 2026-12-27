// Package auto builds the yomi engine that reads text in any script. It has
// the western, cjk, rtl, indic, sea and caucasian recognizers, the router to pick
// one for each line, and the italic recognizer. Importing it links them all,
// 7.6 MB. A program that reads fewer scripts builds its own engine with yomi.New.
package auto

import (
	"github.com/y3owk1n/yomi"
	"github.com/y3owk1n/yomi/models/caucasian"
	"github.com/y3owk1n/yomi/models/cjk"
	"github.com/y3owk1n/yomi/models/indic"
	"github.com/y3owk1n/yomi/models/italic"
	"github.com/y3owk1n/yomi/models/router"
	"github.com/y3owk1n/yomi/models/rtl"
	"github.com/y3owk1n/yomi/models/sea"
	"github.com/y3owk1n/yomi/models/western"
)

// New returns an engine with all of these. opts apply after them, so
// yomi.WithModel can add the model of models/phonetic or models/rtlmarks. The only
// error is a corrupt embedded model.
func New(opts ...yomi.Option) (*yomi.Engine, error) {
	base, err := western.Model()
	if err != nil {
		return nil, err
	}
	r, err := router.Model()
	if err != nil {
		return nil, err
	}
	all := []yomi.Option{yomi.WithRouter(r)}
	for _, load := range []func() (*yomi.Model, error){cjk.Model, rtl.Model, indic.Model, sea.Model, caucasian.Model, italic.Model} {
		m, err := load()
		if err != nil {
			return nil, err
		}
		all = append(all, yomi.WithModel(m))
	}
	return yomi.New(base, append(all, opts...)...), nil
}
