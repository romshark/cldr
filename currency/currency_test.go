package currency

import (
	"fmt"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/currencyhook"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestParse ensures that [Parse] accepts every code in any case.
func TestParse(t *testing.T) {
	test.RequireEqual(t, XXX, Code{})
	for i := range len(codes) / 3 {
		c := Code{uint16(i)}
		for _, s := range [...]string{c.String(), strings.ToLower(c.String())} {
			actual, err := Parse(s)
			test.RequireNoErr(t, err, s)
			test.RequireEqual(t, c, actual, s)
		}
	}
	actual, err := Parse("uSd")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, USD, actual)
}

// TestParseErr ensures that [Parse] fails on what isn't 3 ASCII letters
// and on unknown codes.
func TestParseErr(t *testing.T) {
	f := func(t *testing.T, s string, expect error) {
		t.Helper()
		_, err := Parse(s)
		test.RequireErrIs(t, expect, err, "%q", s)
		test.RequireErrContains(t, err, fmt.Sprintf("currency: parsing %q: ", s))
	}

	for _, s := range [...]string{
		"", "US", "USDX", "U1D", "U$D", "US\x00", "ÜS",
		// The characters next to the letters in ASCII.
		"@SD", "US[", "`SD", "US{",
	} {
		f(t, s, errSyntax)
	}
	f(t, "ABC", errUnknown)
	// The first code after XXX is ADP, and the last ZWR.
	f(t, "AAA", errUnknown)
	f(t, "ZZZ", errUnknown)
}

// TestParseHook ensures that [currencyhook.Parse] agrees with [Parse] without allocating.
func TestParseHook(t *testing.T) {
	parse := currencyhook.Parse.(func(string) (Code, bool))
	for _, s := range [...]string{"USD", "usd", "XXX", "ZWR", "", "US", "U1D", "ABC"} {
		expect, err := Parse(s)
		c, ok := parse(s)
		test.RequireEqual(t, err == nil, ok, "%q", s)
		test.RequireEqual(t, expect, c, "%q", s)
		allocs := testing.AllocsPerRun(10, func() { _, _ = parse(s) })
		test.RequireEqual(t, 0.0, allocs, "%q", s)
	}
}

// TestMustParse ensures that [MustParse] returns the code of a string,
// and panics if it isn't one.
func TestMustParse(t *testing.T) {
	test.RequireEqual(t, EUR, MustParse("eur"))
	defer func() {
		test.RequireTrue(t, recover() != nil)
	}()
	MustParse("EURO")
}

// TestCode ensures that a code returns its string and fraction digits.
func TestCode(t *testing.T) {
	f := func(t *testing.T, c Code, s string, digits int) {
		t.Helper()
		test.RequireEqual(t, s, c.String())
		b, err := c.AppendText([]byte("x"))
		test.RequireNoErr(t, err)
		test.RequireEqual(t, "x"+s, string(b))
		test.RequireEqual(t, digits, c.Digits(), s)
	}

	f(t, Code{}, "XXX", 2)
	f(t, USD, "USD", 2)
	f(t, JPY, "JPY", 0)
	f(t, BHD, "BHD", 3)
	f(t, MustParse("CLF"), "CLF", 4)
	f(t, MustParse("DEM"), "DEM", 2)
}

// TestCashRounding ensures that [Code.CashRounding] returns the digits and
// increment for cash, those of [Code.Digits] and 0 if they don't differ.
func TestCashRounding(t *testing.T) {
	f := func(t *testing.T, c Code, digits, increment int) {
		t.Helper()
		d, i := c.CashRounding()
		test.RequireEqual(t, digits, d, c)
		test.RequireEqual(t, increment, i, c)
	}

	f(t, CHF, 2, 5)
	f(t, DKK, 2, 50)
	f(t, HUF, 0, 5)
	f(t, SEK, 0, 0)
	f(t, USD, 2, 0)
	f(t, JPY, 0, 0)
	f(t, XXX, 2, 0)
}

