package number

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unsafe"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

// TestDecimal ensures that [Decimal] formats numbers as ICU does,
// with the symbols, digits and grouping of the locale.
func TestDecimal(t *testing.T) {
	f := func(t *testing.T, tag string, x float64, expect string) {
		t.Helper()
		s, _ := Decimal(locale.MustParse(tag)).FormatFloat(x)
		test.RequireEqual(t, expect, s, "%s %v", tag, x)
	}

	f(t, "en", 1234567.891, "1,234,567.891")
	f(t, "en", -1234.5678, "-1,234.568")
	f(t, "en", 0.0005, "0")
	f(t, "en", 0.0015, "0.002")
	f(t, "en", math.Copysign(0, -1), "-0")
	f(t, "en", math.NaN(), "NaN")
	f(t, "en", math.Copysign(math.NaN(), -1), "-NaN")
	f(t, "en", math.Inf(1), "∞")
	f(t, "en", math.Inf(-1), "-∞")
	f(t, "en", 1e21, "1,000,000,000,000,000,000,000")
	f(t, "de", 1234567.891, "1.234.567,891")
	f(t, "de-CH", 1234567.891, "1'234'567.891")
	f(t, "fr", 1234567.891, "1\u202f234\u202f567,891")
	// At least two digits before a separator.
	f(t, "es", 1234, "1234")
	f(t, "es", 12345, "12.345")
	// es-MX inherits from es-419, which has other separators.
	f(t, "es-MX", 1234, "1,234")
	f(t, "en-IN", 1234567.891, "12,34,567.891")
	f(t, "tok", 1234567, "1\u00a023\u00a045\u00a067")
	// The likely script of uz-AF is Arab, and that of uz Latn.
	f(t, "uz-AF", 1234.5, "۱٬۲۳۴٫۵")
	f(t, "uz-AF-u-nu-latn", 1234.5, "1.234,5")
	f(t, "uz", 1234.5, "1\u00a0234,5")
	f(t, "ar", 1234567.891, "1,234,567.891")
	f(t, "ar", -1, "\u200e-1")
	f(t, "ar-EG", 1234567.891, "١٬٢٣٤٬٥٦٧٫٨٩١")
	f(t, "ar-EG", -1, "\u061c-١")
	f(t, "ar-EG", math.NaN(), "ليس\u00a0رقمًا")
	f(t, "fa", 1234567.891, "۱٬۲۳۴٬۵۶۷٫۸۹۱")
	f(t, "fa", -1, "\u200e\u2212۱")
	f(t, "bn", 1234567.891, "১২,৩৪,৫৬৭.৮৯১")
	f(t, "und", 1234.5, "1,234.5")
	f(t, "de-CH-u-co-phonebk", 1234.5, "1'234.5")
	f(t, "de-CH-1901", 1234.5, "1'234.5")
	f(t, "en-u-nu-arab", 1234, "١٬٢٣٤")
}

// TestNumberingSystem ensures that [Decimal], [Percent] and [Currency] take
// the numbering system of the keyword nu as ICU does: with the symbols
// of the locale in that system, or else of the root locale, or else in latn.
func TestNumberingSystem(t *testing.T) {
	f := func(t *testing.T, tag string, x float64, expect string) {
		t.Helper()
		s, _ := Decimal(locale.MustParse(tag)).FormatFloat(x)
		test.RequireEqual(t, expect, s, "%s %v", tag, x)
	}

	f(t, "en-u-nu-arab", -1234.5, "\u061c-١٬٢٣٤٫٥")
	f(t, "de-u-nu-arab", -1234.5, "\u061c-١٬٢٣٤٫٥")
	f(t, "en-u-nu-arabext", -1234.5, "\u200e-\u200e۱٬۲۳۴٫۵")
	f(t, "ur-IN-u-nu-arabext", -1234.5, "\u200e-\u200e۱٬۲۳۴٫۵")
	f(t, "en-u-nu-thai", -1234.5, "-๑,๒๓๔.๕")
	f(t, "de-u-nu-thai", -1234.5, "-๑.๒๓๔,๕")
	f(t, "en-u-nu-mymr", 1234.5, "၁,၂၃၄.၅")
	f(t, "my-u-nu-latn", 1234.5, "1,234.5")
	f(t, "ar-EG-u-nu-latn", -1234.5, "\u200e-1,234.5")
	f(t, "fa-u-nu-latn", -1234.5, "\u200e\u22121,234.5")
	f(t, "en-u-nu-arab", math.NaN(), "NaN")
	// hanidec has the digit 〇, outside the run 一 to 九.
	f(t, "zh-u-nu-hanidec", 1203.5, "一,二〇三.五")
	// Algorithmic numbering systems take latn.
	f(t, "en-u-nu-roman", 12, "12")
	f(t, "ja-u-nu-traditio", 12, "12")
	f(t, "ta-u-nu-traditio", 1234.5, "1,234.5")
	// The keywords native, traditio and finance fall back to default.
	f(t, "ar-u-nu-native", -1234.5, "\u061c-١٬٢٣٤٫٥")
	f(t, "hi-u-nu-native", 1234.5, "१,२३४.५")
	f(t, "en-u-nu-native", 1234.5, "1,234.5")
	f(t, "ar-EG-u-nu-default", 1234.5, "١٬٢٣٤٫٥")
	f(t, "ar-u-nu-finance", 1234.5, "1,234.5")
	// ICU fails on an unknown numbering system.
	f(t, "en-u-nu-xyz", 1234.5, "1,234.5")

	s, _ := Percent(locale.MustParse("en-u-nu-arab")).FormatFloat(-0.125)
	test.RequireEqual(t, "\u061c-١٢٪\u061c", s)
	s, _ = Currency(locale.MustParse("en-u-nu-arab"), currency.USD).FormatFloat(-1234.5)
	test.RequireEqual(t, "\u061c-١٬٢٣٤٫٥٠\u00a0$", s)
	// The digits of hanidec take no currency spacing.
	hanidec := Currency(locale.MustParse("en-AU-u-nu-hanidec"), currency.EUR)
	s, _ = hanidec.FormatFloat(-1234.5)
	test.RequireEqual(t, "-EUR一,二三四.五〇", s)
}

