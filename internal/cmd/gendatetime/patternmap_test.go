package main

import (
	"slices"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestPatternMap ensures that [patternMap] orders patterns by base skeleton
// as ICU does, preferring the available formats of a locale to those
// of its parents and to its date and time formats, which it leaves out without std.
func TestPatternMap(t *testing.T) {
	und := root()
	und.TimeFormats = formats("h:mm:ss a zzzz", "h:mm:ss a z", "h:mm:ss a", "hh:mm:ss a")
	und.AvailableFormats = map[string]string{
		"Hm": "HH:mm", "yMMMd": "MMM d, y", "MMMd": "MMM d", "Ed": "d E",
	}
	en := und
	en.AvailableFormats = map[string]string{
		"Hm": "HH:mm", "yMMMd": "MMM d, y", "MMMd": "d MMM", "Ed": "d E",
	}
	en001 := en
	en001.AvailableFormats = map[string]string{
		"Hm": "HH:mm", "yMMMd": "d MMM y", "MMMd": "d MMM", "Ed": "E d",
	}
	resolved := map[string]ModelDates{"und": und, "en": en, "en-001": en001}
	tags := map[string]string{"und": "und", "en": "en", "en-001": "en-001"}
	entries, err := patternMap("en-001", resolved, tags, true)
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []mapEntry{
		{"D", "D", false},
		{"E", "E", false},
		{"Ed", "E d", true},
		{"F", "F", false},
		{"G", "G", false},
		{"H", "H", false},
		{"Hm", "HH:mm", true},
		{"M", "M", false},
		{"MMMd", "d MMM", true},
		{"Q", "Q", false},
		{"S", "S", false},
		{"W", "W", false},
		{"a", "a", false},
		{"ahmmsszzzz", "h:mm:ss a zzzz", false},
		{"ahmmssz", "h:mm:ss a z", false},
		// hh:mm:ss a has the base skeleton of h:mm:ss a.
		{"ahmmss", "h:mm:ss a", false},
		{"d", "d", false},
		{"m", "m", false},
		{"s", "s", false},
		{"v", "v", false},
		{"w", "w", false},
		{"y", "y", false},
		{"yMMMMEEEEd", "EEEE, MMMM d, y", false},
		{"yMMMMd", "MMMM d, y", false},
		// The available format replaces the medium date format.
		{"yMMMd", "d MMM y", true},
		{"yyMd", "M/d/yy", false},
	}, entries)

	entries, err = patternMap("en-001", resolved, tags, false)
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []mapEntry{
		{"D", "D", false},
		{"E", "E", false},
		{"Ed", "E d", true},
		{"F", "F", false},
		{"G", "G", false},
		{"H", "H", false},
		{"Hm", "HH:mm", true},
		{"M", "M", false},
		{"MMMd", "d MMM", true},
		{"Q", "Q", false},
		{"S", "S", false},
		{"W", "W", false},
		{"a", "a", false},
		{"d", "d", false},
		{"m", "m", false},
		{"s", "s", false},
		{"v", "v", false},
		{"w", "w", false},
		{"y", "y", false},
		{"yMMMd", "d MMM y", true},
	}, entries)

	_, err = patternMap("und", map[string]ModelDates{
		"und": {TimeFormats: formats("'at'", "", "", ""), DateFormats: und.DateFormats},
	}, map[string]string{"und": "und"}, true)
	test.RequireErrContains(t, err, `invalid pattern: pattern "'at'" without fields`)
}

// TestHourCycleTimes ensures that [hourCycleTimes] builds the time formats
// of each hour cycle from the available formats of a locale, as ICU does.
func TestHourCycleTimes(t *testing.T) {
	und := root()
	und.AvailableFormats = map[string]string{
		"hm": "h:mm a", "Hm": "HH:mm", "hms": "h:mm:ss a", "Hms": "HH:mm:ss",
	}
	und.AppendItems = map[string]string{"Timezone": "{0} {1}"}
	ja := ModelDates{AvailableFormats: map[string]string{"Hm": "H:mm", "hm": "aK:mm"}}
	resolved := resolve(map[string]ModelDates{"und": und, "ja": ja},
		map[string]string{"und": "und", "ja": "ja"})
	tags := map[string]string{"und": "und", "ja": "ja"}
	f := func(t *testing.T, k string, expect [4][4]string) {
		t.Helper()
		actual, err := hourCycleTimes(k, resolved, tags)
		test.RequireNoErr(t, err)
		test.RequireEqual(t, expect, actual, "%s", k)
	}

	// These come from the available formats of und, not its time formats.
	f(t, "und", [4][4]string{
		{"K:mm:ss a zzzz", "K:mm:ss a z", "K:mm:ss a", "K:mm a"},
		{"h:mm:ss a zzzz", "h:mm:ss a z", "h:mm:ss a", "h:mm a"},
		{"HH:mm:ss zzzz", "HH:mm:ss z", "HH:mm:ss", "HH:mm"},
		{"kk:mm:ss zzzz", "kk:mm:ss z", "kk:mm:ss", "kk:mm"},
	})
	// ja inherits hms and Hms, but has its own hm and Hm.
	f(t, "ja", [4][4]string{
		{"K:mm:ss a zzzz", "K:mm:ss a z", "K:mm:ss a", "aK:mm"},
		{"h:mm:ss a zzzz", "h:mm:ss a z", "h:mm:ss a", "ah:mm"},
		{"HH:mm:ss zzzz", "HH:mm:ss z", "HH:mm:ss", "H:mm"},
		{"kk:mm:ss zzzz", "kk:mm:ss z", "kk:mm:ss", "k:mm"},
	})
}

