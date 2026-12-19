package main

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/skeleton"
	"github.com/romshark/cldr/locale"
)

// cldrFS holds dates.json and zones.json, which the package doc tells how
// to extract, and the files of CLDR:
//
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/dayPeriods.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/metaZones.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/numberingSystems.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/primaryZones.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/timeData.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/weekData.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-bcp47/bcp47/timezone.json
// https://github.com/unicode-org/cldr/blob/main/common/validity/region.xml
//
//go:embed dates.json dayPeriods.json metaZones.json numberingSystems.json
//go:embed primaryZones.json region.xml timeData.json timezone.json weekData.json
//go:embed zones.json
var cldrFS embed.FS

// ModelVersion omits _unicodeVersion, which cldr-json doesn't keep current.
type ModelVersion struct {
	CLDRVersion string `json:"_cldrVersion"`
}

type ModelDayPeriods struct {
	Supplemental struct {
		Version ModelVersion `json:"version"`
		// RuleSets maps locales to their rules by day period, such as morning1.
		RuleSets map[string]map[string]ModelDayPeriodRule `json:"dayPeriodRuleSet"`
	} `json:"supplemental"`
}

// ModelDayPeriodRule is a day period at an instant, such as noon at 12:00,
// or from a time before another, such as morning1 from 06:00 before 12:00.
type ModelDayPeriodRule struct {
	At     string `json:"_at"`
	From   string `json:"_from"`
	Before string `json:"_before"`
}

// ModelTimeData holds the [time data] of regions.
//
// [time data]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Data
type ModelTimeData struct {
	Supplemental struct {
		// TimeData maps regions, and languages in regions such as fr-CA,
		// to the hours that they prefer, such as h for 3:04 PM.
		TimeData map[string]struct {
			Preferred string `json:"_preferred"`
		} `json:"timeData"`
	} `json:"supplemental"`
}

// ModelNumberingSystems holds the [numbering systems] of CLDR.
//
// [numbering systems]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Numbering_Systems
type ModelNumberingSystems struct {
	Supplemental struct {
		// NumberingSystems maps numbering systems to their digits, such as
		// ٠١٢٣٤٥٦٧٨٩ for arab. Algorithmic ones, such as roman, have none.
		NumberingSystems map[string]struct {
			Digits string `json:"_digits"`
			Type   string `json:"_type"`
		} `json:"numberingSystems"`
	} `json:"supplemental"`
}

// ModelDates holds the data of a locale that differs from its [parent locale],
// such as de for de-CH. That of the root locale und is complete. The patterns
// are [date and time formats], [date-time formats], [available formats],
// [append items] and [interval formats]. Fields holds the names of [calendar fields],
// and HourFormat and GMTFormat make up the [localized GMT format].
//
// [parent locale]: https://www.unicode.org/reports/tr35/#Parent_Locales
// [date and time formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Format_Patterns
// [date-time formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#dateTimeFormat
// [available formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#availableFormats_appendItems
// [append items]: https://www.unicode.org/reports/tr35/tr35-dates.html#Missing_Skeleton_Fields
// [calendar fields]: https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Fields
// [localized GMT format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
// [interval formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#intervalFormats
type ModelDates struct {
	// NumberingSystems maps default, native, traditional and finance
	// to numbering systems, such as arab.
	NumberingSystems map[string]string `json:"numberingSystems"`
	// Decimals maps numbering systems to their decimal separators.
	Decimals map[string]string `json:"decimals"`
	// Months holds the names of the months under 1 to 12.
	Months ModelContexts `json:"months"`
	// Days holds the names of the weekdays under sun to sat.
	Days ModelContexts `json:"days"`
	// Quarters holds the names of the quarters under 1 to 4.
	Quarters ModelContexts `json:"quarters"`
	// DayPeriods holds the names of the day periods, such as am and morning1.
	DayPeriods ModelWidths `json:"dayPeriods"`
	// Eras holds the names of BC under 0 and of AD under 1.
	Eras        ModelWidths             `json:"eras"`
	DateFormats map[string]ModelPattern `json:"dateFormats"`
	TimeFormats map[string]ModelPattern `json:"timeFormats"`
	// DateTimeFormats join a date, {1}, and a time, {0}, by length,
	// such as {1} 'at' {0}.
	DateTimeFormats map[string]string `json:"dateTimeFormats"`
	// AvailableFormats maps skeletons, such as yMMMd, to patterns.
	AvailableFormats map[string]string `json:"availableFormats"`
	// AppendItems append a field, {1}, to a pattern, {0}, by kind of field,
	// such as {0} ({2}: {1}) for Day, where {2} is the name of the field.
	AppendItems map[string]string `json:"appendItems"`
	// StandardDateTime is the medium date-time format without at, which joins
	// a date, {1}, and a range of times, {0}.
	StandardDateTime string `json:"standardDateTime"`
	// IntervalFormats maps skeletons, such as yMMMd, to the interval formats
	// by the greatest different field, such as d for Dec 3 – 5, 2026.
	IntervalFormats map[string]map[string]string `json:"intervalFormats"`
	// IntervalFallback joins the start, {0}, and end, {1}, of a range that
	// no interval format covers.
	IntervalFallback string `json:"intervalFallback"`
	// Intervals holds the patterns of IntervalFormats by skeleton and
	// in the order of intervalFields, which intervalsOf takes from them.
	Intervals map[string]intervalPatterns `json:"-"`
	// Fields maps kinds of fields, such as day, to their names.
	Fields     map[string]string `json:"fields"`
	HourFormat string            `json:"hourFormat"`
	GMTFormat  string            `json:"gmtFormat"`
	// UTC holds the long and short UTC names, each empty if none.
	// They are inherited as a pair.
	UTC []string `json:"utc"`
	// UnknownCity is the exemplar city of Etc/Unknown, from zones.json.
	UnknownCity string `json:"-"`
	// ContextTransforms holds the context transforms of all usages,
	// as ICU takes the whole table of the nearest locale that has one.
	ContextTransforms gen.ModelTransforms `json:"contextTransforms"`
}

// ModelContexts holds the names for formats and those that [stand alone],
// such as the months of MMMM and LLLL.
//
// [stand alone]: https://www.unicode.org/reports/tr35/tr35-dates.html#months_days_quarters_eras
type ModelContexts struct {
	Format     ModelWidths `json:"format"`
	StandAlone ModelWidths `json:"standAlone"`
}

// ModelWidths holds names by [width].
//
// [width]: https://www.unicode.org/reports/tr35/tr35-dates.html#months_days_quarters_eras
type ModelWidths struct {
	Abbreviated map[string]string `json:"abbreviated"`
	Wide        map[string]string `json:"wide"`
	Narrow      map[string]string `json:"narrow"`
	Short       map[string]string `json:"short"`
}

// ModelPattern holds a pattern and the numbering systems that some of its fields
// use in place of the default, such as M=romanlow.
type ModelPattern struct {
	Value   string `json:"_value"`
	Numbers string `json:"_numbers"`
}