// TestPercent ensures that [Percent] formats numbers multiplied by 100 as ICU does.
func TestPercent(t *testing.T) {
	f := func(t *testing.T, tag string, x float64, expect string) {
		t.Helper()
		s, _ := Percent(locale.MustParse(tag)).FormatFloat(x)
		test.RequireEqual(t, expect, s, "%s %v", tag, x)
	}

	f(t, "en", 0.256, "26%")
	f(t, "en", -0.5, "-50%")
	f(t, "en", 0, "0%")
	f(t, "en", math.Inf(1), "∞%")
	f(t, "fr", 0.25, "25\u00a0%")
	f(t, "tr", 0.25, "%25")
	f(t, "tr", -0.25, "-%25")
	f(t, "eu", 0.25, "%\u00a025")
	// A pattern with a negative subpattern.
	f(t, "blo", -0.25, "%\u00a0-25")
	f(t, "ar-EG", 0.25, "٢٥٪\u061c")
	f(t, "en-IN", 12345.67, "12,34,567%")
}

// TestCurrency ensures that [Currency] formats amounts as ICU does, with the
// currency format, the symbol and the fraction digits of the currency,
// and that [Format.WithSymbol] sets other symbols.
func TestCurrency(t *testing.T) {
	f := func(t *testing.T, tag, code string, x float64, symbol, narrow, iso string) {
		t.Helper()
		l, c := locale.MustParse(tag), currency.MustParse(code)
		cf := Currency(l, c)
		test.RequireEqual(t, symbol, str(cf.Format(x)), "%s %s %v", tag, code, x)
		test.RequireEqual(t,
			narrow,
			str(cf.WithSymbol(c.NarrowSymbol(l)).Format(x)),
			"%s %s %v", tag, code, x)
		test.RequireEqual(t,
			iso,
			str(cf.WithSymbol(code).Format(x)),
			"%s %s %v", tag, code, x)
	}

	f(t, "en", "USD", 1234.5, "$1,234.50", "$1,234.50", "USD\u00a01,234.50")
	f(t, "en", "USD", -1234567.891,
		"-$1,234,567.89", "-$1,234,567.89", "-USD\u00a01,234,567.89")
	// No space separates a symbol from NaN or infinity.
	f(t, "en", "USD", math.NaN(), "$NaN", "$NaN", "USDNaN")
	f(t, "en", "USD", math.Inf(-1), "-$∞", "-$∞", "-USD∞")
	f(t, "en", "CAD", 2.5, "CA$2.50", "$2.50", "CAD\u00a02.50")
	// The fraction digits are those of the currency.
	f(t, "en", "BHD", 0.005, "BHD\u00a00.005", "BHD\u00a00.005", "BHD\u00a00.005")
	f(t, "ja", "JPY", 1234.5, "￥1,234", "￥1,234", "JPY\u00a01,234")
	f(t, "ja", "JPY", -1234567.891, "-￥1,234,568", "-￥1,234,568", "-JPY\u00a01,234,568")
	f(t, "de", "EUR", 1234.5, "1.234,50\u00a0€", "1.234,50\u00a0€", "1.234,50\u00a0EUR")
	f(t, "de", "EUR", math.NaN(), "NaN\u00a0€", "NaN\u00a0€", "NaN\u00a0EUR")
	// de-AT and fr-CH have their own currency separators.
	f(t, "de-AT", "EUR", 1234.5,
		"€\u00a01.234,50", "€\u00a01.234,50", "EUR\u00a01.234,50")
	f(t, "fr-CH", "CHF", 1234.5,
		"1'234.50\u00a0CHF", "1'234.50\u00a0fr.", "1'234.50\u00a0CHF")
	// No space separates a symbol from the minus sign that follows it.
	f(t, "de-CH", "CHF", -1234567.891,
		"CHF-1'234'567.89", "Fr.-1'234'567.89", "CHF-1'234'567.89")
	f(t, "de-CH", "CHF", math.Inf(-1), "CHF-∞", "Fr.-∞", "CHF-∞")
	f(t, "nl", "EUR", -1234567.891,
		"€\u00a0-1.234.567,89", "€\u00a0-1.234.567,89", "EUR\u00a0-1.234.567,89")
	f(t, "sw", "USD", math.NaN(), "US$\u00a0NaN", "$\u00a0NaN", "USD\u00a0NaN")
	// en-BE inherits the format of EUR, with its separators, from en-150.
	f(t, "en-BE", "EUR", -1234567.891,
		"-€1,234,567.89", "-€1,234,567.89", "-EUR\u00a01,234,567.89")
	// pt-PT sets the separators of PTE, and needs 2 digits for grouping.
	f(t, "pt-PT", "PTE", 1234.5,
		"1234$50\u00a0\u200b", "1234$50\u00a0\u200b", "1234$50\u00a0PTE")
	f(t, "pt-PT", "PTE", -1234567.891,
		"-1,234,567$89\u00a0\u200b",
		"-1,234,567$89\u00a0\u200b",
		"-1,234,567$89\u00a0PTE")
	f(t, "en-IN", "INR", -1234567.891,
		"-₹12,34,567.89", "-₹12,34,567.89", "-INR\u00a012,34,567.89")
	f(t, "ar-EG", "EGP", 2.5,
		"\u200f٢٫٥٠\u00a0ج.م.\u200f", "\u200f٢٫٥٠\u00a0E£", "\u200f٢٫٥٠\u00a0EGP")
	f(t, "ar-EG", "EGP", -1234567.891,
		"\u061c-\u200f١٬٢٣٤٬٥٦٧٫٨٩\u00a0ج.م.\u200f",
		"\u061c-\u200f١٬٢٣٤٬٥٦٧٫٨٩\u00a0E£",
		"\u061c-\u200f١٬٢٣٤٬٥٦٧٫٨٩\u00a0EGP")
	f(t, "he", "ILS", -1234567.891,
		"\u200f\u200e-1,234,567.89\u00a0\u200f₪",
		"\u200f\u200e-1,234,567.89\u00a0\u200f₪",
		"\u200f\u200e-1,234,567.89\u00a0\u200fILS")
}

