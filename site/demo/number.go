package demo

import (
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

var numberDemo = Demo{
	ID: "number",
	Default: State{
		"locale":   "en-IN",
		"value":    "-1234567.891",
		"currency": "INR",
		"nu":       "",
		"digits":   "",
		"skeleton": "compact-long",
	},
	render: renderNumber,
}

// NumberingSystems are the nu keyword values that the Numbers demo offers.
var NumberingSystems = []string{
	"latn", "arab", "arabext", "beng", "deva", "fullwide", "hanidec",
	"khmr", "mymr", "thai", "tibt", "native",
}

// SkeletonPresets are [number.Skeleton] inputs that each show a feature.
var SkeletonPresets = []string{
	"compact-long", "compact-short", "currency/EUR sign-accounting",
	"percent precision-integer", "scientific/+ee", "engineering",
	".00 group-off", "sign-always", "numbering-system/arab",
}

type numberRow struct {
	Call, Out, Cat, Err string
}

type numberView struct {
	Tag, Value string
	Dir        string
	Errs       []string
	Rows       []numberRow
	Currency   string
	Symbols    []CodeLine
}

func renderNumber(s State) templ.Component {
	var v numberView
	tagIn := withKeyword(s["locale"], "nu", s["nu"])
	tag, err := parseTag(tagIn)
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag, v.Dir = tag.String(), dir(tag)
	x, err := parseNumber(s["value"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return numberResult(v)
	}
	v.Value = x.String()
	cur, err := currency.Parse(s["currency"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Currency = cur.String()
	cardinal, _ := plural.LocaleFuncs(tag)

	digits, with := -1, ""
	if d, err := strconv.Atoi(s["digits"]); err == nil && d >= 0 {
		digits = d
		with = ".WithFractionDigits(" + strconv.Itoa(d) + ", " + strconv.Itoa(d) + ")"
	}
	row := func(call string, f number.Format, err error) {
		if digits >= 0 {
			f = f.WithFractionDigits(digits, digits)
		}
		r := numberRow{Call: call + with}
		if err != nil {
			r.Err = err.Error()
		}
		var o plural.Operands
		r.Out, o = formatNumber(f, x)
		r.Cat = cardinal(o)
		v.Rows = append(v.Rows, r)
	}
	cc := "currency." + v.Currency
	row("number.Decimal(tag)", number.Decimal(tag), nil)
	row("number.Scientific(tag)", number.Scientific(tag), nil)
	row("number.Percent(tag)", number.Percent(tag), nil)
	row("number.Currency(tag, "+cc+")", number.Currency(tag, cur), nil)
	amountCat := v.Rows[len(v.Rows)-1].Cat
	row("number.Accounting(tag, "+cc+")", number.Accounting(tag, cur), nil)
	sk := strings.TrimSpace(s["skeleton"])
	f, err := number.Skeleton(tag, sk)
	with = ""
	digits = -1
	row("number.Skeleton(tag, "+quote(sk)+")", f, err)

	cashDigits, increment := cur.CashRounding()
	v.Symbols = []CodeLine{
		{cc + ".Symbol(tag)", quote(cur.Symbol(tag))},
		{cc + ".NarrowSymbol(tag)", quote(cur.NarrowSymbol(tag))},
		{cc + ".FormalSymbol(tag)", quote(cur.FormalSymbol(tag))},
		{cc + ".Name(tag)", quote(cur.Name(tag))},
		{
			cc + ".PluralName(tag, " + quote(amountCat) + ")",
			quote(cur.PluralName(tag, amountCat)),
		},
		{cc + ".Digits()", strconv.Itoa(cur.Digits())},
		{
			cc + ".CashRounding()",
			strconv.Itoa(cashDigits) + ", " + strconv.Itoa(increment),
		},
	}
	return numberResult(v)
}
