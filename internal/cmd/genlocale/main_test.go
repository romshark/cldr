package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/test"
)

// TestGenerate ensures that locale_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "locale_gen.go")
	test.RequireNoErr(t, generate(path, "locale", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../locale/locale_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("locale/locale_gen.go is outdated, run go generate ./locale")
	}
}

// TestGenerateErrData ensures that generate fails on a missing,
// malformed or inconsistent file.
func TestGenerateErrData(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	const version = `{"supplemental": {"version": {"_cldrVersion": "49"}}}`
	const version48 = `{"supplemental": {"version": {"_cldrVersion": "48"}}}`
	const scripts = `{"scriptMetadata": {"Latn": {"rtl": "NO"}}}`
	f := func(t *testing.T, name, data, expect string) {
		t.Helper()
		fsys := fstest.MapFS{
			"aliases.json":              file(version),
			"likelySubtags.json":        file(version),
			"parentLocales.json":        file(minimalParentLocales),
			"languageMatching.json":     file(minimalLanguageMatching),
			"territoryContainment.json": file(version),
			"scriptMetadata.json":       file(scripts),
			"bcp47/calendar.json":       file("{}"),
			"validity/language.xml":     file(minimalValidity),
		}
		switch {
		case data == "":
			delete(fsys, name)
		case name != "":
			fsys[name] = file(data)
		}
		err := generate(filepath.Join(t.TempDir(), "locale_gen.go"), "locale", fsys)
		if expect == "" {
			test.RequireNoErr(t, err)
			return
		}
		test.RequireErrContains(t, err, expect, "%s", name)
	}

	// The minimal files are valid.
	f(t, "", "", "")
	f(t, "aliases.json", "", "open aliases.json")
	f(t, "aliases.json", "{", "aliases.json: unexpected end")
	f(t, "likelySubtags.json", "{", "likelySubtags.json: unexpected end")
	f(t, "likelySubtags.json", version48,
		"aliases.json of CLDR 49, likelySubtags.json of CLDR 48")
	f(t, "parentLocales.json", "", "open parentLocales.json")
	f(t, "parentLocales.json", "{", "parentLocales.json: unexpected end")
	f(t, "parentLocales.json", version48,
		"aliases.json of CLDR 49, parentLocales.json of CLDR 48")
	f(t, "parentLocales.json", version, "parent locale rules map[]")
	f(t, "languageMatching.json", "", "open languageMatching.json")
	f(t, "languageMatching.json", "{", "languageMatching.json: unexpected end")
	f(t, "languageMatching.json", version48,
		"aliases.json of CLDR 49, languageMatching.json of CLDR 48")
	f(t, "languageMatching.json", version, "language matches without the default rule *")
	f(t, "territoryContainment.json", "", "open territoryContainment.json")
	f(t, "territoryContainment.json", "{", "territoryContainment.json: unexpected end")
	f(t, "territoryContainment.json", version48,
		"aliases.json of CLDR 49, territoryContainment.json of CLDR 48")
	f(t, "scriptMetadata.json", "", "open scriptMetadata.json")
	f(t, "scriptMetadata.json", "{", "scriptMetadata.json: unexpected end")
	f(t, "scriptMetadata.json", "{}", "script Latn without metadata")
	f(t, "bcp47/calendar.json", "{", "bcp47/calendar.json: unexpected end")
	f(t, "bcp47/a.json/b", "{}", "bcp47/a.json")
	f(t, "validity/language.xml", "<", "validity/language.xml: XML syntax error")
	f(t, "validity/a.xml/b", "<x/>", "validity/a.xml")
	f(t, "validity/language.xml", "<supplementalData/>", "no language codes")
}

// minimalParentLocales holds the version and the rule nonlikelyScript.
const minimalParentLocales = `{"supplemental": {
	"version": {"_cldrVersion": "49"},
	"parentLocales": {"_localeRules": {"parentLocale": {"nonlikelyScript": "root"}}}
}}`

// minimalLanguageMatching holds the version and the default rules.
const minimalLanguageMatching = `{"supplemental": {
	"version": {"_cldrVersion": "49"},
	"languageMatching": {"written-new": {"languageMatch": [
		{"_desired": "*", "_supported": "*", "_distance": 80},
		{"_desired": "*_*", "_supported": "*_*", "_distance": 50},
		{"_desired": "*_*_*", "_supported": "*_*_*", "_distance": 4}
	]}}
}}`