// TestAccounting ensures that [Accounting] formats amounts as ICU's NumberFormatter does.
func TestAccounting(t *testing.T) {
	f := func(t *testing.T, tag, code string, x float64, expect string) {
		t.Helper()
		s, _ := Accounting(locale.MustParse(tag), currency.MustParse(code)).FormatFloat(x)
		test.RequireEqual(t, expect, s, "%s %s %v", tag, code, x)
	}

	f(t, "en", "USD", -1234.5, "($1,234.50)")
	f(t, "en", "USD", 1234.5, "$1,234.50")
	// -0, and amounts that round to 0, stay negative.
	f(t, "en", "USD", math.Copysign(0, -1), "($0.00)")
	f(t, "en", "USD", -0.001, "($0.00)")
	f(t, "en", "USD", math.NaN(), "$NaN")
	f(t, "en", "USD", math.Inf(-1), "($∞)")
	f(t, "ja", "JPY", -1234.5, "(￥1,234)")
	f(t, "nl", "EUR", -1234.5, "(€\u00a01.234,50)")
	f(t, "fr", "EUR", -1234.5, "(1\u202f234,50\u00a0€)")
	f(t, "fr-CH", "CHF", -1234.5, "(1'234.50\u00a0CHF)")
	f(t, "tr", "EUR", -1234.5, "(€1.234,50)")
	f(t, "fa-AF", "AFN", -1234.5, "\u200e(؋\u00a0۱٬۲۳۴)")
	f(t, "ar", "EGP", -1234.5, "(\u061c1,234.50\u00a0ج.م.\u200f)")
	f(t, "he", "ILS", -1234.5, "\u200f\u200e-1,234.50\u00a0\u200f₪")
	f(t, "bn", "BDT", -1234567.5, "(১২,৩৪,৫৬৭.৫০৳)")
	// Locales without parentheses. es-MX inherits the format of es-419.
	f(t, "de", "EUR", -1234.5, "-1.234,50\u00a0€")
	f(t, "de-CH", "CHF", -1234.5, "CHF-1'234.50")
	f(t, "es-419", "MXN", -1234.5, "-MXN\u00a01,234.50")
	f(t, "es-MX", "MXN", -1234.5, "-$1,234.50")
	// en-IN groups by thousands here, unlike in its currency format.
	f(t, "en-IN", "INR", -1234567.891, "(₹1,234,567.89)")
	// ar has parentheses in latn only.
	f(t, "ar-EG", "EGP", -1234.5, "\u061c-\u200f١٬٢٣٤٫٥٠\u00a0ج.م.\u200f")
	f(t, "ar-EG-u-nu-latn", "EGP", -1234.5, "(\u061c1,234.50\u00a0ج.م.\u200f)")
	// Currencies with a pattern of their own keep it, such as EUR in en-150.
	f(t, "tr", "TRY", -1234.5, "-₺1.234,50")
	f(t, "en-150", "EUR", -1234.5, "-€1,234.50")
	f(t, "en-150", "USD", -1234.5, "-1,234.50\u00a0US$")
	f(t, "pt-PT", "PTE", -1234.5, "-1234$50\u00a0\u200b")

	en, nl := locale.MustParse("en"), locale.MustParse("nl")
	narrow := currency.CAD.NarrowSymbol(en)
	g := func(t *testing.T, f Format, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, str(f.FormatFloat(-1234.5)))
	}
	g(t, Accounting(en, currency.USD).WithSymbol("USD"), "(USD\u00a01,234.50)")
	g(t, Accounting(en, currency.CAD).WithSymbol(narrow), "($1,234.50)")
	g(t, Accounting(nl, currency.EUR).WithSymbol("EUR"), "(EUR\u00a01.234,50)")
}

