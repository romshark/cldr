package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

// TestGenerate ensures that plural_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plural_gen.go")
	test.RequireNoErr(t, generate(path, "plural", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../plural/plural_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("plural/plural_gen.go is outdated, run go generate ./plural")
	}
}

// TestSamples ensures that the generated functions match the samples of CLDR.
func TestSamples(t *testing.T) {
	cardinals, err := gen.ReadJSON[ModelCardinal](cldrFS, "plurals.json")
	test.RequireNoErr(t, err)
	ordinals, err := gen.ReadJSON[ModelOrdinal](cldrFS, "ordinals.json")
	test.RequireNoErr(t, err)
	// Locales holds the tags of the locales but not of the aliases, such as mo,
	// whose tag is ro. The samples check the aliases too.
	var expect []locale.Tag
	for id := range cardinals.Supplemental.PluralsTypeCardinal {
		if tag := locale.MustParse(id); tag.String() == id {
			expect = append(expect, tag)
		}
	}
	locales := plural.Locales()
	test.RequireEqual(t, len(expect), len(locales))
	for _, tag := range expect {
		test.RequireTrue(t, slices.Contains(locales, tag), tag.String())
	}

	check := func(
		t *testing.T, id string,
		f func(plural.Operands) string, rules ModelPluralRules,
	) {
		t.Helper()
		for _, c := range [...]struct{ category, rule string }{
			{plural.Zero, rules.Zero},
			{plural.One, rules.One},
			{plural.Two, rules.Two},
			{plural.Few, rules.Few},
			{plural.Many, rules.Many},
			{plural.Other, rules.Other},
		} {
			s, err := samples(c.rule)
			test.RequireNoErr(t, err, "%s: %s", id, c.rule)
			for _, sample := range s {
				o, err := plural.ParseOperands(sample)
				test.RequireNoErr(t, err, "%s: %s", id, sample)
				test.RequireEqual(t, c.category, f(o), "%s: %s", id, sample)
			}
		}
	}
	for id, rules := range cardinals.Supplemental.PluralsTypeCardinal {
		cardinal, _ := plural.LocaleFuncs(locale.MustParse(id))
		check(t, id, cardinal, rules)
	}
	for id, rules := range ordinals.Supplemental.PluralsTypeOrdinal {
		_, ordinal := plural.LocaleFuncs(locale.MustParse(id))
		check(t, id, ordinal, rules)
	}
}

// TestRanges ensures that the generated functions select the plural ranges of CLDR.
func TestRanges(t *testing.T) {
	ranges, err := gen.ReadJSON[ModelRanges](cldrFS, "pluralRanges.json")
	test.RequireNoErr(t, err)
	for id, r := range ranges.Supplemental.Plurals {
		selectRange := plural.LocaleRangeFunc(locale.MustParse(id))
		for _, start := range rangeCategories {
			for _, end := range rangeCategories {
				expect, ok := r["pluralRange-start-"+start.name+"-end-"+end.name]
				if !ok {
					expect = end.name
				}
				test.RequireEqual(t,
					expect,
					selectRange(start.name, end.name),
					"%s: %s–%s", id, start.name, end.name)
			}
		}
	}
}

// samples returns the samples of rule, such as "0.0~0.3" in
// "n = 1 @integer 1 @decimal 0.0~0.3, …" (U+2026), with each range expanded.
func samples(rule string) ([]string, error) {
	_, s, ok := strings.Cut(rule, "@")
	if !ok {
		return nil, nil
	}
	var list []string
	for part := range strings.SplitSeq(s, "@") {
		// Drop the sample indicator, @integer or @decimal, whose @ is already cut.
		_, values, _ := strings.Cut(strings.TrimSpace(part), " ")
		for v := range strings.SplitSeq(values, ",") {
			v = strings.TrimSpace(v)
			// … (U+2026) means that there are more samples.
			if v == "…" {
				continue
			}
			low, high, isRange := strings.Cut(v, "~")
			if !isRange {
				list = append(list, v)
				continue
			}
			lowInteger, lowFraction, _ := strings.Cut(low, ".")
			highInteger, highFraction, _ := strings.Cut(high, ".")
			digits := len(lowFraction)
			if len(highFraction) != digits {
				return nil, fmt.Errorf("range %q of unequal fraction digits", v)
			}
			a, err := strconv.ParseUint(lowInteger+lowFraction, 10, 64)
			if err != nil {
				return nil, err
			}
			b, err := strconv.ParseUint(highInteger+highFraction, 10, 64)
			if err != nil {
				return nil, err
			}
			for n := a; n <= b; n++ {
				s := fmt.Sprintf("%0*d", digits+1, n)
				if digits > 0 {
					s = s[:len(s)-digits] + "." + s[len(s)-digits:]
				}
				list = append(list, s)
			}
		}
	}
	return list, nil
}