// defaultMatches holds the default rules of the language matching.
var defaultMatches = []ModelLanguageMatch{
	{Desired: "*", Supported: "*", Distance: 80},
	{Desired: "*_*", Supported: "*_*", Distance: 50},
	{Desired: "*_*_*", Supported: "*_*_*", Distance: 4},
}

// parentLocalesData returns the parent locales with the rule nonlikelyScript.
func parentLocalesData(parents map[string]string) ModelParentLocalesData {
	data := ModelParentLocalesData{ParentLocale: parents}
	data.LocaleRules.ParentLocale = map[string]string{"nonlikelyScript": "root"}
	return data
}

// TestBuildErr ensures that build fails if it can't build a table.
func TestBuildErr(t *testing.T) {
	type input struct {
		aliases         ModelAliasData
		likely, parents map[string]string
		matches         []ModelLanguageMatch
		containment     map[string]ModelGroup
		scripts         map[string]ModelScript
		bcp47, validity string
	}
	f := func(t *testing.T, in input, expect string) {
		t.Helper()
		v := validity(t, cmp.Or(in.validity, minimalValidity))
		d := &data{
			bcp47:    []ModelBCP47{bcp47(t, cmp.Or(in.bcp47, "{}"))},
			validity: []gen.ModelValidity{v},
		}
		d.scripts.ScriptMetadata = in.scripts
		d.aliases.Supplemental.Metadata.Alias = in.aliases
		d.likely.Supplemental.LikelySubtags = in.likely
		d.parents.Supplemental.ParentLocales = parentLocalesData(in.parents)
		d.matching.Supplemental.LanguageMatching.Written.LanguageMatch = defaultMatches
		if in.matches != nil {
			d.matching.Supplemental.LanguageMatching.Written.LanguageMatch = in.matches
		}
		d.containment.Supplemental.TerritoryContainment = in.containment
		_, err := build(d)
		test.RequireErrContains(t, err, expect)
	}

	f(t, input{aliases: ModelAliasData{
		ScriptAlias: map[string]ModelAlias{"Qaai": {Replacement: "Zinh Zyyy"}},
	}}, "Qaai")
	f(t, input{likely: map[string]string{"xx": "und"}}, `likely subtags "und" of "xx"`)
	f(t, input{likely: map[string]string{"xx": "xx-US"}},
		`likely subtags "xx-US" of "xx"`)
	f(t, input{parents: map[string]string{"en": "en"}}, "parent locales of en in a cycle")
	f(t, input{bcp47: `{"keyword": {"a": {"aa": {}}}}`}, `extension "a"`)
	f(t, input{bcp47: `{"keyword": {"u": {"ca": {"_preferred": "cl"}}}}`},
		`preferred key "cl"`)
	f(t, input{aliases: ModelAliasData{
		SubdivisionAlias: map[string]ModelAlias{"cn11": {}},
	}}, `subdivision alias "cn11"`)
	f(t, input{validity: "<supplementalData/>"}, "no language codes")
	f(t, input{bcp47: `{"keyword": {"u": {"ca": {"_valueType": "several", "abc": {}}}}}`},
		`value type "several"`)
	f(t, input{containment: map[string]ModelGroup{"001": {Contains: []string{"001"}}}},
		"territory containment of 001 in a cycle")
	f(t, input{containment: map[string]ModelGroup{
		"001":              {Contains: []string{"US"}},
		"001-status-other": {Contains: []string{"CA"}},
	}}, `territory containment "001-status-other" of unknown status`)
	f(t, input{matches: defaultMatches[:2]},
		"language matches without the default rule *_*_*")
	f(t, input{scripts: map[string]ModelScript{"Latn": {RTL: "maybe"}}},
		`script Latn with rtl "maybe"`)
}

