package demo

import (
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/unit"
)

var preferDemo = Demo{
	ID: "prefer",
	Default: State{
		"amount": "1.8",
		"unit":   "meter",
		"usage":  "person-height",
		"locales": "en-US, en-GB, en-CA, fr-CA, en-PR, es-MX, de, sv, ar-EG, " +
			"de-u-ms-ussystem",
	},
	render: renderPrefer,
}

// Usages are those of the unit preferences of CLDR. A quantity without
// preferences for a usage takes those of default.
var Usages = []string{
	"default", "baromtrc", "blood-glucose", "engine", "floor", "fluid",
	"focal-length", "food", "geograph", "land", "media", "oil", "person",
	"person-age", "person-height", "rainfall", "road", "snowfall", "vehicle",
	"vehicle-fuel", "visiblty", "weather", "wind",
}

// PreferPreset is an amount in a usage that locales prefer different units for.
type PreferPreset struct {
	Label, Amount, Unit, Usage string
}

var PreferPresets = []PreferPreset{
	{"Height", "1.8", "meter", "person-height"},
	{"Body weight", "70", "kilogram", "person"},
	{"Road", "150", "meter", "road"},
	{"Weather", "20", "celsius", "weather"},
	{"Fuel", "5", "liter-per-100-kilometer", "vehicle-fuel"},
	{"Floor", "120", "square-meter", "floor"},
	{"Wind", "30", "kilometer-per-hour", "wind"},
	{"Air pressure", "1013", "hectopascal", "baromtrc"},
	{"Blood glucose", "5.3", "millimole-per-liter", "blood-glucose"},
}

type preferRow struct {
	Tag, Dir, Out, Err string
}

type preferView struct {
	Errs  []string
	Lines []CodeLine
	Rows  []preferRow
}

func renderPrefer(s State) templ.Component {
	var v preferView
	u, err := unit.Parse(strings.TrimSpace(s["unit"]))
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return preferResult(v)
	}
	x, err := parseNumber(s["amount"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return preferResult(v)
	}
	skeleton := "unit/" + u.String() + " usage/" + strings.TrimSpace(s["usage"])
	formatCall := "f.FormatInt(" + x.String() + ")"
	if x.IsFloat {
		formatCall = "f.FormatFloat(" + x.String() + ")"
	}
	for _, in := range splitList(s["locales"]) {
		tag, err := parseTag(in)
		if err != nil {
			v.Rows = append(v.Rows, preferRow{Tag: in, Err: err.Error()})
			continue
		}
		r := preferRow{Tag: tag.String(), Dir: dir(tag)}
		f, err := unit.Skeleton(tag, skeleton)
		if err != nil {
			r.Err = err.Error()
		} else {
			r.Out, _ = formatUnit(f, x)
		}
		if v.Lines == nil {
			v.Lines = []CodeLine{{Code: "tag := locale.MustParse(" + quote(r.Tag) + ")"}}
			if r.Err != "" {
				v.Lines = append(v.Lines, CodeLine{
					Code:   "_, err := unit.Skeleton(tag, " + quote(skeleton) + ")",
					Result: r.Err,
				})
			} else {
				v.Lines = append(v.Lines,
					CodeLine{Code: "f, _ := unit.Skeleton(tag, " + quote(skeleton) + ")"},
					CodeLine{Code: formatCall, Result: r.Out},
				)
			}
		}
		v.Rows = append(v.Rows, r)
	}
	return preferResult(v)
}
