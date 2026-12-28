package main

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/test"
)

// TestGenerate ensures that number_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "number_gen.go")
	test.RequireNoErr(t, generate(path, "number", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../number/number_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("number/number_gen.go is outdated, run go generate ./number")
	}
}

// symbols differ from the pattern characters they replace.
var symbols = ModelSymbols{
	Decimal: ",", Group: ".", PercentSign: "٪", MinusSign: "\u2212",
	ApproximatelySign: "≈", Infinity: "∞", NaN: "NaN",
}

// TestCompile ensures that [compile] reads the affixes, digits, grouping and scale
// of a pattern, with the symbols in the affixes.
func TestCompile(t *testing.T) {
	f := func(t *testing.T, pattern string, expect format) {
		t.Helper()
		actual := format{currency: expect.currency}
		test.RequireNoErr(t, compile(&actual, pattern, symbols), "%q", pattern)
		test.RequireEqual(t, expect, actual, "%q", pattern)
	}

	f(t, "#,##0.###", format{
		negPrefix: "\u2212", minInt: 1, maxFrac: 3, primary: 3, secondary: 3,
	})
	f(t, "#,##,##0%", format{
		posSuffix: "٪", negPrefix: "\u2212", negSuffix: "٪",
		minInt: 1, primary: 3, secondary: 2, scale: 2,
	})
	f(t, "%\u00a0#,#0;%\u00a0-#,#0", format{
		posPrefix: "٪\u00a0", negPrefix: "٪\u00a0\u2212",
		minInt: 1, primary: 2, secondary: 2, scale: 2,
	})
	f(t, "00.00#", format{negPrefix: "\u2212", minInt: 2, minFrac: 2, maxFrac: 3})
	// Quoted special characters are literal, and two quotes stand for one.
	f(t, "'#'0' o''clock'", format{
		posPrefix: "#", posSuffix: " o'clock",
		negPrefix: "\u2212#", negSuffix: " o'clock", minInt: 1,
	})
	f(t, "''0'%'", format{
		posPrefix: "'", posSuffix: "%", negPrefix: "\u2212'", negSuffix: "%", minInt: 1,
	})
	// E is a letter but after the number.
	f(t, "E0", format{posPrefix: "E", negPrefix: "\u2212E", minInt: 1})
	// A currency format keeps its currency signs.
	f(t, "¤#,##0.00", format{
		posPrefix: "¤", negPrefix: "\u2212¤", currency: true,
		minInt: 1, minFrac: 2, maxFrac: 2, primary: 3, secondary: 3,
	})
	f(t, "#,##0.00 ¤;(#,##0.00 ¤)", format{
		posSuffix: " ¤", negPrefix: "(", negSuffix: " ¤)", currency: true,
		minInt: 1, minFrac: 2, maxFrac: 2, primary: 3, secondary: 3,
	})
}

// TestCompileErr ensures that [compile] fails on an invalid or unsupported pattern.
func TestCompileErr(t *testing.T) {
	f := func(t *testing.T, pattern, expect string) {
		t.Helper()
		var actual format
		err := compile(&actual, pattern, symbols)
		test.RequireErrContains(t, err, expect, "%q", pattern)
	}

	f(t, "", "no number")
	f(t, "%", "no number")
	f(t, "#,##0.###;", "no number")
	f(t, "0 0", `number split by " "`)
	f(t, "'0", "unterminated quote")
	f(t, "0#", `integer digits "0#"`)
	f(t, ".00", `integer digits ""`)
	f(t, "0.#0", `fraction digits "#0"`)
	f(t, "0.0,0", "separator in the fraction")
	f(t, "#,##0,", `empty group in "#,##0,"`)
	f(t, "#,,##0", `empty group in "#,,##0"`)
	f(t, "#,##0.05", "rounding increment")
	f(t, "@@#", `unsupported pattern character: '@'`)
	f(t, "0.###E0", `unsupported pattern character: 'E'`)
	f(t, "* #0", `unsupported pattern character: '*'`)
	f(t, "+0", `unsupported pattern character: '+'`)
	f(t, "0‰", `unsupported pattern character: '‰'`)
	f(t, "¤0", `unsupported pattern character: '¤'`)
	f(t, "0;+0", `unsupported pattern character: '+'`)
	f(t, "0;0+", `unsupported pattern character: '+'`)
	f(t, "+0;0", `unsupported pattern character: '+'`)
	f(t, "0+;0", `unsupported pattern character: '+'`)

	// ICU ignores a quoted minus sign,
	// but package number would place the approximately sign by it.
	f(t, "0;'\u2212'0", "minus sign \"\u2212\" doesn't locate the approximately sign")

	// Each subpattern of a currency format has one currency sign.
	for pattern, expect := range map[string]string{
		"0":      "0 currency signs",
		"¤0¤":    "2 currency signs",
		"¤0;0":   "0 currency signs",
		"¤0;¤¤0": "2 currency signs",
		"'¤'0":   "quoted currency sign",
	} {
		actual := format{currency: true}
		err := compile(&actual, pattern, symbols)
		test.RequireErrContains(t, err, expect, "%q", pattern)
	}
}