// TestParseLanguageID ensures that parseLanguageID accepts only well-formed identifiers.
func TestParseLanguageID(t *testing.T) {
	f := func(t *testing.T, input string, expect languageID) {
		t.Helper()
		id, ok := parseLanguageID(input)
		test.RequireTrue(t, ok, "%s", input)
		test.RequireDeepEqual(t, expect, id, "%s", input)
	}
	f(t, "und", languageID{})
	f(t, "en", languageID{language: "en"})
	f(t, "sr_latn_rs", languageID{language: "sr", script: "Latn", region: "RS"})
	f(t, "und-419", languageID{region: "419"})
	f(t, "ja-heploc-hepburn",
		languageID{language: "ja", variants: []string{"hepburn", "heploc"}})
	f(t, "de-1996", languageID{language: "de", variants: []string{"1996"}})

	for _, s := range []string{
		"", "e", "root", "Latn", "abcdefghi", "i-klingon", "zh-min-nan", "en-GB-oed",
		"und-AAA", "en-US-US", "en-fonipa-fonipa", "en-US-abcd", "en-", "en-x-a",
	} {
		_, ok := parseLanguageID(s)
		test.RequireFalse(t, ok, "%q", s)
	}
}

// TestCompareRules ensures that compareRules orders the examples of Annex C of TR35.
func TestCompareRules(t *testing.T) {
	expect := []string{
		"en-Latn-GB",
		"zh-Hant-CN",
		"zh-Hans-pinyin",
		"en-GB-scouse",
		"ja-hepburn-heploc",
		"zh-1996-pinyin",
		"zh-hepburn-heploc",
		"zh-hepburn-simple",
		"und-fonipa-hepburn-heploc",
		"und-hepburn-heploc-simple",
		"en-GB",
		"und-hepburn-heploc",
		"und-CA",
	}
	rules := make([]rule, len(expect))
	for i, s := range expect {
		id, ok := parseLanguageID(s)
		test.RequireTrue(t, ok, "%s", s)
		rules[len(rules)-1-i] = rule{from: id}
	}
	slices.SortStableFunc(rules, compareRules)
	actual := make([]string, len(rules))
	for i, r := range rules {
		actual[i] = r.from.literal()
	}
	for i, s := range expect {
		id, _ := parseLanguageID(s)
		test.RequireEqual(t, id.literal(), actual[i], "position %d", i)
	}
}