// UnmarshalJSON also accepts a string, which cldr-json has for a pattern
// without numbering systems.
func (p *ModelPattern) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		*p = ModelPattern{}
		return json.Unmarshal(data, &p.Value)
	}
	type plain ModelPattern
	return json.Unmarshal(data, (*plain)(p))
}

func main() {
	fOut := flag.String("out", "datetime_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "datetime", "Output Go package name")
	fZones := flag.String("zones", "zonenames/zonenames_gen.go",
		"Output Go file path of package zonenames")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, *fZones, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the Go source of the date and time formats in fsys to the file
// path, and that of the zone names to the file zonesPath.
func generate(path, pkgName, zonesPath string, fsys fs.FS) error {
	periods, err := gen.ReadJSON[ModelDayPeriods](fsys, "dayPeriods.json")
	if err != nil {
		return err
	}
	timeData, err := gen.ReadJSON[ModelTimeData](fsys, "timeData.json")
	if err != nil {
		return err
	}
	systems, err := gen.ReadJSON[ModelNumberingSystems](fsys, "numberingSystems.json")
	if err != nil {
		return err
	}
	dates, err := gen.ReadJSON[map[string]ModelDates](fsys, "dates.json")
	if err != nil {
		return err
	}
	names, err := gen.ReadJSON[map[string]ModelZoneNames](fsys, "zones.json")
	if err != nil {
		return err
	}
	for k, n := range names {
		d, ok := dates[k]
		if !ok {
			return fmt.Errorf("zone names of %s without dates", k)
		}
		d.UnknownCity = n.Zones[unknownZone].ExemplarCity
		dates[k] = d
	}
	var buffer, zoneBuffer bytes.Buffer
	ids, tags, err := write(&buffer, pkgName, &periods, &timeData, &systems, dates)
	if err != nil {
		return err
	}
	weekData, err := gen.ReadJSON[ModelWeekData](fsys, "weekData.json")
	if err != nil {
		return err
	}
	weeks, regionWeeks, err := weekTables(&weekData)
	if err != nil {
		return err
	}
	validity, err := gen.ReadXML[gen.ModelValidity](fsys, "region.xml")
	if err != nil {
		return err
	}
	regular, err := gen.RegularRegions(validity)
	if err != nil {
		return err
	}
	writeWeeks(&buffer, weeks, regionWeeks, regular[:])
	keys, err := gen.ReadJSON[ModelTimeZoneKeys](fsys, "timezone.json")
	if err != nil {
		return err
	}
	meta, err := gen.ReadJSON[ModelMetaZones](fsys, "metaZones.json")
	if err != nil {
		return err
	}
	primary, err := gen.ReadJSON[ModelPrimaryZones](fsys, "primaryZones.json")
	if err != nil {
		return err
	}
	zones, err := newZoneTables(&keys, &meta, &primary)
	if err != nil {
		return err
	}
	version := periods.Supplemental.Version.CLDRVersion
	if err := writeZones(&zoneBuffer, version, names, zones, ids, tags); err != nil {
		return err
	}
	if err := gen.WriteSource(path, buffer.Bytes()); err != nil {
		return err
	}
	return gen.WriteSource(zonesPath, zoneBuffer.Bytes())
}

// The widths of names, in the order of the arrays of localeData.
const (
	abbreviated = iota
	wide
	narrow
	short
)

// localeData mirrors the localeData of package datetime, its skeletonLocale
// in quarters, noon and unknownCity, and its intervalLocale in intervals,
// intervalFallback and intervalDateTime.
type localeData struct {
	date, time         [4]int
	hourCycles         int // Index in tables.hourCycles.
	entries            int
	months             [2][3]int // Format and stand-alone, by width.
	weekdays           [2][4]int
	quarters           [2][3]int
	dayPeriods         [3]int
	noon               int
	unknownCity        int
	flexibleDayPeriods [4]int // By width, then for BBBBBB.
	eras               [3]int
	dateTime           int
	appendItems        int
	fieldNames         int
	monthNumerals      int
	zone               int
	utc                int
	zero               rune
	systems            [4]int // Indexes in numberingSystems.
	decimals           int    // By numberingSystems.symbols.
	intervals          int    // Index in tables.intervalLists.
	intervalFallback   int
	intervalDateTime   int
	casing             int // The bits of dateUsages.
}

// names returns the index of the names that appendField of package datetime
// writes for f, or nil if none.
func (l *localeData) names(f field) *int {
	w := max(f.count-3, abbreviated)
	switch f.letter {
	case 'G':
		return &l.eras[w]
	case 'M', 'L':
		if f.count >= 3 {
			return &l.months[standAlone(f.letter)][w]
		}
	case 'E', 'e', 'c':
		return &l.weekdays[standAlone(f.letter)][w]
	case 'a':
		return &l.dayPeriods[w]
	case 'B':
		return &l.flexibleDayPeriods[w]
	case 'z':
		return &l.utc
	}
	return nil
}

// standAlone returns 1 for L, c and q, whose names stand alone, or else 0.
func standAlone(c byte) int {
	if c == 'L' || c == 'c' || c == 'q' {
		return 1
	}
	return 0
}

// zone and offsetFormat mirror those of package datetime.
type zone struct {
	prefix, suffix string
	pos, neg       offsetFormat
}

type offsetFormat struct{ prefix, sep, suffix string }

// numberingSystem mirrors the numberingSystem of package datetime.
type numberingSystem struct {
	name    string
	zero    rune
	decimal int // Index in localeData.decimals.
}

// numberingSystems holds the numbering systems of CLDR, sorted by name.
// symbols lists those with decimal separators in some locale.
type numberingSystems struct {
	list    []numberingSystem
	index   map[string]int
	symbols []string
}

// entry mirrors the entry of package datetime.
type entry struct {
	skeleton, pattern int
	specified         bool
}

// tables holds the tables of datetime_gen.go, each item once.
type tables struct {
	names, patterns nameTable
	skeletons       set[string]
	entries         set[entry]
	entryLists      nameTable // Of entries, as decimal strings.
	// The time formats by hour cycle and length, as indexes of patterns.
	hourCycles set[[4][4]int]
	zones      set[zone]
	locales    set[localeData]
	// The skeletons, patterns and fallbacks of the interval formats,
	// and the standard date-time formats.
	intervalNames   nameTable
	intervalEntries set[intervalEntry]
	intervalLists   nameTable // Of interval entries, as decimal strings.
}

// set lists items once each, in the order added.
type set[T comparable] struct {
	items []T
	index map[T]int
}

// add returns the index of x, which it adds if new.
func (s *set[T]) add(x T) int {
	i, ok := s.index[x]
	if !ok {
		if s.index == nil {
			s.index = make(map[T]int)
		}
		i = len(s.items)
		s.index[x] = i
		s.items = append(s.items, x)
	}
	return i
}

// nameTable lists lists of names once each. Name 0 is empty,
// so that index 0 can stand for no list.
type nameTable struct {
	lists [][]string
	first map[string]int // Index of the first name, by the names joined with NUL.
	n     int            // The number of names, including name 0.
	// The number of lists that the date and time formats use, which come first.
	standard int
}

// add returns the index of the first name of list, which it adds if new.
func (t *nameTable) add(list ...string) int {
	key := strings.Join(list, "\x00")
	i, ok := t.first[key]
	if !ok {
		if t.first == nil {
			t.first = make(map[string]int)
			t.n = 1
		}
		i = t.n
		t.first[key] = i
		t.lists = append(t.lists, list)
		t.n += len(list)
	}
	return i
}

func (t *nameTable) name(i int) string {
	first := 1
	for _, list := range t.lists {
		if i < first+len(list) {
			return list[i-first]
		}
		first += len(list)
	}
	return ""
}

// write writes the source of package datetime. It returns the tags of localeIDs
// in order, and the keys of the locales by tag.
func write(
	b *bytes.Buffer, pkgName string, periods *ModelDayPeriods, timeData *ModelTimeData,
	systemData *ModelNumberingSystems, dates map[string]ModelDates,
) (order []string, tags map[string]string, err error) {
	if _, ok := dates["und"]; !ok {
		return nil, nil, errors.New("no dates of the root locale und")
	}
	dates = maps.Clone(dates)
	for k, decimals := range icuDecimals {
		d, ok := dates[k]
		if !ok {
			continue
		}
		d.Decimals = maps.Clone(d.Decimals)
		if d.Decimals == nil {
			d.Decimals = make(map[string]string)
		}
		for s, decimal := range decimals {
			if _, ok := d.Decimals[s]; !ok {
				d.Decimals[s] = decimal
			}
		}
		dates[k] = d
	}
	systems, err := newNumberingSystems(systemData, dates)
	if err != nil {
		return nil, nil, err
	}
	// tags maps the tags of the locales to their keys in dates.
	tags = make(map[string]string, len(dates))
	for _, k := range slices.Sorted(maps.Keys(dates)) {
		tag, err := locale.Parse(k)
		if err != nil {
			return nil, nil, err
		}
		if _, ok := tags[tag.String()]; ok {
			return nil, nil, fmt.Errorf("locales %q and %q have the same tag", tag, k)
		}
		tags[tag.String()] = k
	}
	for k, d := range dates {
		if d.Intervals, err = intervalsOf(d.IntervalFormats); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", k, err)
		}
		dates[k] = d
	}
	resolved := resolve(dates, tags)
	var t tables
	// Entry 0 ends the lists of entries, as interval entry 0 those of interval entries.
	t.entries.add(entry{})
	t.intervalEntries.add(intervalEntry{})
	sorted := slices.Sorted(maps.Keys(tags))
	ruleSets := periods.Supplemental.RuleSets
	// The patterns and names of the date and time formats come first,
	// so that programs without skeletons can leave out the others.
	for _, tag := range sorted {
		_, err := build(tags[tag], resolved, tags, ruleSets, systems, &t, true)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", tags[tag], err)
		}
	}
	t.names.standard, t.patterns.standard = len(t.names.lists), len(t.patterns.lists)
	ids := make(map[string]int, len(tags))
	for _, tag := range sorted {
		l, err := build(tags[tag], resolved, tags, ruleSets, systems, &t, false)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", tags[tag], err)
		}
		if l.casing, err = casingOf(tags[tag], dates, resolved, tags); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", tags[tag], err)
		}
		ids[tag] = t.locales.add(l)
	}
	if t.names.n > 1<<16 || t.patterns.n > 1<<16 || len(t.skeletons.items) > 1<<16 ||
		len(t.entries.items) > 1<<16 || t.entryLists.n > 1<<16 ||
		len(t.hourCycles.items) > 1<<16 || len(t.zones.items) > 1<<16 ||
		len(t.locales.items) > 1<<16 || t.intervalNames.n > 1<<16 ||
		len(t.intervalEntries.items) > 1<<16 || t.intervalLists.n > 1<<16 {
		return nil, nil, errors.New("too many names, patterns, entries, hour cycles, " +
			"zones, locales or interval formats for uint16")
	}
	hour12, err := hour12Regions(timeData)
	if err != nil {
		return nil, nil, err
	}
	// Package datetime looks up a tag and then its parents. The tags with the likely
	// region of a locale, such as en-US for en, are common but aren't in the data:
	// registering them with the data they inherit saves the lookups of their parents.
	likely := make(map[string]int)
	for k := range ids {
		if tag, ok := likelyRegion(locale.MustParse(k)); ok {
			if _, ok := ids[tag.String()]; !ok {
				likely[tag.String()] = inherited(tag, ids)
			}
		}
	}
	maps.Copy(ids, likely)

	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/gendatetime. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", periods.Supplemental.Version.CLDRVersion)
	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	if err := writeNames(b, &t.names, "names", "skeletonNames"); err != nil {
		return nil, nil, err
	}
	if err := writeNames(b, &t.patterns, "patterns", "skeletonPatterns"); err != nil {
		return nil, nil, err
	}

	writef("var skeletons = [...]string{\n")
	for _, s := range t.skeletons.items {
		writef("%q,\n", s)
	}
	writef("}\n\n")

	writef("var entries = [...]entry{\n")
	for _, e := range t.entries.items {
		writef("{%d, %d, %t},\n", e.skeleton, e.pattern, e.specified)
	}
	writef("}\n\n")

	writeLists(b, "entryLists", &t.entryLists)

	writef("var numberingSystems = [...]numberingSystem{\n")
	for _, s := range systems.list {
		writef("{%q, %+q, %d},\n", s.name, s.zero, s.decimal)
	}
	writef("}\n\n")

	writef("var hourCycleTimes = [...][4][4]uint16{\n")
	for _, c := range t.hourCycles.items {
		writef("{{%d, %d, %d, %d}, {%d, %d, %d, %d}, "+
			"{%d, %d, %d, %d}, {%d, %d, %d, %d}},\n",
			c[0][0], c[0][1], c[0][2], c[0][3], c[1][0], c[1][1], c[1][2], c[1][3],
			c[2][0], c[2][1], c[2][2], c[2][3], c[3][0], c[3][1], c[3][2], c[3][3])
	}
	writef("}\n\n")

	writef("var zones = [...]zone{\n")
	for _, z := range t.zones.items {
		writef("{prefix: %q, suffix: %q,\n", z.prefix, z.suffix)
		writef("pos: offsetFormat{%q, %q, %q}, neg: offsetFormat{%q, %q, %q}},\n",
			z.pos.prefix, z.pos.sep, z.pos.suffix, z.neg.prefix, z.neg.sep, z.neg.suffix)
	}
	writef("}\n\n")

	// Each locale has a comment with the first tag that uses it.
	firstTags := make([]string, len(t.locales.items))
	for _, tag := range slices.Sorted(maps.Keys(ids)) {
		if i := ids[tag]; firstTags[i] == "" {
			firstTags[i] = tag
		}
	}
	writef("var locales = [...]localeData{\n")
	for i, l := range t.locales.items {
		writef("{ // %s\n", firstTags[i])
		writef("date: [4]uint16{%d, %d, %d, %d}, time: [4]uint16{%d, %d, %d, %d},\n",
			l.date[0], l.date[1], l.date[2], l.date[3],
			l.time[0], l.time[1], l.time[2], l.time[3])
		writef("months: [2][3]uint16{{%d, %d, %d}, {%d, %d, %d}},\n",
			l.months[0][0], l.months[0][1], l.months[0][2],
			l.months[1][0], l.months[1][1], l.months[1][2])
		writef("weekdays: [2][4]uint16{{%d, %d, %d, %d}, {%d, %d, %d, %d}},\n",
			l.weekdays[0][0], l.weekdays[0][1], l.weekdays[0][2], l.weekdays[0][3],
			l.weekdays[1][0], l.weekdays[1][1], l.weekdays[1][2], l.weekdays[1][3])
		writef("dayPeriods: [3]uint16{%d, %d, %d}, ",
			l.dayPeriods[0], l.dayPeriods[1], l.dayPeriods[2])
		writef("flexibleDayPeriods: [4]uint16{%d, %d, %d, %d},\n",
			l.flexibleDayPeriods[0], l.flexibleDayPeriods[1], l.flexibleDayPeriods[2],
			l.flexibleDayPeriods[3])
		writef("eras: [3]uint16{%d, %d, %d},\n", l.eras[0], l.eras[1], l.eras[2])
		for _, f := range [...]struct {
			name  string
			index int
		}{
			{"hourCycles", l.hourCycles},
			{"entries", l.entries},
			{"dateTime", l.dateTime},
			{"appendItems", l.appendItems},
			{"fieldNames", l.fieldNames},
			{"decimals", l.decimals},
			{"monthNumerals", l.monthNumerals},
			{"utc", l.utc},
		} {
			if f.index != 0 {
				writef("%s: %d, ", f.name, f.index)
			}
		}
		if l.casing != 0 {
			writef("casing: %#x, ", l.casing)
		}
		writef("\nzone: %d, zero: %+q, systems: [4]uint8{%d, %d, %d, %d},\n},\n",
			l.zone, l.zero, l.systems[0], l.systems[1], l.systems[2], l.systems[3])
	}
	writef("}\n\n")

	if err := writeItems(b, "intervalNames", t.intervalNames.lists, 0); err != nil {
		return nil, nil, err
	}
	writef("var intervalEntries = [...]intervalEntry{\n")
	for _, e := range t.intervalEntries.items {
		p := e.patterns
		writef("{%d, [%d]uint16{%d, %d, %d, %d, %d, %d, %d}},\n",
			e.skeleton, len(p), p[0], p[1], p[2], p[3], p[4], p[5], p[6])
	}
	writef("}\n\n")
	writeLists(b, "intervalLists", &t.intervalLists)
	writef("var intervalLocales = [...]intervalLocale{\n")
	for i, l := range t.locales.items {
		writef("{%d, %d, %d}, // %s\n",
			l.intervals, l.intervalFallback, l.intervalDateTime, firstTags[i])
	}
	writef("}\n\n")

	writef("var skeletonLocales = [...]skeletonLocale{\n")
	for i, l := range t.locales.items {
		q := l.quarters
		writef("{quarters: [2][3]uint16{{%d, %d, %d}, {%d, %d, %d}}",
			q[0][0], q[0][1], q[0][2], q[1][0], q[1][1], q[1][2])
		if l.noon != 0 {
			writef(", noon: %d", l.noon)
		}
		writef(", unknownCity: %d", l.unknownCity)
		writef("}, // %s\n", firstTags[i])
	}
	writef("}\n\n")

	table, err := phash.New(slices.Collect(maps.Keys(ids)))
	if err != nil {
		return nil, nil, err
	}
	writef("var localeIDs = %#v\n\n", table)
	writef("var localesByID = [...]uint16{\n")
	rootID := 0
	for i := range table.Len() {
		writef("%d, // %s\n", ids[table.Key(i)], table.Key(i))
		order = append(order, table.Key(i))
		if table.Key(i) == "und" {
			rootID = i
		}
	}
	writef("}\n\n")

	// und has the digits of its default numbering system,
	// so withDigits returns its locale as is.
	root := ids["und"]
	writef("// root is the format of the zero Format, Date(locale.Root, Full).\n")
	writef("var root = Format{pattern: %q, l: &locales[%d], tag: formatTag{id: %d}}\n\n",
		t.patterns.name(t.locales.items[root].date[0]), root, rootID)

	table, err = phash.New(hour12)
	if err != nil {
		return nil, nil, err
	}
	writef("// hour12Regions holds the regions that prefer the hours 1 to 12, " +
		"and the languages\n// that prefer other hours than their region, " +
		"such as fr-CA, in the [time data].\n//\n// [time data]: " +
		"https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Data\n")
	writef("var hour12Regions = %#v\n", table)
	return order, tags, nil
}

