package demo

import (
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
)

var currencyDemo = Demo{
	ID: "currency",
	Default: State{
		"locale": "bg",
		// site.js sets the time to now.
		"time": "2026-12-07T12:00",
	},
	render: renderCurrency,
}

// CurrencyLocales show the keywords and regions that [currency.ForLocale] reads.
var CurrencyLocales = []string{
	"bg", "de-CH", "en", "en-GB-u-rg-uszzzz", "de-u-cu-chf", "es-419", "en-ZW",
}

// CurrencyMoment is a locale at a time before a change of currency.
type CurrencyMoment struct {
	Label, Locale, Time string
}

var CurrencyMoments = []CurrencyMoment{
	{"Germany in 1995", "de", "1995-06-01T12:00"},
	{"Lithuania in 1992", "lt", "1992-06-01T12:00"},
	{"Croatia, a minute before the euro", "hr", "2022-12-31T22:59"},
	{"Bulgaria in 2025", "bg", "2025-06-01T12:00"},
	{"Venezuela in 2010", "es-VE", "2010-06-01T12:00"},
}

type currencyUse struct {
	Code, Symbol, Name, From, To string
	Tender, Current              bool
}

type currencyView struct {
	Tag, Dir, Time string
	Region, Name   string
	Errs           []string
	Lines          []CodeLine
	Code           string
	OK, Keyword    bool
	Uses           []currencyUse
}

func renderCurrency(s State) templ.Component {
	var v currencyView
	tag, err := parseTag(s["locale"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return currencyResult(v)
	}
	t, err := parseTime(s["time"], "UTC")
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return currencyResult(v)
	}
	v.Tag, v.Dir = tag.String(), dir(tag)
	v.Time = t.Format("2006-01-02 15:04")
	c, ok := currency.ForLocale(tag, t)
	v.Code, v.OK = c.String(), ok
	if cu, err := currency.Parse(tag.Keyword("cu")); err == nil && cu == c {
		v.Keyword = true
	}
	v.Region = currencyRegion(tag)
	v.Name = english.Region(v.Region)

	v.Lines = []CodeLine{
		{Code: "tag := locale.MustParse(" + quote(v.Tag) + ")"},
		{Code: "t := time.Date(" + t.Format("2006, 1, 2, 15, 4") + ", 0, 0, time.UTC)"},
		{
			Code:   "c, ok := currency.ForLocale(tag, t)",
			Result: v.Code + ", " + strconv.FormatBool(ok),
		},
	}
	if ok {
		amount, _ := number.Currency(tag, c).FormatFloat(1234.5)
		v.Lines = append(v.Lines,
			CodeLine{Code: "c.Name(tag)", Result: quote(c.Name(tag))},
			CodeLine{Code: "number.Currency(tag, c).FormatFloat(1234.5)", Result: amount},
		)
	}
	for _, u := range currency.Uses(v.Region) {
		v.Uses = append(v.Uses, currencyUse{
			Code:   u.Code.String(),
			Symbol: u.Code.Symbol(tag),
			Name:   u.Code.Name(tag),
			From:   formatUse(u.From),
			To:     formatUse(u.To),
			Tender: u.Tender,
			Current: ok && !v.Keyword && u.Code == c && u.Tender &&
				!u.From.After(t) && (u.To.IsZero() || t.Before(u.To)),
		})
	}
	return currencyResult(v)
}

// currencyRegion returns the region that [currency.ForLocale] takes the currency
// of, as it finds it: that of the keyword rg, the region of tag, that of the
// keyword sd, or else the likely region.
func currencyRegion(tag locale.Tag) string {
	if r, ok := keywordRegion(tag.Keyword("rg")); ok {
		return r
	}
	if r := tag.Region(); r != "" {
		return r
	}
	if r, ok := keywordRegion(tag.Keyword("sd")); ok {
		return r
	}
	return tag.Maximize().Region()
}

// keywordRegion returns the region of the value of the keyword rg or sd,
// such as US for uszzzz, if it is regular, as ICU requires. Groupings,
// deprecated codes and ZZ aren't.
func keywordRegion(v string) (string, bool) {
	// Keywords without a value are true. ICU reads them as yes, the region YE.
	if v == "true" || len(v) < 3 || len(v) > 6 {
		return "", false
	}
	r := strings.ToUpper(v[:2])
	t, err := locale.Parse("und-" + r)
	if err != nil || t.Region() != r || r == "ZZ" || english.Region(r) == "" {
		return "", false
	}
	for range locale.Subregions(r) {
		return "", false
	}
	return r, true
}

// formatUse formats the start or end of a [currency.Use], with the time of
// day if it isn't midnight in UTC.
func formatUse(t time.Time) string {
	switch {
	case t.IsZero():
		return ""
	case t.Hour() == 0 && t.Minute() == 0:
		return t.Format(time.DateOnly)
	}
	return t.Format("2006-01-02 15:04")
}