// TestBuildRules ensures that buildRules builds the legacy aliases and sorted rules.
func TestBuildRules(t *testing.T) {
	legacy, rules, err := buildRules(&ModelAliasData{
		LanguageAlias: map[string]ModelAlias{
			"sh":         {Replacement: "sr_Latn"},
			"i-klingon":  {Replacement: "tlh"},
			"zh-min":     {Replacement: "nan-x-zh-min"},
			"und-aaland": {Replacement: "und-AX"},
		},
		ScriptAlias: map[string]ModelAlias{"Qaai": {Replacement: "Zinh"}},
		TerritoryAlias: map[string]ModelAlias{
			"SU":  {Replacement: "RU AM"},
			"AAA": {Replacement: "AA"},
		},
		VariantAlias: map[string]ModelAlias{"heploc": {Replacement: "alalc97"}},
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t,
		map[string]string{"i-klingon": "tlh", "zh-min": "nan-x-zh-min"}, legacy)
	test.RequireDeepEqual(t, []rule{
		{
			from: languageID{language: "sh"},
			to:   languageID{language: "sr", script: "Latn"},
		},
		{from: languageID{script: "Qaai"}, to: languageID{script: "Zinh"}},
		{
			from: languageID{region: "SU"}, to: languageID{region: "RU"},
			regions: []string{"RU", "AM"},
		},
		{from: languageID{variants: []string{"aaland"}}, to: languageID{region: "AX"}},
		{
			from: languageID{variants: []string{"heploc"}},
			to:   languageID{variants: []string{"alalc97"}},
		},
	}, rules)
}

// TestBuildRulesErr ensures that buildRules fails on aliases Annex C doesn't specify.
func TestBuildRulesErr(t *testing.T) {
	f := func(t *testing.T, data ModelAliasData) {
		t.Helper()
		_, _, err := buildRules(&data)
		test.RequireErr(t, err, "%+v", data)
	}
	alias := func(k, r string) map[string]ModelAlias {
		return map[string]ModelAlias{k: {Replacement: r}}
	}
	f(t, ModelAliasData{LanguageAlias: alias("xx", "")})
	f(t, ModelAliasData{LanguageAlias: alias("und", "en")})
	f(t, ModelAliasData{LanguageAlias: alias("xx", "yy zz")})
	f(t, ModelAliasData{LanguageAlias: alias("xx", "y")})
	f(t, ModelAliasData{LanguageAlias: alias("i-xx", "yy zz")})
	f(t, ModelAliasData{LanguageAlias: alias("i-xx", "y")})
	f(t, ModelAliasData{LanguageAlias: alias("i-xx", "yy-x-abcdefghi")})
	f(t, ModelAliasData{TerritoryAlias: alias("SU", "RU Latn")})
	f(t, ModelAliasData{ScriptAlias: alias("Qaai", "Zinh Zyyy")})
	// Two types with the same subtags.
	f(t, ModelAliasData{
		LanguageAlias: alias("und-heploc", "und-alalc97"),
		VariantAlias:  alias("heploc", "alalc97"),
	})
}

// TestBuildLikelySubtags ensures that buildLikelySubtags parses the likely subtags
// without those of deprecated languages.
func TestBuildLikelySubtags(t *testing.T) {
	likely, err := buildLikelySubtags(map[string]string{
		"en":       "en-Latn-US",
		"und-TW":   "zh-Hant-TW",
		"und-Cpmn": "und-Cpmn-CY",
		"iw":       "iw-Hebr-IL",
	}, map[string]ModelAlias{"iw": {Replacement: "he"}})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []likelySubtags{
		{
			from: languageID{language: "en"},
			to:   languageID{language: "en", script: "Latn", region: "US"},
		},
		{
			from: languageID{script: "Cpmn"},
			to:   languageID{script: "Cpmn", region: "CY"},
		},
		{
			from: languageID{region: "TW"},
			to:   languageID{language: "zh", script: "Hant", region: "TW"},
		},
	}, likely)

	for _, data := range []map[string]string{
		{"e": "en-Latn-US"},
		{"en-fonipa": "en-Latn-US"},
		{"en": "e"},
		{"en": "en-Latn-US-fonipa"},
		{"en": "en-US"},
		{"en": "en-Latn"},
		{"en": "fr-Latn-FR"},
	} {
		_, err := buildLikelySubtags(data, nil)
		test.RequireErr(t, err, "%v", data)
	}
}

// TestLikelyScripts ensures that likelyScripts keeps the likely scripts of languages.
func TestLikelyScripts(t *testing.T) {
	likely, err := buildLikelySubtags(map[string]string{
		"en":       "en-Latn-US",
		"sr":       "sr-Cyrl-RS",
		"sr-ME":    "sr-Latn-ME",
		"und":      "en-Latn-US",
		"und-Cyrl": "ru-Cyrl-RU",
	}, nil)
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t,
		map[string]string{"en": "Latn", "sr": "Cyrl"},
		likelyScripts(likely))
}

// TestBuildParentLocales ensures that the parent locales are parsed and sorted.
func TestBuildParentLocales(t *testing.T) {
	data := parentLocalesData(map[string]string{
		"zh_Hant": "und",
		"hi-Latn": "en-IN",
		"en-IN":   "en-001",
	})
	parents, err := buildParentLocales(&data, map[string]string{"hi": "Deva"})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []parentLocale{
		{
			locale: languageID{language: "en", region: "IN"},
			parent: languageID{language: "en", region: "001"},
		},
		{
			locale: languageID{language: "hi", script: "Latn"},
			parent: languageID{language: "en", region: "IN"},
		},
		{locale: languageID{language: "zh", script: "Hant"}, parent: languageID{}},
	}, parents)

	// The rule nonlikelyScript makes root the parent of sr-Latn, which ends the chain.
	data = parentLocalesData(map[string]string{"sr": "sr-Latn"})
	_, err = buildParentLocales(&data, map[string]string{"sr": "Cyrl"})
	test.RequireNoErr(t, err)
}

