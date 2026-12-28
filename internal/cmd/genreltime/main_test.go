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

// TestGenerate ensures that reltime_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reltime_gen.go")
	test.RequireNoErr(t, generate(path, "reltime", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../reltime/reltime_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("reltime/reltime_gen.go is outdated, run go generate ./reltime")
	}
}

// TestGenerateErrData ensures that [generate] fails on a missing or malformed file.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "reltime_gen.go"), "reltime", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

	f(t, fstest.MapFS{}, "open relativetimes.json")
	f(t, fstest.MapFS{"relativetimes.json": file("{")},
		"relativetimes.json: unexpected end")
	f(t, fstest.MapFS{"relativetimes.json": file("{}")},
		"no relative times of the root locale und")
	f(t, fstest.MapFS{"relativetimes.json": file(`{"locales": {"und": {}}}`)},
		"und: year: no pattern future-other")
}

// root returns the relative times of a root locale, with only the patterns
// of other in each field.
func root() ModelLocale {
	l := ModelLocale{}
	for _, u := range units {
		for _, w := range widths {
			l[u+w] = map[string]*string{
				"future-other": new("+{0}"), "past-other": new("-{0}"),
			}
		}
	}
	return l
}

// TestBuild ensures that [build] inherits relative times by truncation, drops
// the keys that are null, the phrases of seconds other than 0 and the keys
// that ICU ignores, shares texts and sets, and adds likely regions.
func TestBuild(t *testing.T) {
	tables, err := build(map[string]ModelLocale{
		"und": root(),
		"de": {"day": {
			"-1": new("gestern"), "future-one": new("in {0} Tag"), "3": new("x"),
		}},
		"de-CH": {},
		"en":    {"second": {"0": new("now"), "1": new("in a second")}},
		"en-GB": {"second": {"0": nil}},
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t,
		[]string{"", "+{0}", "-{0}", "gestern", "in {0} Tag", "now"},
		tables.texts)
	test.RequireDeepEqual(t, [][len(keys)]int{
		{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 2},
		{0, 3, 0, 0, 0, 0, 4, 0, 0, 0, 1, 0, 0, 0, 0, 0, 2},
		{0, 0, 5, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 2},
	}, tables.sets)
	test.RequireDeepEqual(t,
		[][len(units)][len(widths)]int{{}, {4: {1, 0, 0}}, {7: {2, 0, 0}}},
		tables.locales)
	test.RequireDeepEqual(t, map[string]int{
		"und": 0, "de": 1, "de-CH": 1, "en": 2, "en-GB": 0,
		// The likely regions.
		"de-DE": 1, "en-US": 2,
	}, tables.ids)
}

// TestBuildErr ensures that [build] fails on locales that package reltime
// can't use.
func TestBuildErr(t *testing.T) {
	f := func(t *testing.T, own map[string]ModelLocale, expect string) {
		t.Helper()
		_, err := build(own)
		test.RequireErrContains(t, err, expect)
	}
	text := func(key, s string) map[string]ModelLocale {
		return map[string]ModelLocale{
			"und": root(), "en": {"day-short": {key: new(s)}},
		}
	}

	f(t, map[string]ModelLocale{"en": root()}, "no relative times of the root locale und")
	f(t, map[string]ModelLocale{"und": root(), "en": {"days": {}}},
		"en: unknown field days")
	f(t, map[string]ModelLocale{"und": root(), "en": {"day-wide": {}}},
		"en: unknown field day-wide")
	f(t, text("future", "in {0} days"), "en: day-short: unknown key future")
	f(t, map[string]ModelLocale{"und": root(), "en": {"day": {"past-other": nil}}},
		"en: day: no pattern past-other")
	f(t, text("future-one", "in '{0}' day"),
		`en: day-short: future-one: pattern "in '{0}' day" has quotes or other arguments`)
	f(t, text("past-other", "{0} {1} ago"), `pattern "{0} {1} ago" has quotes`)
	f(t, text("past-other", "{0} {0} ago"), `pattern "{0} {0} ago" has quotes`)
	f(t, text("-1", strings.Repeat("a", 256)), "en: day-short: -1: text \"aaa")
	f(t, text("-1", strings.Repeat("a", 256)), "is too long")
	// A language subtag has at least 2 letters.
	f(t, map[string]ModelLocale{"und": root(), "e": {}}, `"e"`)
	// iw parses as he.
	f(t, map[string]ModelLocale{"und": root(), "he": {}, "iw": {}},
		`locales "he" and "iw" have the same tag`)
}

// TestCheck ensures that [check] allows quotes and braces in phrases.
func TestCheck(t *testing.T) {
	test.RequireNoErr(t, check("l'altro ieri", false))
	test.RequireNoErr(t, check("{0}", true))
	test.RequireNoErr(t, check("خلال يوم واحد", true))
	test.RequireErrContains(t, check("l'{0}", true), "has quotes")
}

// TestWrite ensures that [write] lays out the texts, sets and locales.
func TestWrite(t *testing.T) {
	tables, err := build(map[string]ModelLocale{
		"und": root(),
		"en":  {"day": {"-1": new("yesterday")}},
	})
	test.RequireNoErr(t, err)
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "reltime", "49", tables))
	out := b.String()
	for _, s := range [...]string{
		"// CLDR Version: 49\n",
		"package reltime\n",
		"import \"github.com/romshark/cldr/internal/phash\"\n",
		"const textData = \"\" +\n\"+{0}-{0}yesterday\"\n",
		// The empty text, then +{0} at 0, -{0} at 4 and yesterday at 8.
		"var texts = [...]uint32{\n0x00000000,0x00000004,0x00000404,0x00000809,\n}\n",
		"var sets = [...][17]uint16{\n" +
			"{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 2},\n" +
			"{0, 3, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 2},\n" +
			"}\n",
		"var locales = [...][8][3]uint16{\n" +
			"{{0, 0, 0},{0, 0, 0},{0, 0, 0},{0, 0, 0}," +
			"{0, 0, 0},{0, 0, 0},{0, 0, 0},{0, 0, 0},},\n" +
			"{{0, 0, 0},{0, 0, 0},{0, 0, 0},{0, 0, 0}," +
			"{1, 0, 0},{0, 0, 0},{0, 0, 0},{0, 0, 0},},\n" +
			"}\n",
		"var localeIDs = phash.Table{",
		"var localesByID = [...]uint16{\n",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}

// TestTruncate ensures that [truncate] returns the nearest locale by truncation.
func TestTruncate(t *testing.T) {
	own := map[string]ModelLocale{"und": {}, "sr": {}, "sr-Latn": {}}
	test.RequireEqual(t, "sr-Latn", truncate("sr-Latn-BA", own))
	test.RequireEqual(t, "sr", truncate("sr-Cyrl-BA", own))
	test.RequireEqual(t, "und", truncate("de-CH", own))
	test.RequireEqual(t, "und", truncate("de", own))
}
