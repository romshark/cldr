package main

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestBuildContainment ensures that buildContainment maps regions to their leaf regions.
func TestBuildContainment(t *testing.T) {
	leaves, err := buildContainment(testContainment)
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, map[string][]string{
		"001": {"AR", "AS", "DE", "GB", "GU", "MX", "US"},
		"009": {"AS", "GU"},
		"019": {"AR", "MX", "US"},
		"150": {"DE", "GB"},
		"419": {"AR", "MX"},
		"EU":  {"DE"},
		"AR":  {"AR"},
		"AS":  {"AS"},
		"DE":  {"DE"},
		"GB":  {"GB"},
		"GU":  {"GU"},
		"MX":  {"MX"},
		"US":  {"US"},
	}, leaves)
}

// testContainment holds regions in groups, like territoryContainment.json.
var testContainment = map[string]ModelGroup{
	"001":                 {Contains: []string{"009", "019", "150"}},
	"009":                 {Contains: []string{"AS", "GU"}},
	"019":                 {Contains: []string{"419", "US"}},
	"419":                 {Contains: []string{"AR", "MX"}},
	"150":                 {Contains: []string{"DE", "GB"}},
	"001-status-grouping": {Contains: []string{"EU"}},
	"EU":                  {Contains: []string{"DE"}},
}

// TestBuildContainmentErr ensures that buildContainment fails on ill-formed regions,
// cycles and regions outside 001.
func TestBuildContainmentErr(t *testing.T) {
	f := func(t *testing.T, groups map[string]ModelGroup, expect string) {
		t.Helper()
		_, err := buildContainment(groups)
		test.RequireErrContains(t, err, expect)
	}
	f(t, map[string]ModelGroup{"001": {Contains: []string{"us"}}},
		`territory containment "001" with region "us"`)
	f(t, map[string]ModelGroup{"1": {Contains: []string{"US"}}},
		`territory containment "1" with region "1"`)
	f(t, map[string]ModelGroup{
		"001": {Contains: []string{"019"}},
		"019": {Contains: []string{"419"}},
		"419": {Contains: []string{"019"}},
	}, "territory containment of 019 in a cycle")
	f(t, map[string]ModelGroup{
		"001": {Contains: []string{"US"}},
		"419": {Contains: []string{"MX"}},
	}, "region 419 outside 001")
}

// TestIsRegion ensures that isRegion accepts only region subtags in canonical case.
func TestIsRegion(t *testing.T) {
	for _, s := range []string{"US", "419", "001"} {
		test.RequireTrue(t, isRegion(s), "%q", s)
	}
	for _, s := range []string{"", "U", "us", "Us", "USA", "41", "4190", "U1"} {
		test.RequireFalse(t, isRegion(s), "%q", s)
	}
}

// TestBuildMatching ensures that buildMatching resolves the rules
// that compare languages and scripts, and partitions the regions.
func TestBuildMatching(t *testing.T) {
	leaves, err := buildContainment(testContainment)
	test.RequireNoErr(t, err)
	tables, err := buildMatching(testMatches(), leaves)
	test.RequireNoErr(t, err)

	// The first rule wins, and one-way rules have one direction.
	test.RequireDeepEqual(t, map[[2]string]int{{"nn", "nb"}: 10, {"nb", "nn"}: 10},
		tables.languages)
	test.RequireDeepEqual(t, map[[4]string]int{
		{"sr", "Latn", "sr", "Cyrl"}: 5,
		{"sr", "Cyrl", "sr", "Latn"}: 5,
		{"zh", "Hant", "zh", "Hans"}: 19,
	}, tables.scripts)

	// The leaf regions in the same sets share a partition,
	// such as AR and MX in $americas and $!enUS.
	const (
		ar = 1 << (iota + 1)
		as
		de
		gb
		us
		mx, gu = ar, as
	)
	test.RequireEqual(t, 6, tables.partitionCount)
	test.RequireDeepEqual(t, map[string]uint64{
		"001": ar | as | de | gb | us,
		"009": as,
		"019": ar | us,
		"150": de | gb,
		"419": ar,
		"EU":  de,
		"AR":  ar,
		"AS":  as,
		"DE":  de,
		"GB":  gb,
		"GU":  gu,
		"MX":  mx,
		"US":  us,
	}, tables.partitions)
	const all = 1<<6 - 1
	test.RequireDeepEqual(t, []regionRule{
		{
			desired:   regionSubtags{"en", "*", as | us},
			supported: regionSubtags{"en", "*", as | us},
			distance:  4,
		},
		{
			desired:   regionSubtags{"en", "*", gb},
			supported: regionSubtags{"en", "*", ar | de | gb},
			distance:  3,
			oneway:    true,
		},
		{
			desired:   regionSubtags{"en", "*", ar | de | gb},
			supported: regionSubtags{"en", "*", ar | de | gb},
			distance:  4,
		},
		{
			desired:   regionSubtags{"en", "*", all},
			supported: regionSubtags{"en", "*", all},
			distance:  5,
		},
		{
			desired:   regionSubtags{"es", "*", ar | us},
			supported: regionSubtags{"es", "*", ar | us},
			distance:  4,
		},
	}, tables.regionRules)
	test.RequireEqual(t, [3]int{80, 50, 4}, tables.defaults)
	test.RequireDeepEqual(t, []languageID{
		{language: "en"},
		{language: "en", region: "GB"},
		{language: "es", region: "419"},
	}, tables.paradigms)
}

