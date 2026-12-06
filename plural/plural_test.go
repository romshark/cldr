package plural_test

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

// TestLocales ensures that Locales lists each locale once, sorted and valid.
func TestLocales(t *testing.T) {
	locales := plural.Locales()
	test.RequireTrue(t, slices.IsSortedFunc(locales, func(a, b locale.Tag) int {
		return strings.Compare(a.String(), b.String())
	}))
	for _, s := range []string{"und", "en", "fr", "pt-PT"} {
		test.RequireTrue(t, slices.Contains(locales, locale.MustParse(s)), s)
	}
	// Haitian French has no rules of its own and falls back to French.
	test.RequireFalse(t, slices.Contains(locales, locale.MustParse("fr-HT")))
	// The alias sh parses as sr-Latn, which falls back to sr.
	test.RequireFalse(t, slices.Contains(locales, locale.MustParse("sr-Latn")))
	// The alias mo parses as ro, which Locales lists once.
	test.RequireEqual(t, len(locales), len(slices.Compact(slices.Clone(locales))))
	for _, l := range locales {
		test.RequireNoErr(t, l.Validate())
	}
}

// TestLocaleCategories ensures that LocaleCategories returns the categories of a locale.
func TestLocaleCategories(t *testing.T) {
	f := func(
		t *testing.T, tag locale.Tag,
		expectCardinal, expectOrdinal plural.Categories,
	) {
		t.Helper()
		cardinal, ordinal := plural.LocaleCategories(tag)
		test.RequireEqual(t, expectCardinal, cardinal)
		test.RequireEqual(t, expectOrdinal, ordinal)
	}

	f(t, locale.MustParse("en"),
		plural.Categories{One: true, Other: true},
		plural.Categories{One: true, Two: true, Few: true, Other: true},
	)
	f(t, locale.MustParse("en-GB"),
		plural.Categories{One: true, Other: true},
		plural.Categories{One: true, Two: true, Few: true, Other: true},
	)
	f(t, locale.MustParse("en-US"),
		plural.Categories{One: true, Other: true},
		plural.Categories{One: true, Two: true, Few: true, Other: true},
	)
	f(t, locale.MustParse("uk"),
		plural.Categories{One: true, Few: true, Many: true, Other: true},
		plural.Categories{Few: true, Other: true},
	)
	f(t, locale.MustParse("ru"),
		plural.Categories{One: true, Few: true, Many: true, Other: true},
		plural.Categories{Other: true},
	)
	f(t, locale.MustParse("de"),
		plural.Categories{One: true, Other: true},
		plural.Categories{Other: true},
	)
	f(t, locale.MustParse("pt"),
		plural.Categories{One: true, Many: true, Other: true},
		// Portuguese has no ordinal rules beyond other.
		plural.Categories{Other: true})
	f(t, locale.MustParse("fr"),
		plural.Categories{One: true, Many: true, Other: true},
		plural.Categories{One: true, Other: true},
	)
	// Haitian French falls back to French.
	f(t, locale.MustParse("fr-HT"),
		plural.Categories{One: true, Many: true, Other: true},
		plural.Categories{One: true, Other: true},
	)
	f(t, locale.MustParse("ar"),
		plural.Categories{
			Zero: true, One: true, Two: true, Few: true, Many: true, Other: true,
		},
		plural.Categories{Other: true},
	)
	f(t, locale.MustParse("ja"),
		plural.Categories{Other: true},
		plural.Categories{Other: true},
	)
	f(t, locale.MustParse("zh"),
		plural.Categories{Other: true},
		plural.Categories{Other: true},
	)
	// Simplified Chinese (China) falls back to Chinese.
	f(t, locale.MustParse("zh-Hans-CN"),
		plural.Categories{Other: true},
		plural.Categories{Other: true},
	)
	// Latin has no CLDR plural rules and falls back to root.
	f(t, locale.MustParse("la"),
		plural.Categories{Other: true},
		plural.Categories{Other: true},
	)
	// Tags with the language und use root, whatever their other subtags.
	for _, tag := range []string{"und-UA", "und-Arab", "und-US", "und-u-nu-latn"} {
		f(t, locale.MustParse(tag),
			plural.Categories{Other: true},
			plural.Categories{Other: true},
		)
	}
}

