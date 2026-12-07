package demo

import (
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/unit"
)

var convertDemo = Demo{
	ID:      "convert",
	Default: State{"amount": "100", "unit": "kilometer-per-hour"},
	render:  renderConvert,
}

// ConvertPresets are amounts and units, such as beaufort, which converts by
// a table, and liter-per-100-kilometer, the reciprocal of mile-per-gallon.
var ConvertPresets = [][2]string{
	{"100", "kilometer-per-hour"},
	{"10", "beaufort"},
	{"100", "celsius"},
	{"5", "liter-per-100-kilometer"},
	{"1", "mile"},
	{"1", "kilowatt-hour"},
	{"1013", "hectopascal"},
	{"1", "gigabyte"},
}

// conversion is the amount in another unit.
type conversion struct {
	Unit, Value string
}

type convertView struct {
	Amount, Unit string
	Errs         []string
	Lines        []CodeLine
	Conversions  []conversion
}

func renderConvert(s State) templ.Component {
	var v convertView
	u, err := unit.Parse(strings.TrimSpace(s["unit"]))
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return convertResult(v)
	}
	x, err := parseNumber(s["amount"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return convertResult(v)
	}
	v.Amount, v.Unit = x.String(), u.String()
	for _, id := range Units {
		to := unit.MustParse(id)
		if to == u || !u.ConvertibleTo(to) {
			continue
		}
		y, err := unit.Convert(x.Float64(), u, to)
		if err != nil {
			continue
		}
		v.Conversions = append(v.Conversions, conversion{
			Unit: id, Value: strconv.FormatFloat(y, 'g', 6, 64),
		})
	}
	v.Lines = []CodeLine{{Code: "u := unit.MustParse(" + quote(v.Unit) + ")"}}
	if len(v.Conversions) > 0 {
		c := v.Conversions[0]
		v.Lines = append(v.Lines,
			CodeLine{Code: "to := unit.MustParse(" + quote(c.Unit) + ")"},
			CodeLine{Code: "u.ConvertibleTo(to)", Result: "true"},
			CodeLine{
				Code:   "unit.Convert(" + v.Amount + ", u, to)",
				Result: c.Value + ", nil",
			},
		)
	}
	return convertResult(v)
}