// TestCompile ensures that compile translates conditions to Go.
func TestCompile(t *testing.T) {
	f := func(t *testing.T, condition, expect string) {
		t.Helper()
		actual, err := compile(condition)
		test.RequireNoErr(t, err, "%s", condition)
		test.RequireEqual(t, expect, actual, "%s", condition)
	}

	f(t, "n = 1", "o.F == 0 && o.I == 1")
	f(t, "i = 1 and v = 0", "o.I == 1 && o.V == 0")
	f(t, "n = 0..1", "o.F == 0 && o.I <= 1")
	f(t, "i = 0,1", "(o.I == 0 || o.I == 1)")
	f(t, "n != 1", "(o.F != 0 || o.I != 1)")
	f(t, "n % 100 != 11,12",
		"(o.F != 0 || (o.I%100 != 11 && o.I%100 != 12))")
	f(t, "n % 100 = 3..10,13",
		"o.F == 0 && ((o.I%100 >= 3 && o.I%100 <= 10) || o.I%100 == 13)")
	f(t, "n % 10 = 2..4 and n % 100 != 12..14",
		"o.F == 0 && o.I%10 >= 2 && o.I%10 <= 4 && (o.I%100 < 12 || o.I%100 > 14)")
	f(t, "v = 0 and i % 10 = 1 or f % 10 = 1",
		"o.V == 0 && o.I%10 == 1 ||\no.F%10 == 1")
	f(t, "t != 0 and i = 0,1", "o.T != 0 && (o.I == 0 || o.I == 1)")
	f(t, "i = 0 or n = 1", "o.I == 0 ||\no.F == 0 && o.I == 1")
	f(t, "e = 0 and i != 0 and i % 1000000 = 0 and v = 0 or e != 0..5",
		"o.C == 0 && o.I != 0 && o.I%1000000 == 0 && o.V == 0 ||\n(o.C < 0 || o.C > 5)")
	f(t, "c = 5", "o.C == 5")
}

// TestCompileErr ensures that compile rejects malformed conditions.
func TestCompileErr(t *testing.T) {
	f := func(t *testing.T, condition string, expect error) {
		t.Helper()
		_, err := compile(condition)
		test.RequireErrIs(t, expect, err, "%q", condition)
	}

	f(t, "", errUnexpectedEnd)
	f(t, "n", errUnexpectedEnd)
	f(t, "n =", errUnexpectedEnd)
	f(t, "n = 1 and", errUnexpectedEnd)
	f(t, "n %", errUnexpectedEnd)
	f(t, "w = 0", errOperand)
	f(t, "n == 1", errUnexpectedToken)
	f(t, "n = 1 xor i = 0", errUnexpectedToken)
	f(t, "n % 0 = 1", errValue)
	f(t, "n = 01", errValue)
	f(t, "n = a", errValue)
	f(t, "n = 1,", errValue)
	f(t, "n = 5..2", errRange)
	f(t, "n = 1..a", errValue)
}

// TestRuleLines ensures that ruleLines breaks long rules before or and and.
func TestRuleLines(t *testing.T) {
	f := func(t *testing.T, category, condition string, expect ...string) {
		t.Helper()
		test.RequireDeepEqual(t, expect, ruleLines(category, condition), "%s", condition)
	}

	f(t, "one", "n = 1", "one: n = 1")

	// With "//" and a tab, which take 4 columns, a line of 90 columns fits.
	// A line of 91 columns breaks.
	digits := strings.Repeat("9", maxCommentWidth-4-len("one: n = 1 or i = "))
	f(t, "one", "n = 1 or i = "+digits, "one: n = 1 or i = "+digits)
	f(t, "one", "n = 1 or i = 9"+digits, "one: n = 1", "    or i = 9"+digits)

	// The cardinal rules of Cornish, Latvian and Croatian.
	f(t, "two", "n % 100 = 2,22,42,62,82"+
		" or n % 1000 = 0 and n % 100000 = 1000..20000,40000,60000,80000"+
		" or n != 0 and n % 1000000 = 100000",
		"two: n % 100 = 2,22,42,62,82",
		"    or n % 1000 = 0 and n % 100000 = 1000..20000,40000,60000,80000",
		"    or n != 0 and n % 1000000 = 100000")
	f(t, "one", "n % 10 = 1 and n % 100 != 11"+
		" or v = 2 and f % 10 = 1 and f % 100 != 11"+
		" or v != 2 and f % 10 = 1",
		"one: n % 10 = 1 and n % 100 != 11",
		"    or v = 2 and f % 10 = 1 and f % 100 != 11",
		"    or v != 2 and f % 10 = 1")
	f(t, "few", "v = 0 and i % 10 = 2..4 and i % 100 != 12..14"+
		" or f % 10 = 2..4 and f % 100 != 12..14",
		"few: v = 0 and i % 10 = 2..4 and i % 100 != 12..14",
		"    or f % 10 = 2..4 and f % 100 != 12..14")

	// A part between ors that doesn't fit breaks before each and.
	long := "i % 1000000 = 100000,200000,300000,400000,500000,600000,700000,800000"
	f(t, "many", long+" and v = 0 and t = 0 or n = 1 or "+long+" and v != 0 and t = 0",
		"many: "+long,
		"        and v = 0",
		"        and t = 0",
		"    or n = 1",
		"    or "+long,
		"        and v != 0",
		"        and t = 0")
}

