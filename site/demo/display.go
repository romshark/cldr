package demo

import (
	"github.com/a-h/templ"

	"github.com/romshark/cldr/display"
)

var displayDemo = Demo{
	ID: "display",
	Default: State{
		"in": "ja",
		"tags": "de-CH, zh-Hant-TW, en-US, es-419, sr-Latn, fr-BE, pt-PT, " +
			"nan, ar-EG, und-Arab, de-1901",
	},
	render: renderDisplay,
}

type displayRow struct {
	Tag, Dir, Name, Self, Err string
}

type displayView struct {
	In, InDir string
	Errs      []string
	Rows      []displayRow
}

func renderDisplay(s State) templ.Component {
	var v displayView
	in, err := parseTag(s["in"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.In, v.InDir = in.String(), dir(in)
	namer := display.In(in)
	for _, x := range splitList(s["tags"]) {
		t, err := parseTag(x)
		if err != nil {
			v.Rows = append(v.Rows, displayRow{Tag: x, Err: err.Error()})
			continue
		}
		v.Rows = append(v.Rows, displayRow{
			Tag:  t.String(),
			Dir:  dir(t),
			Name: namer.Name(t),
			Self: display.Self(t),
		})
	}
	return displayResult(v)
}
