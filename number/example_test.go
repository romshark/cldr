package number_test

import (
	"fmt"
	"math"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

func ExampleDecimal() {
	for _, tag := range []string{"en", "de", "de-CH", "es", "en-IN", "ar-EG"} {
		f := number.Decimal(locale.MustParse(tag))
		i, _ := f.Format(1234)
		x, _ := f.Format(1234567.891)
		fmt.Println(tag, i, x)
	}
	// Output:
	// en 1,234 1,234,567.891
	// de 1.234 1.234.567,891
	// de-CH 1'234 1'234'567.891
	// es 1234 1.234.567,891
	// en-IN 1,234 12,34,567.891
	// ar-EG ١٬٢٣٤ ١٬٢٣٤٬٥٦٧٫٨٩١
}

func ExamplePercent() {
	for _, tag := range []string{"en", "tr", "en-IN"} {
		f := number.Percent(locale.MustParse(tag))
		x, _ := f.Format(0.256)
		y, _ := f.Format(-12345.67)
		fmt.Println(tag, x, y)
	}
	// Output:
	// en 26% -1,234,567%
	// tr %26 -%1.234.567
	// en-IN 26% -12,34,567%
}

func ExampleScientific() {
	const (
		avogadro = 6.02214076e23    // Particles per mole.
		electron = -1.602176634e-19 // Charge in coulombs.
	)
	english := display.In(locale.MustParse("en"))
	for _, s := range []string{"en", "de", "hi", "fa", "ar-EG"} {
		tag := locale.MustParse(s)
		f := number.Scientific(tag)
		x, _ := f.Format(avogadro)
		y, _ := f.WithFractionDigits(0, 4).Format(math.Pi)
		z, _ := f.WithFractionDigits(2, 2).Format(electron)
		fmt.Printf("%s (%s) %q %q %q\n", tag, english.Name(tag), x, y, z)
	}
	// Output:
	// en (English) "6.02214076E23" "3.1416E0" "-1.60E-19"
	// de (German) "6,02214076E23" "3,1416E0" "-1,60E-19"
	// hi (Hindi) "[6.02214076E23]" "[3.1416E0]" "-[1.60E-19]"
	// fa (Persian) "۶٫۰۲۲۱۴۰۷۶×۱۰^۲۳" "۳٫۱۴۱۶×۱۰^۰" "\u200e−۱٫۶۰×۱۰^\u200e−۱۹"
	// ar-EG (Arabic (Egypt)) "٦٫٠٢٢١٤٠٧٦أس٢٣" "٣٫١٤١٦أس٠" "\u061c-١٫٦٠أس\u061c-١٩"
}

func ExampleCurrency() {
	for _, c := range []struct {
		tag  string
		code currency.Code
	}{
		{"en", currency.USD},
		{"de", currency.EUR},
		{"de-CH", currency.CHF},
		{"ja", currency.JPY},
		{"en-IN", currency.INR},
	} {
		s, _ := number.Currency(locale.MustParse(c.tag), c.code).Format(-1234567.891)
		fmt.Printf("%s %q\n", c.tag, s)
	}
	// Output:
	// en "-$1,234,567.89"
	// de "-1.234.567,89\u00a0€"
	// de-CH "CHF-1'234'567.89"
	// ja "-￥1,234,568"
	// en-IN "-₹12,34,567.89"
}

func ExampleAccounting() {
	for _, c := range []struct {
		tag  string
		code currency.Code
	}{
		{"en", currency.USD},
		{"nl", currency.EUR},
		{"ja", currency.JPY},
		{"de", currency.EUR},
	} {
		s, _ := number.Accounting(locale.MustParse(c.tag), c.code).Format(-1234567.891)
		fmt.Printf("%s %q\n", c.tag, s)
	}
	// Output:
	// en "($1,234,567.89)"
	// nl "(€\u00a01.234.567,89)"
	// ja "(￥1,234,568)"
	// de "-1.234.567,89\u00a0€"
}

func ExampleSkeleton() {
	en := locale.MustParse("en")
	for _, s := range []string{
		"compact-short", "compact-long", "currency/EUR sign-accounting",
		"currency/EUR unit-width-iso-code", "scientific/+ee .00", "percent .0", "%x100",
		"precision-increment/0.05",
	} {
		f, _ := number.Skeleton(en, s)
		x, _ := f.Format(-1234.567)
		fmt.Printf("%-32s %q\n", s, x)
	}
	// Output:
	// compact-short                    "-1.2K"
	// compact-long                     "-1.2 thousand"
	// currency/EUR sign-accounting     "(€1,234.57)"
	// currency/EUR unit-width-iso-code "-EUR\u00a01,234.57"
	// scientific/+ee .00               "-1.23E03"
	// percent .0                       "-1,234.6%"
	// %x100                            "-123,456.7%"
	// precision-increment/0.05         "-1,234.55"
}

func ExamplePattern() {
	us := locale.MustParse("en-US")
	for _, p := range []string{
		"#,##0.00", "0.###", "#,##0 'kg'", "0.0%", "¤#,##0.00;(¤#,##0.00)",
		"¤¤ #,##0.00", "##0.##E0", "#,##0.05", "*_#,###,##0.00",
	} {
		f, _ := number.Pattern(us, p)
		x, _ := f.Format(-1234.567)
		fmt.Printf("%-22s %q\n", p, x)
	}
	// Output:
	// #,##0.00               "-1,234.57"
	// 0.###                  "-1234.567"
	// #,##0 'kg'             "-1,235 kg"
	// 0.0%                   "-123456.7%"
	// ¤#,##0.00;(¤#,##0.00)  "($1,234.57)"
	// ¤¤ #,##0.00            "-USD 1,234.57"
	// ##0.##E0               "-1.23E3"
	// #,##0.05               "-1,234.55"
	// *_#,###,##0.00         "___-1,234.57"
}

func ExampleFormat_WithFractionDigits() {
	f := number.Decimal(locale.MustParse("en")).WithFractionDigits(2, 2)
	for _, x := range []float64{1.5, 1.005, 1.015, 1234.5678} {
		s, _ := f.Format(x)
		fmt.Println(s)
	}
	// Output:
	// 1.50
	// 1.00
	// 1.02
	// 1,234.57
}

func ExampleFormat_WithGrouping() {
	es := number.Decimal(locale.MustParse("es"))
	a, _ := es.Format(1234)
	b, _ := es.WithGrouping(3, 0, 1).Format(1234)
	c, _ := es.WithGrouping(3, 2, 1).Format(1234567)
	d, _ := es.WithGrouping(0, 0, 0).Format(1234567)
	fmt.Println(a, b, c, d)
	// Output: 1234 1.234 12.34.567 1234567
}

func ExampleFormat_Format() {
	type celsius float64
	f := number.Decimal(locale.MustParse("en")).WithFractionDigits(0, 9)
	i, _ := f.Format(uint8(255))
	c, _ := f.Format(celsius(-1.5))
	x, _ := f.Format(float32(0.1))
	y, _ := f.Format(float64(float32(0.1)))
	fmt.Println(i, c, x, y)
	// Output: 255 -1.5 0.1 0.100000001
}

func ExampleFormat_Append() {
	en := locale.MustParse("en")
	cardinal, _ := plural.LocaleFuncs(en)
	f := number.Decimal(en)
	var b []byte
	for _, x := range []float64{1.0004, 1.5} {
		var o plural.Operands
		b, o = f.Append(b[:0], x)
		fmt.Printf("%s: %s\n", b, cardinal(o))
	}
	// Output:
	// 1: one
	// 1.5: other
}

func ExampleFormat_WithSymbol() {
	en := locale.MustParse("en")
	f := number.Currency(en, currency.CAD)
	for _, symbol := range []string{
		currency.CAD.Symbol(en),
		currency.CAD.NarrowSymbol(en),
		currency.CAD.String(),
	} {
		s, _ := f.WithSymbol(symbol).Format(5)
		fmt.Printf("%q\n", s)
	}
	// Output:
	// "CA$5.00"
	// "$5.00"
	// "CAD\u00a05.00"
}

func ExampleFormat_FormatRange() {
	for _, tag := range []string{"en", "de", "fr", "ru"} {
		l := locale.MustParse(tag)
		cardinal, _ := plural.LocaleFuncs(l)
		selectRange := plural.LocaleRangeFunc(l)
		s, start, end := number.Decimal(l).FormatRange(1, 3)
		c := selectRange(cardinal(start), cardinal(end))
		eur, _, _ := number.Currency(l, currency.EUR).FormatRange(3, 5)
		approx, _, _ := number.Decimal(l).FormatRange(5, 5)
		fmt.Printf("%s %s (%s) | %q | %s\n", tag, s, c, eur, approx)
	}
	// Output:
	// en 1–3 (other) | "€3.00 – €5.00" | ~5
	// de 1–3 (other) | "3,00–5,00\u00a0€" | ≈5
	// fr 1–3 (other) | "3,00–5,00\u00a0€" | ≃5
	// ru 1–3 (few) | "3,00–5,00\u00a0€" | ≈5
}
