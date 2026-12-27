package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/test"
)

// ruleSets is the type of the RuleSets of [ModelDayPeriods].
type ruleSets = map[string]map[string]ModelDayPeriodRule

// TestGenerate ensures that datetime_gen.go and zonenames_gen.go are up to date.
func TestGenerate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "datetime_gen.go")
	zones := filepath.Join(dir, "zonenames_gen.go")
	test.RequireNoErr(t, generate(path, "datetime", zones, cldrFS))

	for _, f := range [...]struct{ actual, expect string }{
		{path, "datetime/datetime_gen.go"},
		{zones, "datetime/zonenames/zonenames_gen.go"},
	} {
		actual, err := os.ReadFile(f.actual)
		test.RequireNoErr(t, err)
		expect, err := os.ReadFile("../../../" + f.expect)
		test.RequireNoErr(t, err)
		if !bytes.Equal(expect, actual) {
			t.Fatalf("%s is outdated, run go generate ./datetime", f.expect)
		}
	}
}

// names maps keys to the space-separated names, in order.
func names(keys []string, names string) map[string]string {
	m := make(map[string]string)
	for i, name := range strings.Fields(names) {
		m[keys[i]] = name
	}
	return m
}

// widths returns the abbreviated, wide, narrow and short names of keys.
func widths(keys []string, abbreviated, wide, narrow, short string) ModelWidths {
	return ModelWidths{
		Abbreviated: names(keys, abbreviated), Wide: names(keys, wide),
		Narrow: names(keys, narrow), Short: names(keys, short),
	}
}

// formats returns the patterns of the full, long, medium and short formats.
func formats(full, long, medium, short string) map[string]ModelPattern {
	return map[string]ModelPattern{
		"full": {Value: full}, "long": {Value: long},
		"medium": {Value: medium}, "short": {Value: short},
	}
}

// root returns data for the root locale und.
func root() ModelDates {
	months := widths(monthKeys(), "Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec",
		"January February March April May June July August "+
			"September October November December",
		"J F M A M J J A S O N D", "")
	days := widths(weekdays[:], "Sun Mon Tue Wed Thu Fri Sat",
		"Sunday Monday Tuesday Wednesday Thursday Friday Saturday",
		"S M T W T F S", "Su Mo Tu We Th Fr Sa")
	quarters := widths(quarterKeys[:], "Q1 Q2 Q3 Q4", "Q1 Q2 Q3 Q4", "1 2 3 4", "")
	return ModelDates{
		NumberingSystems: map[string]string{"default": "latn", "native": "latn"},
		Decimals:         map[string]string{"latn": "."},
		Months:           ModelContexts{Format: months, StandAlone: months},
		Days:             ModelContexts{Format: days, StandAlone: days},
		Quarters:         ModelContexts{Format: quarters, StandAlone: quarters},
		DayPeriods:       widths([]string{"am", "pm"}, "AM PM", "AM PM", "a p", ""),
		Eras:             widths([]string{"0", "1"}, "BC AD", "BC AD", "B A", ""),
		DateFormats:      formats("EEEE, MMMM d, y", "MMMM d, y", "MMM d, y", "M/d/yy"),
		TimeFormats:      formats("h:mm:ss a zzzz", "h:mm:ss a z", "h:mm:ss a", "h:mm a"),
		DateTimeFormats: map[string]string{
			"full": "{1} 'at' {0}", "long": "{1} 'at' {0}",
			"medium": "{1}, {0}", "short": "{1}, {0}",
		},
		AvailableFormats: map[string]string{"yMMMd": "MMM d, y", "Hm": "HH:mm"},
		AppendItems:      map[string]string{"Day": "{0} ({2}: {1})"},
		StandardDateTime: "{1} {0}",
		IntervalFormats: map[string]map[string]string{
			"yMMMd": {
				"d": "MMM d – d, y",
				"M": "MMM d – MMM d, y",
				"y": "MMM d, y – MMM d, y",
			},
			"h": {"a": "h a – h a", "h": "h – h a"},
		},
		IntervalFallback: "{0} – {1}",
		Fields:           map[string]string{"day": "Day"},
		HourFormat:       "+HH:mm;-HH:mm",
		GMTFormat:        "GMT{0}",
		UTC:              []string{"Coordinated Universal Time", "UTC"},
	}
}

// periods holds the day period rules of und and zh.
var periods = func() *ModelDayPeriods {
	var p ModelDayPeriods
	p.Supplemental.Version.CLDRVersion = "49"
	p.Supplemental.RuleSets = ruleSets{
		"und": {
			"am": {From: "00:00", Before: "12:00"},
			"pm": {From: "12:00", Before: "24:00"},
		},
		"zh": {
			"midnight":   {At: "00:00"},
			"morning1":   {From: "05:00", Before: "12:00"},
			"afternoon1": {From: "12:00", Before: "19:00"},
			"evening1":   {From: "19:00", Before: "24:00"},
			"night1":     {From: "00:00", Before: "05:00"},
		},
	}
	return &p
}()

// newTimeData returns time data from pairs of a key, such as US or fr-CA,
// and its preferred hours.
func newTimeData(keys ...string) *ModelTimeData {
	var d ModelTimeData
	d.Supplemental.TimeData = make(map[string]struct {
		Preferred string `json:"_preferred"`
	})
	for i := 0; i < len(keys); i += 2 {
		d.Supplemental.TimeData[keys[i]] = struct {
			Preferred string `json:"_preferred"`
		}{keys[i+1]}
	}
	return &d
}