// TestWriteAlias ensures that write registers locales but not their aliases.
func TestWriteAlias(t *testing.T) {
	var cardinals ModelCardinal
	cardinals.Supplemental.PluralsTypeCardinal = map[string]ModelPluralRules{
		"und": {Other: "@integer 0~15"},
		"ro":  {One: "i = 1 and v = 0 @integer 1"},
		// mo parses as ro.
		"mo": {One: "i = 1 and v = 0 @integer 1"},
		"sr": {One: "v = 0 and i % 10 = 1 and i % 100 != 11 @integer 1"},
		// sh parses as sr-Latn, which falls back to sr.
		"sh": {One: "v = 0 and i % 10 = 1 and i % 100 != 11 @integer 1"},
	}
	var ordinals ModelOrdinal
	ordinals.Supplemental.PluralsTypeOrdinal = map[string]ModelPluralRules{
		"ro": {One: "n = 1 @integer 1"},
		"mo": {One: "n = 1 @integer 1"},
	}
	var ranges ModelRanges
	ranges.Supplemental.Plurals = map[string]map[string]string{
		"ro": {"pluralRange-start-other-end-one": "other"},
		"mo": {"pluralRange-start-other-end-one": "other"},
	}
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "plural", &cardinals, &ordinals, &ranges))
	for _, s := range []string{"und", "ro", "sr"} {
		test.RequireTrue(t, strings.Contains(b.String(), "}, // "+s+"\n"), s)
	}
	for _, s := range []string{"mo", "sh", "sr-Latn"} {
		test.RequireFalse(t, strings.Contains(b.String(), "// "+s+"\n"), s)
	}
}

// TestWriteErrIllFormed ensures that write fails on an ill-formed locale identifier.
func TestWriteErrIllFormed(t *testing.T) {
	var cardinals ModelCardinal
	cardinals.Supplemental.PluralsTypeCardinal = map[string]ModelPluralRules{
		"und": {Other: "@integer 0~15"},
		// A language subtag has at least 2 letters.
		"e": {},
	}
	err := write(new(bytes.Buffer), "plural", &cardinals, &ModelOrdinal{}, &ModelRanges{})
	test.RequireErr(t, err)
}

// TestWriteErrAlias ensures that write fails if an alias has other rules
// or plural ranges than its locale.
func TestWriteErrAlias(t *testing.T) {
	f := func(
		t *testing.T, alias, locale string,
		cardinal, ordinal ModelPluralRules, ranges map[string]string, expect string,
	) {
		t.Helper()
		var cardinals ModelCardinal
		cardinals.Supplemental.PluralsTypeCardinal = map[string]ModelPluralRules{
			"und":  {Other: "@integer 0~15"},
			locale: {One: "n = 1 @integer 1"},
			alias:  cardinal,
		}
		var ordinals ModelOrdinal
		ordinals.Supplemental.PluralsTypeOrdinal = map[string]ModelPluralRules{
			locale: {One: "n = 1 @integer 1"},
			alias:  ordinal,
		}
		var r ModelRanges
		r.Supplemental.Plurals = map[string]map[string]string{
			locale: {"pluralRange-start-other-end-one": "other"},
		}
		if ranges != nil {
			r.Supplemental.Plurals[alias] = ranges
		}
		err := write(new(bytes.Buffer), "plural", &cardinals, &ordinals, &r)
		test.RequireErrContains(t, err, expect, "%s", alias)
	}

	same := ModelPluralRules{One: "n = 1 @integer 1"}
	other := ModelPluralRules{One: "n = 2 @integer 2"}
	// tl parses as fil.
	f(t, "tl", "fil", other, same, nil, "with rules other")
	f(t, "tl", "fil", same, other, nil, "with rules other")
	f(t, "tl", "fil", same, same, map[string]string{}, "with plural ranges other")
	// sh parses as sr-Latn, which falls back to sr.
	f(t, "sh", "sr", other, same, nil, "with rules other")
	f(t, "sh", "sr", same, ModelPluralRules{}, nil, "with rules other")
	f(t, "sh", "sr", same, same, map[string]string{
		"pluralRange-start-one-end-other": "one",
	}, "with plural ranges other")
}