// TestCheckCompact ensures that [checkCompact] accepts the compact patterns
// that package number reads, and the pattern 0 of no compact notation.
func TestCheckCompact(t *testing.T) {
	f := func(t *testing.T, pattern string, currency bool, expect string) {
		t.Helper()
		err := checkCompact(pattern, currency)
		if expect == "" {
			test.RequireNoErr(t, err, "%q", pattern)
		} else {
			test.RequireErrContains(t, err, expect, "%q", pattern)
		}
	}

	f(t, "0", false, "")
	f(t, "0", true, "")
	f(t, "0K", false, "")
	f(t, "00 mil'.'", false, "")
	f(t, "0K;-0K", false, "")
	f(t, "+0K", false, "")
	// fr writes 1000 as mille, without digits.
	f(t, "mille", false, "")
	// E is a letter after a space, as in 0 E of hu.
	f(t, "0 E", false, "")
	f(t, "¤0K", true, "")
	f(t, "0K", true, "0 currency signs")
	f(t, "¤0K;0K", true, "0 currency signs")
	f(t, "0.0K", false, `number "0.0"`)
	f(t, "#0K", false, `number "#0"`)
	f(t, "0E3", false, `unsupported pattern character: 'E'`)
	f(t, "0‰", false, `unsupported pattern character: '‰'`)
	f(t, "'0", false, "unterminated quote")
}

// TestCheckScientific ensures that [checkScientific] accepts the scientific
// patterns that package number reads.
func TestCheckScientific(t *testing.T) {
	f := func(t *testing.T, pattern, expect string) {
		t.Helper()
		err := checkScientific(pattern)
		if expect == "" {
			test.RequireNoErr(t, err, "%q", pattern)
		} else {
			test.RequireErrContains(t, err, expect, "%q", pattern)
		}
	}

	f(t, "#E0", "")
	f(t, "[#E0]", "")
	// lo and si have no exponent.
	f(t, "#", "")
	f(t, "0.000000E+000", "")
	f(t, "0.00##E0", "")
	f(t, "-0E0", "")
	// E is a letter in quotes and before the number.
	f(t, "'E'#E0", "")
	f(t, "E0", "")
	f(t, "", "no number")
	f(t, "#E", `exponent "E"`)
	f(t, "#E+", `exponent "E+"`)
	f(t, "#E0;-#E0", `unsupported pattern character: ';'`)
	f(t, "##0.##E0", `number "##0.##"`)
	f(t, "00E0", `number "00"`)
	f(t, "#.##E0", `number "#.##"`)
	f(t, "0.E0", `number "0."`)
	f(t, "0.#0E0", `number "0.#0"`)
	f(t, "#,##0E0", `number "#,##0"`)
	f(t, "#E0 x5", `number split by " x"`)
	f(t, "@@E0", `unsupported pattern character: '@'`)
	f(t, "#E0%", `unsupported pattern character: '%'`)
	f(t, "¤#E0", `unsupported pattern character: '¤'`)
	f(t, "+#E0", `unsupported pattern character: '+'`)
	f(t, "'#E0", "unterminated quote")
}

// TestCompactEntries ensures that [compactEntries] sorts the compact patterns
// by power of 10 and plural form, and skips those of powers of 10 of 20 digits
// or more, as ICU does.
func TestCompactEntries(t *testing.T) {
	actual, err := compactEntries(map[string]string{
		"1000-count-other":                  "0K",
		"1000-count-one":                    "0K",
		"10000-count-other":                 "00K",
		"1000-count-1":                      "0 thousand",
		"100000000000000000000-count-other": "0Q",
	}, false)
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []compactEntry{
		{3, 1, "0K"}, {3, 5, "0K"}, {3, 7, "0 thousand"}, {4, 5, "00K"},
	}, actual)
}

// TestCompactEntriesErr ensures that [compactEntries] fails on invalid keys
// and patterns, and on patterns of a power of 10 that differ in zeros.
func TestCompactEntriesErr(t *testing.T) {
	f := func(t *testing.T, patterns map[string]string, expect string) {
		t.Helper()
		_, err := compactEntries(patterns, false)
		test.RequireErrContains(t, err, expect)
	}

	for _, key := range [...]string{
		"1000", "1000-count-several", "2000-count-one", "1010-count-one",
		"-count-one", "01000-count-one",
	} {
		f(t, map[string]string{key: "0K"}, "invalid compact pattern key")
	}
	f(t, map[string]string{"1000-count-one": "0.0K"}, `compact pattern "0.0K"`)
	f(t, map[string]string{"1000-count-one": "0K", "1000-count-other": "00K"},
		`compact patterns "0K" and "00K" differ in zeros`)
}

