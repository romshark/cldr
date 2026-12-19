package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/test"
)

// TestGenerate ensures that spellout_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spellout_gen.go")
	test.RequireNoErr(t, generate(path, "spellout", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../spellout/spellout_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("spellout/spellout_gen.go is outdated, run go generate ./spellout")
	}
}

// TestGenerateErrData ensures that [generate] fails on missing or malformed files.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "spellout_gen.go"), "spellout", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	rules := file(`{"locales": {"und": "%spellout-numbering: 0: =#,##0=;"}}`)
	icu := file(`{"durations": {"und": "%duration: 0: =#,##0=;"}}`)
	transforms := file("{}")

	f(t, fstest.MapFS{}, "open rules.json")
	f(t, fstest.MapFS{"rules.json": file("{")}, "rules.json: unexpected end")
	f(t, fstest.MapFS{"rules.json": rules}, "open icu.json")
	f(t, fstest.MapFS{"rules.json": rules, "icu.json": icu}, "open transforms.json")
	f(t, fstest.MapFS{"rules.json": rules, "icu.json": icu, "transforms.json": file("[")},
		"transforms.json: unexpected end")
	f(t, fstest.MapFS{
		"rules.json":      file("{}"),
		"icu.json":        icu,
		"transforms.json": transforms,
	}, "no rules of the root locale und")
	f(t, fstest.MapFS{
		"rules.json":      rules,
		"icu.json":        file(`{"durations": {}}`),
		"transforms.json": transforms,
	}, "durations: no rules of the root locale und")
	f(t, fstest.MapFS{
		"rules.json":      rules,
		"icu.json":        file(`{"durations": {"und": "%in-numerals: 0: =#,##0=;"}}`),
		"transforms.json": transforms,
	}, "durations of und: no rule set %duration")
	f(t, fstest.MapFS{
		"rules.json": file(`{"locales": {
			"und": "%spellout-numbering: 0: =#,##0=;",
			"en": "%spellout-numbering: 0: =#,##0%=;"
		}}`),
		"icu.json":        icu,
		"transforms.json": transforms,
	}, `en: rule set %spellout-numbering: rule "0: =#,##0%=": `+
		`substitution =#,##0%=: unsupported: pattern "#,##0%"`)
	f(t, fstest.MapFS{
		"rules.json":      rules,
		"icu.json":        icu,
		"transforms.json": file(`{"en": {"number-spellout": {"menu": "no-change"}}}`),
	}, `en: number-spellout: unknown context "menu"`)
}