// TestAltSymbol ensures that [Code.FormalSymbol] and [Code.VariantSymbol]
// return the symbols of a locale, inherited through its parent locales,
// or [Code.Symbol].
func TestAltSymbol(t *testing.T) {
	f := func(t *testing.T, c Code, tag, formal, variant string) {
		t.Helper()
		l := locale.MustParse(tag)
		test.RequireEqual(t, formal, c.FormalSymbol(l), tag, c)
		test.RequireEqual(t, variant, c.VariantSymbol(l), tag, c)
	}

	f(t, TWD, "zh-Hant", "NT$", "$")
	f(t, TWD, "zh-Hant-HK", "NT$", "NT$")
	f(t, TWD, "zh", "NT$", "NT$")
	f(t, SAR, "en", "SAR", "⃁")
	f(t, SAR, "ja", "SAR", "SR")
	f(t, TRY, "en", "TRY", "TL")
	f(t, TRY, "fr", "TRY", "LT")
	f(t, TRY, "fr-CA", "TRY", "TL")
	// hi has a variant symbol of GEL, but the parent of hi-Latn is en-IN.
	f(t, GEL, "hi", "GEL", "ლ")
	f(t, GEL, "hi-Latn", "GEL", "GEL")
	f(t, USD, "en", "$", "$")
	f(t, USD, "qaa", "US$", "US$")
}

// TestSymbol ensures that [Code.Symbol] and [Code.NarrowSymbol] return
// the symbols of a locale, inherited through its parent locales.
func TestSymbol(t *testing.T) {
	f := func(t *testing.T, c Code, tag, symbol, narrow string) {
		t.Helper()
		l := locale.MustParse(tag)
		test.RequireEqual(t, symbol, c.Symbol(l), tag, c)
		test.RequireEqual(t, narrow, c.NarrowSymbol(l), tag, c)
	}

	f(t, USD, "en", "$", "$")
	f(t, USD, "en-CA", "US$", "$")
	f(t, USD, "fr", "$US", "$")
	f(t, CAD, "en", "CA$", "$")
	f(t, CHF, "en", "CHF", "Fr.")
	f(t, CHF, "fr-CH", "CHF", "fr.")
	f(t, JPY, "ja", "￥", "￥")
	// en-IN has $, though its parent en-001 has US$.
	f(t, USD, "en-001", "US$", "$")
	f(t, USD, "en-IN", "$", "$")
	// A narrow symbol falls back to the symbol, which falls back to the code.
	f(t, MustParse("DEM"), "de", "DM", "DM")
	f(t, MustParse("DEM"), "en", "DEM", "DEM")
	f(t, XXX, "en", "¤", "¤")
	// Unknown locales inherit from the root locale.
	f(t, USD, "qaa", "US$", "$")
	// Variants and extensions don't matter, however long.
	f(t, USD, "en-CA-1901-u-ca-buddhist", "US$", "$")
	f(t, USD, "en-CA-u-ca-buddhist-co-phonebk-cu-eur-nu-latn-x-abcdefgh-abcdefgh",
		"US$", "$")
}

// TestSymbolAllocs ensures that the symbols of a code don't allocate.
func TestSymbolAllocs(t *testing.T) {
	tag := locale.MustParse("en-CA-u-ca-buddhist")
	allocs := testing.AllocsPerRun(100, func() {
		_ = USD.Symbol(tag)
		_ = USD.NarrowSymbol(tag)
		_ = USD.FormalSymbol(tag)
		_ = USD.VariantSymbol(tag)
	})
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkSymbol measures [Code.Symbol] for a locale with the symbol,
// a common tag that inherits it, and a tag that finds it through its parents.
func BenchmarkSymbol(b *testing.B) {
	for _, s := range [...]string{"en", "en-US", "en-CA-1901"} {
		tag := locale.MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = USD.Symbol(tag)
			}
		})
	}
}