// newSystems returns the numbering systems of pairs of a name and its digits,
// which are empty for algorithmic ones.
func newSystems(systems ...string) *ModelNumberingSystems {
	var m ModelNumberingSystems
	all := &m.Supplemental.NumberingSystems
	*all = make(map[string]struct {
		Digits string `json:"_digits"`
		Type   string `json:"_type"`
	})
	for i := 0; i < len(systems); i += 2 {
		s := (*all)[systems[i]]
		s.Digits, s.Type = systems[i+1], "numeric"
		if s.Digits == "" {
			s.Type = "algorithmic"
		}
		(*all)[systems[i]] = s
	}
	return &m
}

// systems holds a few numbering systems.
var systems = newSystems("latn", "0123456789", "arab", "٠١٢٣٤٥٦٧٨٩",
	"arabext", "۰۱۲۳۴۵۶۷۸۹", "hanidec", hanidec, "roman", "")

// timeData holds the hours of a few regions.
var timeData = newTimeData("US", "h", "GB", "H", "CA", "h", "fr-CA", "H")

// TestWrite ensures that [write] registers each locale and its likely region,
// writes each list of names, pattern, zone and locale once, and puts the names
// and patterns of the date and time formats first.
func TestWrite(t *testing.T) {
	var b bytes.Buffer
	dates := map[string]ModelDates{
		"und": root(),
		// en inherits everything, and en-GB has a pattern and names of its own.
		"en": {},
		"en-GB": {
			DateFormats: map[string]ModelPattern{"medium": {Value: "d MMM y"}},
			Months: ModelContexts{Format: ModelWidths{
				Abbreviated: map[string]string{"9": "Sept"},
			}},
			DayPeriods: ModelWidths{
				Abbreviated: map[string]string{"noon": "noon"},
				Narrow:      map[string]string{"noon": "n"},
			},
			IntervalFormats: map[string]map[string]string{"yMMMd": {"d": "d–d MMM y"}},
		},
		"de-CH": {
			GMTFormat:        "GMT {0}",
			UnknownCity:      "Unbekannt",
			IntervalFallback: "{0}-{1}",
		},
		"sr-Latn": {UTC: []string{"", "UTC"}},
	}
	_, _, err := write(&b, "datetime", periods, timeData, systems, dates)
	test.RequireNoErr(t, err)
	out := b.String()
	// id returns the locale index of tag in localesByID, or "" if out lacks tag.
	_, byID, _ := strings.Cut(out, "var localesByID = [...]uint16{\n")
	id := func(tag string) string {
		for line := range strings.Lines(byID) {
			if s, ok := strings.CutSuffix(line, ", // "+tag+"\n"); ok {
				return s
			}
		}
		return ""
	}
	for _, s := range [...]string{
		"und", "en", "en-US", "en-GB", "de-CH", "sr-Latn", "sr-Latn-RS",
	} {
		test.RequireTrue(t, id(s) != "", s)
	}
	test.RequireEqual(t, id("und"), id("en"))
	test.RequireEqual(t, id("en"), id("en-US"))
	test.RequireEqual(t, id("sr-Latn"), id("sr-Latn-RS"))
	test.RequireFalse(t, id("en") == id("en-GB"))
	test.RequireFalse(t, id("en") == id("de-CH"))
	// Without a locale sr-Latn-ME, the times of sr-ME have the hours of ME.
	test.RequireTrue(t, id("sr-ME") != "")
	test.RequireFalse(t, id("sr-Latn") == id("sr-ME"))
	// The root locale has no likely region.
	test.RequireEqual(t, "", id("und-US"))
	// The locales of und, en-GB, de-CH, sr-Latn and sr-ME.
	test.RequireEqual(t, 5, strings.Count(out, "date: [4]uint16"))
	// lists counts the lists in the constant name.
	lists := func(name string) int {
		_, s, _ := strings.Cut(out, "const "+name+" = ")
		s, _, _ = strings.Cut(s, "\n\n")
		return strings.Count(s, " // ")
	}
	// The date and time formats of und, 6 other time formats for hour cycles and
	// the medium date format of en-GB, then the canonical items and the available
	// formats of und but MMM d, y and HH:mm, which come before.
	test.RequireEqual(t, 8+6+1, lists("patterns"))
	test.RequireEqual(t, 16, lists("skeletonPatterns"))
	test.RequireEqual(t, 2, strings.Count(out, "prefix: \"GMT"))
	// After the empty name 0 come the names that the formats of und use,
	// the abbreviated months of en-GB and the UTC names of sr-Latn, then those
	// that only skeletons use, such as the exemplar city of Etc/Unknown, Unknown
	// in the root locale. Skeletons and entries come once each, entry 0 first.
	// en-GB has no wide name of noon.
	for _, s := range [...]string{
		"\"JanFebMarAprMayJunJulAugSepOctNovDec\" + // 1\n",
		"\"Coordinated Universal TimeUTC\" + // 34\n",
		"\"JanFebMarAprMayJunJulAugSeptOctNovDec\" + // 36\n",
		"\"UTC\" // 48\n",
		"\"JFMAMJJASOND\" + // 50\n",
		"\"Q1Q2Q3Q4\" + // 83\n",
		"\"{1} 'at' {0}{1} 'at' {0}{1}, {0}{1}, {0}\" + // 97\n",
		"\"Unbekannt\" + // 136\n",
		"\"Unknown\" + // 187\n",
		"\"noonn\" // 188\n",
		"var skeletonLocales = [...]skeletonLocale{\n" +
			"{quarters: [2][3]uint16{{83, 83, 87}, {83, 83, 87}}, unknownCity: 136}, " +
			"// de-CH\n",
		"{quarters: [2][3]uint16{{83, 83, 87}, {83, 83, 87}}, noon: 188, " +
			"unknownCity: 187}, // en-GB\n",
		"var nameOffsets = []uint16{\n0, 0,\n3,",
		"var nameWraps = []uint16{}",
		"var skeletonNameOffsets = []uint16{\n0,\n1,",
		"const firstSkeletonName = 50\n",
		"var patternWraps = []uint16{}",
		"const firstSkeletonPattern = 16\n",
		"var hourCycleTimes = [...][4][4]uint16{\n" +
			"{{9, 9, 9, 9}, {10, 10, 10, 10}, {11, 11, 11, 12}, {13, 13, 13, 14}},\n}",
		"dateTime: 97, ",
		"utc: 34, ",
		"utc: 48, ",
		"\"G\",\n",
		"\"Hm\",\n",
		"\"ahmm\",\n",
		"\"yMMMMEEEEd\",\n",
		"var entries = [...]entry{\n{0, 0, false},\n",
		"var entryLists = [...]uint16{\n0,\n",
		"// hour12Regions holds",
		// en-GB has a pattern of its own for ranges over days, and those of und
		// for the other fields.
		"\"d–d MMM y\" // 11\n",
		"var intervalEntries = [...]intervalEntry{\n" +
			"{0, [7]uint16{0, 0, 0, 0, 0, 0, 0}},\n" +
			"{1, [7]uint16{0, 0, 0, 0, 2, 3, 0}},\n" +
			"{4, [7]uint16{0, 5, 6, 7, 0, 0, 0}},\n" +
			"{4, [7]uint16{0, 5, 6, 11, 0, 0, 0}},\n}",
		"var intervalLists = [...]uint16{\n0,\n1, 2, 0, // 1\n1, 3, 0, // 4\n}",
		"{1, 8, 9}, // de-CH\n",
		"{1, 10, 9}, // en\n",
		"{4, 10, 9}, // en-GB\n",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}

// TestWriteErr ensures that [write] fails on incomplete or invalid data.
func TestWriteErr(t *testing.T) {
	f := func(t *testing.T, data map[string]ModelDates, expect string) {
		t.Helper()
		_, _, err := write(new(bytes.Buffer), "datetime",
			periods, timeData, systems, data)
		test.RequireErrContains(t, err, expect)
	}

	f(t, map[string]ModelDates{"en": {}}, "no dates of the root locale und")
	// A language subtag has at least 2 letters.
	f(t, map[string]ModelDates{"und": root(), "e": {}}, `"e"`)
	// iw parses as he.
	f(t, map[string]ModelDates{"und": root(), "he": {}, "iw": {}},
		`locales "he" and "iw" have the same tag`)
	f(t, map[string]ModelDates{"und": root(), "en": {
		NumberingSystems: map[string]string{"default": "thai"},
	}}, `en: unknown numbering system "thai"`)
	f(t, map[string]ModelDates{"und": root(), "en": {
		Decimals: map[string]string{"thai": "."},
	}}, "decimal separator of unknown numbering system thai")

	bad := root()
	delete(bad.TimeFormats, "long")
	f(t, map[string]ModelDates{"und": bad}, "und: no long time format")
	bad = root()
	bad.DateFormats["full"] = ModelPattern{Value: "EEEE 'd"}
	f(t, map[string]ModelDates{"und": bad},
		`und: full date format "EEEE 'd": invalid pattern: unterminated quote`)
	bad = root()
	bad.DateFormats["short"] = ModelPattern{Value: "Q/yy"}
	f(t, map[string]ModelDates{"und": bad},
		`und: short date format "Q/yy": unsupported: field Q`)
	bad = root()
	bad.Months.StandAlone.Narrow = names(monthKeys(), "J")
	f(t, map[string]ModelDates{"und": bad}, "und: no months 2")
	bad = root()
	bad.Days.Format.Short = nil
	f(t, map[string]ModelDates{"und": bad}, "und: no weekdays sun")
	bad = root()
	bad.Quarters.StandAlone.Wide = names(quarterKeys[:], "Q1")
	f(t, map[string]ModelDates{"und": bad}, "und: no quarters 2")
	bad = root()
	bad.TimeFormats["short"] = ModelPattern{Value: "h:mm b"}
	f(t, map[string]ModelDates{"und": bad},
		`und: short time format "h:mm b": unsupported: field b`)
	bad = root()
	delete(bad.DateTimeFormats, "medium")
	f(t, map[string]ModelDates{"und": bad}, "und: no date-time formats medium")
	bad = root()
	bad.Decimals = map[string]string{"arab": "\u066b"}
	f(t, map[string]ModelDates{"und": bad}, "no decimal separators of latn")

	bad = root()
	bad.DateFormats["short"] = ModelPattern{Value: "d/M/yy", Numbers: "hebr"}
	f(t, map[string]ModelDates{"und": bad},
		`und: short date format: unsupported: numbering systems "hebr"`)
	bad = root()
	bad.DateFormats["short"] = ModelPattern{Value: "d/M/yy", Numbers: "M=romanlow"}
	bad.DateFormats["medium"] = ModelPattern{Value: "d.MM.y"}
	f(t, map[string]ModelDates{"und": bad},
		"und: unsupported: numeric months in two numbering systems")

	bad = root()
	bad.UTC = []string{"UTC"}
	f(t, map[string]ModelDates{"und": bad}, `und: UTC names ["UTC"] aren't a pair`)

	bad = root()
	bad.AvailableFormats = map[string]string{"''": "'at'"}
	f(t, map[string]ModelDates{"und": bad},
		`und: available format '': invalid pattern: pattern "'at'" without fields`)

	bad = root()
	bad.IntervalFormats = map[string]map[string]string{"yMd": {"s": "s–s"}}
	f(t, map[string]ModelDates{"und": bad}, "und: interval format yMd: unknown field s")
	bad = root()
	bad.IntervalFormats = map[string]map[string]string{"y-M": {"y": "y–y"}}
	f(t, map[string]ModelDates{"und": bad}, "und: interval format y-M: invalid skeleton")
	bad = root()
	bad.IntervalFormats = map[string]map[string]string{"Md": {"d": "M/ddd – ddd"}}
	f(t, map[string]ModelDates{"und": bad},
		`und: interval format Md of d "M/ddd – ddd": unsupported: field ddd`)
	bad = root()
	bad.IntervalFormats = map[string]map[string]string{"h": {"h": "h – h 'h"}}
	f(t, map[string]ModelDates{"und": bad},
		`und: interval format h of h "h – h 'h": invalid pattern: unterminated quote`)
	for _, p := range [...]string{"{0}", "{0} – {1} – {1}", "{0} 'à' {1}"} {
		bad = root()
		bad.IntervalFallback = p
		f(t, map[string]ModelDates{"und": bad},
			"und: unsupported: interval fallback "+strconv.Quote(p))
	}
	bad = root()
	bad.StandardDateTime = "{1} 'at' {0}"
	f(t, map[string]ModelDates{"und": bad},
		`und: unsupported: standard date-time format "{1} 'at' {0}"`)

	bad = root()
	bad.GMTFormat = "GMT"
	f(t, map[string]ModelDates{"und": bad}, `und: invalid gmtFormat "GMT"`)
	bad = root()
	bad.HourFormat = "+HH:mm"
	f(t, map[string]ModelDates{"und": bad}, `und: invalid hourFormat "+HH:mm"`)

	_, _, err := write(new(bytes.Buffer), "datetime",
		periods, newTimeData("US", "k"), systems, map[string]ModelDates{"und": root()})
	test.RequireErrContains(t, err, `unsupported: preferred hours "k" of US`)
	_, _, err = write(new(bytes.Buffer), "datetime", periods, timeData,
		newSystems("latn", "0123456789", "arab", "٠١٢٣٤٥٦٧٨"),
		map[string]ModelDates{"und": root()})
	test.RequireErrContains(t, err,
		`numbering system arab: digits "٠١٢٣٤٥٦٧٨" aren't 10 consecutive code points`)
}

// TestHour12Regions ensures that [hour12Regions] returns the regions that prefer
// the hours 1 to 12, and the languages that prefer other hours than their region.
func TestHour12Regions(t *testing.T) {
	keys, err := hour12Regions(newTimeData(
		"US", "h", "GB", "H", "CA", "h", "fr-CA", "H", "en-CA", "h",
		"001", "H", "en-001", "h", "de-AT", "H", "ar-EG", "h"))
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t,
		[]string{"CA", "US", "ar-EG", "en-001", "fr-CA"},
		keys)

	f := func(t *testing.T, d *ModelTimeData, expect string) {
		t.Helper()
		_, err := hour12Regions(d)
		test.RequireErrContains(t, err, expect)
	}
	f(t, newTimeData("US", "K"), `unsupported: preferred hours "K" of US`)
	f(t, newTimeData("US", "h", "-US", "H"), "unsupported: time data of -US")
	f(t, newTimeData("US", "h", "sr-Latn-RS", "H"),
		"unsupported: time data of sr-Latn-RS")
	f(t, newTimeData("GB", "H"), "no regions with the hours 1 to 12")
}

