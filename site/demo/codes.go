package demo

import (
	"github.com/a-h/templ"

	"github.com/romshark/cldr/display"
)

var codesDemo = Demo{
	ID: "codes",
	Default: State{
		"in":    "ja",
		"codes": "CH, 419, BU, Latn, Cyrl, Hans, Hant, Deva",
	},
	render: renderCodes,
}

// codeRow names a region or script code.
type codeRow struct {
	Call, Name string
}

type codesView struct {
	In, InDir string
	Errs      []string
	Rows      []codeRow
}

func renderCodes(s State) templ.Component {
	var v codesView
	in, err := parseTag(s["in"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.In, v.InDir = in.String(), dir(in)
	namer := display.In(in)
	for _, c := range splitList(s["codes"]) {
		// Scripts have 4 letters, and regions 2 letters or 3 digits.
		r := codeRow{Call: "namer.Region(" + quote(c) + ")", Name: namer.Region(c)}
		if len(c) == 4 {
			r = codeRow{Call: "namer.Script(" + quote(c) + ")", Name: namer.Script(c)}
		}
		v.Rows = append(v.Rows, r)
	}
	return codesResult(v)
}