// TestAccountingSkeleton ensures that [Accounting] matches [Skeleton] in every locale.
func TestAccountingSkeleton(t *testing.T) {
	codes := []string{"EUR", "USD", "JPY", "BHD"}
	for _, list := range currencyFormats {
		for _, f := range list {
			if !slices.Contains(codes, f.code) {
				codes = append(codes, f.code)
			}
		}
	}
	xs := []float64{
		0, math.Copysign(0, -1), 1, -1, -1234.5678, 12345678.9, 0.001, -0.001,
		math.NaN(), math.Inf(-1),
	}
	for i := range localeIDs.Len() {
		tag := locale.MustParse(localeIDs.Key(i))
		for _, code := range codes {
			sk, err := Skeleton(tag, "currency/"+code+" sign-accounting")
			test.RequireNoErr(t, err, "%s %s", tag, code)
			f := Accounting(tag, currency.MustParse(code))
			for _, x := range xs {
				test.RequireEqual(t,
					str(sk.FormatFloat(x)),
					str(f.FormatFloat(x)),
					"%s %s %v", tag, code, x)
			}
		}
	}
}

// TestWithSymbol ensures that a no-break space separates the symbol
// of [Format.WithSymbol] from a digit next to it, unless the character
// of the symbol next to the digit is a symbol or a separator.
func TestWithSymbol(t *testing.T) {
	prefix := formatOf(&format{
		posPrefix: "¤", negPrefix: "-¤", decimal: ".", nan: "NaN", zero: '0',
		currency: true, minInt: 1,
	})
	suffix := formatOf(&format{
		posSuffix: "¤", negPrefix: "-", negSuffix: "¤",
		decimal: ".", nan: "NaN", zero: '0', currency: true, minInt: 1,
	})
	// fraction has no integer digits next to the prefix.
	fraction := formatOf(&format{
		posPrefix: "¤", negPrefix: "-¤", decimal: ".", zero: '0',
		currency: true, layout: newLayout(2, 2, 0, 0, 0),
	})
	f := func(t *testing.T, f Format, symbol string, x float64, expect string) {
		t.Helper()
		test.RequireEqual(t,
			expect,
			str(f.WithSymbol(symbol).Format(x)),
			"%q %v", symbol, x)
	}

	f(t, prefix, "CAD", 5, "CAD\u00a05")
	f(t, prefix, "CAD", -5, "-CAD\u00a05")
	f(t, prefix, "$US", 5, "$US\u00a05")
	f(t, prefix, "US$", 5, "US$5")
	f(t, prefix, "X\u00a0", 5, "X\u00a05")
	f(t, prefix, "X ", 5, "X 5")
	f(t, prefix, "", 5, "5")
	f(t, prefix, "CAD", math.NaN(), "CADNaN")
	f(t, suffix, "CAD", 5, "5\u00a0CAD")
	f(t, suffix, "CAD", -5, "-5\u00a0CAD")
	f(t, suffix, "US$", 5, "5\u00a0US$")
	f(t, suffix, "$US", 5, "5$US")
	f(t, suffix, "CAD", math.NaN(), "NaNCAD")
	f(t, fraction, "CAD", 0.5, "CAD.50")
	f(t, fraction, "CAD", 1, "CAD\u00a01.00")
	// Decimal and percent formats have no currency symbol.
	en := locale.MustParse("en")
	f(t, Decimal(en), "CAD", 5, "5")
	f(t, Percent(en), "CAD", 0.05, "5%")
	f(t, Format{}, "CAD", 5, "5")
}

