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

// TestGenerate ensures that ordinal_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ordinal_gen.go")
	test.RequireNoErr(t, generate(path, "ordinal", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../ordinal/ordinal_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("ordinal/ordinal_gen.go is outdated, run go generate ./ordinal")
	}
}

// TestGenerateErrData ensures that [generate] fails on a missing or malformed file.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "ordinal_gen.go"), "ordinal", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

	f(t, fstest.MapFS{}, "open rules.json")
	f(t, fstest.MapFS{"rules.json": file("{")}, "rules.json: unexpected end")
	f(t, fstest.MapFS{"rules.json": file("{}")}, "no rules of the root locale und")
	f(t, fstest.MapFS{"rules.json": file(`{"locales": {
		"und": "%digits-ordinal: 0: =#,##0=.;",
		"en": "%digits-ordinal: 0: =#,##0.0=;"
	}}`)}, `en: rule "0: =#,##0.0=" of %digits-ordinal: unsupported`)
}

// TestWrite ensures that [write] lays out rules, plurals, rule sets and locales.
func TestWrite(t *testing.T) {
	tables, err := build(map[string]string{
		"und": "%digits-ordinal: -x: \u2212>>; 0: =#,##0=.;",
		"en": "%digits-ordinal: -x: \u2212>>; " +
			"0: =#,##0=$(ordinal,one{st}two{nd}few{rd}other{th})$;",
		"ja": "%digits-ordinal: 0: 第=#,##0=;",
		"ms": "%digits-ordinal: -x: \u2212ke->#,##0>; " +
			"0: ke-=#,##0=; 1: No. 1; 2: ke-=#,##0=;",
	})
	test.RequireNoErr(t, err)
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "ordinal", "49", tables))
	out := b.String()
	for _, s := range [...]string{
		"// CLDR Version: 49\n",
		"package ordinal\n",
		"import \"github.com/romshark/cldr/internal/phash\"\n",
		"var rules = [...]rule{\n" +
			"{prefix: \"\u2212\", sub: subSelf, },\n" +
			"{suffix: \".\", sub: subGroups3, },\n" +
			"{prefix: \"\u2212\", sub: subSelf, },\n" +
			"{sub: subGroups3, plural: 1, },\n" +
			"{prefix: \"第\", sub: subGroups3, },\n" +
			"{prefix: \"\u2212ke-\", sub: subGroups3, },\n" +
			"{prefix: \"ke-\", sub: subGroups3, },\n" +
			"{prefix: \"No. 1\", base: 1, },\n" +
			"{prefix: \"ke-\", base: 2, sub: subGroups3, },\n" +
			"}\n",
		"var plurals = [...][6]string{\n" +
			"{\"\", \"\", \"\", \"\", \"\", \"\", },\n" +
			"{\"th\", \"st\", \"nd\", \"rd\", \"th\", \"th\", },\n" +
			"}\n",
		"var ruleSets = [...]ruleSet{\n" +
			"{first: 0, n: 2, negative: true},\n" +
			"{first: 2, n: 2, negative: true},\n" +
			"{first: 4, n: 1, negative: false},\n" +
			"{first: 5, n: 4, negative: true},\n" +
			"}\n",
		"var setNames = [...]setName{\n" +
			"{\"%digits-ordinal\", 0},\n{\"%digits-ordinal\", 1},\n" +
			"{\"%digits-ordinal\", 2},\n{\"%digits-ordinal\", 3},\n}\n",
		"var locales = [...]localeData{\n" +
			"{first: 0, n: 1}, // und\n{first: 1, n: 1}, // en\n" +
			"{first: 2, n: 1}, // ja\n{first: 3, n: 1}, // ms\n}\n",
		"var localesByID = [...]uint16{\n",
		"1, // en-US\n",
		"2, // ja-JP\n",
		"3, // ms-MY\n",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}

// TestBuild ensures that [build] puts und and default rule sets first and shares sets.
func TestBuild(t *testing.T) {
	und := "%digits-ordinal: -x: \u2212>>; 0: =#,##0=.;"
	tables, err := build(map[string]string{
		"und":   und,
		"de-CH": und,
		"fr": "%digits-ordinal-masculine: 0: =#,##0=$(ordinal,one{er}other{e})$;" +
			"%digits-ordinal-feminine: 0: =#,##0=$(ordinal,one{re}other{e})$;" +
			"%digits-ordinal: 0: =%digits-ordinal-masculine=;",
	})
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 3, len(tables.sets))
	test.RequireEqual(t, 3, len(tables.locales))
	und0, de, fr := tables.locales[0], tables.locales[1], tables.locales[2]
	test.RequireEqual(t, "und", und0.tag)
	test.RequireEqual(t, "de-CH", de.tag)
	test.RequireDeepEqual(t, []int{0}, und0.sets)
	test.RequireDeepEqual(t, []int{0}, de.sets)
	test.RequireDeepEqual(t, []string{
		"%digits-ordinal", "%digits-ordinal-feminine", "%digits-ordinal-masculine",
	}, fr.names)
	test.RequireDeepEqual(t, []int{1, 2, 1}, fr.sets)
}