// TestResolve ensures that [resolve] gives each locale the data that it inherits
// from its parents in CLDR.
func TestResolve(t *testing.T) {
	und := root()
	resolved := resolve(map[string]ModelDates{
		"und": und,
		"en": {Months: ModelContexts{Format: ModelWidths{
			Wide: map[string]string{"1": "Jan."},
		}}},
		"en-001": {DateFormats: map[string]ModelPattern{"short": {Value: "dd/MM/y"}}},
		// en-AU inherits from en-001, and en-Latn-GB from en, as en-Latn isn't there.
		"en-AU":      {HourFormat: "+HH.mm;-HH.mm"},
		"en-Latn-GB": {GMTFormat: "UTC{0}"},
		// The parent of sr-Latn is und.
		"sr": {
			NumberingSystems: map[string]string{"default": "arab"},
			UTC:              []string{"", "UTC"},
		},
		"sr-Latn": {},
	}, map[string]string{
		"und": "und", "en": "en", "en-001": "en-001", "en-AU": "en-AU",
		"en-Latn-GB": "en-Latn-GB", "sr": "sr", "sr-Latn": "sr-Latn",
	})
	au := resolved["en-AU"]
	test.RequireEqual(t, "+HH.mm;-HH.mm", au.HourFormat)
	test.RequireEqual(t, "dd/MM/y", au.DateFormats["short"].Value)
	test.RequireEqual(t, und.DateFormats["long"], au.DateFormats["long"])
	test.RequireEqual(t, "Jan.", au.Months.Format.Wide["1"])
	test.RequireEqual(t, "February", au.Months.Format.Wide["2"])
	test.RequireEqual(t, "Jan", au.Months.Format.Abbreviated["1"])
	test.RequireEqual(t, und.GMTFormat, au.GMTFormat)
	gb := resolved["en-Latn-GB"]
	test.RequireEqual(t, "UTC{0}", gb.GMTFormat)
	test.RequireEqual(t, "Jan.", gb.Months.Format.Wide["1"])
	test.RequireEqual(t, und.DateFormats["short"], gb.DateFormats["short"])
	test.RequireEqual(t, "arab", resolved["sr"].NumberingSystems["default"])
	test.RequireEqual(t, "latn", resolved["sr"].NumberingSystems["native"])
	test.RequireEqual(t, "latn", resolved["sr-Latn"].NumberingSystems["default"])
	// UTC names are inherited as a pair.
	test.RequireDeepEqual(t, und.UTC, au.UTC)
	test.RequireDeepEqual(t, []string{"", "UTC"}, resolved["sr"].UTC)
	test.RequireDeepEqual(t, und.UTC, resolved["sr-Latn"].UTC)
	// The root locale keeps its own maps.
	test.RequireEqual(t, "January", resolved["und"].Months.Format.Wide["1"])
}

