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
	"github.com/romshark/cldr/internal/title"
)

// TestGenerate ensures that display_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "display_gen.go")
	test.RequireNoErr(t, generate(path, "display", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../display/display_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("display/display_gen.go is outdated, run go generate ./display")
	}
}

// root returns data for the root locale und.
func root() ModelLocale {
	return ModelLocale{Pattern: ModelPattern{Locale: "{0} ({1})", Separator: "{0}, {1}"}}
}

// TestWrite ensures that [write] lists the names of each locale by code,
// in bitmaps for dense locales, registers each locale and its likely region,
// writes each name and pattern once, and the context transforms and title
// rules of locales that have them.
func TestWrite(t *testing.T) {
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "display", &ModelNames{
		Version: ModelVersion{CLDRVersion: "49"},
		Locales: map[string]ModelLocale{
			"und": root(),
			"en": {
				Languages: map[string]string{
					"de":    "German",
					"de-CH": "Swiss High German",
				},
				Territories: map[string]string{"CH": "Switzerland"},
			},
			"en-AU": {Territories: map[string]string{"CH": "Swiss"}},
			"en-NZ": {Territories: map[string]string{"CH": "Swiss"}},
			// Dense, with more names than a bitmap of the codes takes.
			"fr": {
				Languages: map[string]string{
					"de":    "allemand",
					"de-CH": "haut allemand suisse",
					"fr":    "français",
					"zh":    "chinois",
				},
				Territories: map[string]string{"CH": "Suisse", "FR": "France"},
				ContextTransforms: gen.ModelTransforms{
					"languages": {"uiListOrMenu": "titlecase-firstword"},
				},
			},
			"zh": {
				Pattern:   ModelPattern{Locale: "{0}（{1}）", Separator: "{0}，{1}"},
				Languages: map[string]string{"zh": "中文"},
			},
		},
	}))
	out := b.String()
	for _, s := range [...]string{
		"// CLDR Version: 49\n",
		"package display\n",
		"import (\n\"github.com/romshark/cldr/internal/phash\"\n)\n",
		// The keys of the codes, their indexes in codes, are 0 for fr, then de,
		// de-CH, zh, FR and CH, and the names of each locale follow them.
		"var codes = phash.Table{\nKeys: \"\" +\n\"frdede-CHzhFRCH\",\n",
		// German and Swiss, which en-NZ shares with en-AU, are inside
		// Swiss High German, and allemand inside haut allemand suisse.
		"const names = \"\" +\n" +
			"\"Swiss High GermanSwitzerland" +
			"françaishaut allemand suissechinoisFranceSuisse中文\"\n",
		// Offsets in names shifted by 10 bits, plus lengths.
		"var entries = [...]uint32{\n" +
			"11270,17,17419,\n" +
			"5,\n" +
			"5,\n" +
			"28681,43016,37908,58375,65542,71686,\n" +
			"77830,\n}",
		"var keys = [...]uint16{\n1,2,5,\n5,\n5,\n3,\n}",
		"var bitmaps = [...]uint64{\n0x3f,\n}",
		"var ranks = [...]uint16{\n0,\n}",
		"{open: \" (\", close: \")\", separator: \", \"},\n",
		"{open: \"（\", close: \"）\", separator: \"，\", fullwidth: true},\n",
		"{first: 0, keys: 0, n: 0, parent: 0, pattern: 0}, // und\n",
		"{first: 0, keys: 0, n: 3, parent: 0, pattern: 0}, // en\n",
		"{first: 3, keys: 3, n: 1, parent: 1, pattern: 0}, // en-AU\n",
		"{first: 4, keys: 4, n: 1, parent: 1, pattern: 0}, // en-NZ\n",
		"{first: 5, keys: 0, dense: true, parent: 0, pattern: 0, casing: 0x1}, // fr\n",
		"{first: 11, keys: 5, n: 1, parent: 0, pattern: 1}, // zh\n",
		// The locales by tag, in the order of localeIDs, with their likely regions.
		"var localesByID = [...]uint16{\n",
		"1, // en\n",
		"1, // en-US\n",
		"4, // fr-FR\n",
		"5, // zh-CN\n",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
	test.RequireFalse(t, strings.Contains(out, "// und-US\n"))
	test.RequireFalse(t, strings.Contains(out, "// en-AU-"))

	b.Reset()
	test.RequireNoErr(t, write(&b, "display", &ModelNames{
		Locales: map[string]ModelLocale{"und": root(), "nl": {}},
	}))
	out = b.String()
	for _, s := range [...]string{
		"import (\n\"github.com/romshark/cldr/internal/phash\"\n" +
			"\"github.com/romshark/cldr/internal/title\"\n)\n",
		"{first: 0, keys: 0, n: 0, parent: 0, pattern: 0, rules: title.Dutch}, // nl\n",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}

// TestWriteErr ensures that [write] fails on invalid data and on data
// that package display doesn't support.
func TestWriteErr(t *testing.T) {
	f := func(t *testing.T, locales map[string]ModelLocale, expect string) {
		t.Helper()
		err := write(new(bytes.Buffer), "display", &ModelNames{Locales: locales})
		test.RequireErrContains(t, err, expect)
	}

	f(t, map[string]ModelLocale{"en": {}}, "no names of the root locale und")
	// A language subtag has at least 2 letters.
	f(t, map[string]ModelLocale{"und": root(), "e": {}}, `"e"`)
	// iw parses as he.
	f(t, map[string]ModelLocale{"und": root(), "he": {}, "iw": {}},
		`locales "he" and "iw" have the same tag`)
	f(t, map[string]ModelLocale{
		"und": {Pattern: root().Pattern, Languages: map[string]string{"en": "English"}},
	}, "unsupported: names in the root locale und")
	f(t, map[string]ModelLocale{
		"und": root(),
		"en":  {Pattern: ModelPattern{Locale: "{0}", Separator: "{0}, {1}"}},
	}, `en: invalid patterns "{0}" and "{0}, {1}"`)
	f(t, map[string]ModelLocale{
		"und": root(),
		"en":  {Pattern: ModelPattern{Locale: "({1}) {0}", Separator: "{0}, {1}"}},
	}, `en: invalid patterns "({1}) {0}" and "{0}, {1}"`)
	f(t, map[string]ModelLocale{
		"und": root(),
		"en":  {Pattern: ModelPattern{Locale: "{0} ({1})", Separator: "[{0}, {1}]"}},
	}, `en: unsupported: patterns "{0} ({1})" and "[{0}, {1}]"`)
	f(t, map[string]ModelLocale{
		"und": root(),
		"ca":  {Languages: map[string]string{"ca-valencia": "Valencian"}},
	}, `ca: unsupported: language name of "ca-valencia"`)
	f(t, map[string]ModelLocale{
		"und": root(),
		"en":  {Scripts: map[string]string{"L": "Latin"}},
	}, `en: invalid script "L"`)
	// Only scripts have names on their own.
	f(t, map[string]ModelLocale{
		"und": root(),
		"en":  {Territories: map[string]string{"CH-alt-stand-alone": "Switzerland"}},
	}, `en: invalid region "CH-alt-stand-alone"`)
	f(t, map[string]ModelLocale{
		"und": root(),
		"en": {ContextTransforms: gen.ModelTransforms{
			"relative": {"uiListOrMenu": "titlecase-firstword"},
		}},
	}, `en: unsupported: context transforms of relative`)
	f(t, map[string]ModelLocale{
		"und": root(),
		"en": {ContextTransforms: gen.ModelTransforms{
			"languages": {"uiListOrMenu": "lowercase-words"},
		}},
	}, `en: languages: unknown transform "lowercase-words"`)
}

// TestBuild ensures that [build] keeps the names that differ from those
// a locale inherits through its parent in CLDR, and hides the others,
// resolves context transforms by truncation and ORs them with those of its
// parents in CLDR, and sets the title rules of languages that have them.
func TestBuild(t *testing.T) {
	locales, patterns, err := build(map[string]ModelLocale{
		"und": root(),
		"pa": {
			Languages: map[string]string{"de": "ਜਰਮਨ", "pa": "ਪੰਜਾਬੀ"},
			Scripts:   map[string]string{"Arab": "ਅਰਬੀ"},
		},
		// The parent of pa-Arab in CLDR is und, which has no name of de.
		"pa-Arab": {
			Languages: map[string]string{"de": "", "pa": "پنجابی"},
			Scripts:   map[string]string{"Arab": "عربی"},
		},
		// pa-Guru inherits from pa.
		"pa-Guru": {},
		// en-IN inherits from en-001, and keeps what differs from it.
		"en":     {Territories: map[string]string{"US": "United States", "GB": "UK"}},
		"en-001": {Territories: map[string]string{"US": "US"}},
		"en-IN":  {Territories: map[string]string{"US": "US", "GB": "Britain"}},
		// en-CA hides the name of GB, which it lacks.
		"en-CA": {Territories: map[string]string{"GB": ""}},
		"pt": {ContextTransforms: gen.ModelTransforms{
			"languages": {
				"uiListOrMenu": "titlecase-firstword",
				"stand-alone":  "titlecase-firstword",
			},
			"script": {"stand-alone": "titlecase-firstword"},
		}},
		"pt-PT": {ContextTransforms: gen.ModelTransforms{
			"languages": {"uiListOrMenu": "no-change"},
			"territory": {"uiListOrMenu": "titlecase-firstword"},
		}},
		// pt-AO inherits from pt-PT by truncation and from pt-PT in CLDR.
		"pt-AO": {ContextTransforms: gen.ModelTransforms{
			"languages": {"uiListOrMenu": "no-change"},
			"territory": {"uiListOrMenu": "titlecase-firstword"},
		}},
		"pt-BR": {},
		"tr":    {},
	})
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 1, len(patterns))
	byTag := make(map[string]localeNames)
	for _, l := range locales {
		byTag[l.tag] = l
	}
	test.RequireEqual(t, "und", locales[0].tag)
	test.RequireDeepEqual(t, []string{"Arab", "pa"}, byTag["pa-Arab"].codes)
	test.RequireDeepEqual(t, []string{"عربی", "پنجابی"}, byTag["pa-Arab"].names)
	test.RequireEqual(t, "und", locales[byTag["pa-Arab"].parent].tag)
	test.RequireEqual(t, 0, len(byTag["pa-Guru"].codes))
	test.RequireEqual(t, "pa", locales[byTag["pa-Guru"].parent].tag)
	test.RequireDeepEqual(t, []string{"GB"}, byTag["en-IN"].codes)
	test.RequireDeepEqual(t, []string{"Britain"}, byTag["en-IN"].names)
	test.RequireEqual(t, "en-001", locales[byTag["en-IN"].parent].tag)
	test.RequireDeepEqual(t, []string{"GB"}, byTag["en-CA"].codes)
	test.RequireDeepEqual(t, []string{""}, byTag["en-CA"].names)
	test.RequireEqual(t, 0b1011, byTag["pt"].casing)
	// As in ICU, pt-PT can't turn off what pt capitalizes.
	test.RequireEqual(t, 0b011011, byTag["pt-PT"].casing)
	test.RequireEqual(t, 0b011011, byTag["pt-AO"].casing)
	test.RequireEqual(t, 0b1011, byTag["pt-BR"].casing)
	test.RequireEqual(t, 0, byTag["en"].casing)
	test.RequireEqual(t, title.Turkic, byTag["tr"].rules)
	test.RequireEqual(t, title.Default, byTag["pt"].rules)
}

