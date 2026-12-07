package demo

import (
	"math"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/spellout"
)

var spelloutDemo = Demo{
	ID:      "spellout",
	Default: State{"locale": "fr", "number": "21"},
	render:  renderSpellout,
}

type spelloutRow struct {
	RuleSet, Out string
}

type spelloutView struct {
	Tag, Dir string
	Errs     []string
	Lines    []CodeLine
	Rows     []spelloutRow
}

// spelloutNumber is a number as typed: an integer, which ICU formats as a long,
// or a float, which it formats as a double.
type spelloutNumber struct {
	i       int64
	x       float64
	isFloat bool
}

func (n spelloutNumber) format(f spellout.Format) string {
	if n.isFloat {
		return f.FormatFloat(n.x)
	}
	return f.FormatInt(n.i)
}

// literal returns n as a Go expression of its type.
func (n spelloutNumber) literal() string {
	switch {
	case !n.isFloat:
		return strconv.FormatInt(n.i, 10)
	case math.IsNaN(n.x):
		return "math.NaN()"
	case math.IsInf(n.x, 1):
		return "math.Inf(1)"
	case math.IsInf(n.x, -1):
		return "math.Inf(-1)"
	}
	s := strconv.FormatFloat(n.x, 'g', -1, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return s
}

func renderSpellout(s State) templ.Component {
	var v spelloutView
	tag, err := parseTag(s["locale"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag, v.Dir = tag.String(), dir(tag)
	text := strings.TrimSpace(s["number"])
	var n spelloutNumber
	if n.i, err = strconv.ParseInt(text, 10, 64); err != nil {
		n.isFloat = true
		if n.x, err = strconv.ParseFloat(text, 64); err != nil {
			v.Errs = append(v.Errs, strconv.Quote(text)+" isn't a number")
			return spelloutResult(v)
		}
	}
	for _, name := range spellout.RuleSets(tag) {
		f, _ := spellout.WithRuleSet(tag, name)
		v.Rows = append(v.Rows, spelloutRow{RuleSet: name, Out: n.format(f)})
	}
	v.Lines = []CodeLine{
		{Code: "tag := locale.MustParse(" + quote(v.Tag) + ")"},
		{Code: "spellout.New(tag).Format(" + n.literal() + ")", Result: v.Rows[0].Out},
		{
			Code:   "spellout.Duration(tag).Format(" + n.literal() + ")",
			Result: n.format(spellout.Duration(tag)),
		},
	}
	return spelloutResult(v)
}