// TestIntervalsOf ensures that [intervalsOf] keeps the first pattern of a field
// in the ASCII order of the keys, so B wins over a and H over h.
func TestIntervalsOf(t *testing.T) {
	m, err := intervalsOf(map[string]map[string]string{
		"Bh": {"a": "h a – h a", "B": "h B – h B", "h": "h – h B"},
		"Hm": {"h": "h:mm – h:mm", "H": "HH:mm – HH:mm", "m": "HH:mm – HH:mm"},
	})
	test.RequireNoErr(t, err)
	test.RequireEqual(t, intervalPatterns{4: "h B – h B", 5: "h – h B"}, m["Bh"])
	test.RequireEqual(t,
		intervalPatterns{5: "HH:mm – HH:mm", 6: "HH:mm – HH:mm"},
		m["Hm"])

	_, err = intervalsOf(map[string]map[string]string{"yMd": {"yy": "y–y"}})
	test.RequireErrContains(t, err, "interval format yMd: unknown field yy")
}

// TestInheritIntervals ensures that [inheritIntervals] adds the patterns of
// the parent by skeleton and field, without changing the parent.
func TestInheritIntervals(t *testing.T) {
	parent := map[string]intervalPatterns{
		"yMd": {2: "M/d – M/d/y", 3: "d – d/M/y"},
		"Hm":  {5: "HH:mm – HH:mm"},
	}
	m := map[string]intervalPatterns{"yMd": {3: "M/d – d/y"}}
	inheritIntervals(&m, parent)
	test.RequireDeepEqual(t, map[string]intervalPatterns{
		"yMd": {2: "M/d – M/d/y", 3: "M/d – d/y"},
		"Hm":  {5: "HH:mm – HH:mm"},
	}, m)
	test.RequireEqual(t, "d – d/M/y", parent["yMd"][3])

	m = nil
	inheritIntervals(&m, parent)
	test.RequireDeepEqual(t, parent, m)
}