func formatOf(f *format) Format { return Format{f: f, layout: f.layout} }

// TestASCIISymbols ensures that asciiSymbols has the ASCII symbols and separators.
func TestASCIISymbols(t *testing.T) {
	for c := range rune(0x80) {
		test.RequireEqual(t,
			unicode.In(c, unicode.S, unicode.Z),
			asciiSymbols[c>>6]>>(c&63)&1 == 1,
			"%q", c)
	}
}

// TestWithFractionDigits ensures that [Format.WithFractionDigits] sets the fraction
// digits, to which numbers round half to even.
func TestWithFractionDigits(t *testing.T) {
	f := func(t *testing.T, minDigits, maxDigits int, x float64, expect string) {
		t.Helper()
		format := Decimal(locale.MustParse("en")).WithFractionDigits(minDigits, maxDigits)
		s, _ := format.FormatFloat(x)
		test.RequireEqual(t, expect, s, "%d %d %v", minDigits, maxDigits, x)
	}

	f(t, 0, 0, 0.5, "0")
	f(t, 0, 0, 1.5, "2")
	f(t, 0, 0, 2.5, "2")
	f(t, 0, 0, -2.5, "-2")
	f(t, 2, 2, 1.005, "1.00")
	f(t, 2, 2, 1.015, "1.02")
	f(t, 2, 2, 1.5, "1.50")
	f(t, 2, 2, 9.999, "10.00")
	f(t, 1, 3, 1, "1.0")
	f(t, 0, 18, 0.1, "0.1")
	f(t, 0, 18, 1.5e-18, "0.000000000000000002")
	// Out of range.
	f(t, -1, 30, 1e-19, "0")
	f(t, 5, 2, 1.5, "1.50000")
}

// TestWithGrouping ensures that [Format.WithGrouping] sets group sizes and minimum.
func TestWithGrouping(t *testing.T) {
	f := func(t *testing.T, tag string, p, s, m int, x float64, expect string) {
		t.Helper()
		format := Decimal(locale.MustParse(tag)).WithGrouping(p, s, m)
		test.RequireEqual(t,
			expect,
			str(format.FormatFloat(x)),
			"%s %d %d %d", tag, p, s, m)
	}

	f(t, "en", 3, 2, 1, 1234567.5, "12,34,567.5")
	f(t, "en", 3, 0, 1, 1234567, "1,234,567")
	f(t, "en", 0, 0, 0, 1234567, "1234567")
	f(t, "en", 4, 4, 1, 1234567, "123,4567")
	f(t, "en", 3, 3, 3, 12345, "12345")
	f(t, "en", 3, 3, 3, 123456, "123,456")
	// They replace the Indian grouping of hi and the minimum grouping digits of es.
	f(t, "hi", 3, 3, 1, 1234567, "1,234,567")
	f(t, "es", 3, 3, 1, 1234, "1.234")
	f(t, "ar-EG", 3, 2, 1, 1234567, "١٢٬٣٤٬٥٦٧")
	// Out of range.
	f(t, "en", -1, 3, 1, 1234567, "1234567")
	f(t, "en", 300, 3, 1, 1234567, "1234567")
	f(t, "en", 3, -1, 0, 1234, "1,234")

	test.RequireEqual(t, "1,234", str(Format{}.WithGrouping(3, 3, 1).FormatInt(1234)))
	c := Currency(locale.MustParse("en"), currency.USD).WithGrouping(0, 0, 0)
	test.RequireEqual(t, "-$1234.50", str(c.FormatFloat(-1234.5)))
}

