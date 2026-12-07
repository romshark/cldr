package demo

import (
	"strings"

	"github.com/a-h/templ"

	// Named apart from the helper quote.
	quotes "github.com/romshark/cldr/quote"
)

var quoteDemo = Demo{
	ID: "quote",
	Default: State{
		"locales": "en, de, fr, fr-CH, pl, ru, hu, sv, ja, zh, zh-Hant, ar",
		"text":    "CLDR",
	},
	render: renderQuote,
}

type quoteRow struct {
	Tag, Dir, Quoted, Alt, Err string
}

type quoteView struct {
	Lines []CodeLine
	Rows  []quoteRow
}

func renderQuote(s State) templ.Component {
	var v quoteView
	text := strings.TrimSpace(s["text"])
	for _, in := range splitList(s["locales"]) {
		tag, err := parseTag(in)
		if err != nil {
			v.Rows = append(v.Rows, quoteRow{Tag: in, Err: err.Error()})
			continue
		}
		m := quotes.MarksOf(tag)
		r := quoteRow{
			Tag:    tag.String(),
			Dir:    dir(tag),
			Quoted: m.Quote(text),
			Alt:    m.Alternate().Quote(text),
		}
		if v.Lines == nil {
			v.Lines = []CodeLine{
				{Code: "m := quote.MarksOf(locale.MustParse(" + quote(r.Tag) + "))"},
				{Code: "m.Quote(" + quote(text) + ")", Result: r.Quoted},
				{Code: "m.Alternate().Quote(" + quote(text) + ")", Result: r.Alt},
			}
		}
		v.Rows = append(v.Rows, r)
	}
	return quoteResult(v)
}