// TestCasingOf ensures that [casingOf] takes the context transforms of names
// from the nearest locale with transforms of its own, as ICU does, resolved
// for its usages only, and fails on usages that package datetime doesn't support.
func TestCasingOf(t *testing.T) {
	const tc = "titlecase-firstword"
	pt := gen.ModelTransforms{
		"day-format-except-narrow":       {"uiListOrMenu": tc, "stand-alone": tc},
		"month-standalone-except-narrow": {"stand-alone": tc},
	}
	ptPT := gen.ModelTransforms{"languages": {"uiListOrMenu": "no-change"}}
	ptBR := gen.ModelTransforms{"day-format-except-narrow": {"stand-alone": "no-change"}}
	own := map[string]ModelDates{
		"pt": {ContextTransforms: pt}, "pt-PT": {ContextTransforms: ptPT},
		"pt-BR": {ContextTransforms: ptBR},
	}
	resolved := map[string]ModelDates{
		"pt":    {ContextTransforms: pt},
		"pt-PT": {ContextTransforms: ptPT.Inherit(pt)},
		"pt-BR": {ContextTransforms: ptBR.Inherit(pt)},
	}
	tags := map[string]string{}
	for _, k := range []string{"und", "pt", "pt-PT", "pt-AO", "pt-BR", "fr"} {
		tags[k] = k
	}
	f := func(t *testing.T, k string, expect int) {
		t.Helper()
		bits, err := casingOf(k, own, resolved, tags)
		test.RequireNoErr(t, err)
		test.RequireEqual(t, expect, bits, "%s", k)
	}
	f(t, "pt", 0b11_1000_0000)
	// pt-PT has transforms of its own, though none of names, and pt-AO takes them.
	f(t, "pt-PT", 0)
	f(t, "pt-AO", 0)
	f(t, "pt-BR", 0b1_0000_0000)
	f(t, "fr", 0)

	own["pt"] = ModelDates{ContextTransforms: gen.ModelTransforms{"zone-long": {}}}
	_, err := casingOf("pt", own, resolved, tags)
	test.RequireErrContains(t, err, "unsupported: context transforms of zone-long")
}

