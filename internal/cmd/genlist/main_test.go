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

// TestGenerate ensures that list_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "list_gen.go")
	test.RequireNoErr(t, generate(path, "list", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../list/list_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("list/list_gen.go is outdated, run go generate ./list")
	}
}

// TestGenerateErrData ensures that [generate] fails on a missing or malformed file.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "list_gen.go"), "list", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

	f(t, fstest.MapFS{}, "open listpatterns.json")
	f(t, fstest.MapFS{"listpatterns.json": file("{")},
		"listpatterns.json: unexpected end")
	f(t, fstest.MapFS{"listpatterns.json": file("{}")},
		"no list patterns of the root locale und")
	f(t, fstest.MapFS{"listpatterns.json": file(`{"locales": {"und": {}}}`)},
		`und: standard: 2: pattern "" isn't {0}…{1}…`)
}

// root returns the patterns of a root locale, with each style as 2, start,
// middle and end.
func root() ModelLocale {
	l := ModelLocale{}
	for _, s := range styles {
		for _, name := range s {
			l[name] = map[string]string{
				"2": "{0}+{1}", "start": "{0}, {1}",
				"middle": "{0}, {1}", "end": "{0}+{1}",
			}
		}
	}
	return l
}

// TestBuild ensures that [build] inherits patterns by truncation, shares them,
// and adds likely regions.
func TestBuild(t *testing.T) {
	tables, err := build(map[string]ModelLocale{
		"und":   root(),
		"de":    {"standard": {"2": "{0} und {1}", "end": "{0} und {1}"}},
		"de-CH": {},
		"en":    {"or": {"end": "{0}, or {1}"}},
		"ja":    {"unit-narrow": {"2": "{0}{1}", "start": "{0}{1}"}},
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []string{
		"{0}+{1}", "{0}, {1}", "{0} und {1}", "{0}, or {1}", "{0}{1}",
	}, tables.patterns)
	test.RequireDeepEqual(t,
		[][4]int{{0, 1, 1, 0}, {2, 1, 1, 2}, {0, 1, 1, 3}, {4, 4, 1, 0}},
		tables.sets)
	test.RequireDeepEqual(t, [][3][3]int{
		{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}},
		{{1, 0, 0}, {0, 0, 0}, {0, 0, 0}},
		{{0, 0, 0}, {2, 0, 0}, {0, 0, 0}},
		{{0, 0, 0}, {0, 0, 0}, {0, 0, 3}},
	}, tables.locales)
	test.RequireDeepEqual(t, map[string]int{
		"und": 0, "de": 1, "de-CH": 1, "en": 2, "ja": 3,
		// The likely regions.
		"de-DE": 1, "en-US": 2, "ja-JP": 3,
	}, tables.ids)
}

// TestBuildErr ensures that [build] fails on locales that package list can't use.
func TestBuildErr(t *testing.T) {
	f := func(t *testing.T, own map[string]ModelLocale, expect string) {
		t.Helper()
		_, err := build(own)
		test.RequireErrContains(t, err, expect)
	}
	pattern := func(s string) map[string]ModelLocale {
		return map[string]ModelLocale{"und": root(), "en": {"or": {"end": s}}}
	}

	f(t, map[string]ModelLocale{"en": root()}, "no list patterns of the root locale und")
	f(t, map[string]ModelLocale{"und": root(), "en": {"and": {}}},
		"en: unknown style and")
	f(t, map[string]ModelLocale{"und": root(), "en": {"or": {"3": "{0}{1}"}}},
		"en: or: unknown part 3")
	f(t, pattern("{1}, {0}"), `en: or: end: pattern "{1}, {0}" isn't {0}…{1}…`)
	f(t, pattern("{0}, or"), `pattern "{0}, or" isn't {0}…{1}…`)
	f(t, pattern("{0} '{1}'"), `pattern "{0} '{1}'" isn't {0}…{1}…`)
	f(t, pattern("{0} {2} {1}"), `pattern "{0} {2} {1}" isn't {0}…{1}…`)
	f(t, pattern("{0}{1}{1}"), `pattern "{0}{1}{1}" isn't {0}…{1}…`)
	f(t, pattern("{0}"+strings.Repeat(" ", 256)+"{1}"), "is too long")
	// A language subtag has at least 2 letters.
	f(t, map[string]ModelLocale{"und": root(), "e": {}}, `"e"`)
	// iw parses as he.
	f(t, map[string]ModelLocale{"und": root(), "he": {}, "iw": {}},
		`locales "he" and "iw" have the same tag`)
}

// TestWrite ensures that [write] lays out the patterns, sets and locales.
func TestWrite(t *testing.T) {
	tables, err := build(map[string]ModelLocale{
		"und": root(),
		"en":  {"standard": {"end": "{0}, and {1}"}},
	})
	test.RequireNoErr(t, err)
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "list", "49", tables))
	out := b.String()
	for _, s := range [...]string{
		"// CLDR Version: 49\n",
		"package list\n",
		"import \"github.com/romshark/cldr/internal/phash\"\n",
		"const patternText = \"\" +\n\"+, and \"\n",
		// + at 0 in patternText, and ", " and ", and " at 1, without suffixes.
		"var patterns = [...]uint32{\n0x00000100,0x00010200,0x00010600,\n}\n",
		"var sets = [...][4]uint16{\n{0, 1, 1, 0},{0, 1, 1, 2},\n}\n",
		"var locales = [...][3][3]uint16{\n" +
			"{{0, 0, 0},{0, 0, 0},{0, 0, 0},},\n" +
			"{{1, 0, 0},{0, 0, 0},{0, 0, 0},},\n" +
			"}\n",
		"var localeIDs = phash.Table{",
		"var localesByID = [...]uint8{\n",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}

// TestSplit ensures that [split] returns the separator and the suffix of a pattern.
func TestSplit(t *testing.T) {
	f := func(t *testing.T, pattern, sep, suffix string) {
		t.Helper()
		s, x, err := split(pattern)
		test.RequireNoErr(t, err)
		test.RequireEqual(t, sep, s, "%q", pattern)
		test.RequireEqual(t, suffix, x, "%q", pattern)
	}
	f(t, "{0}, {1}", ", ", "")
	f(t, "{0}{1}", "", "")
	f(t, "{0}, {1} rānei", ", ", " rānei")
	f(t, "{0}ን {1}ን", "ን ", "ን")
}

// TestTruncate ensures that [truncate] returns the nearest locale by truncation.
func TestTruncate(t *testing.T) {
	own := map[string]ModelLocale{"und": {}, "sr": {}, "sr-Latn": {}}
	test.RequireEqual(t, "sr-Latn", truncate("sr-Latn-BA", own))
	test.RequireEqual(t, "sr", truncate("sr-Cyrl-BA", own))
	test.RequireEqual(t, "und", truncate("de-CH", own))
	test.RequireEqual(t, "und", truncate("de", own))
}