// TestBuildParentLocalesErr ensures that buildParentLocales fails on unsupported data.
func TestBuildParentLocalesErr(t *testing.T) {
	f := func(t *testing.T, parents, rules map[string]string, expect string) {
		t.Helper()
		data := ModelParentLocalesData{ParentLocale: parents}
		data.LocaleRules.ParentLocale = rules
		_, err := buildParentLocales(&data, map[string]string{"sr": "Cyrl"})
		test.RequireErrContains(t, err, expect)
	}
	nonlikely := map[string]string{"nonlikelyScript": "root"}

	f(t, nil, nil, "parent locale rules map[]")
	f(t, nil, map[string]string{"nonlikelyScript": "en"}, "parent locale rules")
	f(t, nil, map[string]string{"nonlikelyScript": "root", "other": "root"},
		"parent locale rules")

	f(t, map[string]string{"e": "en"}, nonlikely, `parent locale of "e"`)
	f(t, map[string]string{"und": "en"}, nonlikely, `parent locale of "und"`)
	f(t, map[string]string{"root": "en"}, nonlikely, `parent locale of "root"`)
	f(t, map[string]string{"en-IN": "root"}, nonlikely, `parent locale "root" of "en-IN"`)
	f(t, map[string]string{"ca-ES-valencia": "ca"}, nonlikely,
		"parent locale of ca-ES-valencia, which doesn't pack")
	f(t, map[string]string{"en-IN": "en-001", "EN_in": "en-001"}, nonlikely,
		"two parent locales of en-IN")
	f(t, map[string]string{"en": "en"}, nonlikely, "parent locales of en in a cycle")
	f(t, map[string]string{"en-GB": "en-IN", "en-IN": "en-GB"}, nonlikely,
		"parent locales of en-GB in a cycle")
	// en-IN leads back to en by truncation, and sr-Cyrl to sr.
	f(t, map[string]string{"en": "en-IN"}, nonlikely, "parent locales of en in a cycle")
	f(t, map[string]string{"sr": "sr-Cyrl"}, nonlikely, "parent locales of sr in a cycle")
}

// TestParentOf ensures that parentOf finds parents as Tag.Parent does.
func TestParentOf(t *testing.T) {
	parents := map[string]languageID{"en-IN": {language: "en", region: "001"}}
	scripts := map[string]string{"en": "Latn", "sr": "Cyrl"}
	f := func(t *testing.T, input, expect string) {
		t.Helper()
		id, ok := parseLanguageID(input)
		test.RequireTrue(t, ok, "%s", input)
		test.RequireEqual(t, expect, parentOf(id, parents, scripts).String(), "%s", input)
	}
	f(t, "en-IN", "en-001")
	f(t, "sr-Latn", "und")
	f(t, "xx-Latn", "und")
	f(t, "sr-Cyrl", "sr")
	f(t, "sr-Cyrl-RS", "sr-Cyrl")
	f(t, "sl-1994-biske", "sl-1994")
	f(t, "sl", "und")
}

// bcp47 returns the file of cldr-bcp47 that the JSON s holds.
func bcp47(t *testing.T, s string) ModelBCP47 {
	t.Helper()
	var file ModelBCP47
	test.RequireNoErr(t, json.Unmarshal([]byte(s), &file))
	return file
}

// bcp47Keys returns the keys of the cldr-bcp47 files that the JSON strings hold.
func bcp47Keys(t *testing.T, files ...string) []bcp47Key {
	t.Helper()
	models := make([]ModelBCP47, len(files))
	for i, s := range files {
		models[i] = bcp47(t, s)
	}
	keys, err := decodeKeys(models)
	test.RequireNoErr(t, err)
	return keys
}

// TestDecodeKeys ensures that decodeKeys separates the attributes of keys
// from their type names.
func TestDecodeKeys(t *testing.T) {
	keys := bcp47Keys(t, `{"keyword": {"u": {"ca": {
			"_alias": "calendar",
			"Gregory": {"_alias": "gregorian"}
		}}}}`,
		`{"keyword": {"t": {"x0": {"_valueType": "any", "PRIVATE_USE": {}}}}}`)
	test.RequireDeepEqual(t, []bcp47Key{
		{
			singleton: "u", name: "ca", Alias: "calendar",
			types: map[string]ModelValue{"Gregory": {Alias: "gregorian"}},
		},
		{
			singleton: "t", name: "x0", ValueType: "any",
			types: map[string]ModelValue{"PRIVATE_USE": {}},
		},
	}, keys)
}