// TestPtnMapAdd ensures that [ptnMap.add] adds and replaces patterns
// as addPatternWithOptionalSkeleton does.
func TestPtnMapAdd(t *testing.T) {
	type add struct {
		pattern, key string
		override     bool
	}
	f := func(t *testing.T, adds []add, expect ...mapEntry) {
		t.Helper()
		var m ptnMap
		for _, a := range adds {
			test.RequireNoErr(t, m.add(a.pattern, a.key, a.override))
		}
		var actual []mapEntry
		for _, b := range m {
			for _, e := range b {
				actual = append(actual, mapEntry{e.skel.String(), e.pattern, e.specified})
			}
		}
		test.RequireDeepEqual(t, expect, actual, "%v", adds)
	}

	// Without override, a pattern doesn't replace one of the same base skeleton.
	f(t, []add{{"d MMM", "", false}, {"dd MMM", "", false}},
		mapEntry{"MMMd", "d MMM", false})
	// With override, it replaces the pattern of one of the same skeleton,
	// or base and types, and adds one of the same base and other types.
	f(t, []add{{"d MMM", "", false}, {"MMM d", "", true}},
		mapEntry{"MMMd", "MMM d", false})
	f(t, []add{{"E d", "", false}, {"EEE d", "", true}},
		mapEntry{"Ed", "EEE d", false})
	f(t, []add{{"d MMM", "", false}, {"dd MMM", "", true}},
		mapEntry{"MMMd", "d MMM", false}, mapEntry{"MMMdd", "dd MMM", false})
	f(t, []add{{"d MMM", "", false}, {"d LLL", "", true}},
		mapEntry{"LLLd", "d LLL", false}, mapEntry{"MMMd", "d MMM", false})
	// An available format replaces a derived pattern, but not another
	// available format.
	f(t, []add{{"d MMM", "", false}, {"MMM d", "MMMd", true}, {"d. MMM", "MMMd", true}},
		mapEntry{"MMMd", "MMM d", true})
	f(t, []add{{"MMM d", "MMMd", true}, {"d MMM", "", false}},
		mapEntry{"MMMd", "MMM d", true})
	// A derived pattern with other letters for the fields of an available format
	// is added.
	f(t, []add{{"MMM d", "MMMd", true}, {"d LLL", "", false}},
		mapEntry{"LLLd", "d LLL", false}, mapEntry{"MMMd", "MMM d", true})
	// The elements go by the first letter of their base skeletons.
	f(t, []add{{"y", "", false}, {"a", "", false}, {"H", "", false}, {"B", "", false}},
		mapEntry{"B", "B", false}, mapEntry{"H", "H", false},
		mapEntry{"a", "a", false}, mapEntry{"y", "y", false})

	var m ptnMap
	test.RequireErrContains(t, m.add("'d'", "", false), "without fields")
	test.RequireErrContains(t, m.add("1", "", false), "without fields")
}

// TestParents ensures that [parents] returns the parents of a locale in CLDR
// that tags has, ending with und.
func TestParents(t *testing.T) {
	tags := map[string]string{
		"und": "und", "en": "en", "en-001": "en-001", "en-AU": "en-AU",
		"sr": "sr", "sr-Latn": "sr-Latn", "sr-Latn-ME": "sr-Latn-ME",
		"ca-ES-valencia": "ca-ES-VALENCIA",
	}
	f := func(t *testing.T, k string, expect ...string) {
		t.Helper()
		test.RequireTrue(t, slices.Equal(expect, parents(k, tags)), "%s: %q", k,
			parents(k, tags))
	}

	f(t, "und", "und")
	f(t, "en", "en", "und")
	f(t, "en-AU", "en-AU", "en-001", "en", "und")
	f(t, "sr-Latn-ME", "sr-Latn-ME", "sr-Latn", "und")
	f(t, "ca-ES-VALENCIA", "ca-ES-VALENCIA", "und")
}