// TestBuildErr ensures that [build] fails on locales that package ordinal can't use.
func TestBuildErr(t *testing.T) {
	f := func(t *testing.T, rules map[string]string, expect string) {
		t.Helper()
		_, err := build(rules)
		test.RequireErrContains(t, err, expect)
	}
	und := "%digits-ordinal: 0: =#,##0=.;"

	f(t, map[string]string{"en": und}, "no rules of the root locale und")
	// A language subtag has at least 2 letters.
	f(t, map[string]string{"und": und, "e": und}, `"e"`)
	// iw parses as he.
	f(t, map[string]string{"und": und, "he": und, "iw": und},
		`locales "he" and "iw" have the same tag`)
	f(t, map[string]string{"und": "%digits-ordinal-masculine: 0: =#,##0=.;"},
		"und: no rule set %digits-ordinal")
	f(t, map[string]string{"und": und, "en": "%digits-ordinal: 1: x;"},
		"en: rule set %digits-ordinal without a rule for 0")
}

// TestParse ensures that [parse] reads rules, skips fractions and resolves aliases.
func TestParse(t *testing.T) {
	sets, err := parse(`
		%digits-ordinal-masculine:
			-x: ` + "\u2212" + `>>;
			0: =#,##0=$(ordinal,one{st}other{th})$;
			x.x: =#,##0.#=;
		%digits-ordinal-feminine:
			0: =%digits-ordinal-masculine=;
		%digits-ordinal:
			0: =%digits-ordinal-feminine=;
		%digits-ordinal-short:
			0: =#,##,##0=;
			1: No. 1;
			2: =#,##0= x$y;
	`)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 4, len(sets))
	m := sets["%digits-ordinal-masculine"]
	test.RequireTrue(t, sets["%digits-ordinal-feminine"] == m)
	test.RequireTrue(t, sets["%digits-ordinal"] == m)
	test.RequireEqual(t, rule{prefix: "\u2212", sub: subSelf}, *m.negative)
	test.RequireDeepEqual(t, []rule{{
		sub:    subGroups3,
		plural: [6]string{"th", "st", "th", "th", "th", "th"},
	}}, m.rules)
	s := sets["%digits-ordinal-short"]
	test.RequireTrue(t, s.negative == nil)
	test.RequireDeepEqual(t, []rule{
		{sub: subGroups32},
		{base: 1, prefix: "No. 1"},
		{base: 2, sub: subGroups3, suffix: " x$y"},
	}, s.rules)
}

// TestParseErr ensures that [parse] fails on rules that package ordinal can't format.
func TestParseErr(t *testing.T) {
	f := func(t *testing.T, text, expect string) {
		t.Helper()
		_, err := parse(text)
		test.RequireErrContains(t, err, expect)
	}
	f(t, "%a: 0: x; y", `text after the last rule: " y"`)
	f(t, "%%a: 0: x;", `unsupported: rule set "%%a: 0: x"`)
	f(t, "%a 0: x;", `unsupported: rule set "%a 0: x"`)
	f(t, "%a: 0: x; %a: 0: y;", "rule set %a twice")
	f(t, "0: x;", `rule "0: x" before a rule set`)
	f(t, "%a: 0 x;", `unsupported: rule "0 x" of %a`)
	// ICU drops an apostrophe at the start of a rule.
	f(t, "%a: 0: 'x;", `unsupported: rule "0: 'x" of %a`)
	f(t, "%a: -x: \u2212>>; -x: \u2212>>; 0: x;", "negative rule of %a twice")
	f(t, "%a: -x: =#,##0=; 0: x;", `rule "-x: =#,##0=" of %a: unsupported: substitution`)
	f(t, "%a: 0: x; 0: y;", `rule "0: y" of %a: base value 0 after 0`)
	f(t, "%a: 0: =#,##0.0=;", `rule "0: =#,##0.0=" of %a: unsupported: substitution`)
	f(t, "%a: 0: =%b=;", "rule set %a formats with %b, which is missing")
	f(t, "%a: 0: =%b=; %b: 0: =%a=;", "which is missing")
	f(t, "%a: x.x: =#,##0.#=;", "rule set %a without rules")
	f(t, "%a: 1: x;", "rule set %a without a rule for 0")
	f(t, "%a: 0: =%b=; 1: x; %b: 0: y;", "unsupported: rule set %a formats with %b")
}