// TestWrite ensures that [write] lays out rules, substitutions, rule sets
// and locales.
func TestWrite(t *testing.T) {
	tables, err := build(map[string]string{
		"und": "%spellout-numbering: -x: minus >>; 0: =#,##0=;",
		"en": "%spellout-numbering: 0: zero; 1: one; 2: two; 10: ten[->>];" +
			"%spellout-ordinal: 0: =%spellout-numbering=$(ordinal,one{st}other{th})$;",
	}, map[string]string{"und": "%duration: 0: =#,##0=;"}, nil)
	test.RequireNoErr(t, err)
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "spellout", "49", "79.1", tables))
	out := b.String()
	for _, s := range [...]string{
		"// CLDR Version: 49\n// ICU Version of the durations: 79.1\n",
		"package spellout\n",
		"import \"github.com/romshark/cldr/internal/phash\"\n",
		"var texts = \"\" +\n" +
			"\"minus zerotwothsten-spellout-numberingspellout-ordinalduratione\"\n",
		// The default of und first: its normal rule, then its -x rule.
		// The bracket of ten[->>] makes the rules of 10 and 11.
		"var rules = [...]rule{\n" +
			"{text: 0, subs: [2]uint16{1, 0}},\n" +
			"{text: 0<<8 | 6, subs: [2]uint16{2, 0}, pos: [3]uint8{6, 0, 0}},\n" +
			"{text: 6<<8 | 4},\n" +
			"{text: 60<<8 | 3, base: 1},\n" +
			"{text: 10<<8 | 3, base: 2},\n" +
			"{text: 16<<8 | 3, base: 3, info: 1},\n" +
			"{text: 16<<8 | 4, base: 4, subs: [2]uint16{3, 0}, " +
			"pos: [3]uint8{4, 0, 0}, info: 1},\n" +
			"{text: 0, plural: 1, subs: [2]uint16{4, 0}, info: 64},\n" +
			"{text: 0, subs: [2]uint16{1, 0}},\n}\n",
		"var ruleSets = [...]ruleSet{\n" +
			"{first: 0, n: 1, special: [6]uint16{2, 0, 0, 0, 0, 0}},\n" +
			"{first: 2, n: 5},\n{first: 7, n: 1},\n{first: 8, n: 1},\n}\n",
		"var bases = [...]int64{\n0,\n1,\n2,\n10,\n11,\n}\n",
		"var divisors = [...]int64{\n1,\n10,\n}\n",
		"var subs = [...]sub{\n{},\n" +
			"{kind: subSame, flags: 2, ref: 1},\n" +
			"{kind: subAbsolute, flags: 1, ref: 0},\n" +
			"{kind: subModulus, flags: 1, ref: 0},\n" +
			"{kind: subSame, flags: 0, ref: 1},\n}\n",
		"var patterns = [...]pattern{\n" +
			"{minInt: 0, minFrac: 0, maxFrac: 0, primary: 0, secondary: 0},\n" +
			"{minInt: 1, minFrac: 0, maxFrac: 0, primary: 3, secondary: 3},\n}\n",
		"var plurals = [...]pluralTexts{\n{},\n" +
			"{texts: [6]uint32{13<<8 | 2, 15<<8 | 2, 13<<8 | 2, 13<<8 | 2, " +
			"13<<8 | 2, 13<<8 | 2, }, ordinal: true},\n}\n",
		// The durations of und differ from its numbers, which have -x.
		"var setNames = [...]setName{\n" +
			"{20<<8 | 18, 0},\n{20<<8 | 18, 1},{38<<8 | 16, 2},\n{54<<8 | 8, 3},\n}\n",
		"var locales = [...]localeData{\n" +
			"{first: 0, n: 1, duration: 0}, // und\n" +
			"{first: 1, n: 2, duration: 0}, // en\n}\n",
		"var durations = [...]durationData{\n{first: 3, n: 1}, // und\n}\n",
		"1, // en-US\n",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}

// TestBuild ensures that [build] shares the rule sets that format alike,
// puts the default rule set of each locale first, and finds its durations.
func TestBuild(t *testing.T) {
	en := "%spellout-numbering: 0: =%%digit=; %%digit: 0: zero; 1: one;" +
		"%spellout-cardinal: 0: =%spellout-numbering=;"
	tables, err := build(map[string]string{
		"und": "%spellout-numbering: 0: =#,##0=;",
		"en":  en,
		"it":  en,
		// Like en, but with another %%digit.
		"de": "%spellout-numbering: 0: =%%digit=; %%digit: 0: null; 1: eins;" +
			"%spellout-cardinal: 0: =%spellout-numbering=;",
		"fr": "%spellout-numbering-year: 0: =%spellout-numbering=;" +
			"%spellout-numbering: 0: =#,##0=;",
	}, map[string]string{
		"und": "%duration: 0: =#,##0=;",
		"en":  "%in-numerals: 0: =0= sec.; %duration: 0: =%in-numerals=;",
	}, nil)
	test.RequireNoErr(t, err)
	byTag := map[string]localeSets{}
	for _, l := range tables.locales {
		byTag[l.tag] = l
	}
	test.RequireEqual(t, "und", tables.locales[0].tag)
	test.RequireDeepEqual(t, []string{"spellout-numbering"}, byTag["und"].names)
	test.RequireDeepEqual(t,
		[]string{"spellout-numbering", "spellout-cardinal"},
		byTag["en"].names)
	test.RequireDeepEqual(t, byTag["en"].sets, byTag["it"].sets)
	test.RequireTrue(t, byTag["en"].sets[0] != byTag["de"].sets[0])
	test.RequireTrue(t, byTag["en"].sets[1] != byTag["de"].sets[1])
	test.RequireDeepEqual(t,
		[]string{"spellout-numbering", "spellout-numbering-year"},
		byTag["fr"].names)
	test.RequireEqual(t, byTag["und"].sets[0], byTag["fr"].sets[0])
	test.RequireEqual(t, 0, byTag["und"].sets[0])
	test.RequireDeepEqual(t,
		[]string{"duration", "in-numerals"},
		tables.durations[0].names)
	test.RequireEqual(t, 0, byTag["en"].duration)
	test.RequireEqual(t, 1, byTag["und"].duration)
	test.RequireEqual(t, 1, byTag["it"].duration)
	// The durations of und format as its numbers.
	test.RequireDeepEqual(t, []int{0}, tables.durations[1].sets)
	// The default of und, three each of en and de, the year of fr, and two
	// durations of en.
	test.RequireEqual(t, 10, len(tables.sets))
}