// TestUnmarshalPattern ensures that a [ModelPattern] decodes from a string
// and from an object with numbering systems.
func TestUnmarshalPattern(t *testing.T) {
	var p map[string]ModelPattern
	test.RequireNoErr(t, json.Unmarshal([]byte(
		`{"a": "d/M/y", "b": {"_value": "d/M/yy", "_numbers": "M=romanlow"}}`), &p))
	test.RequireEqual(t, ModelPattern{Value: "d/M/y"}, p["a"])
	test.RequireEqual(t, ModelPattern{Value: "d/M/yy", Numbers: "M=romanlow"}, p["b"])
	test.RequireErr(t, json.Unmarshal([]byte(`{"a": 1}`), &p))
}

// TestFieldsOf ensures that [fieldsOf] returns the fields of a pattern
// outside its quoted text.
func TestFieldsOf(t *testing.T) {
	f := func(t *testing.T, pattern string, expect ...field) {
		t.Helper()
		actual, err := fieldsOf(pattern)
		test.RequireNoErr(t, err, "%q", pattern)
		test.RequireDeepEqual(t, expect, actual, "%q", pattern)
	}

	f(t, "")
	f(t, "y-MM-dd", field{'y', 1}, field{'M', 2}, field{'d', 2})
	f(t, "EEEE, d. MMMM y", field{'E', 4}, field{'d', 1}, field{'M', 4}, field{'y', 1})
	f(t, "d 'de' MMMM", field{'d', 1}, field{'M', 4})
	f(t, "h 'o''clock' a", field{'h', 1}, field{'a', 1})
	f(t, "''h''", field{'h', 1})
	f(t, "Bh:mm:ss [zzzz]",
		field{'B', 1}, field{'h', 1}, field{'m', 2}, field{'s', 2}, field{'z', 4})

	_, err := fieldsOf("h 'o''clock")
	test.RequireErrContains(t, err, "unterminated quote")
}

// TestLocaleDataNames ensures that [localeData.names] returns the lists of names
// that appendField of package datetime takes for fields.
func TestLocaleDataNames(t *testing.T) {
	var l localeData
	f := func(t *testing.T, c byte, n int, expect *int) {
		t.Helper()
		test.RequireTrue(t, l.names(field{c, n}) == expect, "%c%d", c, n)
	}

	f(t, 'G', 1, &l.eras[abbreviated])
	f(t, 'G', 4, &l.eras[wide])
	f(t, 'G', 5, &l.eras[narrow])
	f(t, 'M', 2, nil)
	f(t, 'M', 3, &l.months[0][abbreviated])
	f(t, 'L', 4, &l.months[1][wide])
	f(t, 'E', 6, &l.weekdays[0][short])
	f(t, 'e', 3, &l.weekdays[0][abbreviated])
	f(t, 'c', 4, &l.weekdays[1][wide])
	f(t, 'a', 1, &l.dayPeriods[abbreviated])
	f(t, 'B', 5, &l.flexibleDayPeriods[narrow])
	f(t, 'B', 6, &l.flexibleDayPeriods[3])
	f(t, 'z', 4, &l.utc)
	f(t, 'y', 4, nil)
	f(t, 'O', 4, nil)
}

// TestCheckPattern ensures that [checkPattern] accepts the fields that Date
// and Time of package datetime support and fails on the others.
func TestCheckPattern(t *testing.T) {
	const supported = "G GGGG GGGGG y yy yyyy yyyyyyyyyy u r M MM MMM MMMM MMMMM " +
		"MMMMMM L LL LLL LLLL LLLLL d dd D DDDD F FF g E EEE EEEE EEEEE EEEEEE " +
		"eee eeeeee ccc cccccc a aaaa aaaaa B BBBB BBBBB BBBBBB h hh hhh H HH " +
		"K KK k kk m mm s ss S SSS SSSSSSSSSSSSS A z zzzz Z ZZZZ ZZZZZ O OOOO " +
		"v vvvv X XXXXX x xxxxx"
	for s := range strings.FieldsSeq(supported) {
		_, err := checkPattern(s)
		test.RequireNoErr(t, err, s)
	}
	// Only the formats of skeletons and patterns may have quarters, weeks,
	// numeric days of the week, b and V.
	const unsupported = "GGGGGG yyyyyyyyyyy LLLLLLLLLLL ddd EEEEEEE e ee c cc " +
		"aaaaaa b BBBBBBB SSSSSSSSSSSSSS zzzzz ZZZZZZ OO vv XXXXXX Y U Q q w W V C"
	for s := range strings.FieldsSeq(unsupported) {
		_, err := checkPattern("'x' " + s)
		test.RequireErrContains(t, err, "unsupported: field "+s)
	}
}