// TestZeroDigit ensures that [zeroDigit] returns the zero of a numbering system
// with 10 consecutive digits, or of hanidec.
func TestZeroDigit(t *testing.T) {
	f := func(t *testing.T, name string, expect rune) {
		t.Helper()
		zero, err := zeroDigit(name, systems)
		test.RequireNoErr(t, err, name)
		test.RequireEqual(t, expect, zero, name)
	}

	f(t, "arab", '\u0660')
	f(t, "hanidec", '\u3007')
	var short ModelNumberingSystems
	short.Supplemental.NumberingSystems = map[string]ModelNumberingSystem{
		"short": {Digits: "012345678", Type: "numeric"},
	}
	_, err := zeroDigit("short", &short)
	test.RequireErrContains(t, err, "aren't consecutive")
	// Package number keeps the digit zero in 17 bits.
	short.Supplemental.NumberingSystems["high"] = ModelNumberingSystem{
		Digits: "\U00020000\U00020001\U00020002\U00020003\U00020004" +
			"\U00020005\U00020006\U00020007\U00020008\U00020009",
		Type: "numeric",
	}
	_, err = zeroDigit("high", &short)
	test.RequireErrContains(t, err, `digit zero of "high" out of range: U+20000`)
	for _, name := range [...]string{"roman", "none"} {
		_, err = zeroDigit(name, systems)
		test.RequireErrContains(t, err, "no numeric numbering system", name)
	}
}

// systems holds the numbering systems of the tests.
var systems = func() *ModelNumberingSystems {
	var systems ModelNumberingSystems
	systems.Supplemental.NumberingSystems = map[string]ModelNumberingSystem{
		"latn":    {Digits: "0123456789", Type: "numeric"},
		"arab":    {Digits: "٠١٢٣٤٥٦٧٨٩", Type: "numeric"},
		"thai":    {Digits: "๐๑๒๓๔๕๖๗๘๙", Type: "numeric"},
		"hanidec": {Digits: "〇一二三四五六七八九", Type: "numeric"},
		"roman":   {Type: "algorithmic"},
	}
	return &systems
}()

// latnSymbols are symbols that differ from the pattern characters they replace.
var latnSymbols = map[string]string{
	"decimal": ",", "group": ".", "percentSign": "٪", "minusSign": "\u2212",
	"approximatelySign": "≈", "infinity": "∞", "nan": "NaN",
}

// system returns the data of a numbering system with the decimal format pattern.
func system(pattern string) ModelSystem {
	return ModelSystem{
		Symbols:       latnSymbols,
		DecimalFormat: pattern, PercentFormat: "#,##0%",
		CurrencyFormat: "#,##0.00 ¤", AccountingFormat: "#,##0.00 ¤",
		ScientificFormat: "#E0", RangePattern: "{0}–{1}",
	}
}

// localeOf returns the data of a locale in latn with the decimal format pattern.
func localeOf(pattern string) ModelLocale {
	return ModelLocale{
		MinimumGroupingDigits: "1", DefaultNumberingSystem: "latn",
		Systems: map[string]ModelSystem{"latn": system(pattern)},
	}
}

// root returns the data of the root locale und with the decimal format pattern.
func root(pattern string) ModelLocale {
	return with(localeOf(pattern), "latn", func(s *ModelSystem) {
		s.CurrencySpacing = &ModelCurrencySpacing{spacing, spacing}
	})
}

// with returns l with its data in the numbering system ns changed by set.
func with(l ModelLocale, ns string, set func(*ModelSystem)) ModelLocale {
	l.Systems = maps.Clone(l.Systems)
	s := l.Systems[ns]
	set(&s)
	l.Systems[ns] = s
	return l
}

