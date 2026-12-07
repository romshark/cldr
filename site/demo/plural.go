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
	},
	render: renderPlural,
}

type pluralView struct {
	Tag, Input string
	Errs       []string

	Ops               plural.Operands
	OpsOK             bool
	Cardinal, Ordinal string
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
	v := pluralView{Input: withExponent(s["number"], s["c"])}
	tag, err := parseTag(s["locale"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag = tag.String()
	if v.Ops, err = plural.ParseOperands(v.Input); err != nil {
		v.Errs = append(v.Errs, err.Error())
	} else {
		v.OpsOK = true
		cardinal, ordinal := plural.LocaleFuncs(tag)
		v.Cardinal, v.Ordinal = cardinal(v.Ops), ordinal(v.Ops)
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