// TestFlexibleDayPeriods ensures that [flexibleDayPeriods] names the day periods
// of the hours and noon by the rules of the locale or its nearest parent.
func TestFlexibleDayPeriods(t *testing.T) {
	names := map[string]string{
		"am": "AM", "pm": "PM", "midnight": "MN", "noon": "NN",
		"morning1": "M", "afternoon1": "A", "night1": "N",
	}
	periods, err := flexibleDayPeriods("zh-Hant", names, periods.Supplemental.RuleSets)
	test.RequireNoErr(t, err)
	// zh-Hant takes the rules of zh, without midnight or noon. evening1 has no name.
	test.RequireEqual(t,
		"N N N N N M M M M M M M A A A A A A A PM PM PM PM PM A",
		strings.Join(periods, " "))

	// A locale without rules of its own or of its parents takes those of und.
	periods, err = flexibleDayPeriods("en", names, ruleSets{
		"und": {
			"pm":     {From: "12:00", Before: "22:00"},
			"night1": {From: "22:00", Before: "05:00"},
			"am":     {From: "05:00", Before: "12:00"},
			"noon":   {At: "12:00"},
		},
	})
	test.RequireNoErr(t, err)
	test.RequireEqual(t,
		"N N N N N AM AM AM AM AM AM AM PM PM PM PM PM PM PM PM PM PM N N NN",
		strings.Join(periods, " "))

	// A period may last all day.
	periods, err = flexibleDayPeriods("en", names, ruleSets{
		"en": {"night1": {From: "00:00", Before: "24:00"}},
	})
	test.RequireNoErr(t, err)
	test.RequireEqual(t, strings.Repeat("N ", 24)+"N", strings.Join(periods, " "))
}

// TestFlexibleDayPeriodsErr ensures that [flexibleDayPeriods] fails on rules
// that it doesn't support or that don't cover each hour once.
func TestFlexibleDayPeriodsErr(t *testing.T) {
	f := func(t *testing.T, rules map[string]ModelDayPeriodRule, expect string) {
		t.Helper()
		_, err := flexibleDayPeriods("en", map[string]string{"am": "AM", "pm": "PM"},
			ruleSets{"en": rules})
		test.RequireErrContains(t, err, expect)
	}
	am := ModelDayPeriodRule{From: "00:00", Before: "12:00"}
	pm := ModelDayPeriodRule{From: "12:00", Before: "24:00"}

	_, err := flexibleDayPeriods("en", nil, nil)
	test.RequireErrContains(t, err, "no rules of day periods")
	// Neither night1 nor am has a name.
	_, err = flexibleDayPeriods("zh", map[string]string{"pm": "PM"},
		periods.Supplemental.RuleSets)
	test.RequireErrContains(t, err, "no name of day period night1 or am")
	f(t, map[string]ModelDayPeriodRule{"am": am, "pm": pm, "noon": {At: "13:00"}},
		"unsupported: day period noon at 13:00")
	f(t, map[string]ModelDayPeriodRule{"am": am}, "no day period at 12:00")
	f(t, map[string]ModelDayPeriodRule{
		"am": am, "pm": pm, "night1": {From: "22:00", Before: "02:00"},
	}, "day periods overlap at 0:00")
	f(t, map[string]ModelDayPeriodRule{"am": am, "pm": {From: "12:00", Before: "12:00"}},
		"day period pm from 12:00 before 12:00")
	f(t, map[string]ModelDayPeriodRule{"am": {From: "00:00", Before: "12:30"}, "pm": pm},
		`day period am: unsupported: time "12:30" not on the hour`)
	for _, s := range [...]string{"", "12", "1:00", "25:00", "x:00"} {
		f(t, map[string]ModelDayPeriodRule{"am": {From: s, Before: "12:00"}, "pm": pm},
			"day period am: invalid time "+strconv.Quote(s))
	}
}

// TestZoneOf ensures that [zoneOf] splits a localized GMT format into the text
// around the offset and the formats of positive and negative offsets.
func TestZoneOf(t *testing.T) {
	f := func(t *testing.T, gmtFormat, hourFormat string, expect zone) {
		t.Helper()
		actual, err := zoneOf(gmtFormat, hourFormat)
		test.RequireNoErr(t, err, "%q %q", gmtFormat, hourFormat)
		test.RequireEqual(t, expect, actual, "%q %q", gmtFormat, hourFormat)
	}

	f(t, "GMT{0}", "+HH:mm;-HH:mm", zone{
		prefix: "GMT",
		pos:    offsetFormat{"+", ":", ""}, neg: offsetFormat{"-", ":", ""},
	})
	f(t, "{0} GMT", "+H.mm;\u2212H.mm", zone{
		suffix: " GMT",
		pos:    offsetFormat{"+", ".", ""}, neg: offsetFormat{"\u2212", ".", ""},
	})
	f(t, "UTC{0}", "+HHmm;-HHmm", zone{
		prefix: "UTC",
		pos:    offsetFormat{"+", "", ""}, neg: offsetFormat{"-", "", ""},
	})
	f(t, "GMT{0}\u200e", "\u200e+HH:mm;-HH:mm\u200e", zone{
		prefix: "GMT", suffix: "\u200e",
		pos: offsetFormat{"\u200e+", ":", ""}, neg: offsetFormat{"-", ":", "\u200e"},
	})
}

// TestZoneOfErr ensures that [zoneOf] fails on an invalid or unsupported
// localized GMT format.
func TestZoneOfErr(t *testing.T) {
	f := func(t *testing.T, gmtFormat, hourFormat, expect string) {
		t.Helper()
		_, err := zoneOf(gmtFormat, hourFormat)
		test.RequireErrContains(t, err, expect, "%q %q", gmtFormat, hourFormat)
	}

	f(t, "GMT", "+HH:mm;-HH:mm", `invalid gmtFormat "GMT"`)
	f(t, "{0}GMT{0}", "+HH:mm;-HH:mm", `invalid gmtFormat "{0}GMT{0}"`)
	f(t, "GMT{0}", "+HH:mm", `invalid hourFormat "+HH:mm"`)
	f(t, "GMT{0}", "+HH;-HH", `no hours before the minutes in "+HH"`)
	f(t, "GMT{0}", "+mm:HH;-HH:mm", `no hours before the minutes in "+mm:HH"`)
	f(t, "GMT{0}", "+HH:mm;-HH'h'mm", `unsupported: '\'' in "-HH'h'mm"`)
	f(t, "GMT{0}", "+HH:mmZ;-HH:mm", `unsupported: 'Z' in "+HH:mmZ"`)
}