// TestResolve ensures that [resolve] adds to each locale what it inherits
// through its parent locales, the numbering systems of root to und, and those
// of icu to their locales.
func TestResolve(t *testing.T) {
	actual, err := resolve(map[string]map[string]any{
		"und": {
			"minimumGroupingDigits": "1", "defaultNumberingSystem": "latn",
			"systems": map[string]any{"latn": map[string]any{
				"symbols":       map[string]any{"decimal": ".", "group": ","},
				"decimalFormat": "#,##0.###",
			}},
		},
		"en": {},
		// The parent of en-IN is en-001.
		"en-001": {"systems": map[string]any{"latn": map[string]any{
			"symbols": map[string]any{"group": "'"},
		}}},
		"en-IN": {"minimumGroupingDigits": "2"},
	}, map[string]any{"arab": map[string]any{
		"symbols": map[string]any{"decimal": "\u066b"},
	}}, map[string]map[string]any{
		"en-001": {"arab": map[string]any{
			"symbols": map[string]any{"group": "\u066c"},
		}},
		// A locale that numbers.json lacks.
		"en-AU": {"thai": map[string]any{"decimalFormat": "0"}},
	})
	test.RequireNoErr(t, err)

	latn := func(group string) ModelSystem {
		return ModelSystem{
			Symbols:       map[string]string{"decimal": ".", "group": group},
			DecimalFormat: "#,##0.###",
		}
	}
	arab := ModelSystem{Symbols: map[string]string{"decimal": "\u066b"}}
	arab001 := ModelSystem{
		Symbols: map[string]string{"decimal": "\u066b", "group": "\u066c"},
	}
	test.RequireDeepEqual(t, map[string]ModelLocale{
		"und": {
			MinimumGroupingDigits: "1", DefaultNumberingSystem: "latn",
			Systems: map[string]ModelSystem{"latn": latn(","), "arab": arab},
		},
		"en": {
			MinimumGroupingDigits: "1", DefaultNumberingSystem: "latn",
			Systems: map[string]ModelSystem{"latn": latn(","), "arab": arab},
		},
		"en-001": {
			MinimumGroupingDigits: "1", DefaultNumberingSystem: "latn",
			Systems: map[string]ModelSystem{"latn": latn("'"), "arab": arab001},
		},
		"en-IN": {
			MinimumGroupingDigits: "2", DefaultNumberingSystem: "latn",
			Systems: map[string]ModelSystem{"latn": latn("'"), "arab": arab001},
		},
		"en-AU": {
			MinimumGroupingDigits: "1", DefaultNumberingSystem: "latn",
			Systems: map[string]ModelSystem{
				"latn": latn("'"), "arab": arab001, "thai": {DecimalFormat: "0"},
			},
		},
	}, actual)
}

// TestResolveErr ensures that [resolve] fails without und, on invalid or
// duplicate tags, and on data of the wrong type.
func TestResolveErr(t *testing.T) {
	f := func(t *testing.T, own map[string]map[string]any, expect string) {
		t.Helper()
		_, err := resolve(own, nil, nil)
		test.RequireErrContains(t, err, expect)
	}

	f(t, map[string]map[string]any{"en": {}}, "no numbers of the root locale und")
	// A language subtag has at least 2 letters.
	f(t, map[string]map[string]any{"und": {}, "e": {}}, `"e"`)
	// iw parses as he.
	f(t, map[string]map[string]any{"und": {}, "he": {}, "iw": {}},
		`locales "he" and "iw" have the same tag`)
	f(t, map[string]map[string]any{"und": {"systems": 1}}, "und: json: cannot unmarshal")
}

// newGenerator returns a generator of the locales.
func newGenerator(t *testing.T, locales map[string]ModelLocale) *generator {
	t.Helper()
	tags, err := tagsOf(locales)
	test.RequireNoErr(t, err)
	return &generator{
		systems: systems, locales: locales, tags: tags, keys: make(map[string]*numbers),
	}
}