// TestLocaleFuncs ensures that the functions of a locale select the category of a number.
func TestLocaleFuncs(t *testing.T) {
	f := func(t *testing.T, id, number, expectCardinal, expectOrdinal string) {
		t.Helper()
		o, err := plural.ParseOperands(number)
		test.RequireNoErr(t, err)
		cardinal, ordinal := plural.LocaleFuncs(locale.MustParse(id))
		test.RequireEqual(t, expectCardinal, cardinal(o), "%s: %s", id, number)
		test.RequireEqual(t, expectOrdinal, ordinal(o), "%s: %s", id, number)
	}

	f(t, "en", "1", plural.One, plural.One)
	f(t, "en", "1.0", plural.Other, plural.One)
	f(t, "en", "2", plural.Other, plural.Two)
	f(t, "en", "23", plural.Other, plural.Few)
	f(t, "en", "113", plural.Other, plural.Other)
	f(t, "ru", "21", plural.One, plural.Other)
	f(t, "ru", "22", plural.Few, plural.Other)
	f(t, "ru", "11", plural.Many, plural.Other)
	f(t, "ru", "1.5", plural.Other, plural.Other)
	// CLDR 38 added many to French for millions.
	f(t, "fr", "1", plural.One, plural.One)
	f(t, "fr", "1000000", plural.Many, plural.Other)
	f(t, "fr", "1c6", plural.Many, plural.Other)
	f(t, "fr", "1.5", plural.One, plural.Other)
	f(t, "ar", "0", plural.Zero, plural.Other)
	f(t, "ar", "103", plural.Few, plural.Other)
	f(t, "ar", "111", plural.Many, plural.Other)
	f(t, "ar", "3.5", plural.Other, plural.Other)
	// Haitian French falls back to French.
	f(t, "fr-HT", "1000000", plural.Many, plural.Other)
	// Latin has no CLDR plural rules and falls back to root.
	f(t, "la", "1", plural.Other, plural.Other)

	// 0 is one in pt but other in pt-PT.
	f(t, "pt", "0", plural.One, plural.Other)
	f(t, "pt-PT", "0", plural.Other, plural.Other)
	// Extensions and private use don't select rules.
	f(t, "pt-PT-u-nu-latn", "0", plural.Other, plural.Other)
	f(t, "pt-PT-t-en", "0", plural.Other, plural.Other)
	f(t, "pt-PT-x-test", "0", plural.Other, plural.Other)
	// A variant is removed first, as the last subtag.
	f(t, "pt-PT-ao1990", "0", plural.Other, plural.Other)
	f(t, "pt-PT-ao1990-u-nu-latn", "0", plural.Other, plural.Other)
	// For plural rules, pt-AO falls back to pt by removing its region.
	f(t, "pt-AO", "0", plural.One, plural.Other)
	f(t, "pt-AO-u-nu-latn", "0", plural.One, plural.Other)

	// The alias mo parses as ro, and ro-MD falls back to ro.
	for _, id := range []string{"ro", "mo", "ro-MD"} {
		f(t, id, "0", plural.Few, plural.Other)
		f(t, id, "1", plural.One, plural.One)
	}
	// Aliases that x/text, with the data of CLDR 32, left as they were.
	// arb is Standard Arabic, which CLDR replaces by its macrolanguage ar.
	f(t, "arb", "0", plural.Zero, plural.Other)
	f(t, "swh", "1", plural.One, plural.Other)

	// As in ICU, a negative exponent, as of 1.2345E-2, is many in Spanish,
	// and in French, though i = 0 is one there: ICU tests many first.
	o := plural.Operands{V: 6, F: 12345, T: 12345, C: -2}
	for _, id := range [...]string{"es", "fr"} {
		cardinal, _ := plural.LocaleFuncs(locale.MustParse(id))
		test.RequireEqual(t, plural.Many, cardinal(o), id)
	}
}

