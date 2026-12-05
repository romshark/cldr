package main

import (
	"bytes"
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
	Infinity: "∞", NaN: "NaN",
}

// TestCompile ensures that [compile] reads the affixes, digits, grouping and scale
// of a pattern, with the symbols in the affixes.
func TestCompile(t *testing.T) {
	f := func(t *testing.T, pattern string, expect format) {
		t.Helper()
		var actual format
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
}

// TestZeroDigit ensures that [zeroDigit] returns the zero of a numbering system
// with 10 consecutive digits.
func TestZeroDigit(t *testing.T) {
	var systems ModelNumberingSystems
	systems.Supplemental.NumberingSystems = map[string]ModelNumberingSystem{
		"arab":    {Digits: "٠١٢٣٤٥٦٧٨٩", Type: "numeric"},
		"hanidec": {Digits: "〇一二三四五六七八九", Type: "numeric"},
		"short":   {Digits: "012345678", Type: "numeric"},
		"roman":   {Type: "algorithmic"},
	}
	zero, err := zeroDigit("arab", &systems)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, '\u0660', zero)
	for _, name := range [...]string{"hanidec", "short"} {
		_, err = zeroDigit(name, &systems)
		test.RequireErrContains(t, err, "aren't consecutive", name)
	}
	for _, name := range [...]string{"roman", "none"} {
		_, err = zeroDigit(name, &systems)
		test.RequireErrContains(t, err, "no numeric numbering system", name)
	}
}

// latn holds the numbering system latn.
var latn = func() *ModelNumberingSystems {
	var systems ModelNumberingSystems
	systems.Supplemental.NumberingSystems = map[string]ModelNumberingSystem{
		"latn": {Digits: "0123456789", Type: "numeric"},
	}
	return &systems
}()

// numbers returns the data of a locale with the decimal format pattern.
func numbers(pattern string) ModelNumbers {
	return ModelNumbers{
		NumberingSystem: "latn", MinimumGroupingDigits: "1", Symbols: symbols,
		DecimalFormat: pattern, PercentFormat: "#,##0%",
	}
}

// TestWrite ensures that [write] registers every locale, and each locale without
// a region with its likely region and the formats it inherits,
// and lists each format once.
func TestWrite(t *testing.T) {
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "number", latn, map[string]ModelNumbers{
		"und":     numbers("#,##0.###"),
		"en":      numbers("#,##0.###"),
		"en-US":   numbers("0.###"),
		"de-CH":   numbers("0.###"),
		"es":      numbers("0.###"),
		"sr-Latn": numbers("0.###"),
	}))
	out := b.String()
	// ids returns the indexes of the formats of tag, or "" if out lacks tag.
	ids := func(tag string) string {
		_, s, _ := strings.Cut(out, `"`+tag+`":`)
		s, _, _ = strings.Cut(s, "\n")
		return strings.TrimSpace(s)
	}
	for _, s := range [...]string{
		"und", "en", "en-US", "de-CH", "es", "es-ES", "sr-Latn-RS",
	} {
		test.RequireTrue(t, ids(s) != "", s)
	}
	// en-US keeps its own formats.
	test.RequireFalse(t, ids("en") == ids("en-US"))
	test.RequireEqual(t, ids("es"), ids("es-ES"))
	test.RequireEqual(t, ids("sr-Latn"), ids("sr-Latn-RS"))
	// The root locale has no likely region.
	test.RequireEqual(t, "", ids("und-US"))
	// The decimal formats #,##0.### and 0.### and the percent format.
	test.RequireEqual(t, 3, strings.Count(out, "posPrefix:"))
}

// TestWriteErr ensures that [write] fails on incomplete or invalid data.
func TestWriteErr(t *testing.T) {
	f := func(t *testing.T, data map[string]ModelNumbers, expect string) {
		t.Helper()
		err := write(new(bytes.Buffer), "number", latn, data)
		test.RequireErrContains(t, err, expect)
	}

	und := numbers("#,##0.###")
	f(t, map[string]ModelNumbers{"en": und}, "no numbers of the root locale und")
	// A language subtag has at least 2 letters.
	f(t, map[string]ModelNumbers{"und": und, "e": und}, `"e"`)
	// iw parses as he.
	f(t, map[string]ModelNumbers{"und": und, "he": und, "iw": und},
		`locales "he" and "iw" have the same tag`)

	bad := und
	bad.NumberingSystem = "arab"
	f(t, map[string]ModelNumbers{"und": bad}, `und: no numeric numbering system "arab"`)
	for _, s := range [...]string{"", "0", "x"} {
		bad = und
		bad.MinimumGroupingDigits = s
		f(t, map[string]ModelNumbers{"und": bad},
			`und: invalid minimumGroupingDigits "`+s+`"`)
	}
	bad = und
	bad.DecimalFormat = "0E0"
	f(t, map[string]ModelNumbers{"und": bad}, `und: decimal format "0E0"`)
	bad = und
	bad.PercentFormat = "0‰"
	f(t, map[string]ModelNumbers{"und": bad}, `und: percent format "0‰"`)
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
		"no numbers of the root locale und")
}