// TestNumbersOf ensures that [generator.numbersOf] takes the numbering system
// that the keyword nu names, with the symbols and patterns it lacks from latn,
// and the compact patterns, the long ones falling back to the short ones.
func TestNumbersOf(t *testing.T) {
	ar := localeOf("#,##0.###")
	ar.DefaultNumberingSystem = "arab"
	ar.OtherNumberingSystems = map[string]string{"native": "arab", "traditional": "roman"}
	ar = with(ar, "latn", func(s *ModelSystem) {
		s.AccountingFormat = "¤#,##0.00;(¤#,##0.00)"
		s.ScientificFormat = "[#E0]"
		s.CompactShort = map[string]string{"1000-count-other": "0K"}
	})
	ar = with(ar, "arab", func(s *ModelSystem) {
		s.Symbols = map[string]string{"decimal": "\u066b", "group": "\u066c"}
		s.PercentFormat = "#,##0 %"
		s.RangePattern = "{0} – {1}"
	})
	g := newGenerator(t, map[string]ModelLocale{"und": root("0.###"), "ar": ar})
	f := func(t *testing.T, ns string, zero rune, decimal, percent string) *numbers {
		t.Helper()
		n, err := g.numbersOf("ar", ns)
		test.RequireNoErr(t, err, ns)
		test.RequireEqual(t, zero, n.skeleton.zero, ns)
		test.RequireEqual(t, decimal, n.decimal.decimal, ns)
		test.RequireEqual(t, percent, n.skeleton.patterns[1], ns)
		return n
	}

	n := f(t, "", '\u0660', "\u066b", "#,##0 %")
	test.RequireDeepEqual(t, ModelSymbols{
		Decimal: "\u066b", Group: "\u066c",
		CurrencyDecimal: "\u066b", CurrencyGroup: "\u066c",
		PercentSign: "٪", MinusSign: "\u2212", ApproximatelySign: "≈",
		Infinity: "∞", NaN: "NaN",
	}, n.skeleton.symbols)
	test.RequireEqual(t, ranges{"{0} – {1}", "≈", "\u2212"}, n.ranges)
	test.RequireEqual(t, "\u2212", n.decimal.negPrefix)
	test.RequireEqual(t, "[#E0]", n.skeleton.patterns[4])
	test.RequireDeepEqual(t, [3][]compactEntry{
		{{3, 5, "0K"}}, {{3, 5, "0K"}}, nil,
	}, n.skeleton.compact)
	// In arab, the accounting format of root aliases its currency format.
	n = f(t, "arab", '\u0660', "\u066b", "#,##0 %")
	test.RequireEqual(t, n.currency, n.accounting)
	f(t, "native", '\u0660', "\u066b", "#,##0 %")
	n = f(t, "latn", '0', ",", "#,##0%")
	test.RequireEqual(t, ranges{"{0}–{1}", "≈", "\u2212"}, n.ranges)
	test.RequireEqual(t, "(¤", n.accounting.negPrefix)
	test.RequireEqual(t, ")", n.accounting.negSuffix)
	// traditio names roman, which is algorithmic.
	f(t, "traditio", '0', ",", "#,##0%")
	// ar has no finance numbering system.
	f(t, "finance", '\u0660', "\u066b", "#,##0 %")
	// ar has no data in thai.
	f(t, "thai", '\u0e50', ",", "#,##0%")
}

// TestNumbersOfCurrencies ensures that, as in ICU, a currency takes its pattern
// and separators from the locale that sets them, and its other symbols from the locale.
func TestNumbersOfCurrencies(t *testing.T) {
	en150 := with(localeOf("#,##0.###"), "latn", func(s *ModelSystem) {
		s.Symbols = maps.Clone(latnSymbols)
		s.Symbols["currencyDecimal"] = "·"
	})
	en150.Currencies = map[string]ModelCurrencyFormat{"EUR": {Pattern: "¤#,##0.00"}}
	// en-BE inherits EUR from en-150, and en-DE sets its own decimal separator.
	enBE := with(en150, "latn", func(s *ModelSystem) {
		s.Symbols = map[string]string{
			"decimal": "d", "group": "g", "minusSign": "-", "infinity": "∞", "nan": "NaN",
		}
	})
	enDE := enBE
	enDE.Currencies = map[string]ModelCurrencyFormat{
		"EUR": {Pattern: "¤#,##0.00", Decimal: ":"},
	}
	g := newGenerator(t, map[string]ModelLocale{
		"und": root("#,##0.###"), "en": localeOf("#,##0.###"),
		"en-150": en150, "en-BE": enBE, "en-DE": enDE,
	})
	f := func(t *testing.T, k, decimal, group string) {
		t.Helper()
		n, err := g.numbersOf(k, "")
		test.RequireNoErr(t, err)
		test.RequireDeepEqual(t, []currencyFormat{{"EUR", format{
			posPrefix: "¤", negPrefix: "-¤", decimal: decimal, group: group,
			nan: "NaN", infinity: "∞", zero: '0', currency: true,
			minInt: 1, minFrac: 2, maxFrac: 2, primary: 3, secondary: 3, minGrouping: 1,
		}}}, n.currencies, k)
		test.RequireDeepEqual(t,
			[]currencyPattern{{"EUR", "¤#,##0.00", decimal, group}},
			n.skeleton.currencies, k)
	}

	f(t, "en-BE", "·", ".")
	f(t, "en-DE", ":", "g")

	// A currency with the currency and accounting format of the locale has none.
	en150.Currencies["EUR"] = ModelCurrencyFormat{Pattern: "#,##0.00 ¤"}
	n, err := g.numbersOf("en-150", "")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 0, len(n.currencies))
	test.RequireEqual(t, 1, len(n.skeleton.currencies))

	// It has one if the accounting format differs, as TRY in tr does.
	g.locales["en-150"] = with(en150, "latn", func(s *ModelSystem) {
		s.AccountingFormat = "#,##0.00 ¤;(#,##0.00 ¤)"
	})
	n, err = g.numbersOf("en-150", "")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 1, len(n.currencies))
	test.RequireEqual(t, n.currency, n.currencies[0].format)
}