// TestLocaleRangeFunc ensures that the range function of a locale selects
// the category of a range.
func TestLocaleRangeFunc(t *testing.T) {
	f := func(t *testing.T, id, start, end, expect string) {
		t.Helper()
		selectRange := plural.LocaleRangeFunc(locale.MustParse(id))
		test.RequireEqual(t, expect, selectRange(start, end), "%s: %s–%s", id, start, end)
	}

	// 0–1 is other in English, although 1 is one.
	f(t, "en", plural.Other, plural.One, plural.Other)
	f(t, "en", plural.One, plural.Other, plural.Other)
	// 0–1 is one in French, as are 0 and 1.
	f(t, "fr", plural.One, plural.One, plural.One)
	// CLDR lists no one–many in French, as of 1–1000000, so the end decides.
	f(t, "fr", plural.One, plural.Many, plural.Many)
	f(t, "ru", plural.One, plural.Few, plural.Few)
	f(t, "ru", plural.Few, plural.One, plural.One)
	f(t, "ar", plural.Zero, plural.One, plural.Zero)
	f(t, "ar", plural.Few, plural.Many, plural.Many)
	f(t, "ka", plural.One, plural.Other, plural.One)
	f(t, "lv", plural.One, plural.Zero, plural.Other)
	f(t, "sl", plural.One, plural.One, plural.Few)

	// Locales fall back as for their rules.
	f(t, "en-US", plural.Other, plural.One, plural.Other)
	f(t, "ro-MD-u-nu-latn", plural.Few, plural.One, plural.Few)
	f(t, "mo", plural.Few, plural.One, plural.Few)
	// Breton and the root locale have no plural ranges, so the end decides.
	f(t, "br", plural.One, plural.Two, plural.Two)
	f(t, "br", plural.Few, plural.One, plural.One)
	f(t, "und", plural.Other, plural.Other, plural.Other)
	f(t, "la", plural.Other, plural.Other, plural.Other)
}

// TestLocaleRangeFuncCategories ensures that the range function of each locale
// selects one of its cardinal categories.
func TestLocaleRangeFuncCategories(t *testing.T) {
	all := [...]string{
		plural.Zero, plural.One, plural.Two, plural.Few, plural.Many, plural.Other,
	}
	for _, tag := range plural.Locales() {
		cardinal, _ := plural.LocaleCategories(tag)
		selectRange := plural.LocaleRangeFunc(tag)
		for _, start := range all {
			for _, end := range all {
				if !marks(cardinal, start) || !marks(cardinal, end) {
					continue
				}
				c := selectRange(start, end)
				test.RequireTrue(t, marks(cardinal, c),
					"%s: %s–%s: %s", tag, start, end, c)
			}
		}
	}
}

// TestParseOperands ensures that ParseOperands returns the operands of TR35's examples.
func TestParseOperands(t *testing.T) {
	f := func(t *testing.T, number string, expect plural.Operands) {
		t.Helper()
		o, err := plural.ParseOperands(number)
		test.RequireNoErr(t, err, "%s", number)
		test.RequireEqual(t, expect, o, "%s", number)
	}

	// The examples of the plural operands in TR35.
	f(t, "1", plural.Operands{I: 1})
	f(t, "1.0", plural.Operands{I: 1, V: 1})
	f(t, "1.00", plural.Operands{I: 1, V: 2})
	f(t, "1.3", plural.Operands{I: 1, V: 1, F: 3, T: 3})
	f(t, "1.30", plural.Operands{I: 1, V: 2, F: 30, T: 3})
	f(t, "1.03", plural.Operands{I: 1, V: 2, F: 3, T: 3})
	f(t, "1.230", plural.Operands{I: 1, V: 3, F: 230, T: 23})
	f(t, "1200000", plural.Operands{I: 1200000})
	f(t, "1.2c6", plural.Operands{I: 1200000, C: 6})
	f(t, "123c6", plural.Operands{I: 123000000, C: 6})
	f(t, "123c5", plural.Operands{I: 12300000, C: 5})
	f(t, "1200.50", plural.Operands{I: 1200, V: 2, F: 50, T: 5})
	f(t, "1.20050c3", plural.Operands{I: 1200, V: 2, F: 50, T: 5, C: 3})

	f(t, "-1.5", plural.Operands{I: 1, V: 1, F: 5, T: 5})
	f(t, "1.2e6", plural.Operands{I: 1200000, C: 6})
	f(t, "0c999999999", plural.Operands{C: 999999999})
	f(t, "18446744073709551615", plural.Operands{I: 18446744073709551615})
	f(t, "0.9999999999999999999", plural.Operands{
		V: 19, F: 9999999999999999999, T: 9999999999999999999,
	})
}