// TestDecodeKeysErr ensures that decodeKeys fails on unknown extensions,
// ill-formed or repeated keys and attributes or values of the wrong type.
func TestDecodeKeysErr(t *testing.T) {
	f := func(t *testing.T, files ...string) {
		t.Helper()
		models := make([]ModelBCP47, len(files))
		for i, s := range files {
			models[i] = bcp47(t, s)
		}
		_, err := decodeKeys(models)
		test.RequireErr(t, err, "%s", files)
	}
	f(t, `{"keyword": {"a": {"aa": {}}}}`)
	f(t, `{"keyword": {"u": {"a1": {}}}}`)
	f(t, `{"keyword": {"t": {"aa": {}}}}`)
	f(t, `{"keyword": {"u": {"ca": {}}}}`, `{"keyword": {"u": {"ca": {}}}}`)
	f(t, `{"keyword": {"u": {"ca": []}}}`)
	f(t, `{"keyword": {"u": {"ca": {"_alias": 1}}}}`)
	f(t, `{"keyword": {"u": {"ca": {"_valueType": 1}}}}`)
	f(t, `{"keyword": {"u": {"ca": {"gregory": {"_alias": 1}}}}}`)
	f(t, `{"keyword": {"t": {"x0": {"PRIVATE_USE": 1}}}}`)
}

// TestBuildValueAliases ensures that aliases and deprecated values map to canonical ones.
func TestBuildValueAliases(t *testing.T) {
	u, tt, err := buildValueAliases(bcp47Keys(t, `{"keyword": {
		"u": {
			"ca": {
				"_alias": "calendar",
				"gregory": {"_alias": "gregorian"},
				"ethioaa": {"_alias": "ethiopic-amete-alem"},
				"islamic-civil": {},
				"islamicc": {
					"_deprecated": true,
					"_alias": "islamic-civil",
					"_preferred": "islamic-civil"
				}
			},
			"ks": {
				"level1": {"_alias": "primary"},
				"level4": {"_alias": "quaternary quarternary"}
			},
			"tz": {
				"cnckg": {"_deprecated": true, "_preferred": "cnsha"},
				"cnsha": {"_alias": "Asia/Shanghai"},
				"old": {"_deprecated": true, "_preferred": "cnckg"}
			}
		},
		"t": {
			"m0": {"prprname": {"_alias": "names"}}
		}
	}}`))
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, map[string]string{
		"ca-ethiopic-amete-alem": "ethioaa",
		"ca-islamicc":            "islamic-civil",
		"ks-primary":             "level1",
		"tz-cnckg":               "cnsha",
		// A preferred value that is deprecated in turn.
		"tz-old": "cnsha",
	}, u)
	test.RequireDeepEqual(t, map[string]string{"m0-names": "prprname"}, tt)
}

// TestBuildValueAliasesErr ensures that buildValueAliases fails on unsupported data.
func TestBuildValueAliasesErr(t *testing.T) {
	f := func(t *testing.T, s string) {
		t.Helper()
		_, _, err := buildValueAliases(bcp47Keys(t, s))
		test.RequireErr(t, err, "%s", s)
	}
	f(t, `{"keyword": {"u": {"ca": {"_alias": "cl"}}}}`)
	f(t, `{"keyword": {"u": {"ca": {"_preferred": "cl"}}}}`)
	f(t, `{"keyword": {"u": {"kr": {
		"_valueType": "multiple", "space": {"_alias": "spaces"}
	}}}}`)
	f(t, `{"keyword": {"u": {"ca": {"old": {"_preferred": "new"}}}}}`)
	f(t, `{"keyword": {"u": {"ca": {
		"aaa": {"_alias": "ccc"}, "bbb": {"_alias": "ccc"}
	}}}}`)
	f(t, `{"keyword": {"u": {"ca": {
		"aaa": {"_deprecated": true, "_preferred": "bbb"},
		"bbb": {"_deprecated": true, "_preferred": "aaa"}
	}}}}`)
}

// validity returns the file of the folder validity that the XML s holds.
func validity(t *testing.T, s string) gen.ModelValidity {
	t.Helper()
	var file gen.ModelValidity
	test.RequireNoErr(t, xml.Unmarshal([]byte(s), &file))
	return file
}

