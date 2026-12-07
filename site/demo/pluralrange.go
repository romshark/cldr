package demo

import (
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/plural"
)

var pluralRangeDemo = Demo{
	ID:      "pluralrange",
	Default: State{"locale": "en", "from": "0", "to": "1"},
	render:  renderPluralRange,
}

// PluralRangePresets are locales with ranges, from and to, that take another
// category than their end.
var PluralRangePresets = [][3]string{
	{"en", "0", "1"},
	{"ar", "0", "1"},
	{"he", "1", "2"},
	{"ka", "1", "5"},
	{"lv", "10", "20"},
	{"mk", "1", "21"},
	{"sl", "5", "101"},
}

type pluralRangeView struct {
	Tag                   string
	Errs                  []string
	From, To              string
	FromCat, ToCat, Range string
}

func renderPluralRange(s State) templ.Component {
	var v pluralRangeView
	tag, err := parseTag(s["locale"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag = tag.String()
	v.From, v.To = strings.TrimSpace(s["from"]), strings.TrimSpace(s["to"])
	from, err1 := plural.ParseOperands(v.From)
	to, err2 := plural.ParseOperands(v.To)
	if err1 != nil || err2 != nil {
		for _, err := range []error{err1, err2} {
			if err != nil {
				v.Errs = append(v.Errs, err.Error())
			}
		}
		return pluralRangeResult(v)
	}
	cardinal, _ := plural.LocaleFuncs(tag)
	v.FromCat, v.ToCat = cardinal(from), cardinal(to)
	v.Range = plural.LocaleRangeFunc(tag)(v.FromCat, v.ToCat)
	return pluralRangeResult(v)
}