// TestFormatInt ensures that [Format.FormatInt] and [Format.FormatUint]
// format integers of any size.
func TestFormatInt(t *testing.T) {
	en := Decimal(locale.MustParse("en"))
	test.RequireEqual(t, "-9,223,372,036,854,775,808", str(en.FormatInt(math.MinInt64)))
	test.RequireEqual(t, "18,446,744,073,709,551,615", str(en.FormatUint(math.MaxUint64)))
	test.RequireEqual(t, "0", str(en.FormatUint(0)))
	test.RequireEqual(t, "5.00", str(en.WithFractionDigits(2, 2).FormatInt(5)))
	test.RequireEqual(t, "-1,200%", str(Percent(locale.MustParse("en")).FormatInt(-12)))
}

// TestSetUint ensures that setUint sets the digits of numbers of each length.
func TestSetUint(t *testing.T) {
	var us []uint64
	for _, p := range pow10u {
		us = append(us, p-1, p, p+1)
	}
	us = append(us, math.MaxUint64)
	for _, u := range us {
		var d decimal
		d.setUint(u)
		s := strconv.FormatUint(u, 10)
		if u == 0 {
			s = ""
		}
		test.RequireEqual(t, strings.TrimRight(s, "0"), string(d.digits[:d.n]), "%d", u)
		test.RequireEqual(t, len(s), d.point, "%d", u)
	}
}

// str returns s.
func str(s string, _ plural.Operands) string { return s }

// TestFormat ensures that the Format methods return the string and the operands
// of the Append methods.
func TestFormat(t *testing.T) {
	f := Decimal(locale.MustParse("ar-EG")).WithFractionDigits(1, 2)
	b, o := f.AppendFloat(nil, -1234.567)
	s, so := f.FormatFloat(-1234.567)
	test.RequireEqual(t, string(b), s)
	test.RequireEqual(t, o, so)
	b, o = f.AppendInt(nil, -1234)
	s, so = f.FormatInt(-1234)
	test.RequireEqual(t, string(b), s)
	test.RequireEqual(t, o, so)
	b, o = f.AppendUint(nil, 1234)
	s, so = f.FormatUint(1234)
	test.RequireEqual(t, string(b), s)
	test.RequireEqual(t, o, so)
}

// TestAppend ensures that [Format.Append] and [Format.Format] write values
// of every [Value] type with their operands.
func TestAppend(t *testing.T) {
	type celsius float64
	type count uint8
	en := Decimal(locale.MustParse("en"))
	requireValue(t, en, -1234, "-1,234")
	requireValue(t, en, int8(math.MinInt8), "-128")
	requireValue(t, en, int16(math.MinInt16), "-32,768")
	requireValue(t, en, int32(math.MinInt32), "-2,147,483,648")
	requireValue(t, en, int64(math.MaxInt32), "2,147,483,647")
	requireValue(t, en, uint(1234), "1,234")
	requireValue(t, en, uint8(math.MaxUint8), "255")
	requireValue(t, en, uint16(math.MaxUint16), "65,535")
	requireValue(t, en, uint32(math.MaxUint32), "4,294,967,295")
	requireValue(t, en, uint64(math.MaxUint32), "4,294,967,295")
	requireValue(t, en, uintptr(1234), "1,234")
	requireValue(t, en, -1234.5678, "-1,234.568")
	requireValue(t, en, celsius(-1.5), "-1.5")
	requireValue(t, en, count(7), "7")
	en = en.WithFractionDigits(0, 18)
	requireValue(t, en, float32(0.1), "0.1")
	requireValue(t, en, float32(1.1), "1.1")
	requireValue(t, en, float32(-1234.5678), "-1,234.5677")
	requireValue(t, en, float32(1<<24+1), "16,777,216")
	requireValue(t, en, float32(1.5e-10), "0.00000000015")
	requireValue(t, en, float32(1e-45), "0")
	requireValue(t, en, 0.1, "0.1")
}

// requireValue requires that f.Append and f.Format write x as expect,
// with its operands.
func requireValue[T Value](t *testing.T, f Format, x T, expect string) {
	t.Helper()
	b, o := f.Append(nil, x)
	test.RequireEqual(t, expect, string(b), "%T %v", x, x)
	s, so := f.Format(x)
	test.RequireEqual(t, expect, s, "%T %v", x, x)
	test.RequireEqual(t, o, so, "%T %v", x, x)
	operands, err := plural.ParseOperands(strings.ReplaceAll(expect, ",", ""))
	test.RequireNoErr(t, err)
	test.RequireEqual(t, operands, o, "%T %v", x, x)
}