// writeNames writes the lists of t with writeItems, those of the date and time
// formats as name and the others as skeletonName. The others start at the index
// in a constant such as firstSkeletonName for skeletonNames.
func writeNames(b *bytes.Buffer, t *nameTable, name, skeletonName string) error {
	first := 1
	for _, list := range t.lists[:t.standard] {
		first += len(list)
	}
	if err := writeItems(b, name, t.lists[:t.standard], 0); err != nil {
		return err
	}
	if err := writeItems(b, skeletonName, t.lists[t.standard:], first); err != nil {
		return err
	}
	fmt.Fprintf(b, "const first%s%s = %d\n\n", strings.ToUpper(skeletonName[:1]),
		strings.TrimSuffix(skeletonName[1:], "s"), first)
	return nil
}

// writeLists writes the lists of t, each a list of indexes ended by index 0,
// as the array name, a list per line with the index of its first item.
func writeLists(b *bytes.Buffer, name string, t *nameTable) {
	fmt.Fprintf(b, "var %s = [...]uint16{\n0,\n", name)
	first := 1
	for _, list := range t.lists {
		fmt.Fprintf(b, "%s, // %d\n", strings.Join(list, ", "), first)
		first += len(list)
	}
	fmt.Fprintf(b, "}\n\n")
}