// TestSetCasing ensures that [tables.setCasing] gives each locale the context
// transforms of number-spellout of its nearest parent with them, and fails
// where a tag would take other transforms than its rules.
func TestSetCasing(t *testing.T) {
	newTables := func(t *testing.T, aliases map[string]string) *tables {
		t.Helper()
		und := "%spellout-numbering: 0: =#,##0=;"
		rules := map[string]string{"und": und, "en": und, "en-IN": und, "fr": und}
		durations := map[string]string{"und": "%duration: 0: =#,##0=;"}
		tables, err := build(rules, durations, aliases)
		test.RequireNoErr(t, err)
		return tables
	}
	titlecase := gen.ModelTransforms{"number-spellout": {
		"uiListOrMenu": "titlecase-firstword", "stand-alone": "titlecase-firstword",
	}}

	tables := newTables(t, nil)
	test.RequireNoErr(t, tables.setCasing(map[string]gen.ModelTransforms{
		"en": titlecase,
		// hi-Latn takes the rules of en-IN, its parent in CLDR.
		"hi-Latn": titlecase,
		"fr": {"number-spellout": {
			"uiListOrMenu": "no-change", "stand-alone": "titlecase-firstword",
		}},
	}))
	casings := map[string]int{}
	for _, l := range tables.locales {
		casings[l.tag] = l.casing
	}
	test.RequireDeepEqual(t,
		map[string]int{"und": 0, "en": 3, "en-IN": 3, "fr": 2},
		casings)

	// en-GB takes the rules of en.
	err := newTables(t, nil).setCasing(map[string]gen.ModelTransforms{
		"en": titlecase, "en-GB": {"number-spellout": nil},
	})
	test.RequireErrContains(t, err,
		"unsupported: context transforms of en-GB, which takes the rules of en")
	// Aliases take the rules of their targets.
	err = newTables(t, map[string]string{"xx": "en"}).setCasing(
		map[string]gen.ModelTransforms{"en": titlecase})
	test.RequireErrContains(t, err,
		"unsupported: context transforms of xx, which takes the rules of en")
}

// TestResolve ensures that [resolve] follows aliases and truncates tags as ICU.
func TestResolve(t *testing.T) {
	tags := []string{"und", "ar", "id", "yue", "zh", "zh-Hant"}
	resolved, err := resolve(map[string]string{
		"ars": "ar-SA", "in": "id",
		"zh-HK": "zh-Hant-HK", "zh-Hant-HK": "yue",
		"zh-MO": "zh-Hant-MO", "zh-TW": "zh-Hant-TW",
	}, tags)
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, map[string]int{
		"ars": 1, "ar-SA": 1,
		"zh-HK": 3, "zh-Hant-HK": 3,
		// Not zh-Hant-HK, the parent of zh-Hant-MO in CLDR.
		"zh-MO": 5, "zh-Hant-MO": 5,
		"zh-TW": 5, "zh-Hant-TW": 5,
	}, resolved)

	_, err = resolve(map[string]string{"en-GB": "en-AU", "en-AU": "en-GB"}, tags)
	test.RequireErrContains(t, err, "loop")
	_, err = resolve(map[string]string{"en-GB": "e"}, tags)
	test.RequireErrContains(t, err, `"e"`)
}