// TestWriteErr ensures that write fails on incomplete rules, malformed conditions
// and invalid plural ranges.
func TestWriteErr(t *testing.T) {
	type rules = map[string]ModelPluralRules
	type ranges = map[string]map[string]string
	f := func(t *testing.T, cardinal, ordinal rules, r ranges, expect string) {
		t.Helper()
		var cardinals ModelCardinal
		cardinals.Supplemental.PluralsTypeCardinal = cardinal
		var ordinals ModelOrdinal
		ordinals.Supplemental.PluralsTypeOrdinal = ordinal
		var rangesModel ModelRanges
		rangesModel.Supplemental.Plurals = r
		err := write(new(bytes.Buffer), "plural", &cardinals, &ordinals, &rangesModel)
		test.RequireErrContains(t, err, expect)
	}

	und := ModelPluralRules{Other: "@integer 0~15"}
	f(t, rules{"en": und}, nil, nil, "no rules of the root locale und")
	f(t, rules{"und": und}, rules{"en": und}, nil,
		`ordinal rules of "en" without cardinal`)
	f(t, rules{"und": {One: "n = @integer 1"}}, nil, nil, `compiling "n ="`)

	f(t, rules{"und": und}, nil, ranges{"en": {}},
		`plural ranges of "en" without cardinal`)
	for _, r := range []map[string]string{
		{"pluralRange-start-other-end-other": "lots"},
		{"pluralRange-start-lots-end-other": "other"},
		{"pluralRange-start-other-end-lots": "other"},
		{"pluralRange-start-other-other": "other"},
		{"range-start-other-end-other": "other"},
	} {
		f(t, rules{"und": und}, nil, ranges{"und": r}, "und: invalid plural range")
	}
	// The root locale has only the category other.
	for _, r := range []map[string]string{
		{"pluralRange-start-other-end-other": "one"},
		{"pluralRange-start-one-end-other": "other"},
		{"pluralRange-start-other-end-one": "other"},
	} {
		f(t, rules{"und": und}, nil, ranges{"und": r},
			"a category the cardinal rules lack")
	}
}

// TestWriteRanges ensures that a locale without plural ranges uses those of its parent.
func TestWriteRanges(t *testing.T) {
	var cardinals ModelCardinal
	cardinals.Supplemental.PluralsTypeCardinal = map[string]ModelPluralRules{
		"und":   {Other: "@integer 0~15"},
		"pt":    {One: "i = 0..1 @integer 0, 1"},
		"pt-PT": {One: "i = 1 and v = 0 @integer 1"},
	}
	var ranges ModelRanges
	ranges.Supplemental.Plurals = map[string]map[string]string{
		"pt": {"pluralRange-start-one-end-one": "other"},
	}
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "plural", &cardinals, &ModelOrdinal{}, &ranges))
	// An entry of ruleEntries ends with the index of its range function.
	rangeFunc := func(id string) string {
		m := regexp.MustCompile(`(\d+)}, // ` + id + "\n").FindStringSubmatch(b.String())
		test.RequireTrue(t, m != nil, id)
		return m[1]
	}
	test.RequireEqual(t, rangeFunc("pt"), rangeFunc("pt-PT"))
	test.RequireTrue(t, rangeFunc("und") != rangeFunc("pt"))
}

// TestResolve ensures that resolve removes subtags until it finds a locale with rules.
func TestResolve(t *testing.T) {
	isLocale := map[string]bool{"sr": true, "sr-Latn": true, "pt-PT": true}
	f := func(t *testing.T, tag, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, resolve(locale.MustParse(tag), isLocale), "%s", tag)
	}

	f(t, "sr-Latn-RS", "sr-Latn")
	f(t, "sr-Cyrl", "sr")
	f(t, "pt-PT-ao1990", "pt-PT")
	f(t, "pt-BR", "und")
	f(t, "en", "und")
}

// TestGenerateErrData ensures that generate fails on a missing or malformed file.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "plural_gen.go"), "plural", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

	f(t, fstest.MapFS{}, "open ordinals.json")
	f(t, fstest.MapFS{"ordinals.json": file("{")}, "ordinals.json: unexpected end")
	f(t, fstest.MapFS{"ordinals.json": file("{}"), "plurals.json": file("{")},
		"plurals.json: unexpected end")
	f(t, fstest.MapFS{"ordinals.json": file("{}"), "plurals.json": file("{}")},
		"open pluralRanges.json")
	f(t, fstest.MapFS{
		"ordinals.json":     file("{}"),
		"plurals.json":      file("{}"),
		"pluralRanges.json": file("{"),
	}, "pluralRanges.json: unexpected end")
	f(t, fstest.MapFS{
		"ordinals.json":     file("{}"),
		"plurals.json":      file("{}"),
		"pluralRanges.json": file("{}"),
	}, "no rules of the root locale und")
}