// TestZero ensures that the zero [Format] is the decimal format of [locale.Root].
func TestZero(t *testing.T) {
	root := Decimal(locale.Root)
	test.RequireEqual(t,
		str(root.FormatFloat(-1234.5)),
		str(Format{}.FormatFloat(-1234.5)))
	test.RequireEqual(t,
		str(root.FormatFloat(math.NaN())),
		str(Format{}.FormatFloat(math.NaN())))
	test.RequireEqual(t, str(root.FormatInt(-1234)), str(Format{}.FormatInt(-1234)))
	test.RequireEqual(t, str(root.FormatUint(1234)), str(Format{}.FormatUint(1234)))
	test.RequireEqual(t, "1.50", str(Format{}.WithFractionDigits(2, 2).FormatFloat(1.5)))
}

// TestOperands ensures that the Append methods of [Format] return the operands
// of the number as written.
func TestOperands(t *testing.T) {
	f := func(t *testing.T, format Format, x float64, expect plural.Operands) {
		t.Helper()
		_, o := format.AppendFloat(nil, x)
		test.RequireEqual(t, expect, o, "%v", x)
	}

	en := Decimal(locale.MustParse("en"))
	f(t, en, 1, plural.Operands{I: 1})
	f(t, en, -1.5, plural.Operands{I: 1, V: 1, F: 5, T: 5})
	f(t, en, 1.23456, plural.Operands{I: 1, V: 3, F: 235, T: 235})
	f(t, en, 0.9999, plural.Operands{I: 1})
	f(t, en.WithFractionDigits(2, 2), 1.5, plural.Operands{I: 1, V: 2, F: 50, T: 5})
	f(t, Percent(locale.MustParse("en")), 0.256, plural.Operands{I: 26})
	f(t, en, math.NaN(), plural.Operands{})
	f(t, en, math.Inf(-1), plural.Operands{})
	// An integer of more than 18 digits keeps its last 18 digits plus 10¹⁸.
	f(t, en, 1e21, plural.Operands{I: 1e18})
	_, o := en.AppendUint(nil, math.MaxUint64)
	test.RequireEqual(t, plural.Operands{I: 1e18 + 446744073709551615}, o)
	_, o = en.AppendInt(nil, -1234)
	test.RequireEqual(t, plural.Operands{I: 1234}, o)

	// 1 with a fraction digit is other in English.
	cardinal, _ := plural.LocaleFuncs(locale.MustParse("en"))
	_, o = en.AppendInt(nil, 1)
	test.RequireEqual(t, plural.One, cardinal(o))
	_, o = en.WithFractionDigits(1, 1).AppendInt(nil, 1)
	test.RequireEqual(t, plural.Other, cardinal(o))
}

// TestAllocs ensures that [Decimal], [Percent], [Currency], [Accounting] and the Append
// methods of [Format] don't allocate if dst has room, with the keyword nu or not.
func TestAllocs(t *testing.T) {
	// th has no data of thai, whose digits replace those of latn.
	for _, s := range [...]string{"ar-EG", "en-u-nu-arab", "th-u-nu-thai"} {
		tag := locale.MustParse(s)
		var buf [128]byte
		allocs := testing.AllocsPerRun(100, func() {
			f := Decimal(tag)
			_, _ = f.AppendFloat(buf[:0], -1234567.891)
			_, _ = f.AppendInt(buf[:0], math.MinInt64)
			_, _ = f.AppendUint(buf[:0], math.MaxUint64)
			_, _ = Percent(tag).AppendFloat(buf[:0], 0.25)
			_, _ = Currency(tag, currency.EGP).AppendFloat(buf[:0], -1234.5)
			_, _ = Accounting(tag, currency.EGP).AppendFloat(buf[:0], -1234.5)
			_, _ = Scientific(tag).AppendFloat(buf[:0], -1234.5)
			_, _ = f.Append(buf[:0], float32(-1234.5))
			_, _ = f.Append(buf[:0], int8(-128))
		})
		test.RequireEqual(t, 0.0, allocs, s)
	}
	// The string allocates.
	tag := locale.MustParse("ar-EG")
	var s string
	allocs := testing.AllocsPerRun(100, func() {
		s, _ = Decimal(tag).FormatFloat(1234.5)
	})
	test.RequireEqual(t, 1.0, allocs)
	test.RequireEqual(t, "١٬٢٣٤٫٥", s)
	allocs = testing.AllocsPerRun(100, func() { s, _ = Decimal(tag).Format(1234) })
	test.RequireEqual(t, 1.0, allocs)
	test.RequireEqual(t, "١٬٢٣٤", s)
}

// FuzzAppendFloat ensures that [Format.AppendFloat] returns the operands
// of the number it writes, which parses as x if no fraction digits round away.
func FuzzAppendFloat(f *testing.F) {
	for _, x := range [...]float64{0, 1, -1.5, 1234567.891, 1e21, 5e-324, 0.0005} {
		f.Add(x, 0, 3)
	}
	f.Fuzz(func(t *testing.T, x float64, minDigits, maxDigits int) {
		format := Format{}.WithFractionDigits(minDigits, maxDigits)
		b, o := format.AppendFloat(nil, x)
		requireFloat(t, format, x, b, o)
	})
}