// TestGenerateErrData ensures that [generate] fails on a missing or malformed file.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		dir := t.TempDir()
		err := generate(filepath.Join(dir, "datetime_gen.go"), "datetime",
			filepath.Join(dir, "zonenames_gen.go"), fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	periods := file("{}")
	timeData := file(`{"supplemental": {"timeData": {"US": {"_preferred": "h"}}}}`)
	systems := file(`{"supplemental": {"numberingSystems": {}}}`)

	f(t, fstest.MapFS{}, "open dayPeriods.json")
	f(t, fstest.MapFS{"dayPeriods.json": file("{")}, "dayPeriods.json: unexpected end")
	f(t, fstest.MapFS{"dayPeriods.json": periods}, "open timeData.json")
	f(t, fstest.MapFS{"dayPeriods.json": periods, "timeData.json": file("{")},
		"timeData.json: unexpected end")
	f(t, fstest.MapFS{"dayPeriods.json": periods, "timeData.json": timeData},
		"open numberingSystems.json")
	f(t, fstest.MapFS{
		"dayPeriods.json": periods, "timeData.json": timeData,
		"numberingSystems.json": file("{"),
	}, "numberingSystems.json: unexpected end")
	f(t, fstest.MapFS{
		"dayPeriods.json": periods, "timeData.json": timeData,
		"numberingSystems.json": systems,
	}, "open dates.json")
	f(t, fstest.MapFS{
		"dayPeriods.json": periods, "timeData.json": timeData,
		"numberingSystems.json": systems, "dates.json": file("{"),
	}, "dates.json: unexpected end")
	fsys := fstest.MapFS{
		"dayPeriods.json": periods, "timeData.json": timeData,
		"numberingSystems.json": systems, "dates.json": file("{}"),
	}
	f(t, fsys, "open zones.json")
	fsys["zones.json"] = file("{")
	f(t, fsys, "zones.json: unexpected end")
	fsys["zones.json"] = file(`{"und": {}}`)
	f(t, fsys, "zone names of und without dates")
	fsys["zones.json"] = file("{}")
	f(t, fsys, "no dates of the root locale und")

	dates, err := json.Marshal(map[string]ModelDates{"und": root()})
	test.RequireNoErr(t, err)
	fsys = fstest.MapFS{"dates.json": file(string(dates)), "zones.json": file("{}")}
	for _, name := range [...]string{
		"dayPeriods.json", "timeData.json", "numberingSystems.json",
	} {
		data, err := fs.ReadFile(cldrFS, name)
		test.RequireNoErr(t, err)
		fsys[name] = file(string(data))
	}
	f(t, fsys, "open weekData.json")
	fsys["weekData.json"] = file("{")
	f(t, fsys, "weekData.json: unexpected end")
	fsys["weekData.json"] = file("{}")
	f(t, fsys, "no firstDay of 001")
	fsys["weekData.json"] = file(`{"supplemental": {"weekData": {` +
		`"firstDay": {"001": "mon"}, "minDays": {"001": "1"},` +
		`"weekendStart": {"001": "sat"}, "weekendEnd": {"001": "sun"}}}}`)
	f(t, fsys, "open region.xml")
	fsys["region.xml"] = file("<")
	f(t, fsys, "region.xml: XML syntax error")
	fsys["region.xml"] = file("<supplementalData/>")
	f(t, fsys, "no regular regions")
	fsys["region.xml"] = file(`<supplementalData><idValidity>` +
		`<id type="region" idStatus="regular">US</id></idValidity></supplementalData>`)
	for _, x := range [...]struct{ name, data string }{
		{"timezone.json", `{"keyword": {"u": {"tz": {` + testZones.keys + `}}}}`},
		{"metaZones.json", `{"supplemental": {"metaZones": {` +
			`"metazoneInfo": {"timezone": {` + testZones.usages + `}},` +
			`"metazones": [` + testZones.goldens + `]}}}`},
		{"primaryZones.json", `{"supplemental": {` +
			`"primaryZones": {"DE": "Europe/Zurich"}}}`},
	} {
		f(t, fsys, "open "+x.name)
		fsys[x.name] = file("{")
		f(t, fsys, x.name+": unexpected end")
		fsys[x.name] = file(x.data)
	}
	f(t, fsys, "primary zone Europe/Zurich of DE isn't in the region")
	fsys["primaryZones.json"] = file(`{}`)
	f(t, fsys, "no zone names of the root locale und")
	fsys["zones.json"] = file(`{"und": {"regionFormat": "{0}",` +
		`"fallbackFormat": "{1} ({0})"}}`)
	setAbsentNames(t, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "datetime_gen.go")
	zones := filepath.Join(dir, "zonenames_gen.go")
	test.RequireNoErr(t, generate(path, "datetime", zones, fsys))
	out, err := os.ReadFile(zones)
	test.RequireNoErr(t, err)
	test.RequireTrue(t, bytes.Contains(out, []byte("// Europe/Dublin Irish\n")))
}
