package demo

import (
	"github.com/a-h/templ"

	"github.com/romshark/cldr/datetime"
	_ "github.com/romshark/cldr/datetime/zonenames"
)

var dateDemo = Demo{
	ID: "datetime",
	Default: State{
		"locale": "fr",
		"time":   "2026-12-05T15:04:05",
		"zone":   "Europe/Paris",
		"hc":     "",
	},
	render: renderDate,
}

var HourCycles = []string{"h11", "h12", "h23", "h24"}

// DateLocales differ in the order, names and digits of their fields.
var DateLocales = []string{"fr", "en-US", "en-GB", "de", "ja", "ko", "ar-EG", "hi"}

type dateRow struct {
	Length, Date, Time string
}

type dateView struct {
	Tag, Dir string
	Errs     []string
	Rows     []dateRow
}

func renderDate(s State) templ.Component {
	var v dateView
	tag, err := parseTag(withKeyword(s["locale"], "hc", s["hc"]))
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag, v.Dir = tag.String(), dir(tag)
	t, err := parseTime(s["time"], s["zone"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return dateResult(v)
	}
	for _, l := range []struct {
		name string
		l    datetime.Length
	}{
		{"Full", datetime.Full},
		{"Long", datetime.Long},
		{"Medium", datetime.Medium},
		{"Short", datetime.Short},
	} {
		v.Rows = append(v.Rows, dateRow{
			Length: l.name,
			Date:   datetime.Date(tag, l.l).Format(t),
			Time:   datetime.Time(tag, l.l).Format(t),
		})
	}
	return dateResult(v)
}
