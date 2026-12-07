package demo

import (
	"github.com/a-h/templ"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/datetime"
	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/unit"
)

// roadSkeleton writes kilometers as a locale writes the length of a road,
// which en-US converts to miles, or to feet if short.
const roadSkeleton = "unit/kilometer usage/road unit-width-full-name"

var ledgerDemo = Demo{
	ID: "ledger",
	Default: State{
		"tags": "en-US, de-CH, fr, es-MX, pt-BR, ru, ar-EG, he, fa, hi, " +
			"th-u-nu-thai, zh-Hant-TW, ja, ko",
		"amount":   "1234.5",
		"currency": "EUR",
		"time":     "2026-12-05T15:04",
		"distance": "42.195",
		// site.js sets prefer from navigator.languages.
		"prefer": "",
	},
	render: renderLedger,
}

type ledgerRow struct {
	Tag, Name, Date, Time, Amount, Distance string
	Dir                                     string
	Err                                     string
	Preferred                               bool
}

type ledgerView struct {
	Rows   []ledgerRow
	Errs   []string
	Prefer string
	Conf   string
}

func renderLedger(s State) templ.Component {
	var v ledgerView
	amount, amountErr := parseNumber(s["amount"])
	if amountErr != nil {
		v.Errs = append(v.Errs, "Amount: "+amountErr.Error())
	}
	cur, err := currency.Parse(s["currency"])
	if err != nil {
		v.Errs = append(v.Errs, "Currency: "+err.Error())
	}
	// The formats of the ledger don't show the zone.
	t, err := parseTime(s["time"], "UTC")
	if err != nil {
		v.Errs = append(v.Errs, "Time: "+err.Error())
	}
	km, kmErr := parseNumber(s["distance"])
	if kmErr != nil {
		v.Errs = append(v.Errs, "Distance: "+kmErr.Error())
	}

	var tags []locale.Tag
	var rows []int
	for _, in := range splitList(s["tags"]) {
		tag, err := parseTag(in)
		if err != nil {
			v.Rows = append(v.Rows, ledgerRow{Tag: in, Err: err.Error()})
			continue
		}
		name := display.Self(tag)
		if name == "" {
			name = english.Name(tag)
		}
		r := ledgerRow{Tag: tag.String(), Name: name, Dir: dir(tag)}
		if !t.IsZero() {
			r.Date = datetime.Date(tag, datetime.Full).Format(t)
			r.Time = datetime.Time(tag, datetime.Short).Format(t)
		}
		if amountErr == nil {
			r.Amount, _ = formatNumber(number.Currency(tag, cur), amount)
		}
		if kmErr == nil {
			if f, err := unit.Skeleton(tag, roadSkeleton); err == nil {
				r.Distance, _ = formatUnit(f, km)
			}
		}
		tags = append(tags, tag)
		rows = append(rows, len(v.Rows))
		v.Rows = append(v.Rows, r)
	}

	if s["prefer"] != "" && len(tags) > 0 {
		desired := locale.ParseAcceptLanguage(s["prefer"])
		i, _, conf := locale.NewMatcher(tags...).Match(desired...)
		if conf != locale.No {
			v.Rows[rows[i]].Preferred = true
			v.Prefer = s["prefer"]
			v.Conf = conf.String()
		}
	}
	return ledgerTable(v)
}
