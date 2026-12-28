package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/test"
)

// TestGenerate ensures that currency_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "currency_gen.go")
	test.RequireNoErr(t, generate(path, "currency", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../currency/currency_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("currency/currency_gen.go is outdated, run go generate ./currency")
	}
}

// TestGenerateErrData ensures that [generate] fails on a missing or malformed file.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "currency_gen.go"), "currency", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	validity := file(`<supplementalData><idValidity>
		<id type="currency" idStatus="unknown">XXX</id>
	</idValidity></supplementalData>`)

	regions := file(`<supplementalData><idValidity>
		<id type="region" idStatus="regular">US</id>
	</idValidity></supplementalData>`)

	f(t, fstest.MapFS{}, "open currency.xml")
	f(t, fstest.MapFS{"currency.xml": file("<")}, "currency.xml: XML syntax error")
	f(t, fstest.MapFS{"currency.xml": validity}, "open region.xml")
	f(t, fstest.MapFS{"currency.xml": validity, "region.xml": file("<")},
		"region.xml: XML syntax error")
	f(t, fstest.MapFS{"currency.xml": validity, "region.xml": regions},
		"open currencyData.json")
	f(t, fstest.MapFS{
		"currency.xml": validity, "region.xml": regions,
		"currencyData.json": file("{"),
	}, "currencyData.json: unexpected end")
	f(t, fstest.MapFS{
		"currency.xml": validity, "region.xml": regions,
		"currencyData.json": file("{}"),
	}, "open currencies.json")
	f(t, fstest.MapFS{
		"currency.xml": validity, "region.xml": regions,
		"currencyData.json": file("{}"), "currencies.json": file("{"),
	}, "currencies.json: unexpected end")
	fsys := fstest.MapFS{
		"currency.xml": validity, "region.xml": regions,
		"currencyData.json": file("{}"), "currencies.json": file("{}"),
	}
	f(t, fsys, "open names.json")
	fsys["names.json"] = file("{")
	f(t, fsys, "names.json: unexpected end")
	fsys["names.json"] = file(`{"version": {"_cldrVersion": "48"}}`)
	f(t, fsys, "names.json is of CLDR 48, currencyData.json of ")
	fsys["names.json"] = file("{}")
	f(t, fsys, "no default fractions")
}

// regular holds the regular regions US and DE.
var regular = gen.ModelValidity{IDs: []gen.ModelID{
	{Type: "region", IDStatus: "regular", Codes: "DE US"},
}}

// TestWrite ensures that [write] declares the codes in use and writes the tables
// of codes, digits, cash roundings, symbols, names, uses and regular regions.
func TestWrite(t *testing.T) {
	validity := gen.ModelValidity{IDs: []gen.ModelID{
		{Type: "currency", IDStatus: "regular", Codes: "EUR JPY"},
		{Type: "currency", IDStatus: "deprecated", Codes: "DEM"},
		{Type: "currency", IDStatus: "unknown", Codes: "XXX"},
	}}
	var data ModelCurrencyData
	data.Supplemental.Version.CLDRVersion = "49"
	data.Supplemental.CurrencyData.Fractions = map[string]ModelFraction{
		"DEFAULT": {Digits: "2", Rounding: "0"},
		"EUR":     {Digits: "2", Rounding: "0", CashRounding: "5"},
		"JPY":     {Digits: "0", Rounding: "0"},
	}
	data.Supplemental.CurrencyData.Regions = map[string][]ModelUse{
		"DE": {
			{"EUR": {"_from": "1999-01-01"}},
			{"DEM": {"_from": "1948-06-20", "_to": "2002-02-28"}},
		},
		"ZZ": {{"XXX": {"_tender": "false"}}},
	}
	// The variables take the English names, here those of und.
	names := map[string]map[string]map[string]string{
		"und": {
			"EUR": {"name": "Euro"}, "JPY": {"name": "Japanese Yen"},
			"XXX": {"name": "Unknown Currency"},
		},
		"ja": {"JPY": {"name": "日本円", "other": "円"}},
	}
	currencies := ModelCurrencies{
		Symbols: map[string]map[string]ModelSymbols{
			"und": {"EUR": {Symbol: new("€"), Variant: new("EU")}},
			"en":  {},
			// The parent of en-AU is en-001.
			"en-001": {"JPY": {Symbol: new("JP¥")}},
			"en-AU":  {"JPY": {Symbol: new("AU¥")}},
			"ja":     {"JPY": {Symbol: new("¥"), Narrow: new("¥"), Formal: new("円")}},
			"ko":     {"JPY": {Variant: new("엔")}},
		},
	}
	var b bytes.Buffer
	test.RequireNoErr(t,
		write(&b, "currency", &validity, &regular, &data, &currencies, names))
	out := b.String()
	for _, s := range [...]string{
		"// CLDR Version: 49\n",
		"EUR = Code{2} // Euro\n",
		"JPY = Code{3} // Japanese Yen\n",
		"XXX = Code{0} // Unknown Currency\n",
		`const codes = "XXXDEMEURJPY"`,
		`const digits = "2220"`,
		"var cashRoundings = [...]cashRounding{\n{2, 2, 5}, // EUR\n}",
		// Offsets in symbolNames and lengths. ¥ is inside JP¥.
		`const symbolNames = "€JP¥AU¥円엔EU"`,
		"var rootSymbols = [len(codes) / 3]symbolText{\n2: {0, 3}, // \"€\"\n}",
		"var rootNarrowSymbols = [len(codes) / 3]symbolText{\n}",
		"var symbols = [...]symbol{\n" +
			"{3, symbolText{3, 4}}, // \"JP¥\"\n" +
			"{3, symbolText{7, 4}}, // \"AU¥\"\n" +
			"{3, symbolText{5, 2}}, // \"¥\"\n}",
		"var narrowSymbols = [...]symbol{\n{3, symbolText{5, 2}}, // \"¥\"\n}",
		"var formalSymbols = [...]altSymbol{\n" +
			"{2, 3, symbolText{11, 3}}, // ja \"円\"\n}",
		"var variantSymbols = [...]altSymbol{\n" +
			"{3, 3, symbolText{14, 3}}, // ko \"엔\"\n" +
			"{root, 2, symbolText{17, 2}}, // und \"EU\"\n}",
		`var locales = [...]localeSymbols{
{0, 1, 0, 0, root}, // en-001
{1, 2, 0, 0, 0}, // en-AU
{2, 3, 0, 1, root}, // ja
{3, 3, 1, 1, root}, // ko
}`,
		// ja keeps its JPY names in other and the display name, und only those
		// in other, to which the other kinds fall back.
		"var nameStarts = [...]uint32{\n0,0,0,2,2,5,\n}",
		"var nameKeys = [...]uint16{\n29,30, // ja\n5,21,29, // und\n}",
		"const nameTexts = \"\" +\n\"日本円Unknown CurrencyEuroJapanese Yen\"\n",
		// Offsets above 8 bits of length, such as 6<<8|3 for 円 inside 日本円.
		"var names = [...]nameText{\n1539,9,\n2320,6404,7436,\n}",
		"import \"github.com/romshark/cldr/internal/phash\"\n",
		"var localeIDs = phash.Table{\n",
		// localesByID follows the order of localeIDs.
		"var localesByID = [...]uint16{\n",
		"root, // en\n",
		"0, // en-001\n",
		"1, // en-AU\n",
		"root, // en-US\n",
		"2, // ja\n",
		"2, // ja-JP\n",
		"3, // ko\n",
		"root, // und\n",
		"var uses = [...]use{\n" +
			"{'D'<<8 | 'E', 2, 15252480, noEnd, true}, // DE EUR from=1999-01-01\n" +
			"{'D'<<8 | 'E', 1, -11325600, 16915680, true}, " +
			"// DE DEM from=1948-06-20 to=2002-02-28\n" +
			"{'Z'<<8 | 'Z', 0, noStart, noEnd, false}, // ZZ XXX\n}",
		// DE is bit 3*26+4, and US bit 20*26+18.
		"var regularRegions = [...]uint64{\n0,\n0x40000,\n0,\n0,\n0,\n0,\n0,\n0,\n" +
			"0x4000000,\n0,\n0,\n}",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
	test.RequireFalse(t, strings.Contains(out, "DEM ="))
}

// TestWriteErr ensures that [write] fails on invalid codes, digits, symbols
// or names.
func TestWriteErr(t *testing.T) {
	f := func(t *testing.T, codes string, fractions map[string]ModelFraction,
		symbols map[string]map[string]ModelSymbols,
		names map[string]map[string]map[string]string, expect string,
	) {
		t.Helper()
		validity := gen.ModelValidity{IDs: []gen.ModelID{
			{Type: "currency", IDStatus: "regular", Codes: codes},
		}}
		var data ModelCurrencyData
		data.Supplemental.CurrencyData.Fractions = fractions
		currencies := ModelCurrencies{Symbols: symbols}
		err := write(new(bytes.Buffer), "currency", &validity, &regular,
			&data, &currencies, names)
		test.RequireErrContains(t, err, expect)
	}
	fractions := map[string]ModelFraction{"DEFAULT": {Digits: "2", Rounding: "0"}}
	und := map[string]map[string]ModelSymbols{"und": {}}
	noNames := map[string]map[string]map[string]string{"und": {}}

	f(t, "EUR", fractions, nil, nil, "no currency code XXX")
	f(t, "XXX", nil, nil, nil, "no default fractions")
	f(t, "XXX", fractions, nil, nil, "no symbols of the root locale und")
	f(t, "XXX", fractions, und, nil, "no names of the root locale und")
	f(t, "XXX", fractions, und, map[string]map[string]map[string]string{
		"und": {}, "en": {},
	}, "en: names, but no symbols")
	f(t, "XXX", fractions, und, map[string]map[string]map[string]string{
		"und": {"XXX": {"name": strings.Repeat("x", 256)}},
	}, "too long")

	// The regular regions come last.
	validity := gen.ModelValidity{IDs: []gen.ModelID{
		{Type: "currency", IDStatus: "regular", Codes: "XXX"},
	}}
	var data ModelCurrencyData
	data.Supplemental.CurrencyData.Fractions = fractions
	currencies := ModelCurrencies{Symbols: und}
	err := write(new(bytes.Buffer), "currency", &validity, &gen.ModelValidity{},
		&data, &currencies, noNames)
	test.RequireErrContains(t, err, "no regular regions")
	data.Supplemental.CurrencyData.Regions = map[string][]ModelUse{
		"DE": {{"EUR": {}}},
	}
	err = write(new(bytes.Buffer), "currency", &validity, &regular, &data,
		&currencies, noNames)
	test.RequireErrContains(t, err, `DE EUR: unknown currency`)
}

// TestBuildCodes ensures that [buildCodes] expands the ranges of the currency
// codes of every status and returns them sorted, after XXX.
func TestBuildCodes(t *testing.T) {
	actual, err := buildCodes(&gen.ModelValidity{IDs: []gen.ModelID{
		{Type: "region", IDStatus: "regular", Codes: "US"},
		{Type: "currency", IDStatus: "regular", Codes: "\n\t\tUSD EUR\n\t"},
		{Type: "currency", IDStatus: "deprecated", Codes: "ARL~M"},
		{Type: "currency", IDStatus: "unknown", Codes: "XXX"},
	}})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []code{
		{code: "XXX", inUse: true},
		{code: "ARL"},
		{code: "ARM"},
		{code: "EUR", inUse: true},
		{code: "USD", inUse: true},
	}, actual)
}

// TestBuildCodesErr ensures that [buildCodes] fails on invalid or duplicate codes,
// and without XXX.
func TestBuildCodesErr(t *testing.T) {
	f := func(t *testing.T, codes, expect string) {
		t.Helper()
		_, err := buildCodes(&gen.ModelValidity{IDs: []gen.ModelID{
			{Type: "currency", IDStatus: "regular", Codes: codes},
		}})
		test.RequireErrContains(t, err, expect, "%q", codes)
	}

	f(t, "XXX US", `invalid currency code "US"`)
	f(t, "XXX USDX", `invalid currency code "USDX"`)
	f(t, "XXX usd", `invalid currency code "usd"`)
	f(t, "XXX U1D", `invalid currency code "U1D"`)
	f(t, "XXX ARL~", `string range "ARL~"`)
	f(t, "XXX USD EUR USD", `duplicate currency code "USD"`)
	f(t, "USD", "no currency code XXX")
}

// TestSetDigits ensures that [setDigits] sets the digits of each code,
// those of the entry DEFAULT if the code has none.
func TestSetDigits(t *testing.T) {
	codes := []code{{code: "XXX"}, {code: "JPY"}, {code: "USD"}}
	test.RequireNoErr(t, setDigits(codes, map[string]ModelFraction{
		"DEFAULT": {Digits: "2", Rounding: "0"},
		"JPY":     {Digits: "0", Rounding: "0"},
		"XXX":     {Digits: "9", Rounding: "0", CashDigits: "1"},
		"USD":     {Digits: "2", Rounding: "0", CashRounding: "5"},
	}))
	test.RequireDeepEqual(t, []code{
		{code: "XXX", digits: 9, cashDigits: 1},
		{code: "JPY"},
		{code: "USD", digits: 2, cashDigits: 2, cashIncrement: 5},
	}, codes)
}

// TestSetDigitsErr ensures that [setDigits] fails without the entry DEFAULT,
// on unknown codes, rounding increments other than for cash, and invalid digits
// or cash rounding.
func TestSetDigitsErr(t *testing.T) {
	f := func(t *testing.T, fractions map[string]ModelFraction, expect string) {
		t.Helper()
		err := setDigits([]code{{code: "XXX"}, {code: "JPY"}}, fractions)
		test.RequireErrContains(t, err, expect)
	}
	def := ModelFraction{Digits: "2", Rounding: "0"}

	f(t, map[string]ModelFraction{"JPY": {Digits: "0", Rounding: "0"}},
		"no default fractions")
	f(t, map[string]ModelFraction{"DEFAULT": def, "USD": def},
		`fractions of unknown currency "USD"`)
	f(t, map[string]ModelFraction{"DEFAULT": def, "JPY": {Digits: "0", Rounding: "5"}},
		`unsupported: rounding increment "5" of JPY`)
	for _, digits := range [...]string{"", "x", "-1", "10"} {
		f(t, map[string]ModelFraction{
			"DEFAULT": def, "JPY": {Digits: digits, Rounding: "0"},
		}, `invalid digits "`+digits+`" of JPY`)
		// Empty cash digits are the digits.
		if digits != "" {
			f(t, map[string]ModelFraction{
				"DEFAULT": def, "JPY": {Digits: "0", Rounding: "0", CashDigits: digits},
			}, `invalid cash digits "`+digits+`" of JPY`)
		}
	}
	for _, increment := range [...]string{"x", "-1", "1", "256"} {
		f(t, map[string]ModelFraction{
			"DEFAULT": def, "JPY": {Digits: "0", Rounding: "0", CashRounding: increment},
		}, `invalid cash rounding "`+increment+`" of JPY`)
	}
}

var codes = []code{{code: "XXX"}, {code: "EUR"}, {code: "USD"}}

// TestBuildSymbols ensures that [buildSymbols] returns the symbols that each locale has,
// differing from those it inherits through its parent locale, by tag.
func TestBuildSymbols(t *testing.T) {
	actual, err := buildSymbols(codes, map[string]map[string]ModelSymbols{
		"und":    {"EUR": {Symbol: new("€"), Narrow: new("€"), Variant: new("EU")}},
		"en":     {"USD": {Symbol: new("$"), Narrow: new("$")}},
		"en-001": {"USD": {Symbol: new("US$")}},
		// The parent of en-IN is en-001, so en-IN lists the $ it has from en.
		"en-IN": {"EUR": {Symbol: new("EUR")}},
		"de":    {"USD": {Formal: new("US-$")}},
		// iw is he.
		"iw": {"USD": {Symbol: new("$")}},
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, map[string]localeSymbols{
		"und": {
			symbols: []symbol{{1, "€"}}, narrow: []symbol{{1, "€"}},
			variant: []symbol{{1, "EU"}},
		},
		"de":     {formal: []symbol{{2, "US-$"}}},
		"en":     {symbols: []symbol{{2, "$"}}, narrow: []symbol{{2, "$"}}},
		"en-001": {symbols: []symbol{{2, "US$"}}},
		"en-IN":  {symbols: []symbol{{1, "EUR"}, {2, "$"}}},
		"he":     {symbols: []symbol{{2, "$"}}},
	}, actual)
}

// TestBuildSymbolsErr ensures that [buildSymbols] fails on the symbols of
// an unknown code or locale, and on a locale without the narrow, formal or variant
// symbol of its parent.
func TestBuildSymbolsErr(t *testing.T) {
	f := func(t *testing.T, symbols map[string]map[string]ModelSymbols, expect string) {
		t.Helper()
		_, err := buildSymbols(codes, symbols)
		test.RequireErrContains(t, err, expect)
	}
	und := map[string]ModelSymbols{}

	f(t, map[string]map[string]ModelSymbols{"en": und},
		"no symbols of the root locale und")
	f(t, map[string]map[string]ModelSymbols{"und": und, "en": {"ABC": {}}},
		`en: symbols of unknown currency "ABC"`)
	// A language subtag has at least 2 letters.
	f(t, map[string]map[string]ModelSymbols{"und": und, "e": und}, `"e"`)
	f(t, map[string]map[string]ModelSymbols{"und": und, "he": und, "iw": und},
		`locales "he" and "iw" have the same tag`)
	f(t, map[string]map[string]ModelSymbols{
		"und":    und,
		"en":     {"USD": {Narrow: new("$")}},
		"en-001": {"USD": {Narrow: new("")}},
	}, "en-001: no narrow symbol of USD, which en has")
	f(t, map[string]map[string]ModelSymbols{
		"und": {"USD": {Formal: new("US$")}},
		"en":  {"USD": {Formal: new("")}},
	}, "en: no formal symbol of USD, which und has")
	f(t, map[string]map[string]ModelSymbols{
		"und": {"USD": {Variant: new("US$")}},
		"en":  {"USD": {Variant: new("")}},
	}, "en: no variant symbol of USD, which und has")
}

// TestBuildNames ensures that [buildNames] keeps only the names that a lookup
// through [locale.Tag.Parent] wouldn't find.
func TestBuildNames(t *testing.T) {
	codes := []code{{code: "XXX"}, {code: "EUR"}, {code: "RUB"}, {code: "USD"}}
	actual, err := buildNames(codes, map[string]map[string]map[string]string{
		"und": {},
		"en": {
			"EUR": {"name": "Euro", "one": "euro", "other": "euros"},
			"USD": {"name": "US Dollar", "one": "US dollar", "other": "US dollars"},
		},
		"en-001": {"USD": {"other": "US dollars!"}},
		// The parent of en-IN is en-001, so en-IN keeps the US dollars of en.
		"en-IN": {},
		// Without plural names, other is the display name.
		"de": {"EUR": {"name": "Euro"}},
		// fr doesn't keep the display name of EUR, which is its name in one.
		"fr": {
			"EUR": {"name": "euro", "one": "euro", "other": "euros"},
			"XXX": {"name": "devise inconnue"},
		},
		// fr-CA drops the name of XXX, which falls back to the code.
		"fr-CA": {"XXX": {"name": ""}},
		"ru": {"RUB": {
			"name": "российский рубль", "one": "российский рубль",
			"few": "российских рубля", "many": "российских рублей",
			"other": "российского рубля",
		}},
	})
	test.RequireNoErr(t, err)
	// The keys are code*8 + kind, with one 1, few 3, many 4, other 5 and display 6.
	test.RequireDeepEqual(t, map[string][]name{
		"und": nil,
		"en": {
			{9, "euro"},
			{13, "euros"},
			{14, "Euro"},
			{25, "US dollar"},
			{29, "US dollars"},
			{30, "US Dollar"},
		},
		"en-001": {{29, "US dollars!"}},
		"en-IN":  {{29, "US dollars"}},
		"de":     {{13, "Euro"}},
		"fr":     {{5, "devise inconnue"}, {9, "euro"}, {13, "euros"}},
		"fr-CA":  {{5, "XXX"}},
		"ru": {
			{17, "российский рубль"},
			{19, "российских рубля"},
			{20, "российских рублей"},
			{21, "российского рубля"},
		},
	}, actual)
}

// TestBuildNamesErr ensures that [buildNames] fails without und, on unknown
// codes, kinds and locales, on invalid names and on too many codes.
func TestBuildNamesErr(t *testing.T) {
	f := func(t *testing.T, codes []code, names map[string]map[string]map[string]string,
		expect string,
	) {
		t.Helper()
		_, err := buildNames(codes, names)
		test.RequireErrContains(t, err, expect)
	}
	und := map[string]map[string]string{}

	f(t, codes, map[string]map[string]map[string]string{"en": und},
		"no names of the root locale und")
	f(t, codes, map[string]map[string]map[string]string{
		"und": und, "en": {"ABC": {"name": "ABC"}},
	}, `en: names of unknown currency "ABC"`)
	f(t, codes, map[string]map[string]map[string]string{
		"und": und, "en": {"USD": {"displayName": "US Dollar"}},
	}, `en: unknown name "displayName" of USD`)
	f(t, codes, map[string]map[string]map[string]string{
		"und": und, "en": {"USD": {"other": "US {dollars}"}},
	}, `en: invalid name "US {dollars}" of USD`)
	f(t, codes, map[string]map[string]map[string]string{
		"und": und, "en": {"USD": {"one": "dollar's"}},
	}, `en: invalid name "dollar's" of USD`)
	// A language subtag has at least 2 letters.
	f(t, codes, map[string]map[string]map[string]string{"und": und, "e": und}, `"e"`)
	f(t, codes, map[string]map[string]map[string]string{"und": und, "he": und, "iw": und},
		`locales "he" and "iw" have the same tag`)
	f(t, make([]code, 1<<13+1), map[string]map[string]map[string]string{"und": und},
		"too many currencies for the keys of their names")
}