// TestParseFormatter ensures that [parseFormatter] picks the default rule set
// as ICU, and parses brackets, fraction rule sets and >>>.
func TestParseFormatter(t *testing.T) {
	def := func(t *testing.T, desc, expect string) {
		t.Helper()
		f, err := parseFormatter(desc)
		test.RequireNoErr(t, err)
		test.RequireEqual(t, expect, f.def.name)
	}
	def(t, "%a: 0: x; %spellout-numbering: 0: y; %b: 0: z;", "%spellout-numbering")
	def(t, "%a: 0: x; %b: 0: y; %%c: 0: z;", "%b")
	def(t, "%duration: 0: x; %in-numerals: 0: y;", "%duration")

	f, err := parseFormatter(`
		%a:
			x.x: << point >%%frac>;
			0: zero; 1: one; 10: ten; 20: twenty[->>];
			60/60: <0<>>; 3600/60: <#,##0<:>>>;
		%%frac:
			10: <%a< tenth$(cardinal,one{}other{s})$;
			100: <%a< hundredths;
	`)
	test.RequireNoErr(t, err)
	a, frac := f.byName["%a"], f.byName["%%frac"]
	test.RequireFalse(t, a.fraction)
	test.RequireTrue(t, frac.fraction)
	var bases []int64
	for _, r := range a.rules {
		bases = append(bases, r.base)
	}
	test.RequireDeepEqual(t, []int64{0, 1, 10, 20, 21, 60, 3600}, bases)
	test.RequireEqual(t, "twenty", a.rules[3].text)
	test.RequireEqual(t, "twenty-", a.rules[4].text)
	test.RequireEqual(t, int64(10), a.rules[4].divisor())
	test.RequireEqual(t, int64(3600), a.rules[6].divisor())
	test.RequireTrue(t, a.rules[6].subs[1].pred == a.rules[5])

	x := a.special[specialIndex(baseImproper)]
	test.RequireEqual(t, " point ", x.text)
	test.RequireEqual(t, subIntegral, x.subs[0].kind)
	test.RequireTrue(t, x.subs[0].set == a)
	test.RequireEqual(t, subFractional, x.subs[1].kind)
	test.RequireTrue(t, x.subs[1].set == frac)
	test.RequireFalse(t, x.subs[1].byDigits)

	// Fraction rule sets don't increment default base values.
	test.RequireEqual(t, int64(10), frac.rules[0].base)
	test.RequireEqual(t, subNumerator, frac.rules[0].subs[0].kind)
	test.RequireEqual(t, " tenth$(cardinal,one{}other{s})$", frac.rules[0].text)
	test.RequireEqual(t, 6, frac.rules[0].pluralStart)
	test.RequireEqual(t,
		plural{texts: [6]string{"s", "", "s", "s", "s", "s"}},
		*frac.rules[0].plural)
}

// TestParseErr ensures that [parseFormatter] fails on rules that ICU rejects
// or package spellout can't format.
func TestParseErr(t *testing.T) {
	f := func(t *testing.T, desc, expect string) {
		t.Helper()
		_, err := parseFormatter(desc)
		test.RequireErrContains(t, err, expect)
	}
	f(t, "", "no rule sets")
	f(t, "0: x;", `unsupported: rule set without a name: "0: x;"`)
	f(t, "%a: 0: x; %%lenient-parse: &a<b;", "unsupported: lenient-parse")
	f(t, "%a: 0: x; %a: 0: y;", "rule set %a twice")
	f(t, "%a:", "rule set %a without rules")
	f(t, "%%a: 0: x;", "no public rule set")
	f(t, "%a: -x: minus >>;", "rule set %a: no rules")
	f(t, "%a: 10: x; 5: y;", "rules out of order, base 5 < 11")
	f(t, "%a: 1/0: x;", "radix 0")
	f(t, "%a: 1x0: x;", `character 'x' in descriptor`)
	f(t, "%a: 1>: x;", "character in descriptor")
	f(t, "%a: y.y: x;", `unsupported: descriptor "y.y"`)
	f(t, "%a: -x: <<; 0: x;", "<< in a negative rule")
	f(t, "%a: 0: =%b=;", "no rule set %b")
	f(t, "%a: 0: >>>;", ">>> without a preceding rule")
	f(t, "%a: 0: =#,##0.#0=;", `unsupported: pattern "#,##0.#0"`)
	f(t, "%a: 0: =#.#=;", "without integer digits")
	f(t, "%a: 0: x$(cardinal,one{a})$;", "unsupported: plural")
	f(t, "%a: 0: x$(selectordinal,other{a})$;",
		`unsupported: plural type "selectordinal"`)
	f(t, "%a: 0: $(cardinal,other{a})$$(cardinal,other{b})$;", "two plural patterns")
	f(t, "%a: 0: $(cardinal,other{=#,##0=})$;", "substitution in a plural pattern")
	f(t, "%a: 0: x|y[z];", "unsupported: | outside brackets")
	f(t, "%a: x.x: <<.>#,##0>; 0: x;", "fractions without a rule set")
	f(t, "%a: x,x: << >>; x,x: << >>; 0: x;", "unsupported: fraction rules x,x")
	f(t, "%a: x.x: << >%%f>; 0: x; %%f: 10: >>;", ">> in a fraction rule set")
}