// FuzzAppendFloat32 is [FuzzAppendFloat] for a float32 in [Format.Append].
func FuzzAppendFloat32(f *testing.F) {
	for _, x := range [...]float32{0, 0.1, -1.5, 1234.5677, 1 << 24, 1e38, 1e-45} {
		f.Add(x, 0, 3)
	}
	f.Fuzz(func(t *testing.T, x float32, minDigits, maxDigits int) {
		format := Format{}.WithFractionDigits(minDigits, maxDigits)
		b, o := format.Append(nil, x)
		requireFloat(t, format, x, b, o)
	})
}

// requireFloat requires that b, x in format f, parses as x if no fraction digits
// round away, and that o are its operands.
func requireFloat[T float32 | float64](
	t *testing.T, f Format, x T, b []byte, o plural.Operands,
) {
	t.Helper()
	x64, bitSize := float64(x), 8*int(unsafe.Sizeof(x))
	if math.IsNaN(x64) || math.IsInf(x64, 0) {
		test.RequireEqual(t, plural.Operands{}, o)
		return
	}
	s := strings.ReplaceAll(string(b), ",", "")
	if o.I < pow18 {
		expect, err := plural.ParseOperands(s)
		test.RequireNoErr(t, err, "%v: %s", x, b)
		test.RequireEqual(t, expect, o, "%v: %s", x, b)
	}
	shortest := strconv.FormatFloat(x64, 'f', -1, bitSize)
	if _, frac, _ := strings.Cut(shortest, "."); len(frac) <= f.layout.maxFrac() {
		y, err := strconv.ParseFloat(s, bitSize)
		test.RequireNoErr(t, err, "%v: %s", x, b)
		test.RequireEqual(t, x64, y, "%s", b)
	}
}

// BenchmarkAppendFloat measures [Format.AppendFloat].
func BenchmarkAppendFloat(b *testing.B) {
	for _, c := range [...]struct {
		name, tag string
		x         float64
	}{
		{"en", "en", 1234567.891},
		{"ar-EG", "ar-EG", 1234567.891},
		// 1/3 has more fraction digits than [decimal.setFloat] reads without strconv.
		{"en-third", "en", 1.0 / 3},
	} {
		b.Run(c.name, func(b *testing.B) {
			f := Decimal(locale.MustParse(c.tag))
			var buf [64]byte
			for b.Loop() {
				_, _ = f.AppendFloat(buf[:0], c.x)
			}
		})
	}
}

// BenchmarkAppend measures [Format.Append] for each kind of [Value].
func BenchmarkAppend(b *testing.B) {
	f := Decimal(locale.MustParse("en"))
	var buf [64]byte
	b.Run("float64", func(b *testing.B) {
		for b.Loop() {
			_, _ = f.Append(buf[:0], 1234567.891)
		}
	})
	b.Run("float32", func(b *testing.B) {
		for b.Loop() {
			_, _ = f.Append(buf[:0], float32(1234.567))
		}
	})
	b.Run("int", func(b *testing.B) {
		for b.Loop() {
			_, _ = f.Append(buf[:0], 1234567)
		}
	})
	b.Run("uint8", func(b *testing.B) {
		for b.Loop() {
			_, _ = f.Append(buf[:0], uint8(123))
		}
	})
}

// BenchmarkAppendInt measures [Format.AppendInt].
func BenchmarkAppendInt(b *testing.B) {
	f := Decimal(locale.MustParse("en"))
	var buf [64]byte
	for b.Loop() {
		_, _ = f.AppendInt(buf[:0], 1234567)
	}
}

// BenchmarkDecimal measures [Decimal] for a common tag,
// and for one that finds its formats through its parent.
func BenchmarkDecimal(b *testing.B) {
	for _, s := range [...]string{"en-US", "zh-TW"} {
		tag := locale.MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = Decimal(tag)
			}
		})
	}
}

// BenchmarkCurrency measures [Currency] for a common tag, and for one
// that finds its formats and the symbol through its parents.
func BenchmarkCurrency(b *testing.B) {
	for _, s := range [...]string{"de-DE", "de-CH-1901"} {
		tag := locale.MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = Currency(tag, currency.EUR)
			}
		})
	}
}

// TestRoot ensures that root is the [Decimal] format of [locale.Root].
func TestRoot(t *testing.T) {
	test.RequireEqual(t, Decimal(locale.Root), root)
}
