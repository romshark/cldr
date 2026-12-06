package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/test"
)

// ruleSets is the type of the RuleSets of [ModelDayPeriods].
type ruleSets = map[string]map[string]ModelDayPeriodRule

// TestGenerate ensures that datetime_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "datetime_gen.go")
	test.RequireNoErr(t, generate(path, "datetime", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../datetime/datetime_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("datetime/datetime_gen.go is outdated, run go generate ./datetime")
	}
}

// months returns the names of the months by their keys, 1 to 12.
func months(names string) map[string]string {
	m := make(map[string]string)
	for i, name := range strings.Fields(names) {
		m[strconv.Itoa(i+1)] = name
	}
	return m
}

// days returns the names of the weekdays by their keys, sun to sat.
func days(names string) map[string]string {
	m := make(map[string]string)
	for i, name := range strings.Fields(names) {
		m[weekdays[i]] = name
	}
	return m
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
	return ModelDates{
		Digits: "0123456789",
		Months: ModelNames{
			Abbreviated: months("Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec"),
			Wide: months("January February March April May June July August " +
				"September October November December"),
		},
		Days: ModelNames{
			Wide: days("Sunday Monday Tuesday Wednesday Thursday Friday Saturday"),
		},
		DayPeriods:  map[string]string{"am": "AM", "pm": "PM"},
		DateFormats: formats("EEEE, MMMM d, y", "MMMM d, y", "MMM d, y", "M/d/yy"),
		TimeFormats: formats("h:mm:ss a zzzz", "h:mm:ss a z", "h:mm:ss a", "h:mm a"),
		HourFormat:  "+HH:mm;-HH:mm",
		GMTFormat:   "GMT{0}",
		UTC:         []string{"Coordinated Universal Time", "UTC"},
	}
}

// periods holds the rules of the day periods of und and zh.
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

// TestWrite ensures that [write] registers each locale and its likely region,
// and lists each list of names, pattern, zone and locale once.
func TestWrite(t *testing.T) {
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "datetime", periods, map[string]ModelDates{
		"und": root(),
		// en inherits everything, and en-GB has a pattern and a name of its own.
		"en": {},
		"en-GB": {
			DateFormats: map[string]ModelPattern{"medium": {Value: "d MMM y"}},
			Months:      ModelNames{Abbreviated: map[string]string{"9": "Sept"}},
		},
		"de-CH":   {GMTFormat: "GMT {0}"},
		"sr-Latn": {UTC: []string{"", "UTC"}},
	}))
	out := b.String()
	// id returns the index of the locale of tag in localesByID, or "" if out lacks tag.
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
	// The root locale has no likely region.
	test.RequireEqual(t, "", id("und-US"))
	// The locales of und, en-GB, de-CH and sr-Latn.
	test.RequireEqual(t, 4, strings.Count(out, "date: [4]uint16"))
	// The patterns of und and the medium date format of en-GB.
	patterns := out[strings.Index(out, "var patterns"):strings.Index(out, "var zones")]
	test.RequireEqual(t, 9, strings.Count(patterns, ",\n"))
	test.RequireEqual(t, 2, strings.Count(out, "prefix: \"GMT"))
	// After the empty name 0, the names of und, then the abbreviated months of en-GB
	// and the UTC names of sr-Latn.
	for _, s := range [...]string{
		"\"JanFebMarAprMayJunJulAugSepOctNovDec\" + // 13\n",
		"\"AMPM\" + // 32\n",
		"\"Coordinated Universal TimeUTC\" + // 34\n",
		"\"JanFebMarAprMayJunJulAugSeptOctNovDec\" + // 36\n",
		"\"UTC\" // 48\n",
		"var nameOffsets = [...]uint16{\n0, 0,\n7,",
		"const nameWrap = ",
		"utc: 34, ",
		"utc: 48, ",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}

// TestWriteErr ensures that [write] fails on incomplete or invalid data.
func TestWriteErr(t *testing.T) {
	f := func(t *testing.T, data map[string]ModelDates, expect string) {
		t.Helper()
		err := write(new(bytes.Buffer), "datetime", periods, data)
		test.RequireErrContains(t, err, expect)
	}

	f(t, map[string]ModelDates{"en": {}}, "no dates of the root locale und")
	// A language subtag has at least 2 letters.
	f(t, map[string]ModelDates{"und": root(), "e": {}}, `"e"`)
	// iw parses as he.
	f(t, map[string]ModelDates{"und": root(), "he": {}, "iw": {}},
		`locales "he" and "iw" have the same tag`)
	f(t, map[string]ModelDates{"und": root(), "en": {Digits: "012345678"}},
		`en: digits "012345678" aren't 10 consecutive code points`)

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
	bad.Months.Wide = months("January")
	f(t, map[string]ModelDates{"und": bad}, "und: no name 2 of months")
	bad = root()
	bad.DateFormats["long"] = ModelPattern{Value: "EEE, MMMM d, y"}
	f(t, map[string]ModelDates{"und": bad}, "und: no name sun of weekdaysAbbr")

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
	bad.GMTFormat = "GMT"
	f(t, map[string]ModelDates{"und": bad}, `und: invalid gmtFormat "GMT"`)
	bad = root()
	bad.HourFormat = "+HH:mm"
	f(t, map[string]ModelDates{"und": bad}, `und: invalid hourFormat "+HH:mm"`)
}