// TestFind ensures that [generator.find] finds the data of a tag with
// the keyword nu as package number does.
func TestFind(t *testing.T) {
	latn := &numbers{decimal: format{zero: '0'}}
	arab := &numbers{decimal: format{zero: '\u0660'}}
	arLatn := &numbers{decimal: format{zero: '0', decimal: "."}}
	svArab := &numbers{decimal: format{zero: '0', decimal: ","}}
	native := &numbers{decimal: format{zero: '\u0e50'}}
	g := newGenerator(t, map[string]ModelLocale{"und": root("0")})
	g.keys = map[string]*numbers{
		"und": latn, "ar": arab, "ar-u-nu-latn": arLatn, "sv-u-nu-arab": svArab,
		"th-u-nu-native": native,
	}
	f := func(t *testing.T, tag, ns string, expect *numbers) {
		t.Helper()
		actual, err := g.find(tag, ns)
		test.RequireNoErr(t, err, tag, ns)
		test.RequireDeepEqual(t, expect, actual, tag, ns)
	}

	f(t, "ar-EG", "", arab)
	f(t, "ar-EG", "arab", arab)
	// The data of a key with -u-nu- has the digits of latn, which find replaces.
	f(t, "ar-EG", "latn", arLatn.withZero('0'))
	f(t, "sv-SE", "arab", svArab.withZero('\u0660'))
	f(t, "en", "latn", latn)
	// The data in latn with the digits of arab.
	f(t, "en", "arab", latn.withZero('\u0660'))
	f(t, "th-TH", "native", native)
	f(t, "ar", "native", arab)
	f(t, "en", "finance", latn)

	_, err := g.find("en", "roman")
	test.RequireErrContains(t, err, `no numeric numbering system "roman"`)
}

// TestWithZero ensures that [numbers.withZero] sets the digits of every format.
func TestWithZero(t *testing.T) {
	n := &numbers{currencies: []currencyFormat{{"EUR", format{zero: '0'}}}}
	m := n.withZero('\u0660')
	test.RequireDeepEqual(t, &numbers{
		decimal: format{zero: '\u0660'}, percent: format{zero: '\u0660'},
		currency: format{zero: '\u0660'}, accounting: format{zero: '\u0660'},
		currencies: []currencyFormat{{"EUR", format{zero: '\u0660'}}},
		skeleton:   skeleton{zero: '\u0660'},
	}, m)
	test.RequireEqual(t, '0', n.currencies[0].format.zero)
}