// minimalValidity holds the codes of each type.
const minimalValidity = `<supplementalData><idValidity>
	<id type='language' idStatus='regular'>en</id>
	<id type='script' idStatus='regular'>Latn</id>
	<id type='region' idStatus='regular'>US</id>
	<id type='variant' idStatus='regular'>1994</id>
	<id type='subdivision' idStatus='regular'>usca</id>
</idValidity></supplementalData>`

// TestBuildValidity ensures that buildValidity expands and sorts the codes by status.
func TestBuildValidity(t *testing.T) {
	v, err := buildValidity([]gen.ModelValidity{validity(t, `<supplementalData>
	<version number="$Revision$"/>
	<idValidity>
		<id type='language' idStatus='regular'>		<!-- 4 items -->
			aa aaa~b
			en
		</id>
		<id type='language' idStatus='unknown'>und</id>
		<id type='script' idStatus='regular'>Adlm Latf~g</id>
		<id type='script' idStatus='private_use'>Qaaq</id>
		<id type='region' idStatus='macroregion'>001~2 EU</id>
		<id type='region' idStatus='deprecated'>SU</id>
		<id type='variant' idStatus='regular'>1994 fonipa</id>
		<id type='subdivision' idStatus='regular'>usca ustx</id>
		<id type='subdivision' idStatus='unknown'>uszzzz</id>
		<id type='subdivision' idStatus='deprecated'>cz110~1</id>
	</idValidity>
</supplementalData>`)})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, &validCodes{
		languages:           []string{"aa", "aaa", "aab", "en", "und"},
		scripts:             []string{"adlm", "latf", "latg", "qaaq"},
		regions:             []string{"001", "002", "eu", "su"},
		variants:            []string{"1994", "fonipa"},
		regularScripts:      []string{"adlm", "latf", "latg"},
		subdivisions:        []string{"usca", "ustx"},
		unknownSubdivisions: []string{"uszzzz"},
		otherSubdivisions:   []string{"cz110", "cz111"},
	}, v)

	_, err = buildValidity([]gen.ModelValidity{validity(t, minimalValidity)})
	test.RequireNoErr(t, err)
}

// TestBuildValidityErr ensures that buildValidity fails on unknown or ill-formed data.
func TestBuildValidityErr(t *testing.T) {
	f := func(t *testing.T, extra string) {
		t.Helper()
		files := []gen.ModelValidity{
			validity(t, minimalValidity),
			validity(t, "<supplementalData><idValidity>"+extra+
				"</idValidity></supplementalData>"),
		}
		_, err := buildValidity(files)
		test.RequireErr(t, err, "%s", extra)
	}
	f(t, `<id type='currency' idStatus='regular'>usd</id>`)
	f(t, `<id type='language' idStatus='obsolete'>xx</id>`)
	f(t, `<id type='language' idStatus='regular'>ab~</id>`)
	f(t, `<id type='language' idStatus='regular'>abcd</id>`)
	f(t, `<id type='script' idStatus='regular'>Lat</id>`)
	f(t, `<id type='region' idStatus='regular'>U1</id>`)
	f(t, `<id type='variant' idStatus='regular'>abcd</id>`)
	f(t, `<id type='subdivision' idStatus='regular'>u1ca</id>`)
	f(t, `<id type='language' idStatus='deprecated'>en</id>`)

	// A type without codes.
	v := validity(t, `<supplementalData><idValidity>
	<id type='language' idStatus='regular'>en</id>
</idValidity></supplementalData>`)
	_, err := buildValidity([]gen.ModelValidity{v})
	test.RequireErr(t, err)
}

// TestBuildRightToLeft ensures that buildRightToLeft keeps the right-to-left scripts
// and their variants.
func TestBuildRightToLeft(t *testing.T) {
	scripts, err := buildRightToLeft(map[string]ModelScript{
		"Arab": {RTL: "YES"},
		"Latn": {RTL: "NO"},
		"Syrc": {RTL: "YES"},
		"Zzzz": {RTL: "UNKNOWN"},
	}, []string{"arab", "aran", "latf", "latn", "syre"})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []string{"Arab", "Aran", "Syrc", "Syre"}, scripts)
}