// TestParseRule ensures that [parseRule] splits rules at the substitution and plural.
func TestParseRule(t *testing.T) {
	f := func(t *testing.T, text string, negative bool, expect rule) {
		t.Helper()
		r, err := parseRule(text, negative)
		test.RequireNoErr(t, err, "%q", text)
		test.RequireEqual(t, expect, r, "%q", text)
	}
	th := [6]string{"th", "st", "th", "th", "th", "th"}
	f(t, "=#,##0=$(ordinal,one{st}other{th})$", false, rule{sub: subGroups3, plural: th})
	f(t, "a=#,##0=b$(ordinal,one{st}other{th})$c", false,
		rule{prefix: "a", sub: subGroups3, infix: "b", plural: th, suffix: "c"})
	f(t, "第=#,##0=", false, rule{prefix: "第", sub: subGroups3})
	f(t, "=#,##,##0=-ਵਾਂ", false, rule{sub: subGroups32, suffix: "-ਵਾਂ"})
	f(t, "No. 1", false, rule{prefix: "No. 1"})
	f(t, "US$ =#,##0=$", false, rule{prefix: "US$ ", sub: subGroups3, suffix: "$"})
	f(t, "=%digits-ordinal=", false, rule{alias: "%digits-ordinal"})
	f(t, "\u2212>>", true, rule{prefix: "\u2212", sub: subSelf})
	f(t, "\u2212ke->#,##0>", true, rule{prefix: "\u2212ke-", sub: subGroups3})
	f(t, "\u2212>#,##,##0>", true, rule{prefix: "\u2212", sub: subGroups32})

	e := func(t *testing.T, text string, negative bool, expect string) {
		t.Helper()
		_, err := parseRule(text, negative)
		test.RequireErrContains(t, err, expect)
	}
	e(t, "=#,##0", false, `unsupported: substitution in "=#,##0"`)
	e(t, "=#,##0= =#,##0=", false, "unsupported: substitution in")
	e(t, "=%a= =#,##0=", false, "unsupported: substitution =%a=")
	e(t, "<<", false, "unsupported: substitution in")
	e(t, ">>", false, "unsupported: substitution >>")
	e(t, "=#,##0=", true, "unsupported: substitution =#,##0=")
	e(t, "=%%a=", false, "unsupported: substitution =%%a=")
	e(t, "$(ordinal,other{th})$=#,##0=", false, "unsupported: plural in")
	e(t, "=#,##0=$(ordinal,other{th})", false, "unsupported: plural in")
	e(t, "\u2212>>$(ordinal,other{th})$", true, "unsupported: plural in")
	e(t, "=#,##0=$(ordinal,other{a})$$(ordinal,other{b})$", false,
		"unsupported: plural in")
	e(t, "=#,##0=$(cardinal,other{th})$", false,
		`unsupported: plural "cardinal,other{th}"`)
}

// TestParsePlural ensures that [parsePlural] fills missing categories with other.
func TestParsePlural(t *testing.T) {
	texts, err := parsePlural("ordinal,one{st}two{nd}few{rd}other{th}")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, [6]string{"th", "st", "nd", "rd", "th", "th"}, texts)
	texts, err = parsePlural("ordinal,zero{z}many{m}other{}")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, [6]string{"z", "", "", "", "m", ""}, texts)

	for _, s := range [...]string{
		"cardinal,other{a}",
		"ordinal,",
		"ordinal,one{st}",
		"ordinal,other{a",
		"ordinal,other{a}x",
		"ordinal,other{a}other{b}",
		"ordinal,other{a}lots{b}",
		"ordinal,other{#}",
		"ordinal,other{'a'}",
		"ordinal,other{{a}}",
	} {
		_, err := parsePlural(s)
		test.RequireErrContains(t, err, "unsupported: plural", "%q", s)
	}
}

// TestParseBase ensures that [parseBase] takes ascending base values up to 255.
func TestParseBase(t *testing.T) {
	base, err := parseBase("0", nil)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 0, base)
	base, err = parseBase("255", []rule{{base: 3}})
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 255, base)

	for _, s := range [...]string{"256", "-1", "01", "+1", "1e2", "10/100", "x", ""} {
		_, err := parseBase(s, nil)
		test.RequireErrContains(t, err, "unsupported: base value", "%q", s)
	}
	_, err = parseBase("3", []rule{{base: 3}})
	test.RequireErrContains(t, err, "base value 3 after 3")
}

// TestIsName ensures that [isName] accepts the names of public rule sets.
func TestIsName(t *testing.T) {
	for _, s := range [...]string{"%digits-ordinal", "%digits-ordinal-feminine", "%a"} {
		test.RequireTrue(t, isName(s), "%q", s)
	}
	for _, s := range [...]string{"", "%", "%%a", "a", "%Digits", "%a_b", "%a:", "%a1"} {
		test.RequireFalse(t, isName(s), "%q", s)
	}
}

// TestIsSpace ensures that [isSpace] matches the white space of ICU patterns.
func TestIsSpace(t *testing.T) {
	for _, r := range "\t\n\v\f\r \u0085\u200e\u200f\u2028\u2029" {
		test.RequireTrue(t, isSpace(r), "%U", r)
	}
	for _, r := range "a\u00a0\u202f\u3000\u200b" {
		test.RequireFalse(t, isSpace(r), "%U", r)
	}
}