// TestWrite ensures that [write] registers every locale, the likely tags with
// the formats they inherit, and the locales with the keyword nu whose data
// the lookup of package number wouldn't find, and lists each format and each list
// of currency formats once.
func TestWrite(t *testing.T) {
	eur := map[string]ModelCurrencyFormat{"EUR": {Pattern: "¤ #,##0.00"}}
	en, enUS := localeOf("#,##0.###"), localeOf("0.###")
	en.Currencies, enUS.Currencies = eur, eur
	en = with(en, "latn", func(s *ModelSystem) {
		s.AccountingFormat = "¤#,##0.00;(¤#,##0.00)"
	})
	// The format of USD is the currency format of es.
	es := localeOf("0.###")
	es.Currencies = map[string]ModelCurrencyFormat{"USD": {Decimal: ","}}
	// ar has the digits of arab by default, and th those of thai natively.
	ar := with(localeOf("0.###"), "arab", func(s *ModelSystem) {
		s.Symbols = map[string]string{"decimal": "\u066b"}
	})
	ar.DefaultNumberingSystem = "arab"
	th := with(localeOf("#,##0.###"), "thai", func(s *ModelSystem) {})
	th.OtherNumberingSystems = map[string]string{"native": "thai"}
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "number", systems, map[string]ModelLocale{
		"und":     root("#,##0.###"),
		"en":      en,
		"en-US":   enUS,
		"de-CH":   localeOf("0.###"),
		"es":      es,
		"sr-Latn": localeOf("0.###"),
		"ar":      ar,
		"th":      th,
	}))
	out := b.String()
	// ids returns the indexes of the formats of tag in formatsByID,
	// or "" if out lacks tag.
	_, byID, _ := strings.Cut(out, "var formatsByID = [...]formatIDs{\n")
	byID, _, _ = strings.Cut(byID, "}\n\n")
	ids := func(tag string) string {
		for line := range strings.Lines(byID) {
			if s, ok := strings.CutSuffix(line, " // "+tag+"\n"); ok {
				return s
			}
		}
		return ""
	}
	for _, s := range [...]string{
		"und", "en", "en-US", "de-CH", "es", "es-ES", "sr-Latn", "sr-Latn-RS",
		"sr-ME", "sr-RO", "sr-TR", "ar", "ar-EG", "ar-u-nu-latn",
		"th", "th-TH", "th-u-nu-native",
		// traditio falls back to native.
		"th-u-nu-traditio",
	} {
		test.RequireTrue(t, ids(s) != "", s)
	}
	// ar-EG inherits the key ar-u-nu-latn from ar, and th-TH th-u-nu-native from th.
	// The data of th in thai is that of und, which the lookup finds.
	test.RequireEqual(t, 18, strings.Count(byID, "\n"), byID)
	// en-US keeps its own formats.
	test.RequireFalse(t, ids("en") == ids("en-US"))
	test.RequireEqual(t, ids("es"), ids("es-ES"))
	test.RequireEqual(t, ids("sr-Latn"), ids("sr-Latn-RS"))
	test.RequireEqual(t, ids("sr-Latn"), ids("sr-ME"))
	test.RequireEqual(t, ids("ar"), ids("ar-EG"))
	test.RequireFalse(t, ids("ar") == ids("ar-u-nu-latn"))
	// The root locale has no likely region.
	test.RequireEqual(t, "", ids("und-US"))
	// The currency format lists hold EUR once, at index 1. es has none.
	_, lists, _ := strings.Cut(out, "var currencyFormats = ")
	lists, _, _ = strings.Cut(lists, "}\n\n")
	test.RequireEqual(t, "[...][]currencyFormat{\n{},\n{{\"EUR\", 7},},\n", lists)
	test.RequireTrue(t, strings.HasSuffix(ids("en"), " 1},"), ids("en"))
	test.RequireTrue(t, strings.HasSuffix(ids("en-US"), " 1},"), ids("en-US"))
	test.RequireTrue(t, strings.HasSuffix(ids("es"), " 0},"), ids("es"))
	// en-US is a locale of its own, without the accounting format of en.
	_, accounting, _ := strings.Cut(out, "var accountingFormats = [...]format{\n")
	accounting, _, _ = strings.Cut(accounting, "}\n\n")
	test.RequireEqual(t, 1, strings.Count(accounting, "{\n"), accounting)
	test.RequireTrue(t, strings.Contains(accounting, `negPrefix: "(¤"`), accounting)
	test.RequireTrue(t, strings.Contains(out, "\n1, // en\n"))
	test.RequireTrue(t, strings.Contains(out, "\n0, // en-US\n"))
	for _, s := range [...]string{
		"var numberingSystems = [...]numberingSystem{\n" +
			"{\"arab\", '\\u0660'},\n{\"hanidec\", '\\u3007'},\n" +
			"{\"latn\", '0'},\n{\"roman\", '0'},\n{\"thai\", '\\u0e50'},\n}",
		"var skeletonsByID = [...]uint16{\n",
		"var skeletons = [...]skeletonData{\n",
		"var skeletonSymbols = [...]symbols{\n",
		`"#,##0.###",` + "\n",
		// Skeletons keep the pattern of USD in es.
		"var currencyPatterns = [...][]currencyPattern{\n{},\n",
		`{{"EUR", `,
		`{{"USD", 2, ",", "."},},`,
		"const compactText = ",
		"var compactSets = [...]uint16{",
		"var rangesByID = [...]uint8{\n",
		"var rangeData = [...]ranges{\n{\"{0}–{1}\", \"≈\", \"\u2212\"},\n}",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}