// TestFlatten ensures that [flatten] keys names by the canonical codes
// of package locale, and skips empty names and replaced codes.
func TestFlatten(t *testing.T) {
	flat, err := flatten(&ModelLocale{
		Languages: map[string]string{
			"de":      "German",
			"zh-Hant": "Traditional Chinese",
			"es-419":  "Latin American Spanish",
			"sh":      "Serbo-Croatian",
			"und":     "Unknown language",
			"fr":      "",
		},
		Scripts: map[string]string{
			"Latn":                 "Latin",
			"Qaai":                 "Inherited",
			"Hans":                 "Simplified",
			"Hans-alt-stand-alone": "Simplified Han",
			"Qaai-alt-stand-alone": "Inherited",
		},
		Territories: map[string]string{"CH": "Switzerland", "419": "Latin America"},
		Variants: map[string]string{
			"1996":  "German orthography of 1996",
			"POSIX": "Computer",
		},
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, map[string]string{
		"de":      "German",
		"zh-Hant": "Traditional Chinese",
		"es-419":  "Latin American Spanish",
		"und":     "Unknown language",
		"Latn":    "Latin",
		"Hans":    "Simplified",
		"CH":      "Switzerland",
		"419":     "Latin America",
		"1996":    "German orthography of 1996",
		// Without -alt, as keys of up to 16 bytes are faster to find.
		"Hans-stand-alone": "Simplified Han",
	}, flat)
}

// TestPatternOf ensures that [patternOf] splits patterns around their placeholders,
// and detects fullwidth parentheses.
func TestPatternOf(t *testing.T) {
	f := func(t *testing.T, locale, separator string, expect pattern) {
		t.Helper()
		actual, err := patternOf(ModelPattern{Locale: locale, Separator: separator})
		test.RequireNoErr(t, err)
		test.RequireEqual(t, expect, actual)
	}

	f(t, "{0} ({1})", "{0}, {1}", pattern{" (", ")", ", ", false})
	f(t, "{0}（{1}）", "{0}，{1}", pattern{"（", "）", "，", true})
	f(t, "{0}། ({1}།)", "{0}་, {1}", pattern{"། (", "།)", "་, ", false})
	f(t, "{0} en {1}", "{0} uß {1}", pattern{" en ", "", " uß ", false})
}

// TestResolve ensures that [resolve] gives each locale the names and patterns
// that it inherits through truncation.
func TestResolve(t *testing.T) {
	resolved, err := resolve(map[string]ModelLocale{
		"und": root(),
		"en":  {Languages: map[string]string{"de": "German", "fr": "French"}},
		// en-Latn-GB inherits from en, as en-Latn isn't there.
		"en-Latn-GB": {
			Pattern:   ModelPattern{Separator: "{0}; {1}"},
			Languages: map[string]string{"fr": ""},
		},
	})
	test.RequireNoErr(t, err)
	gb := resolved["en-Latn-GB"]
	test.RequireEqual(t,
		ModelPattern{Locale: "{0} ({1})", Separator: "{0}; {1}"},
		gb.Pattern)
	test.RequireDeepEqual(t, map[string]string{"de": "German", "fr": ""}, gb.Languages)
	test.RequireEqual(t, root().Pattern, resolved["en"].Pattern)
}

// TestGenerateErrData ensures that [generate] fails on a missing or malformed file.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "display_gen.go"), "display", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

	f(t, fstest.MapFS{}, "open names.json")
	f(t, fstest.MapFS{"names.json": file("{")}, "names.json: unexpected end")
	f(t, fstest.MapFS{"names.json": file("{}")}, "no names of the root locale und")
}
