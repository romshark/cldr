package demo

import (
	"fmt"
	"time"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/datetime"
	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/reltime"
	"github.com/romshark/cldr/spellout"
)

var casingDemo = Demo{
	ID: "casing",
	Default: State{
		"context": "Menu",
		"locales": "fr, es, pt, pt-PT, it, ca, pl, cs, uk, ru, sv, nl, tr, en",
	},
	render: renderCasing,
}

// casingContexts are the contexts of package casing by name.
var casingContexts = map[string]casing.Context{
	"MidSentence":   casing.MidSentence,
	"SentenceStart": casing.SentenceStart,
	"Menu":          casing.Menu,
	"StandAlone":    casing.StandAlone,
}

// casingTime is the time whose month the demo writes.
var casingTime = time.Date(2026, time.June, 3, 0, 0, 0, 0, time.UTC)

// casingColumns are the texts of a locale that the demo capitalizes.
var casingColumns = [...]string{"Name", "June 2026", "21 in words", "Yesterday"}

type casingCell struct {
	Text string
	Up   bool // Capitalized for the context.
}

type casingRow struct {
	Tag, Dir, Err string
	Cells         [len(casingColumns)]casingCell
}

type casingView struct {
	Context string
	Errs    []string
	Lines   []CodeLine
	Rows    []casingRow
}

func renderCasing(s State) templ.Component {
	v := casingView{Context: s["context"]}
	c, ok := casingContexts[v.Context]
	if !ok {
		v.Errs = append(v.Errs, fmt.Sprintf("unknown context %q", v.Context))
	}
	for _, in := range splitList(s["locales"]) {
		tag, err := parseTag(in)
		if err != nil {
			v.Rows = append(v.Rows, casingRow{Tag: in, Err: err.Error()})
			continue
		}
		month, err := datetime.Pattern(tag, "LLLL y")
		if err != nil {
			v.Rows = append(v.Rows, casingRow{Tag: in, Err: err.Error()})
			continue
		}
		texts := func(c casing.Context) [len(casingColumns)]string {
			return [...]string{
				display.In(tag).For(c).Name(tag),
				month.For(c).Format(casingTime),
				spellout.New(tag).For(c).FormatInt(21),
				reltime.Long(tag, reltime.Day).For(c).Format(-1),
			}
		}
		r := casingRow{Tag: tag.String(), Dir: dir(tag)}
		mid, got := texts(casing.MidSentence), texts(c)
		for i := range r.Cells {
			r.Cells[i] = casingCell{Text: got[i], Up: got[i] != mid[i]}
		}
		if v.Lines == nil && ok {
			k := "casing." + v.Context
			v.Lines = []CodeLine{
				{Code: "tag := locale.MustParse(" + quote(r.Tag) + ")"},
				{Code: "display.In(tag).For(" + k + ").Name(tag)", Result: got[0]},
				{Code: `f, _ := datetime.Pattern(tag, "LLLL y")`},
				{Code: "f.For(" + k + ").Format(june2026)", Result: got[1]},
				{Code: "spellout.New(tag).For(" + k + ").Format(21)", Result: got[2]},
				{
					Code:   "reltime.Long(tag, reltime.Day).For(" + k + ").Format(-1)",
					Result: got[3],
				},
			}
		}
		v.Rows = append(v.Rows, r)
	}
	return casingResult(v)
}