// writeItems writes lists as the constant name, a list per line with the index
// of its first item, and their offsets as the variables nameOffsets and nameWraps,
// with name in the singular. The offsets start at item start, and item 0 is empty.
// They only grow, so they keep their low 16 bits, and nameWraps holds,
// for each multiple of 1<<16, the index of the first offset to reach it.
func writeItems(b *bytes.Buffer, name string, lists [][]string, start int) error {
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	writef("const %s = \"\" +\n", name)
	first := max(start, 1)
	for i, list := range lists {
		writef("%q", strings.Join(list, ""))
		if i < len(lists)-1 {
			writef(" +")
		}
		writef(" // %d\n", first)
		first += len(list)
	}
	if len(lists) == 0 {
		writef("\"\"\n")
	}
	writef("\n")

	var wraps []int
	index, offset := 1, 0
	// The items of package datetime hold slices, and slicing an array
	// would take code at init.
	writef("var %sOffsets = []uint16{\n0,", strings.TrimSuffix(name, "s"))
	if start == 0 {
		writef(" 0,")
		index++
	}
	writef("\n")
	for _, list := range lists {
		for _, s := range list {
			if len(s) >= 1<<16 {
				return fmt.Errorf("%s: %q too long", name, s)
			}
			offset += len(s)
			for offset >= (len(wraps)+1)<<16 {
				wraps = append(wraps, index)
			}
			writef("%d,", offset&(1<<16-1))
			index++
		}
		writef("\n")
	}
	writef("}\n\n")
	writef("var %sWraps = []uint16{", strings.TrimSuffix(name, "s"))
	for i, w := range wraps {
		if i > 0 {
			writef(", ")
		}
		writef("%d", w)
	}
	writef("}\n\n")
	return nil
}

