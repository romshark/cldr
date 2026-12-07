package demo

import (
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/plural"
)

var pluralDemo = Demo{
	ID: "plural",
	Default: State{
		"locale": "ru",
		"number": "21",
		"c":      "",
		"kind":   "cardinal",
		"from":   "1",
		"to":     "5",
	},
	render: renderPlural,
}

// gridSize goes past 111 so the grid shows 101 and 111 beside 1 and 11.
const gridSize = 120

type pluralCell struct {
	N   int
	Cat string
}

type pluralLegend struct {
	Cat   string
	Count int
}

type pluralView struct {
	Tag, Input string
	Errs       []string

	Ops                   plural.Operands
	OpsOK                 bool
	Cardinal, Ordinal     string
	Kind                  string
	Grid                  []pluralCell
	Legend                []pluralLegend
	From, To              string
	FromCat, ToCat, Range string
}

func categories(c plural.Categories) []string {
	var out []string
	for _, x := range []struct {
		ok  bool
		cat string
	}{
		{c.Zero, plural.Zero},
		{c.One, plural.One},
		{c.Two, plural.Two},
		{c.Few, plural.Few},
		{c.Many, plural.Many},
		{c.Other, plural.Other},
	} {
		if x.ok {
			out = append(out, x.cat)
		}
	}
	return out
}

// withExponent joins number and the compact exponent c, as in 1.2c6.
func withExponent(number, c string) string {
	number, c = strings.TrimSpace(number), strings.TrimSpace(c)
	if c == "" || c == "0" {
		return number
	}
	return number + "c" + c
}

func renderPlural(s State) templ.Component {
	v := pluralView{Input: withExponent(s["number"], s["c"]), Kind: s["kind"]}
	if v.Kind != "ordinal" {
		v.Kind = "cardinal"
	}
	tag, err := parseTag(s["locale"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag = tag.String()
	cardinal, ordinal := plural.LocaleFuncs(tag)
	cardinalCats, ordinalCats := plural.LocaleCategories(tag)

	if v.Ops, err = plural.ParseOperands(v.Input); err != nil {
		v.Errs = append(v.Errs, err.Error())
	} else {
		v.OpsOK = true
		v.Cardinal, v.Ordinal = cardinal(v.Ops), ordinal(v.Ops)
	}

	selectCat, cats := cardinal, categories(cardinalCats)
	if v.Kind == "ordinal" {
		selectCat, cats = ordinal, categories(ordinalCats)
	}
	count := map[string]int{}
	for n := range gridSize {
		c := selectCat(plural.Operands{I: uint64(n)})
		count[c]++
		v.Grid = append(v.Grid, pluralCell{N: n, Cat: c})
	}
	for _, c := range cats {
		v.Legend = append(v.Legend, pluralLegend{Cat: c, Count: count[c]})
	}

	v.From, v.To = strings.TrimSpace(s["from"]), strings.TrimSpace(s["to"])
	from, err1 := plural.ParseOperands(v.From)
	to, err2 := plural.ParseOperands(v.To)
	if err1 == nil && err2 == nil {
		v.FromCat, v.ToCat = cardinal(from), cardinal(to)
		v.Range = plural.LocaleRangeFunc(tag)(v.FromCat, v.ToCat)
	} else {
		for _, err := range []error{err1, err2} {
			if err != nil {
				v.Errs = append(v.Errs, err.Error())
			}
		}
	}
	return pluralResult(v)
}

func (v pluralView) operands() []struct{ Name, Value, Doc string } {
	o := v.Ops
	u := func(x uint64) string { return strconv.FormatUint(x, 10) }
	return []struct{ Name, Value, Doc string }{
		{"I", u(o.I), "integer digits"},
		{"V", strconv.Itoa(o.V), "visible fraction digits"},
		{"F", u(o.F), "fraction digits"},
		{"T", u(o.T), "fraction digits without trailing zeros"},
		{"C", strconv.Itoa(o.C), "compact exponent"},
	}
}