// TestParseOperandsErr ensures that ParseOperands and OperandsOf reject
// malformed numbers and tell why.
func TestParseOperandsErr(t *testing.T) {
	f := func(t *testing.T, number, expect string) {
		t.Helper()
		message := fmt.Sprintf("plural: parsing %q: %s", number, expect)
		_, err := plural.ParseOperands(number)
		var parseErr plural.ParseError
		test.RequireTrue(t, errors.As(err, &parseErr), "%q", number)
		test.RequireEqual(t, message, err.Error(), "%q", number)
		test.RequireEqual(t, expect, errors.Unwrap(err).Error(), "%q", number)
		_, parseErr = plural.OperandsOf(number)
		test.RequireFalse(t, parseErr.IsZero(), "%q", number)
		test.RequireEqual(t, message, parseErr.Error(), "%q", number)
	}

	for _, number := range []string{
		"", "-", "+1", "1.", ".5", "1..5", "1.5.0", "a", "1a", "--1", " 1",
		"c6", "1c", "1c-6", "1c6.5", "1c6c6",
	} {
		f(t, number, "invalid syntax")
	}
	for _, number := range []string{
		"18446744073709551616", "1c20", "0.99999999999999999999",
		"1c9223372036854775808", "18446744073709551615.5c1",
	} {
		f(t, number, "out of range")
	}
}

// TestParseErrorZero ensures that a valid source number has a zero ParseError
// and that ParseOperands returns nil for it.
func TestParseErrorZero(t *testing.T) {
	_, parseErr := plural.OperandsOf("1.5")
	test.RequireTrue(t, parseErr.IsZero())
	_, err := plural.ParseOperands("1.5")
	test.RequireTrue(t, err == nil)
	test.RequireEqual(t, "plural: valid", plural.ParseError{}.Error())
}

// TestParseOperandsAllocs ensures that ParseOperands allocates only the error
// and that OperandsOf doesn't allocate.
func TestParseOperandsAllocs(t *testing.T) {
	for _, s := range benchmarkNumbers {
		_, err := plural.ParseOperands(s)
		expect := 0.0
		if err != nil {
			expect = 1
		}
		allocs := testing.AllocsPerRun(100, func() { _, _ = plural.ParseOperands(s) })
		test.RequireEqual(t, expect, allocs, "%q", s)
		allocs = testing.AllocsPerRun(100, func() { _, _ = plural.OperandsOf(s) })
		test.RequireEqual(t, 0.0, allocs, "%q", s)
	}
}

// FuzzParseOperands ensures that the operands of any number hold its value and digits.
func FuzzParseOperands(f *testing.F) {
	for _, s := range [...]string{
		"0", "1", "1.0", "1.30", "1.03", "-1.5", "007.50", "1200.50",
		"1.2c6", "1.2e6", "123c5", "1.20050c3", "0.000c999", "0c999999999",
		"18446744073709551615", "0.9999999999999999999",
		"", "-", "--1", "1.", ".5", "1c", "1c6.5", "1c6c6",
		"18446744073709551616", "1c20", "18446744073709551615.5c1",
	} {
		f.Add(s)
	}
	locales := plural.Locales()

	f.Fuzz(func(t *testing.T, s string) {
		o, err := plural.ParseOperands(s)
		// The sign and the letter of the exponent don't change the operands.
		number := strings.TrimPrefix(s, "-")
		for _, same := range [...]string{"-" + number, strings.ReplaceAll(s, "c", "e")} {
			other, otherErr := plural.ParseOperands(same)
			test.RequireEqual(t, err == nil, otherErr == nil, "%q, %q", s, same)
			test.RequireEqual(t, o, other, "%q, %q", s, same)
		}
		// OperandsOf agrees with ParseOperands.
		operandsOf, parseErr := plural.OperandsOf(s)
		test.RequireEqual(t, o, operandsOf, "%q", s)
		test.RequireEqual(t, err == nil, parseErr.IsZero(), "%q", s)
		if err != nil {
			test.RequireEqual(t, err.Error(), parseErr.Error(), "%q", s)
			return
		}

		// The value is that of the number, which big.Rat parses with the exponent e.
		value, ok := new(big.Rat).SetString(strings.ReplaceAll(number, "c", "e"))
		test.RequireTrue(t, ok, "%q", s)
		fraction := new(big.Rat).SetFrac(
			new(big.Int).SetUint64(o.F),
			new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(o.V)), nil))
		operandsValue := fraction.Add(fraction, new(big.Rat).SetUint64(o.I))
		test.RequireEqual(t,
			value.RatString(),
			operandsValue.RatString(),
			"%q: %+v", s, o)

		// Without the exponent, the integer and the visible fraction digits
		// are written as the same number.
		written := strconv.FormatUint(o.I, 10)
		if o.V > 0 {
			written += fmt.Sprintf(".%0*d", o.V, o.F)
		}
		again, err := plural.ParseOperands(written)
		test.RequireNoErr(t, err, "%q: %s", s, written)
		withoutExponent := o
		withoutExponent.C = 0
		test.RequireEqual(t, withoutExponent, again, "%q: %s", s, written)

		// The rules of each locale select one of its categories.
		for _, tag := range locales {
			cardinal, ordinal := plural.LocaleCategories(tag)
			cardinalFunc, ordinalFunc := plural.LocaleFuncs(tag)
			test.RequireTrue(t, marks(cardinal, cardinalFunc(o)), "%s: %q", tag, s)
			test.RequireTrue(t, marks(ordinal, ordinalFunc(o)), "%s: %q", tag, s)
		}
	})
}