// TestWriteErr ensures that [write] fails on incomplete or invalid data.
func TestWriteErr(t *testing.T) {
	f := func(t *testing.T, data map[string]ModelLocale, expect string) {
		t.Helper()
		err := write(new(bytes.Buffer), "number", systems, data)
		test.RequireErrContains(t, err, expect)
	}

	und, en := root("#,##0.###"), localeOf("#,##0.###")
	f(t, map[string]ModelLocale{"en": en}, "no numbers of the root locale und")
	f(t, map[string]ModelLocale{"und": und, "he": en, "iw": en},
		`locales "he" and "iw" have the same tag`)

	f(t, map[string]ModelLocale{"und": with(und, "latn", func(s *ModelSystem) {
		s.CurrencySpacing = nil
	})}, "unsupported currencySpacing of und")
	f(t, map[string]ModelLocale{"und": with(und, "latn", func(s *ModelSystem) {
		s.CurrencySpacing = &ModelCurrencySpacing{spacing, ModelSpacing{}}
	})}, "unsupported currencySpacing of und")
	f(t, map[string]ModelLocale{"und": und, "en": with(en, "arab", func(s *ModelSystem) {
		s.CurrencySpacing = &ModelCurrencySpacing{spacing, ModelSpacing{}}
	})}, "en: currencySpacing of arab differs from und")
	f(t, map[string]ModelLocale{"und": with(und, "latn", func(s *ModelSystem) {
		s.CurrencyFormat = "0"
	})}, `und: currency format "0"`)
	bad := en
	bad.Currencies = map[string]ModelCurrencyFormat{"EUR": {Pattern: "0"}}
	f(t, map[string]ModelLocale{"und": und, "en": bad}, `en: EUR: currency format "0"`)

	bad = und
	bad.DefaultNumberingSystem = "xyz"
	f(t, map[string]ModelLocale{"und": bad}, `und: no numeric numbering system "xyz"`)
	f(t, map[string]ModelLocale{"und": und, "en": with(en, "xyz", func(s *ModelSystem) {
		s.DecimalFormat = "0"
	})}, `en-u-nu-xyz: no numeric numbering system "xyz"`)
	for _, s := range [...]string{"", "0", "x"} {
		bad = und
		bad.MinimumGroupingDigits = s
		f(t, map[string]ModelLocale{"und": bad},
			`und: invalid minimumGroupingDigits "`+s+`"`)
	}
	f(t, map[string]ModelLocale{"und": with(und, "latn", func(s *ModelSystem) {
		s.DecimalFormat = "0E0"
	})}, `und: decimal format "0E0"`)
	f(t, map[string]ModelLocale{"und": with(und, "latn", func(s *ModelSystem) {
		s.PercentFormat = "0‰"
	})}, `und: percent format "0‰"`)
	f(t, map[string]ModelLocale{"und": with(und, "latn", func(s *ModelSystem) {
		s.AccountingFormat = "0"
	})}, `und: accounting format "0"`)
	f(t, map[string]ModelLocale{"und": with(und, "latn", func(s *ModelSystem) {
		s.ScientificFormat = "##0.##E0"
	})}, `und: scientific format "##0.##E0": invalid pattern: number "##0.##"`)
	f(t, map[string]ModelLocale{"und": with(und, "latn", func(s *ModelSystem) {
		s.CompactShort = map[string]string{"1000": "0K"}
	})}, `und: invalid compact pattern key "1000"`)
	for _, p := range [...]string{"", "{0}{1}", "{1}–{0}", "{0}–{1} ", "{0}'–'{1}"} {
		f(t, map[string]ModelLocale{"und": with(und, "latn", func(s *ModelSystem) {
			s.RangePattern = p
		})}, fmt.Sprintf("und: invalid pattern: range pattern %q", p))
	}
	// Package number keeps the index in rangeData in 6 bits.
	locales := map[string]ModelLocale{"und": und}
	for i := range 1 << 6 {
		// The private use languages qaa to qtz.
		k := fmt.Sprintf("q%c%c", 'a'+i/26, 'a'+i%26)
		locales[k] = with(en, "latn", func(s *ModelSystem) {
			s.RangePattern = fmt.Sprintf("{0}%d{1}", i)
		})
	}
	f(t, locales, "65 data of ranges out of range")
	// The layout of package number holds sizes up to 255.
	f(t, map[string]ModelLocale{"und": with(und, "latn", func(s *ModelSystem) {
		s.DecimalFormat = "0." + strings.Repeat("#", 256)
	})}, "format sizes [0 256 0 0 1] out of range")
}

// TestGenerateErrData ensures that [generate] fails on a missing or malformed file.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "number_gen.go"), "number", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

	f(t, fstest.MapFS{}, "open numberingSystems.json")
	f(t, fstest.MapFS{"numberingSystems.json": file("{")},
		"numberingSystems.json: unexpected end")
	f(t, fstest.MapFS{"numberingSystems.json": file("{}"), "numbers.json": file("{")},
		"numbers.json: unexpected end")
	f(t, fstest.MapFS{"numberingSystems.json": file("{}"), "numbers.json": file("{}")},
		"open root.json")
	f(t, fstest.MapFS{
		"numberingSystems.json": file("{}"), "numbers.json": file("{}"),
		"root.json": file("{"),
	}, "root.json: unexpected end")
	f(t, fstest.MapFS{
		"numberingSystems.json": file("{}"), "numbers.json": file("{}"),
		"root.json": file("{}"),
	}, "open icu.json")
	f(t, fstest.MapFS{
		"numberingSystems.json": file("{}"), "numbers.json": file("{}"),
		"root.json": file("{}"), "icu.json": file("{"),
	}, "icu.json: unexpected end")
	f(t, fstest.MapFS{
		"numberingSystems.json": file("{}"), "numbers.json": file("{}"),
		"root.json": file("{}"), "icu.json": file("{}"),
	}, "no numbers of the root locale und")
}