// testMatches returns matching data like that of languageMatching.json.
func testMatches() *ModelLanguageMatches {
	data := &ModelLanguageMatches{
		MatchVariables: map[string]ModelMatchVariable{
			"$enUS":     {Value: "009+US"},
			"$americas": {Value: "019"},
		},
		LanguageMatch: []ModelLanguageMatch{
			{Desired: "nn", Supported: "nb", Distance: 10},
			{Desired: "nb", Supported: "nn", Distance: 20},
			{Desired: "*", Supported: "*", Distance: 80},
			{Desired: "sr_Latn", Supported: "sr_Cyrl", Distance: 5},
			{Desired: "zh_Hant", Supported: "zh_Hans", Distance: 19, Oneway: true},
			{Desired: "*_*", Supported: "*_*", Distance: 50},
			{Desired: "en_*_$enUS", Supported: "en_*_$enUS", Distance: 4},
			{Desired: "en_*_GB", Supported: "en_*_$!enUS", Distance: 3, Oneway: true},
			{Desired: "en_*_$!enUS", Supported: "en_*_$!enUS", Distance: 4},
			{Desired: "en_*_*", Supported: "en_*_*", Distance: 5},
			{Desired: "es_*_$americas", Supported: "es_*_$americas", Distance: 4},
			{Desired: "*_*_*", Supported: "*_*_*", Distance: 4},
		},
	}
	data.ParadigmLocales.Locales = []string{"en", "en_GB", "es-419"}
	return data
}

// TestBuildMatchingErr ensures that buildMatching fails on rules, variables
// and paradigm locales that package locale can't handle.
func TestBuildMatchingErr(t *testing.T) {
	leaves, err := buildContainment(testContainment)
	test.RequireNoErr(t, err)
	f := func(t *testing.T, change func(*ModelLanguageMatches), expect string) {
		t.Helper()
		data := testMatches()
		change(data)
		_, err := buildMatching(data, leaves)
		test.RequireErrContains(t, err, expect)
	}
	// rule replaces rule i.
	rule := func(i int, desired, supported string) func(*ModelLanguageMatches) {
		return func(data *ModelLanguageMatches) {
			data.LanguageMatch[i].Desired = desired
			data.LanguageMatch[i].Supported = supported
		}
	}

	f(t, rule(0, "en_*", "en_*"), "wildcard in a rule of 2 subtags")
	f(t, rule(0, "en", "en_*"), "subtags of different or too many fields")
	f(t, rule(0, "en_*_*_*", "en_*_*_*"), "subtags of different or too many fields")
	f(t, rule(0, "*", "en"), "wildcard on one side")
	f(t, rule(5, "*_Latn", "*_Latn"), `subtag "Latn" after a wildcard language`)
	f(t, rule(0, "en", "en"), `same subtag "en" on both sides`)
	f(t, rule(3, "sr_Latn", "sr_Latn"), `same subtag "Latn" on both sides`)
	f(t, rule(0, "EN", "nb"), `ill-formed subtag "EN"`)
	f(t, rule(0, "e", "nb"), `ill-formed subtag "e"`)
	f(t, rule(0, "abcde", "nb"), `ill-formed subtag "abcde"`)
	f(t, rule(3, "sr_latn", "sr_Cyrl"), `ill-formed subtag "latn"`)
	f(t, rule(6, "en_*_$xx", "en_*_$xx"), `unknown variable "$xx"`)
	f(t, rule(6, "en_*_150", "en_*_150"), `with region "150"`)
	f(t, rule(6, "en_*_ZZ", "en_*_ZZ"), `with region "ZZ"`)
	f(t, func(data *ModelLanguageMatches) { data.LanguageMatch[0].Distance = 101 },
		"distance 101")
	f(t, func(data *ModelLanguageMatches) {
		data.LanguageMatch = append(data.LanguageMatch[:5:5], data.LanguageMatch[6:]...)
	}, `language match "en_*_$enUS", "en_*_$enUS" without the default rule *_*`)
	f(t, func(data *ModelLanguageMatches) {
		data.LanguageMatch = append(data.LanguageMatch, data.LanguageMatch[0])
	}, `language match "nn", "nb" after the default rule *_*_*`)
	f(t, func(data *ModelLanguageMatches) {
		data.LanguageMatch = data.LanguageMatch[:len(data.LanguageMatch)-1]
	}, "language matches without the default rule *_*_*")
	f(t, func(data *ModelLanguageMatches) {
		data.MatchVariables["enUS"] = ModelMatchVariable{Value: "US"}
	}, `match variable "enUS"`)
	f(t, func(data *ModelLanguageMatches) {
		data.MatchVariables["$"] = ModelMatchVariable{Value: "US"}
	}, `match variable "$"`)
	f(t, func(data *ModelLanguageMatches) {
		data.MatchVariables["$x"] = ModelMatchVariable{Value: "US+ZZ"}
	}, `match variable "$x" with region "ZZ"`)
	f(t, func(data *ModelLanguageMatches) {
		data.ParadigmLocales.Locales = []string{"en-fonipa"}
	}, `paradigm locale "en-fonipa"`)
	f(t, func(data *ModelLanguageMatches) {
		data.ParadigmLocales.Locales = []string{"e"}
	}, `paradigm locale "e"`)
}