// TestParsePattern ensures that [parsePattern] reads digits, groups
// and the decimal point.
func TestParsePattern(t *testing.T) {
	f := func(t *testing.T, s string, expect pattern) {
		t.Helper()
		p, err := parsePattern(s)
		test.RequireNoErr(t, err, "%q", s)
		test.RequireEqual(t, expect, p, "%q", s)
	}
	f(t, "#,##0", pattern{minInt: 1, primary: 3, secondary: 3})
	f(t, "#,##,##0", pattern{minInt: 1, primary: 3, secondary: 2})
	f(t, "0", pattern{minInt: 1})
	f(t, "00", pattern{minInt: 2})
	f(t, "#,##0.", pattern{minInt: 1, primary: 3, secondary: 3, point: true})
	f(t, "0.0#", pattern{minInt: 1, minFrac: 1, maxFrac: 2})
	f(t, "#,##0.###", pattern{minInt: 1, maxFrac: 3, primary: 3, secondary: 3})

	for _, s := range [...]string{
		"", "#", "#.0", "0#", "#,##0,", "#,,##0", "#,##0%", "0E0", "0.#0", "'0'",
	} {
		_, err := parsePattern(s)
		test.RequireErrContains(t, err, "unsupported: pattern", "%q", s)
	}
}

// TestParsePlural ensures that [parsePlural] fills missing categories with other.
func TestParsePlural(t *testing.T) {
	p, err := parsePlural("ordinal,one{st}two{nd}few{rd}other{th}")
	test.RequireNoErr(t, err)
	test.RequireEqual(t,
		plural{ordinal: true, texts: [6]string{"th", "st", "nd", "rd", "th", "th"}},
		*p)
	p, err = parsePlural("cardinal,zero{z}many{m}other{}")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, plural{texts: [6]string{"z", "", "", "", "m", ""}}, *p)

	for _, s := range [...]string{
		"spellout,other{a}",
		"cardinal,",
		"cardinal,one{a}",
		"cardinal,other{a",
		"cardinal,other{a}x",
		"cardinal,other{a}other{b}",
		"cardinal,other{a}lots{b}",
		"cardinal,other{#}",
		"cardinal,other{'a'}",
		"cardinal,other{{a}}",
	} {
		_, err := parsePlural(s)
		test.RequireErrContains(t, err, "unsupported: plural", "%q", s)
	}
}

// TestExponent ensures that [expectedExponent] and [power] compute
// as ICU's longs.
func TestExponent(t *testing.T) {
	for _, c := range [...]struct {
		base, radix int64
		expect      int
	}{
		{0, 10, 0},
		{1, 10, 0},
		{9, 10, 0},
		{10, 10, 1},
		{999, 10, 2},
		{1000, 10, 3},
		{60, 60, 1},
		{3599, 60, 1},
		{3600, 60, 2},
		{1e18, 10, 18},
		{math.MaxInt64, 10, 18},
		{100, 0, 0},
	} {
		test.RequireEqual(t,
			c.expect,
			expectedExponent(c.base, c.radix),
			"%d/%d", c.base, c.radix)
	}
	test.RequireEqual(t, int64(1), power(10, 0))
	test.RequireEqual(t, int64(1e18), power(10, 18))
	// 10^19 wraps around.
	test.RequireEqual(t, int64(-8446744073709551616), power(10, 19))
}

// TestIsSpace ensures that [isSpace] matches the white space of ICU patterns.
func TestIsSpace(t *testing.T) {
	for _, r := range []rune{
		'\t', '\n', '\v', '\f', '\r', ' ',
		0x85, 0x200e, 0x200f, 0x2028, 0x2029,
	} {
		test.RequireTrue(t, isSpace(r), "%U", r)
	}
	for _, r := range []rune{'a', 0xa0, 0x202f, 0x3000, 0x200b} {
		test.RequireFalse(t, isSpace(r), "%U", r)
	}
}