// hour12Regions returns the regions whose [time data] prefers the hours 1 to 12, h,
// to 0 to 23, H, and the languages that prefer other hours than their region,
// such as fr-CA. Regions without data prefer H.
//
// [time data]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Data
func hour12Regions(timeData *ModelTimeData) ([]string, error) {
	data := timeData.Supplemental.TimeData
	hour12 := make(map[string]bool, len(data))
	for k, d := range data {
		switch d.Preferred {
		case "h":
			hour12[k] = true
		case "H":
		default:
			return nil, fmt.Errorf("%w: preferred hours %q of %s",
				errUnsupported, d.Preferred, k)
		}
	}
	var keys []string
	for _, k := range slices.Sorted(maps.Keys(data)) {
		lang, region, ok := strings.Cut(k, "-")
		switch {
		case !ok && hour12[k]:
			keys = append(keys, k)
		case ok && (lang == "" || strings.Contains(region, "-")):
			return nil, fmt.Errorf("%w: time data of %s", errUnsupported, k)
		case ok && hour12[k] != hour12[region]:
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("no regions with the hours 1 to 12")
	}
	return keys, nil
}

// resolve completes the data of each locale with that of its [parent locales].
// tags maps the tags of the locales to their keys.
//
// [parent locales]: https://www.unicode.org/reports/tr35/#Parent_Locales
func resolve(own map[string]ModelDates, tags map[string]string) map[string]ModelDates {
	resolved := make(map[string]ModelDates, len(own))
	var datesOf func(l string) ModelDates
	datesOf = func(l string) ModelDates {
		if d, ok := resolved[l]; ok {
			return d
		}
		d := own[l]
		if l != "und" {
			d.inherit(datesOf(parents(l, tags)[1]))
		}
		resolved[l] = d
		return d
	}
	for l := range own {
		datesOf(l)
	}
	return resolved
}

// inherit sets the data that d lacks to that of its parent p.
func (d *ModelDates) inherit(p ModelDates) {
	inherit(&d.NumberingSystems, p.NumberingSystems)
	inherit(&d.Decimals, p.Decimals)
	d.Months.inherit(p.Months)
	d.Days.inherit(p.Days)
	d.Quarters.inherit(p.Quarters)
	d.DayPeriods.inherit(p.DayPeriods)
	d.Eras.inherit(p.Eras)
	inherit(&d.DateFormats, p.DateFormats)
	inherit(&d.TimeFormats, p.TimeFormats)
	inherit(&d.DateTimeFormats, p.DateTimeFormats)
	inherit(&d.AvailableFormats, p.AvailableFormats)
	inherit(&d.AppendItems, p.AppendItems)
	d.StandardDateTime = cmp.Or(d.StandardDateTime, p.StandardDateTime)
	inheritIntervals(&d.Intervals, p.Intervals)
	d.IntervalFallback = cmp.Or(d.IntervalFallback, p.IntervalFallback)
	inherit(&d.Fields, p.Fields)
	d.HourFormat = cmp.Or(d.HourFormat, p.HourFormat)
	d.GMTFormat = cmp.Or(d.GMTFormat, p.GMTFormat)
	if d.UTC == nil {
		d.UTC = p.UTC
	}
	d.UnknownCity = cmp.Or(d.UnknownCity, p.UnknownCity)
	d.ContextTransforms = d.ContextTransforms.Inherit(p.ContextTransforms)
}

func (c *ModelContexts) inherit(p ModelContexts) {
	c.Format.inherit(p.Format)
	c.StandAlone.inherit(p.StandAlone)
}

func (w *ModelWidths) inherit(p ModelWidths) {
	inherit(&w.Abbreviated, p.Abbreviated)
	inherit(&w.Wide, p.Wide)
	inherit(&w.Narrow, p.Narrow)
	inherit(&w.Short, p.Short)
}

// inherit sets *m to a new map, with the entries of parent that *m lacks.
func inherit[V any](m *map[string]V, parent map[string]V) {
	merged := make(map[string]V, len(parent)+len(*m))
	maps.Copy(merged, parent)
	maps.Copy(merged, *m)
	*m = merged
}

// dateUsages holds the usages of the context transforms of names in formats,
// in the order of their bits in package datetime, and unsupportedUsages those
// of ICU's DateFormatSymbols that it doesn't support.
var (
	dateUsages = [...]string{
		"era-abbr", "era-name", "month-format-except-narrow",
		"month-standalone-except-narrow", "day-format-except-narrow",
		"day-standalone-except-narrow",
	}
	unsupportedUsages = [...]string{
		"era-narrow", "month-narrow", "day-narrow", "zone-long", "zone-short",
		"metazone-long", "metazone-short",
	}
)

// casingOf returns the bits of dateUsages in the context transforms of the locale k
// as ICU's DateFormatSymbols takes them: all those of the nearest of k
// and its parents that has transforms of its own in own, with none inherited.
func casingOf(
	k string, own, resolved map[string]ModelDates, tags map[string]string,
) (int, error) {
	for _, p := range parents(k, tags) {
		t := own[p].ContextTransforms
		if len(t) == 0 {
			continue
		}
		table := make(gen.ModelTransforms, len(t))
		for usage := range t {
			if slices.Contains(unsupportedUsages[:], usage) {
				return 0, fmt.Errorf("%w: context transforms of %s",
					errUnsupported, usage)
			}
			table[usage] = resolved[p].ContextTransforms[usage]
		}
		return table.Bits(dateUsages[:]...)
	}
	return 0, nil
}

// likelyRegion returns tag with the region that [locale.Tag.Maximize] adds,
// such as en-US for en and zh-Hant-TW for zh-Hant. It reports false for the root
// locale, a tag with subtags other than a language and a script,
// or a tag without a likely region.
func likelyRegion(tag locale.Tag) (locale.Tag, bool) {
	base := tag.Language()
	if s := tag.Script(); s != "" {
		base += "-" + s
	}
	r := tag.Maximize().Region()
	if tag == locale.Root || r == "" || locale.MustParse(base) != tag {
		return locale.Tag{}, false
	}
	return locale.MustParse(base + "-" + r), true
}

// inherited returns the index of the nearest parent of tag in ids.
func inherited(tag locale.Tag, ids map[string]int) int {
	for {
		tag = tag.Parent()
		if i, ok := ids[tag.String()]; ok {
			return i
		}
	}
}

var (
	errPattern     = errors.New("invalid pattern")
	errUnsupported = errors.New("unsupported")
)

// lengths are the keys of the formats, in the order of the lengths
// of package datetime.
var lengths = [...]string{"full", "long", "medium", "short"}

// weekdays are the keys of the weekdays, in the order of [time.Weekday].
var weekdays = [...]string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// quarterKeys are the keys of the quarters.
var quarterKeys = [...]string{"1", "2", "3", "4"}

// romanLower holds the months 1 to 12 in the numbering system romanlow.
var romanLower = []string{
	"i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix", "x", "xi", "xii",
}

// appendKeys holds the keys of the [append items] by field, as ICU reads them,
// and fieldKeys those of the names of [calendar fields]. ICU appends fields
// without a key with {0} ├{2}: {1}┤, and names them F0 to F15.
//
// [append items]: https://www.unicode.org/reports/tr35/tr35-dates.html#Missing_Skeleton_Fields
// [calendar fields]: https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Fields
var (
	appendKeys = [...]string{
		"Era", "Year", "Quarter", "Month", "Week", "", "Day-Of-Week",
		"", "", "Day", "", "Hour", "Minute", "Second", "", "Timezone",
	}
	fieldKeys = [...]string{
		"era", "year", "quarter", "month", "week", "weekOfMonth", "weekday",
		"dayOfYear", "weekdayOfMonth", "day", "dayperiod", "hour", "minute", "second",
		"", "zone",
	}
)

// build adds the patterns, names and zone of the locale k to t,
// and returns their indexes. With standard, it adds only the patterns
// of the date and time formats and the names that they use.
func build(
	k string, resolved map[string]ModelDates, tags map[string]string,
	ruleSets map[string]map[string]ModelDayPeriodRule, systems *numberingSystems,
	t *tables, standard bool,
) (localeData, error) {
	d := resolved[k]
	var l localeData
	var err error
	if l.systems, err = systems.of(&d); err != nil {
		return localeData{}, err
	}
	l.zero = systems.list[l.systems[0]].zero
	// used holds the lists of names that the date and time formats use.
	used := make(map[*int]bool)
	// romanMonths stays nil if no pattern has numeric months.
	var romanMonths *bool
	for _, kind := range [...]struct {
		name     string
		formats  map[string]ModelPattern
		patterns *[4]int
	}{{"date", d.DateFormats, &l.date}, {"time", d.TimeFormats, &l.time}} {
		for i, length := range lengths {
			p, ok := kind.formats[length]
			if !ok {
				return localeData{}, fmt.Errorf("no %s %s format", length, kind.name)
			}
			roman, err := numbers(p.Numbers)
			if err != nil {
				return localeData{}, fmt.Errorf("%s %s format: %w",
					length, kind.name, err)
			}
			fields, err := checkPattern(p.Value)
			if err != nil {
				return localeData{}, fmt.Errorf("%s %s format %q: %w",
					length, kind.name, p.Value, err)
			}
			for _, f := range fields {
				if f.letter == 'M' && f.count <= 2 {
					if romanMonths != nil && *romanMonths != roman {
						return localeData{}, fmt.Errorf(
							"%w: numeric months in two numbering systems", errUnsupported)
					}
					romanMonths = &roman
				}
				if list := l.names(f); list != nil {
					used[list] = true
				}
			}
			kind.patterns[i] = t.patterns.add(p.Value)
		}
	}
	times, err := hourCycleTimes(k, resolved, tags)
	if err != nil {
		return localeData{}, err
	}
	var cycles [4][4]int
	for c, patterns := range times {
		for i, p := range patterns {
			fields, err := checkPattern(p)
			if err != nil {
				return localeData{}, fmt.Errorf("%s time format %q of hour field %c: %w",
					lengths[i], p, hourCycles[c], err)
			}
			for _, f := range fields {
				if list := l.names(f); list != nil {
					used[list] = true
				}
			}
			cycles[c][i] = t.patterns.add(p)
		}
	}
	l.hourCycles = t.hourCycles.add(cycles)
	if romanMonths != nil && *romanMonths {
		l.monthNumerals = t.names.add(romanLower...)
	}
	add := func(list *int, names ...string) {
		if !standard || used[list] {
			*list = t.names.add(names...)
		}
	}

	decimals := make(map[string]string, len(systems.symbols))
	for _, s := range systems.symbols {
		decimals[s] = decimal(&d, s)
	}
	months, days, quarters := monthKeys(), weekdays[:], quarterKeys[:]
	q := &d.Quarters
	ampm, eras := []string{"am", "pm"}, []string{"0", "1"}
	for _, list := range [...]struct {
		name  string
		names map[string]string
		keys  []string
		index *int
	}{
		{"months", d.Months.Format.Abbreviated, months, &l.months[0][abbreviated]},
		{"months", d.Months.Format.Wide, months, &l.months[0][wide]},
		{"months", d.Months.Format.Narrow, months, &l.months[0][narrow]},
		{"months", d.Months.StandAlone.Abbreviated, months, &l.months[1][abbreviated]},
		{"months", d.Months.StandAlone.Wide, months, &l.months[1][wide]},
		{"months", d.Months.StandAlone.Narrow, months, &l.months[1][narrow]},
		{"weekdays", d.Days.Format.Abbreviated, days, &l.weekdays[0][abbreviated]},
		{"weekdays", d.Days.Format.Wide, days, &l.weekdays[0][wide]},
		{"weekdays", d.Days.Format.Narrow, days, &l.weekdays[0][narrow]},
		{"weekdays", d.Days.Format.Short, days, &l.weekdays[0][short]},
		{"weekdays", d.Days.StandAlone.Abbreviated, days, &l.weekdays[1][abbreviated]},
		{"weekdays", d.Days.StandAlone.Wide, days, &l.weekdays[1][wide]},
		{"weekdays", d.Days.StandAlone.Narrow, days, &l.weekdays[1][narrow]},
		{"weekdays", d.Days.StandAlone.Short, days, &l.weekdays[1][short]},
		{"quarters", q.Format.Abbreviated, quarters, &l.quarters[0][abbreviated]},
		{"quarters", q.Format.Wide, quarters, &l.quarters[0][wide]},
		{"quarters", q.Format.Narrow, quarters, &l.quarters[0][narrow]},
		{"quarters", q.StandAlone.Abbreviated, quarters, &l.quarters[1][abbreviated]},
		{"quarters", q.StandAlone.Wide, quarters, &l.quarters[1][wide]},
		{"quarters", q.StandAlone.Narrow, quarters, &l.quarters[1][narrow]},
		{"day periods", d.DayPeriods.Abbreviated, ampm, &l.dayPeriods[abbreviated]},
		{"day periods", d.DayPeriods.Wide, ampm, &l.dayPeriods[wide]},
		{"day periods", d.DayPeriods.Narrow, ampm, &l.dayPeriods[narrow]},
		{"eras", d.Eras.Abbreviated, eras, &l.eras[abbreviated]},
		{"eras", d.Eras.Wide, eras, &l.eras[wide]},
		{"eras", d.Eras.Narrow, eras, &l.eras[narrow]},
		{"date-time formats", d.DateTimeFormats, lengths[:], &l.dateTime},
		{"decimal separators", decimals, systems.symbols, &l.decimals},
	} {
		names := make([]string, len(list.keys))
		for i, key := range list.keys {
			if names[i] = list.names[key]; names[i] == "" {
				return localeData{}, fmt.Errorf("no %s %s",
					list.name, cmp.Or(key, "symbol"))
			}
		}
		add(list.index, names...)
	}

	items, fieldNames := fieldItems(&d)
	add(&l.appendItems, items...)
	add(&l.fieldNames, fieldNames...)

	if d.UTC != nil && len(d.UTC) != 2 {
		return localeData{}, fmt.Errorf("UTC names %q aren't a pair", d.UTC)
	}
	// Without names, package datetime writes the offset from GMT.
	if strings.Join(d.UTC, "") != "" {
		add(&l.utc, d.UTC...)
	}
	// Without names, b writes AM or PM.
	noon := []string{
		d.DayPeriods.Abbreviated["noon"], d.DayPeriods.Wide["noon"],
		d.DayPeriods.Narrow["noon"],
	}
	if strings.Join(noon, "") != "" {
		add(&l.noon, noon...)
	}
	// As in ICU, the root locale has no exemplar city of Etc/Unknown,
	// and VVV writes Unknown instead.
	add(&l.unknownCity, cmp.Or(d.UnknownCity, "Unknown"))
	// As in ICU, BBBBBB writes wide names but falls back to abbreviated AM or PM.
	ampmWide := maps.Clone(d.DayPeriods.Wide)
	ampmWide["am"], ampmWide["pm"] = d.DayPeriods.Abbreviated["am"],
		d.DayPeriods.Abbreviated["pm"]
	for w, names := range [...]map[string]string{
		d.DayPeriods.Abbreviated, d.DayPeriods.Wide, d.DayPeriods.Narrow, ampmWide,
	} {
		periods, err := flexibleDayPeriods(k, names, ruleSets)
		if err != nil {
			return localeData{}, err
		}
		add(&l.flexibleDayPeriods[w], periods...)
	}
	if standard {
		return l, nil
	}

	entries, err := patternMap(k, resolved, tags, true)
	if err != nil {
		return localeData{}, err
	}
	list := make([]string, 0, len(entries)+1)
	for _, e := range entries {
		list = append(list, strconv.Itoa(t.entries.add(entry{
			skeleton:  t.skeletons.add(e.skeleton),
			pattern:   t.patterns.add(e.pattern),
			specified: e.specified,
		})))
	}
	l.entries = t.entryLists.add(append(list, "0")...)
	if err := addIntervals(&d, t, &l); err != nil {
		return localeData{}, err
	}

	z, err := zoneOf(d.GMTFormat, d.HourFormat)
	if err != nil {
		return localeData{}, err
	}
	l.zone = t.zones.add(z)
	return l, nil
}

// fieldItems returns the append items and field names of d, by field.
func fieldItems(d *ModelDates) (items, names []string) {
	items = make([]string, len(appendKeys))
	names = make([]string, len(fieldKeys))
	for i := range items {
		items[i] = cmp.Or(d.AppendItems[appendKeys[i]], "{0} ├{2}: {1}┤")
		names[i] = cmp.Or(d.Fields[fieldKeys[i]], "F"+strconv.Itoa(i))
	}
	return items, names
}

// monthKeys returns the keys of the months, 1 to 12.
func monthKeys() []string {
	keys := make([]string, 12)
	for i := range keys {
		keys[i] = strconv.Itoa(i + 1)
	}
	return keys
}

// icuDecimals holds the decimal separators, by locale and numbering system,
// that ICU has from the CLDR XML and cldr-json lacks. It leaves out oc-ES,
// for which ICU 79 has "." in 44 numbering systems besides latn.
var icuDecimals = map[string]map[string]string{
	"und":     {"arab": "\u066b", "arabext": "\u066b"}, // "٫"
	"az":      {"arabext": ","},
	"ha":      {"arab": ".", "arabext": "."},
	"mn":      {"mong": ","},
	"ms":      {"arabext": "."},
	"no":      {"arabext": ","},
	"pa":      {"arab": "."},
	"sd":      {"arabext": "."},
	"sd-Deva": {"arabext": "."},
	"sv":      {"arabext": ","},
	"ur":      {"arab": "،"},
}

// hanidec holds the digits of hanidec, the only numbering system whose digits
// aren't consecutive code points. Package datetime knows them by their 0.
const hanidec = "〇一二三四五六七八九"

// newNumberingSystems returns the numbering systems of data. Algorithmic ones,
// such as roman, get the digits of latn.
func newNumberingSystems(
	data *ModelNumberingSystems, dates map[string]ModelDates,
) (*numberingSystems, error) {
	symbols := make(map[string]bool)
	for _, d := range dates {
		for s := range d.Decimals {
			symbols[s] = true
		}
	}
	if !symbols["latn"] {
		return nil, errors.New("no decimal separators of latn")
	}
	systems := &numberingSystems{
		index:   make(map[string]int),
		symbols: slices.Sorted(maps.Keys(symbols)),
	}
	all := data.Supplemental.NumberingSystems
	for _, name := range slices.Sorted(maps.Keys(all)) {
		s := numberingSystem{name: name, zero: '0'}
		if all[name].Type == "numeric" {
			var err error
			if s.zero, err = zeroDigit(all[name].Digits); err != nil {
				return nil, fmt.Errorf("numbering system %s: %w", name, err)
			}
		}
		i, ok := slices.BinarySearch(systems.symbols, name)
		if !ok {
			i, _ = slices.BinarySearch(systems.symbols, "latn")
		}
		s.decimal = i
		systems.index[name] = len(systems.list)
		systems.list = append(systems.list, s)
	}
	for s := range symbols {
		if _, ok := systems.index[s]; !ok {
			return nil, fmt.Errorf("decimal separator of unknown numbering system %s", s)
		}
	}
	if len(systems.list) > 1<<8 || len(systems.symbols) > 1<<8 {
		return nil, errors.New("too many numbering systems for uint8")
	}
	return systems, nil
}

// zeroDigit returns the zero of digits, which must be 10 consecutive code points
// or [hanidec].
func zeroDigit(digits string) (rune, error) {
	zero, _ := utf8.DecodeRuneInString(digits)
	if digits == hanidec {
		return zero, nil
	}
	i := 0
	for _, r := range digits {
		if r != zero+rune(i) {
			i = -1
			break
		}
		i++
	}
	if i != 10 {
		return 0, fmt.Errorf("digits %q aren't 10 consecutive code points", digits)
	}
	return zero, nil
}

// decimal returns the decimal separator of d in the numbering system s.
// As in ICU, numbering systems without one use that of latn.
func decimal(d *ModelDates, s string) string {
	return cmp.Or(d.Decimals[s], d.Decimals["latn"])
}

// of returns the indexes of the default, native, traditional and finance numbering
// systems of d. As in ICU, traditional falls back to native, and native and finance
// to default.
func (systems *numberingSystems) of(d *ModelDates) ([4]int, error) {
	names := d.NumberingSystems
	def := names["default"]
	native := cmp.Or(names["native"], def)
	var indexes [4]int
	for i, name := range [...]string{
		def, native, cmp.Or(names["traditional"], native), cmp.Or(names["finance"], def),
	} {
		j, ok := systems.index[name]
		if !ok {
			return indexes, fmt.Errorf("unknown numbering system %q", name)
		}
		indexes[i] = j
	}
	return indexes, nil
}

// numbers reports whether the numbering systems s of a pattern put its numeric
// months in romanlow, the only one that package datetime supports.
func numbers(s string) (romanMonths bool, err error) {
	if s == "" {
		return false, nil
	}
	if s != "M=romanlow" {
		return false, fmt.Errorf("%w: numbering systems %q", errUnsupported, s)
	}
	return true, nil
}

// field is a pattern field, such as {'M', 4} for MMMM.
type field struct {
	letter byte
	count  int
}

// fieldsOf returns the fields of the pattern p.
func fieldsOf(p string) ([]field, error) {
	var fields []field
	quoted := false
	for i := 0; i < len(p); {
		c := p[i]
		switch {
		case c == '\'':
			// Two quotes stand for one, so they toggle quoted twice.
			quoted = !quoted
			i++
		case !quoted && ('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'):
			j := i + 1
			for j < len(p) && p[j] == c {
				j++
			}
			fields = append(fields, field{c, j - i})
			i = j
		default:
			i++
		}
	}
	if quoted {
		return nil, fmt.Errorf("%w: unterminated quote", errPattern)
	}
	return fields, nil
}

// checkPattern returns the fields of pattern p, a date or time format, and fails
// on those that Date and Time of package datetime don't support.
func checkPattern(p string) ([]field, error) {
	fields, err := fieldsOf(p)
	if err != nil {
		return nil, err
	}
	for _, f := range fields {
		c, n := f.letter, f.count
		if !skeleton.Supported(c, n) || skeleton.SkeletonOnly(c, n) {
			return nil, fmt.Errorf("%w: field %s",
				errUnsupported, strings.Repeat(string(f.letter), f.count))
		}
	}
	return fields, nil
}

// flexibleDayPeriods returns the names of the [day periods] of the hours 0 to 23
// in the locale k, then that of noon, or of 12:00 if k has no noon. As in ICU,
// k takes the rules of its nearest parent by truncation but names from its parents
// in CLDR, ignores midnight, and falls back to AM or PM for periods without a name.
//
// [day periods]: https://www.unicode.org/reports/tr35/tr35-dates.html#Day_Period_Rule_Sets
func flexibleDayPeriods(
	k string, names map[string]string,
	ruleSets map[string]map[string]ModelDayPeriodRule,
) ([]string, error) {
	rules, ok := ruleSets[k]
	for l := k; !ok && l != "und"; {
		if i := strings.LastIndexByte(l, '-'); i >= 0 {
			l = l[:i]
		} else {
			l = "und"
		}
		rules, ok = ruleSets[l]
	}
	if !ok {
		return nil, errors.New("no rules of day periods")
	}
	periods := make([]string, 25)
	for _, period := range slices.Sorted(maps.Keys(rules)) {
		r := rules[period]
		if r.At != "" {
			switch {
			case period == "midnight":
				// ICU ignores midnight.
			case period == "noon" && r.At == "12:00":
				periods[24] = period
			default:
				return nil, fmt.Errorf("%w: day period %s at %s",
					errUnsupported, period, r.At)
			}
			continue
		}
		from, err := hourOf(r.From)
		if err != nil {
			return nil, fmt.Errorf("day period %s: %w", period, err)
		}
		before, err := hourOf(r.Before)
		if err != nil {
			return nil, fmt.Errorf("day period %s: %w", period, err)
		}
		if from == before {
			return nil, fmt.Errorf("day period %s from %s before %s",
				period, r.From, r.Before)
		}
		// A period may last past midnight, such as from 21:00 before 06:00,
		// or all day, from 00:00 before 24:00.
		n := (before - from + 24) % 24
		if n == 0 {
			n = 24
		}
		for i := range n {
			h := (from + i) % 24
			if periods[h] != "" {
				return nil, fmt.Errorf("day periods overlap at %d:00", h)
			}
			periods[h] = period
		}
	}
	for h, period := range periods[:24] {
		if period == "" {
			return nil, fmt.Errorf("no day period at %d:00", h)
		}
		ampm := "am"
		if h >= 12 {
			ampm = "pm"
		}
		periods[h] = cmp.Or(names[period], names[ampm])
		if periods[h] == "" {
			return nil, fmt.Errorf("no name of day period %s or %s", period, ampm)
		}
	}
	periods[24] = cmp.Or(names[periods[24]], periods[12])
	return periods, nil
}

// hourOf returns the hour of s, a time on the hour from 00:00 to 24:00.
func hourOf(s string) (int, error) {
	h, m, ok := strings.Cut(s, ":")
	hour, err := strconv.Atoi(h)
	if !ok || err != nil || len(h) != 2 || hour < 0 || hour > 24 {
		return 0, fmt.Errorf("invalid time %q", s)
	}
	if m != "00" {
		return 0, fmt.Errorf("%w: time %q not on the hour", errUnsupported, s)
	}
	return hour, nil
}

// zoneOf returns the localized GMT format of gmtFormat, such as GMT{0},
// and hourFormat, such as +HH:mm;-HH:mm.
func zoneOf(gmtFormat, hourFormat string) (zone, error) {
	prefix, suffix, ok := strings.Cut(gmtFormat, "{0}")
	if !ok || strings.Contains(suffix, "{0}") {
		return zone{}, fmt.Errorf("invalid gmtFormat %q", gmtFormat)
	}
	pos, neg, ok := strings.Cut(hourFormat, ";")
	if !ok {
		return zone{}, fmt.Errorf("invalid hourFormat %q", hourFormat)
	}
	z := zone{prefix: prefix, suffix: suffix}
	var err error
	if z.pos, err = offsetFormatOf(pos); err != nil {
		return zone{}, fmt.Errorf("hourFormat %q: %w", hourFormat, err)
	}
	if z.neg, err = offsetFormatOf(neg); err != nil {
		return zone{}, fmt.Errorf("hourFormat %q: %w", hourFormat, err)
	}
	return z, nil
}

// offsetFormatOf returns the format of p, one half of an hourFormat, such as +HH:mm.
// As in ICU, it ignores whether p has H or HH, which the short and long formats
// override.
func offsetFormatOf(p string) (offsetFormat, error) {
	m := strings.Index(p, "mm")
	h := strings.LastIndexByte(p[:max(m, 0)], 'H')
	if m < 0 || h < 0 {
		return offsetFormat{}, fmt.Errorf("%w: no hours before the minutes in %q",
			errPattern, p)
	}
	start := h
	if h > 0 && p[h-1] == 'H' {
		start--
	}
	f := offsetFormat{prefix: p[:start], sep: p[h+1 : m], suffix: p[m+2:]}
	for _, s := range [...]string{f.prefix, f.sep, f.suffix} {
		if i := strings.IndexFunc(s, func(r rune) bool {
			return r == '\'' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
		}); i >= 0 {
			return offsetFormat{}, fmt.Errorf("%w: %q in %q", errUnsupported, s[i], p)
		}
	}
	return f, nil
}