// TestBuildMatchingVariables ensures that a variable can remove regions
// and that a negated variable holds the other leaf regions of 001.
func TestBuildMatchingVariables(t *testing.T) {
	leaves, err := buildContainment(testContainment)
	test.RequireNoErr(t, err)
	data := testMatches()
	data.MatchVariables["$enUS"] = ModelMatchVariable{Value: "001-019-150+US"}
	tables, err := buildMatching(data, leaves)
	test.RequireNoErr(t, err)
	enUS, notEnUS := tables.regionRules[0].desired, tables.regionRules[2].desired
	p := tables.partitions
	test.RequireEqual(t, p["AS"]|p["GU"]|p["US"], enUS.partitions)
	test.RequireEqual(t, p["AR"]|p["DE"]|p["GB"]|p["MX"], notEnUS.partitions)
}

// TestBuildMatchingPartitions ensures that buildMatching fails on more partitions
// than bits of a uint64.
func TestBuildMatchingPartitions(t *testing.T) {
	world := ModelGroup{}
	data := testMatches()
	data.MatchVariables = make(map[string]ModelMatchVariable)
	for i := range 64 {
		region := fmt.Sprintf("%c%c", 'A'+i/26, 'A'+i%26)
		world.Contains = append(world.Contains, region)
		data.MatchVariables[fmt.Sprintf("$v%d", i)] = ModelMatchVariable{Value: region}
	}
	leaves, err := buildContainment(map[string]ModelGroup{"001": world})
	test.RequireNoErr(t, err)
	data.LanguageMatch = defaultMatches
	_, err = buildMatching(data, leaves)
	test.RequireErrContains(t, err, "65 region partitions")
}

// TestWriteLikely ensures that writeLikely writes the likely subtags of languages
// apart from the others, which it writes as records of fixed width.
func TestWriteLikely(t *testing.T) {
	var b bytes.Buffer
	writeLikely(&b, []likelySubtags{
		{
			from: languageID{language: "en"},
			to:   languageID{language: "en", script: "Latn", region: "US"},
		},
		{
			from: languageID{language: "zh"},
			to:   languageID{language: "zh", script: "Hans", region: "CN"},
		},
		{
			from: languageID{language: "zh", region: "TW"},
			to:   languageID{language: "zh", script: "Hant", region: "TW"},
		},
		{
			from: languageID{region: "419"},
			to:   languageID{language: "es", script: "Latn", region: "419"},
		},
	})
	expect := `
// likelyScripts holds the scripts of likelyLanguages.
const likelyScripts = "HansLatn"

// likelyRegions holds the regions of likelyLanguages, padded with spaces.
const likelyRegions = "CN US "

// likelyLanguages holds the likely subtags of languages, such as en-Latn-US
// for en, sorted by language.
var likelyLanguages = [...]likelyLanguage{
{0x15c0, 0x101}, // en-Latn-US
{0x6900, 0x8000}, // zh-Hans-CN
}

// likelySubtags holds the other likely subtags, such as zh-Hant-TW
// for und-TW, as records of two identifiers padded with spaces.
var likelySubtags = table{keyWidth: 9, width: 18, records: "" +
"      419esLatn419zh    TW zhHantTW "}

// likelyTable holds the keys and values of likelySubtags packed,
// sorted by key.
var likelyTable = [...][2]lsr{
{0x5239, 0xb30303475239}, // und-419: es-Latn-419
{0x34800000052e0, 0x3480202ea52e0}, // zh-TW: zh-Hant-TW
}
`
	test.RequireEqual(t, expect, b.String())
}