// TestResolve ensures that [resolve] gives each locale the data that it inherits
// through truncation.
func TestResolve(t *testing.T) {
	und := root()
	resolved, err := resolve(map[string]ModelDates{
		"und": und,
		"en":  {Months: ModelNames{Wide: map[string]string{"1": "Jan."}}},
		// en-Latn-GB inherits from en, as en-Latn isn't there.
		"en-Latn-GB": {HourFormat: "+HH.mm;-HH.mm"},
		"de":         {Digits: "٠١٢٣٤٥٦٧٨٩", UTC: []string{"", "UTC"}},
	})
	test.RequireNoErr(t, err)
	gb := resolved["en-Latn-GB"]
	test.RequireEqual(t, "+HH.mm;-HH.mm", gb.HourFormat)
	test.RequireEqual(t, "Jan.", gb.Months.Wide["1"])
	test.RequireEqual(t, "February", gb.Months.Wide["2"])
	test.RequireEqual(t, "Jan", gb.Months.Abbreviated["1"])
	test.RequireEqual(t, und.GMTFormat, gb.GMTFormat)
	test.RequireEqual(t, und.Digits, gb.Digits)
	test.RequireEqual(t, "٠١٢٣٤٥٦٧٨٩", resolved["de"].Digits)
	test.RequireEqual(t, und.TimeFormats["short"], resolved["de"].TimeFormats["short"])
	// UTC names are inherited as a pair, so de has no long name.
	test.RequireDeepEqual(t, und.UTC, gb.UTC)
	test.RequireDeepEqual(t, []string{"", "UTC"}, resolved["de"].UTC)
	// The root locale keeps its own maps.
	test.RequireEqual(t, "January", resolved["und"].Months.Wide["1"])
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

// TestListOf ensures that [listOf] returns the list of names of each supported
// field and fails on the others.
func TestListOf(t *testing.T) {
	for f, expect := range map[field]string{
		{'G', 1}: "eras", {'G', 3}: "eras",
		{'y', 1}: "", {'y', 2}: "", {'d', 2}: "", {'h', 1}: "", {'H', 2}: "",
		{'m', 1}: "", {'s', 2}: "", {'z', 1}: "utc", {'z', 4}: "utc",
		{'M', 1}: "", {'M', 2}: "", {'M', 3}: "monthsAbbr", {'M', 4}: "months",
		{'E', 1}: "weekdaysAbbr", {'E', 3}: "weekdaysAbbr", {'E', 4}: "weekdays",
		{'c', 4}: "weekdaysStandAlone",
		{'a', 1}: "dayPeriods", {'B', 1}: "flexibleDayPeriods",
	} {
		actual, err := listOf(f)
		test.RequireNoErr(t, err, "%c%d", f.letter, f.count)
		test.RequireEqual(t, expect, actual, "%c%d", f.letter, f.count)
	}
	const unsupported = "GGGG yyyy MMMMM L ddd EEEEE c aaaa b BBBB K k hhh S zzzzz " +
		"v Z O Q w e"
	for s := range strings.FieldsSeq(unsupported) {
		_, err := listOf(field{s[0], len(s)})
		test.RequireErrContains(t, err, "unsupported: field "+s)
	}
}

// TestFlexibleDayPeriods ensures that [flexibleDayPeriods] names the day period
// of each hour by the rules of the locale or of its nearest parent.
func TestFlexibleDayPeriods(t *testing.T) {
	names := map[string]string{
		"am": "AM", "pm": "PM", "midnight": "MN",
		"morning1": "M", "afternoon1": "A", "night1": "N",
	}
	periods, err := flexibleDayPeriods("zh-Hant", names, periods.Supplemental.RuleSets)
	test.RequireNoErr(t, err)
	// zh-Hant takes the rules of zh, without midnight. evening1 has no name.
	test.RequireEqual(t, "N N N N N M M M M M M M A A A A A A A PM PM PM PM PM",
		strings.Join(periods, " "))

	// A locale without rules of its own or of its parents takes those of und.
	periods, err = flexibleDayPeriods("en", names, ruleSets{
		"und": {
			"pm":     {From: "12:00", Before: "22:00"},
			"night1": {From: "22:00", Before: "05:00"},
			"am":     {From: "05:00", Before: "12:00"},
		},
	})
	test.RequireNoErr(t, err)
	test.RequireEqual(t,
		"N N N N N AM AM AM AM AM AM AM PM PM PM PM PM PM PM PM PM PM N N",
		strings.Join(periods, " "))

	// A period may last all day.
	periods, err = flexibleDayPeriods("en", names, ruleSets{
		"en": {"night1": {From: "00:00", Before: "24:00"}},
	})
	test.RequireNoErr(t, err)
	test.RequireEqual(t, strings.Repeat("N ", 23)+"N", strings.Join(periods, " "))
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
	f(t, map[string]ModelDayPeriodRule{"am": am, "pm": pm, "noon": {At: "12:00"}},
		"unsupported: day period noon at 12:00")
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
	f(t, "{0} GMT", "+H.mm;−H.mm", zone{
		suffix: " GMT",
		pos:    offsetFormat{"+", ".", ""}, neg: offsetFormat{"−", ".", ""},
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
		err := generate(filepath.Join(t.TempDir(), "datetime_gen.go"), "datetime", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

	f(t, fstest.MapFS{}, "open dayPeriods.json")
	f(t, fstest.MapFS{"dayPeriods.json": file("{")}, "dayPeriods.json: unexpected end")
	f(t, fstest.MapFS{"dayPeriods.json": file("{}")}, "open dates.json")
	f(t, fstest.MapFS{"dayPeriods.json": file("{}"), "dates.json": file("{")},
		"dates.json: unexpected end")
	f(t, fstest.MapFS{"dayPeriods.json": file("{}"), "dates.json": file("{}")},
		"no dates of the root locale und")
}
