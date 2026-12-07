package demo

import (
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
	"github.com/romshark/cldr/unit"
)

var unitDemo = Demo{
	ID: "unit",
	Default: State{
		"locale":  "ru",
		"amount":  "21",
		"unit":    "kilometer-per-hour",
		"options": "compact-short",
	},
	render: renderUnit,
}

// Units are suggestions. The field takes anything [unit.Parse] does,
// such as gigabyte-per-second.
var Units = []string{
	"kilometer-per-hour", "mile-per-hour", "meter-per-second", "knot",
	"celsius", "fahrenheit", "kelvin",
	"meter", "kilometer", "centimeter", "foot", "inch", "mile", "light-year",
	"kilogram", "gram", "pound", "ounce", "stone",
	"liter", "milliliter", "cup", "gallon", "pint-metric",
	"second", "minute", "hour", "day", "week", "month", "year", "night",
	"byte", "kilobyte", "megabyte", "gigabyte", "terabyte", "gigabyte-per-second",
	"kilowatt-hour", "watt", "horsepower", "kilocalorie",
	"liter-per-100-kilometer", "mile-per-gallon",
	"square-meter", "hectare", "acre",
	"degree", "percent", "permille", "pixel", "decibel",
}

// UnitOptions are skeleton stems that the Units demo adds to its unit.
var UnitOptions = []string{
	"compact-short", "compact-long", "unit-width-full-name", "unit-width-narrow",
	"precision-integer", ".0", "sign-always",
}

// agreementAmounts show unit names changing with the plural category.
var agreementAmounts = []string{"1", "2", "5", "21", "1.5", "1000000"}

type unitRow struct {
	Call, Out, Cat, Err string
}

type unitView struct {
	Tag, Dir, Unit, Amount string
	Errs                   []string
	Rows                   []unitRow
	Agreement              []unitRow
	Skeleton               string
}

func renderUnit(s State) templ.Component {
	var v unitView
	tag, err := parseTag(s["locale"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag, v.Dir = tag.String(), dir(tag)
	u, err := unit.Parse(strings.TrimSpace(s["unit"]))
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return unitResult(v)
	}
	v.Unit = u.String()
	x, err := parseNumber(s["amount"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return unitResult(v)
	}
	v.Amount = x.String()
	cardinal, _ := plural.LocaleFuncs(tag)

	row := func(call string, f unit.Format, x num) unitRow {
		out, o := formatUnit(f, x)
		return unitRow{Call: call, Out: out, Cat: cardinal(o)}
	}
	for _, w := range []struct {
		name string
		new  func(locale.Tag, unit.Unit) unit.Format
	}{
		{"Long", unit.Long}, {"Short", unit.Short}, {"Narrow", unit.Narrow},
	} {
		v.Rows = append(v.Rows, row("unit."+w.name+"(tag, u)", w.new(tag, u), x))
	}
	v.Skeleton = strings.TrimSpace("unit/" + v.Unit + " " + s["options"])
	call := "unit.Skeleton(tag, " + quote(v.Skeleton) + ")"
	if f, err := unit.Skeleton(tag, v.Skeleton); err != nil {
		v.Rows = append(v.Rows, unitRow{Call: call, Err: err.Error()})
	} else {
		v.Rows = append(v.Rows, row(call, f, x))
	}

	long := unit.Long(tag, u)
	v.Agreement = append(v.Agreement, unitRow{
		Call: "Name()", Out: long.Name(),
	})
	for _, a := range agreementAmounts {
		x, _ := parseNumber(a)
		v.Agreement = append(v.Agreement, row(a, long, x))
	}
	return unitResult(v)
}

func formatUnit(f unit.Format, n num) (string, plural.Operands) {
	if n.IsFloat {
		return f.FormatFloat(n.Float)
	}
	return f.FormatInt(n.Int)
}
