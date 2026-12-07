package demo

import (
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/ordinal"
)

var ordinalDemo = Demo{
	ID:      "ordinal",
	Default: State{"locale": "fr", "number": "22"},
	render:  renderOrdinal,
}

// ruleSets are the digit ordinal rule sets of CLDR. [ordinal.NewRuleSet]
// fails on those a locale lacks.
var ruleSets = []string{
	"%digits-ordinal",
	"%digits-ordinal-masculine",
	"%digits-ordinal-feminine",
	"%digits-ordinal-neuter",
	"%digits-ordinal-plural",
	"%digits-ordinal-masculine-plural",
	"%digits-ordinal-feminine-plural",
	"%digits-ordinal-neuter-plural",
	"%digits-ordinal-masculine-adjective",
	"%digits-ordinal-masculine-oblique",
	"%digits-ordinal-masculine-oblique-plural",
	"%digits-ordinal-reale",
	"%digits-ordinal-locative",
}

// cases complete ruleSets for each gender, as in
// %digits-ordinal-feminine-dative.
var cases = []string{
	"genitive", "dative", "accusative", "instrumental", "locative",
	"prepositional", "ablative",
}

func init() {
	for _, g := range []string{"masculine", "feminine", "neuter", "plural"} {
		for _, c := range cases {
			ruleSets = append(ruleSets, "%digits-ordinal-"+g+"-"+c)
		}
	}
}

// ordinalNumbers are the columns after the one of the typed number.
var ordinalNumbers = []int64{1, 2, 3, 4, 11, 21, 23, 101, 1000}

type ordinalRow struct {
	RuleSet string
	Out     []string
}

// label shortens the common prefix to keep the column narrow.
func (r ordinalRow) label() string {
	if s, ok := strings.CutPrefix(r.RuleSet, "%digits-ordinal-"); ok {
		return "…-" + s
	}
	return r.RuleSet
}

type ordinalView struct {
	Tag, Dir string
	Number   string
	Errs     []string
	Numbers  []string
	Rows     []ordinalRow
}

func renderOrdinal(s State) templ.Component {
	var v ordinalView
	tag, err := parseTag(s["locale"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag, v.Dir = tag.String(), dir(tag)
	numbers := ordinalNumbers
	v.Number = strings.TrimSpace(s["number"])
	if n, err := strconv.ParseInt(v.Number, 10, 64); err == nil {
		numbers = append([]int64{n}, numbers...)
	} else if v.Number != "" {
		v.Errs = append(v.Errs, strconv.Quote(v.Number)+" isn't an integer")
		v.Number = ""
	}
	for _, n := range numbers {
		v.Numbers = append(v.Numbers, strconv.FormatInt(n, 10))
	}
	for _, name := range ruleSets {
		f, err := ordinal.NewRuleSet(tag, name)
		if err != nil {
			continue
		}
		r := ordinalRow{RuleSet: name}
		for _, n := range numbers {
			r.Out = append(r.Out, f.FormatInt(n))
		}
		v.Rows = append(v.Rows, r)
	}
	return ordinalResult(v)
}
