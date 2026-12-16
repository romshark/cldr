package demo

import (
	"slices"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/reltime"
)

var relTimeDemo = Demo{
	ID: "reltime",
	Default: State{
		"offset":  "-1",
		"unit":    "day",
		"method":  "Format",
		"locales": relTimeLocales,
	},
	render: renderRelTime,
}

// RelTimePreset is an offset in a unit that shows the relative times of some locales.
type RelTimePreset struct {
	Label, Offset, Unit, Locales string
}

const relTimeLocales = "en, de, fr, es, pt, it, ru, pl, ja, zh, ko, ar, he, hi"

var RelTimePresets = []RelTimePreset{
	{"Yesterday", "-1", "day", relTimeLocales},
	{"Day after tomorrow", "2", "day", relTimeLocales},
	{"Now", "0", "second", relTimeLocales},
	{"Next quarter", "1", "quarter", relTimeLocales},
	{"Fractions", "1.5", "day", relTimeLocales},
	{"Plural forms", "-22", "hour", "en, ru, uk, pl, cs, lt, sl, ar, cy, ga"},
}

// RelTimeOffsets are the offsets of phrases, such as yesterday, and 3,
// which has none.
var RelTimeOffsets = []string{"-2", "-1", "0", "1", "2", "3"}

// RelTimeUnits are the units of package reltime by name.
var RelTimeUnits = []string{
	"year", "quarter", "month", "week", "day", "hour", "minute", "second",
}

var relTimeUnitNames = map[string]string{
	"year": "reltime.Year", "quarter": "reltime.Quarter", "month": "reltime.Month",
	"week": "reltime.Week", "day": "reltime.Day", "hour": "reltime.Hour",
	"minute": "reltime.Minute", "second": "reltime.Second",
}

var relTimeWidths = [...]struct {
	name string
	f    func(locale.Tag, reltime.Unit) reltime.Format
}{
	{"reltime.Long", reltime.Long},
	{"reltime.Short", reltime.Short},
	{"reltime.Narrow", reltime.Narrow},
}

type relTimeRow struct {
	Tag, Dir, Err string
	Texts         [len(relTimeWidths)]string
}

type relTimeView struct {
	Lines []CodeLine
	Rows  []relTimeRow
	Err   string
}

func renderRelTime(s State) templ.Component {
	var v relTimeView
	n, err := parseNumber(s["offset"])
	if err != nil {
		v.Err = err.Error()
		return relTimeResult(v)
	}
	i := slices.Index(RelTimeUnits, s["unit"])
	if i < 0 {
		v.Err = quote(s["unit"]) + " isn't a unit, such as day"
		return relTimeResult(v)
	}
	u := reltime.Unit(i)
	method := s["method"]
	if method != "Format" && method != "FormatNumeric" {
		v.Err = quote(method) + " isn't Format or FormatNumeric"
		return relTimeResult(v)
	}
	call := ")." + method + "(" + n.String() + ")"
	for _, in := range splitList(s["locales"]) {
		tag, err := parseTag(in)
		if err != nil {
			v.Rows = append(v.Rows, relTimeRow{Tag: in, Err: err.Error()})
			continue
		}
		r := relTimeRow{Tag: tag.String(), Dir: dir(tag)}
		for j, w := range relTimeWidths {
			r.Texts[j] = formatRelTime(w.f(tag, u), method, n)
		}
		if v.Lines == nil {
			v.Lines = []CodeLine{{Code: "tag := locale.MustParse(" + quote(r.Tag) + ")"}}
			for j, w := range relTimeWidths {
				v.Lines = append(v.Lines, CodeLine{
					Code:   w.name + "(tag, " + relTimeUnitNames[s["unit"]] + call,
					Result: r.Texts[j],
				})
			}
		}
		v.Rows = append(v.Rows, r)
	}
	return relTimeResult(v)
}

// formatRelTime calls method of f with n as an int64 or a float64.
func formatRelTime(f reltime.Format, method string, n num) string {
	switch {
	case method == "FormatNumeric" && n.IsFloat:
		return f.FormatNumeric(n.Float)
	case method == "FormatNumeric":
		return f.FormatNumeric(n.Int)
	case n.IsFloat:
		return f.Format(n.Float)
	}
	return f.Format(n.Int)
}