// marks reports whether c marks the category.
func marks(c plural.Categories, category string) bool {
	switch category {
	case plural.Zero:
		return c.Zero
	case plural.One:
		return c.One
	case plural.Two:
		return c.Two
	case plural.Few:
		return c.Few
	case plural.Many:
		return c.Many
	case plural.Other:
		return c.Other
	}
	return false
}

// benchmarkTags holds tags with rules of their own and tags that fall back.
var benchmarkTags = [...]string{
	"en", "pt-PT", "fr-HT", "zh-Hans-CN", "en-US-u-nu-latn", "pt-PT-ao1990",
}

// TestLocaleFuncsAllocs ensures that LocaleFuncs and LocaleRangeFunc don't allocate.
func TestLocaleFuncsAllocs(t *testing.T) {
	for _, s := range benchmarkTags {
		tag := locale.MustParse(s)
		allocs := testing.AllocsPerRun(100, func() { _, _ = plural.LocaleFuncs(tag) })
		test.RequireEqual(t, 0.0, allocs, "%s", s)
		allocs = testing.AllocsPerRun(100, func() { _ = plural.LocaleRangeFunc(tag) })
		test.RequireEqual(t, 0.0, allocs, "%s", s)
	}
}

// BenchmarkLocaleFuncs measures LocaleFuncs.
func BenchmarkLocaleFuncs(b *testing.B) {
	for _, s := range benchmarkTags {
		tag := locale.MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_, _ = plural.LocaleFuncs(tag)
			}
		})
	}
}

// BenchmarkLocaleCategories measures LocaleCategories.
func BenchmarkLocaleCategories(b *testing.B) {
	for _, s := range benchmarkTags {
		tag := locale.MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_, _ = plural.LocaleCategories(tag)
			}
		})
	}
}

// BenchmarkCardinal measures the cardinal functions of locales for 10 numbers.
func BenchmarkCardinal(b *testing.B) {
	var operands []plural.Operands
	for _, s := range [...]string{
		"0", "1", "2", "3", "6", "11", "22", "101", "1.5", "1c6",
	} {
		o, err := plural.ParseOperands(s)
		test.RequireNoErr(b, err)
		operands = append(operands, o)
	}
	for _, s := range [...]string{"ja", "en", "fr", "ru", "ar", "cy"} {
		cardinal, _ := plural.LocaleFuncs(locale.MustParse(s))
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				for _, o := range operands {
					_ = cardinal(o)
				}
			}
		})
	}
}

// BenchmarkRange measures the range functions of locales for the 4 ranges
// of one and other.
func BenchmarkRange(b *testing.B) {
	categories := [...]string{plural.One, plural.Other}
	for _, s := range [...]string{"ja", "en", "sl", "ar"} {
		selectRange := plural.LocaleRangeFunc(locale.MustParse(s))
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				for _, start := range categories {
					for _, end := range categories {
						_ = selectRange(start, end)
					}
				}
			}
		})
	}
}

// benchmarkNumbers holds the strings of TestParseOperandsAllocs
// and BenchmarkOperandsOf, the last two invalid.
var benchmarkNumbers = [...]string{
	"1", "-1.5", "1200.50", "1.2c6", "0.9999999999999999999",
	"1.", "18446744073709551616",
}

// BenchmarkOperandsOf measures OperandsOf.
func BenchmarkOperandsOf(b *testing.B) {
	for _, s := range benchmarkNumbers {
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_, _ = plural.OperandsOf(s)
			}
		})
	}
}