// TestBuildRightToLeftErr ensures that buildRightToLeft fails on unknown
// or ill-formed data and on regular scripts without metadata.
func TestBuildRightToLeftErr(t *testing.T) {
	f := func(
		t *testing.T, metadata map[string]ModelScript, regular []string, expect string,
	) {
		t.Helper()
		_, err := buildRightToLeft(metadata, regular)
		test.RequireErrContains(t, err, expect)
	}
	f(t, map[string]ModelScript{"Arab": {RTL: "yes"}}, nil, `script Arab with rtl "yes"`)
	f(t, map[string]ModelScript{"Ara": {RTL: "YES"}}, nil, `ill-formed script "Ara"`)
	f(t, map[string]ModelScript{"Ara1": {RTL: "YES"}}, nil, `ill-formed script "Ara1"`)
	f(t, nil, []string{"adlm"}, "script Adlm without metadata")
	// The script of a variant lacks metadata.
	f(t, nil, []string{"aran"}, "script Arab without metadata")
}

// TestBuildKeys ensures that buildKeys reads the value types and type names.
func TestBuildKeys(t *testing.T) {
	keys, err := buildKeys(bcp47Keys(t,
		`{"keyword": {
			"u": {
				"ca": {
					"_valueType": "incremental",
					"_alias": "calendar",
					"islamic-civil": {},
					"islamic": {},
					"gregory": {"_alias": "gregorian"}
				},
				"kr": {
					"_valueType": "multiple",
					"space": {},
					"REORDER_CODE": {}
				}
			}
		}}`,
		`{"keyword": {"t": {"x0": {"_valueType": "any", "PRIVATE_USE": {}}}}}`))
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, map[string]keyValues{
		"ca": {
			valueType: "incremental",
			values:    []string{"gregory", "islamic", "islamic-civil"},
		},
		"kr": {
			valueType: "multiple",
			values:    []string{"space"},
			indirect:  []string{"REORDER_CODE"},
		},
		"x0": {valueType: "any", indirect: []string{"PRIVATE_USE"}},
	}, keys)

	// TR35 makes single the default.
	keys, err = buildKeys(bcp47Keys(t, `{"keyword": {"u": {"kn": {"true": {}}}}}`))
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, map[string]keyValues{
		"kn": {valueType: "single", values: []string{"true"}},
	}, keys)
}

// TestBuildKeysErr ensures that buildKeys fails on unknown or ill-formed data.
func TestBuildKeysErr(t *testing.T) {
	f := func(t *testing.T, s string) {
		t.Helper()
		_, err := buildKeys(bcp47Keys(t, s))
		test.RequireErr(t, err, "%s", s)
	}
	f(t, `{"keyword": {"u": {"ca": {"_valueType": "several", "abc": {}}}}}`)
	f(t, `{"keyword": {"u": {"ca": {"CURRENCY_CODE": {}}}}}`)
	f(t, `{"keyword": {"u": {"ca": {"1994": {}}}}}`)
	f(t, `{"keyword": {"u": {"ca": {"ab": {}}}}}`)
	f(t, `{"keyword": {"u": {"ca": {"_alias": "calendar"}}}}`)
}

// TestBuildSubdivisionAliases ensures that subdivision aliases map to rg and sd values.
func TestBuildSubdivisionAliases(t *testing.T) {
	values, err := buildSubdivisionAliases(map[string]ModelAlias{
		"cn11":   {Replacement: "cnbj"},
		"cn1234": {Replacement: "cnbj"},
		"fi01":   {Replacement: "AX"},
		"lud":    {Replacement: "lucl ludi lurd luvd luwi"},
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, map[string]string{
		"cn11":   "cnbj",
		"cn1234": "cnbj",
		"fi01":   "axzzzz",
		"lud":    "lucl",
	}, values)

	for _, a := range []map[string]ModelAlias{
		{"cn11": {}},
		{"c": {Replacement: "cnbj"}},
		{"cn11": {Replacement: "001"}},
		{"cn11": {Replacement: "c"}},
		// A unicode_subdivision_suffix has at most 4 letters or digits.
		{"cn12345": {Replacement: "cnbj"}},
		{"cn11": {Replacement: "cn12345"}},
	} {
		_, err := buildSubdivisionAliases(a)
		test.RequireErr(t, err, "%v", a)
	}
}
