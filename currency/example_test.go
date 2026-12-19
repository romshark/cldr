package currency_test

import (
	"fmt"
	"time"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

func ExampleParse() {
	c, err := currency.Parse("eur")
	fmt.Println(c, err)

	_, err = currency.Parse("EURO")
	fmt.Println("ERR:", err)
	// Output:
	// EUR <nil>
	// ERR: currency: parsing "EURO": invalid syntax
}

func ExampleCode_Digits() {
	fmt.Println(currency.USD.Digits(), currency.JPY.Digits(), currency.BHD.Digits())
	// Output: 2 0 3
}

func ExampleCode_Symbol() {
	for _, tag := range []string{"en", "en-CA", "fr", "ja"} {
		l := locale.MustParse(tag)
		fmt.Println(tag, currency.USD.Symbol(l), currency.USD.NarrowSymbol(l))
	}
	// Output:
	// en $ $
	// en-CA US$ $
	// fr $US $
	// ja $ $
}

func ExampleCode_Name() {
	for _, tag := range []string{"en", "de", "ja"} {
		l := locale.MustParse(tag)
		fmt.Println(tag, currency.USD.Name(l), currency.EUR.Name(l))
	}
	// Output:
	// en US Dollar Euro
	// de US-Dollar Euro
	// ja 米ドル ユーロ
}

func ExampleCode_PluralName() {
	ru := locale.MustParse("ru")
	cardinal, _ := plural.LocaleFuncs(ru)
	for _, n := range []uint64{1, 2, 5} {
		fmt.Println(n, currency.RUB.PluralName(ru, cardinal(plural.Operands{I: n})))
	}
	// Output:
	// 1 российский рубль
	// 2 российских рубля
	// 5 российских рублей
}

func ExampleForRegion() {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	for _, region := range []string{"CH", "DE", "PA", "AQ"} {
		c, ok := currency.ForRegion(region, now)
		fmt.Println(region, c, ok)
	}
	c, _ := currency.ForRegion("DE", time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC))
	fmt.Println("DE in 1995:", c)
	// Output:
	// CH CHF true
	// DE EUR true
	// PA PAB true
	// AQ XXX false
	// DE in 1995: DEM
}

func ExampleForLocale() {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	tags := []string{"de-CH", "en", "en-GB-u-rg-uszzzz", "de-u-cu-chf", "es-419"}
	for _, tag := range tags {
		c, ok := currency.ForLocale(locale.MustParse(tag), now)
		fmt.Println(tag, c, ok)
	}
	// Output:
	// de-CH CHF true
	// en USD true
	// en-GB-u-rg-uszzzz USD true
	// de-u-cu-chf CHF true
	// es-419 XXX false
}

func ExampleUses() {
	// The euro came to HR at midnight in Zagreb, 23:00 in UTC.
	for _, u := range currency.Uses("HR")[:3] {
		fmt.Print(u.Code, " from ", u.From.Format(time.DateTime))
		if !u.To.IsZero() {
			fmt.Print(" to ", u.To.Format(time.DateTime))
		}
		fmt.Println()
	}
	// Output:
	// EUR from 2022-12-31 23:00:00
	// HRK from 1994-05-30 00:00:00 to 2023-01-14 23:00:00
	// HRD from 1991-12-23 00:00:00 to 1995-01-02 00:00:00
}
