package demo

import (
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/plural"
	"github.com/romshark/cldr/unit"
)

var unitPluralDemo = Demo{
	ID:      "unitplural",
	Default: State{"locale": "ru", "unit": "hour"},
	render:  renderUnitPlural,
}

// UnitPluralLocales use 3 to 6 plural categories.
var UnitPluralLocales = []string{"ru", "pl", "ar", "cy", "lt", "lv", "sl", "fr"}

// pluralAmounts take every category of each of UnitPluralLocales.
var pluralAmounts = []string{"0", "1", "2", "3", "5", "6", "11", "21", "1.5", "1000000"}

type unitPluralView struct {
	Tag, Dir, Unit string
	Errs           []string
	Rows           []unitRow
}

func renderUnitPlural(s State) templ.Component {
	var v unitPluralView
	tag, err := parseTag(s["locale"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag, v.Dir = tag.String(), dir(tag)
	u, err := unit.Parse(strings.TrimSpace(s["unit"]))
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return unitPluralResult(v)
	}
	v.Unit = u.String()
	cardinal, _ := plural.LocaleFuncs(tag)
	f := unit.Long(tag, u)
	v.Rows = append(v.Rows, unitRow{Call: "f.Name()", Out: f.Name()})
	for _, a := range pluralAmounts {
		x, _ := parseNumber(a)
		out, o := formatUnit(f, x)
		v.Rows = append(v.Rows, unitRow{
			Call: "f.Format(" + a + ")", Out: out, Cat: cardinal(o),
		})
	}
	return unitPluralResult(v)
}
