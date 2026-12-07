package demo

import (
	"github.com/a-h/templ"

	"github.com/romshark/cldr/unit"
)

var systemDemo = Demo{
	ID: "system",
	Default: State{
		"locales": "en-US, en-GB, en-CA, en-PR, en-LR, en-BS, es-MX, de, ja, " +
			"de-u-ms-ussystem, en-GB-u-rg-uszzzz",
	},
	render: renderSystem,
}

type systemRow struct {
	Tag, System, Temperature, Paper, Err string
}

type systemView struct {
	Lines []CodeLine
	Rows  []systemRow
}

func renderSystem(s State) templ.Component {
	var v systemView
	for _, in := range splitList(s["locales"]) {
		tag, err := parseTag(in)
		if err != nil {
			v.Rows = append(v.Rows, systemRow{Tag: in, Err: err.Error()})
			continue
		}
		r := systemRow{
			Tag:         tag.String(),
			System:      unit.SystemOf(tag).String(),
			Temperature: unit.TemperatureSystemOf(tag).String(),
			Paper:       unit.PaperSizeOf(tag).String(),
		}
		if v.Lines == nil {
			v.Lines = []CodeLine{
				{Code: "tag := locale.MustParse(" + quote(r.Tag) + ")"},
				{Code: "unit.SystemOf(tag)", Result: r.System},
				{Code: "unit.TemperatureSystemOf(tag)", Result: r.Temperature},
				{Code: "unit.PaperSizeOf(tag)", Result: r.Paper},
			}
		}
		v.Rows = append(v.Rows, r)
	}
	return systemResult(v)
}
