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
	"github.com/romshark/cldr/locale"
)

// cldrFS holds dates.json, which the package doc tells how to extract,
// and the file of CLDR:
//
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/dayPeriods.json
//
//go:embed dates.json dayPeriods.json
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

// ModelDates holds the data of a locale that differs from its parent by truncation,
// such as de for de-CH. That of the root locale und is complete.
type ModelDates struct {
	// Digits are the digits of the default numbering system,
	// such as ٠١٢٣٤٥٦٧٨٩ (Arabic-Indic digits).
	Digits         string     `json:"digits"`
	Months         ModelNames `json:"months"`
	Days           ModelNames `json:"days"`
	DaysStandAlone ModelNames `json:"daysStandAlone"`
	// DayPeriods holds abbreviated names by day period, such as am.
	DayPeriods map[string]string `json:"dayPeriods"`
	// Eras holds the abbreviated names of BC under 0 and of AD under 1.
	Eras        map[string]string       `json:"eras"`
	DateFormats map[string]ModelPattern `json:"dateFormats"`
	TimeFormats map[string]ModelPattern `json:"timeFormats"`
	HourFormat  string                  `json:"hourFormat"`
	GMTFormat   string                  `json:"gmtFormat"`
	// UTC holds the long and short UTC names, each empty if none.
	// They are inherited as a pair, so that az-Cyrl can lack the long name of az,
	// its parent by truncation. Its parent in CLDR is und.
	UTC []string `json:"utc"`
}

// ModelNames holds the abbreviated and wide names of the months, under 1 to 12,
// or of the weekdays, under sun to sat.
type ModelNames struct {
	Abbreviated map[string]string `json:"abbreviated"`
	Wide        map[string]string `json:"wide"`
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
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the Go source of the date and time formats in fsys to the file path.
func generate(path, pkgName string, fsys fs.FS) error {
	periods, err := gen.ReadJSON[ModelDayPeriods](fsys, "dayPeriods.json")
	if err != nil {
		return err
	}
	dates, err := gen.ReadJSON[map[string]ModelDates](fsys, "dates.json")
	if err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := write(&buffer, pkgName, &periods, dates); err != nil {
		return err
	}
	return gen.WriteSource(path, buffer.Bytes())
}

// localeData mirrors the localeData of package datetime.
type localeData struct {
	date, time         [4]int
	months, monthsAbbr int
	weekdays           int
	weekdaysAbbr       int
	weekdaysStandAlone int
	dayPeriods         int
	flexibleDayPeriods int
	eras               int
	monthNumerals      int
	zone               int
	utc                int
	zero               rune
}

// zone and offsetFormat mirror those of package datetime.
type zone struct {
	prefix, suffix string
	pos, neg       offsetFormat
}

type offsetFormat struct{ prefix, sep, suffix string }

// tables holds the tables of datetime_gen.go, each item once.
type tables struct {
	names    nameTable
	patterns set[string]
	zones    set[zone]
	locales  set[localeData]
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
}

// add returns the index of the first name of list, which it adds if new.
func (t *nameTable) add(list []string) int {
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

func write(
	b *bytes.Buffer, pkgName string,
	periods *ModelDayPeriods, dates map[string]ModelDates,
) error {
	resolved, err := resolve(dates)
	if err != nil {
		return err
	}
	// tags maps the tags of the locales to their keys in dates.
	tags := make(map[string]string, len(dates))
	for _, k := range slices.Sorted(maps.Keys(dates)) {
		tag, err := locale.Parse(k)
		if err != nil {
			return err
		}
		if _, ok := tags[tag.String()]; ok {
			return fmt.Errorf("locales %q and %q have the same tag", tag, k)
		}
		tags[tag.String()] = k
	}
	var t tables
	ids := make(map[string]int, len(tags))
	for _, tag := range slices.Sorted(maps.Keys(tags)) {
		k := tags[tag]
		l, err := build(k, resolved[k], periods.Supplemental.RuleSets, &t)
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		ids[tag] = t.locales.add(l)
	}
	if t.names.n > 1<<16 || len(t.patterns.items) > 1<<16 ||
		len(t.zones.items) > 1<<16 || len(t.locales.items) > 1<<16 {
		return errors.New("too many names, patterns, zones or locales for uint16")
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

	// Each line holds a list of names, with the index of its first name.
	writef("const names = \"\" +\n")
	first := 1
	for i, list := range t.names.lists {
		writef("%q", strings.Join(list, ""))
		if i < len(t.names.lists)-1 {
			writef(" +")
		}
		writef(" // %d\n", first)
		first += len(list)
	}
	writef("\n")

	// The offsets only grow, so they keep their low 16 bits,
	// and nameWrap is the index of the first at least 1<<16.
	wrap, index, offset := 0, 2, 0
	writef("var nameOffsets = [...]uint16{\n0, 0,\n")
	for _, list := range t.names.lists {
		for _, s := range list {
			if offset += len(s); offset >= 1<<17 {
				return errors.New("names too long for nameOffsets")
			}
			if offset >= 1<<16 && wrap == 0 {
				wrap = index
			}
			writef("%d,", offset&(1<<16-1))
			index++
		}
		writef("\n")
	}
	writef("}\n\n")
	if wrap == 0 {
		wrap = index
	}
	writef("const nameWrap = %d\n\n", wrap)

	writef("var patterns = [...]string{\n")
	for _, p := range t.patterns.items {
		writef("%q,\n", p)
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
		for _, f := range [...]struct {
			name  string
			index int
		}{
			{"months", l.months},
			{"monthsAbbr", l.monthsAbbr},
			{"weekdays", l.weekdays},
			{"weekdaysAbbr", l.weekdaysAbbr},
			{"weekdaysStandAlone", l.weekdaysStandAlone},
			{"dayPeriods", l.dayPeriods},
			{"flexibleDayPeriods", l.flexibleDayPeriods},
			{"eras", l.eras},
			{"monthNumerals", l.monthNumerals},
			{"utc", l.utc},
		} {
			if f.index != 0 {
				writef("%s: %d, ", f.name, f.index)
			}
		}
		writef("\nzone: %d, zero: %+q,\n},\n", l.zone, l.zero)
	}
	writef("}\n\n")

	table, err := phash.New(slices.Collect(maps.Keys(ids)))
	if err != nil {
		return err
	}
	writef("var localeIDs = %#v\n\n", table)
	writef("var localesByID = [...]uint16{\n")
	for i := range table.Len() {
		writef("%d, // %s\n", ids[table.Key(i)], table.Key(i))
	}
	writef("}\n")
	return nil
}

// resolve completes the data of each locale with that of its parents by truncation.
func resolve(own map[string]ModelDates) (map[string]ModelDates, error) {
	if _, ok := own["und"]; !ok {
		return nil, errors.New("no dates of the root locale und")
	}
	resolved := make(map[string]ModelDates, len(own))
	var datesOf func(l string) ModelDates
	datesOf = func(l string) ModelDates {
		if d, ok := resolved[l]; ok {
			return d
		}
		d := own[l]
		if l != "und" {
			d.inherit(datesOf(truncate(l, own)))
		}
		resolved[l] = d
		return d
	}
	for l := range own {
		datesOf(l)
	}
	return resolved, nil
}

// truncate returns the nearest parent of l by truncation in own, or und,
// as the extraction of dates.json does.
func truncate(l string, own map[string]ModelDates) string {
	for {
		i := strings.LastIndexByte(l, '-')
		if i < 0 {
			return "und"
		}
		l = l[:i]
		if _, ok := own[l]; ok {
			return l
		}
	}
}

// inherit sets the data that d lacks to that of its parent p.
func (d *ModelDates) inherit(p ModelDates) {
	d.Digits = cmp.Or(d.Digits, p.Digits)
	d.Months.inherit(p.Months)
	d.Days.inherit(p.Days)
	d.DaysStandAlone.inherit(p.DaysStandAlone)
	inherit(&d.DayPeriods, p.DayPeriods)
	inherit(&d.Eras, p.Eras)
	inherit(&d.DateFormats, p.DateFormats)
	inherit(&d.TimeFormats, p.TimeFormats)
	d.HourFormat = cmp.Or(d.HourFormat, p.HourFormat)
	d.GMTFormat = cmp.Or(d.GMTFormat, p.GMTFormat)
	if d.UTC == nil {
		d.UTC = p.UTC
	}
}

func (n *ModelNames) inherit(p ModelNames) {
	inherit(&n.Abbreviated, p.Abbreviated)
	inherit(&n.Wide, p.Wide)
}

// inherit sets *m to a new map, with the entries of parent that *m lacks.
func inherit[V any](m *map[string]V, parent map[string]V) {
	merged := make(map[string]V, len(parent)+len(*m))
	maps.Copy(merged, parent)
	maps.Copy(merged, *m)
	*m = merged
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

// romanLower holds the months 1 to 12 in the numbering system romanlow.
var romanLower = []string{
	"i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix", "x", "xi", "xii",
}

// build adds the patterns, names and zone of the locale k to t,
// and returns their indexes.
func build(
	k string, d ModelDates, ruleSets map[string]map[string]ModelDayPeriodRule, t *tables,
) (localeData, error) {
	zero, err := zeroDigit(d.Digits)
	if err != nil {
		return localeData{}, err
	}
	l := localeData{zero: zero}
	// used holds the lists of names that the patterns use.
	used := make(map[string]bool)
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
			fields, err := fieldsOf(p.Value)
			if err != nil {
				return localeData{}, fmt.Errorf("%s %s format %q: %w",
					length, kind.name, p.Value, err)
			}
			for _, f := range fields {
				list, err := listOf(f)
				if err != nil {
					return localeData{}, fmt.Errorf("%s %s format %q: %w",
						length, kind.name, p.Value, err)
				}
				used[list] = true
				if f.letter == 'M' && f.count <= 2 {
					if romanMonths != nil && *romanMonths != roman {
						return localeData{}, fmt.Errorf(
							"%w: numeric months in two numbering systems", errUnsupported)
					}
					romanMonths = &roman
				}
			}
			kind.patterns[i] = t.patterns.add(p.Value)
		}
	}
	if romanMonths != nil && *romanMonths {
		l.monthNumerals = t.names.add(romanLower)
	}

	for _, list := range [...]struct {
		name  string
		names map[string]string
		keys  []string
		index *int
	}{
		{"months", d.Months.Wide, monthKeys(), &l.months},
		{"monthsAbbr", d.Months.Abbreviated, monthKeys(), &l.monthsAbbr},
		{"weekdays", d.Days.Wide, weekdays[:], &l.weekdays},
		{"weekdaysAbbr", d.Days.Abbreviated, weekdays[:], &l.weekdaysAbbr},
		{"weekdaysStandAlone", d.DaysStandAlone.Wide, weekdays[:], &l.weekdaysStandAlone},
		{"dayPeriods", d.DayPeriods, []string{"am", "pm"}, &l.dayPeriods},
		{"eras", d.Eras, []string{"0", "1"}, &l.eras},
	} {
		if !used[list.name] {
			continue
		}
		names := make([]string, len(list.keys))
		for i, key := range list.keys {
			if names[i] = list.names[key]; names[i] == "" {
				return localeData{}, fmt.Errorf("no name %s of %s", key, list.name)
			}
		}
		*list.index = t.names.add(names)
	}
	if d.UTC != nil && len(d.UTC) != 2 {
		return localeData{}, fmt.Errorf("UTC names %q aren't a pair", d.UTC)
	}
	// Without names, package datetime writes the offset from GMT.
	if used["utc"] && strings.Join(d.UTC, "") != "" {
		l.utc = t.names.add(d.UTC)
	}
	if used["flexibleDayPeriods"] {
		names, err := flexibleDayPeriods(k, d.DayPeriods, ruleSets)
		if err != nil {
			return localeData{}, err
		}
		l.flexibleDayPeriods = t.names.add(names)
	}

	z, err := zoneOf(d.GMTFormat, d.HourFormat)
	if err != nil {
		return localeData{}, err
	}
	l.zone = t.zones.add(z)
	return l, nil
}

// monthKeys returns the keys of the months, 1 to 12.
func monthKeys() []string {
	keys := make([]string, 12)
	for i := range keys {
		keys[i] = strconv.Itoa(i + 1)
	}
	return keys
}

// zeroDigit returns the zero of digits, which must be 10 consecutive code points.
func zeroDigit(digits string) (rune, error) {
	zero, _ := utf8.DecodeRuneInString(digits)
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

// listOf returns the list of names that f uses, or "" if none,
// and fails on the fields that package datetime doesn't support.
func listOf(f field) (string, error) {
	unsupported := fmt.Errorf("%w: field %s",
		errUnsupported, strings.Repeat(string(f.letter), f.count))
	switch f.letter {
	case 'G':
		if f.count <= 3 {
			return "eras", nil
		}
	case 'y', 'd', 'h', 'H', 'm', 's':
		if f.count <= 2 {
			return "", nil
		}
	case 'M':
		switch f.count {
		case 1, 2:
			return "", nil
		case 3:
			return "monthsAbbr", nil
		case 4:
			return "months", nil
		}
	case 'E':
		switch {
		case f.count <= 3:
			return "weekdaysAbbr", nil
		case f.count == 4:
			return "weekdays", nil
		}
	case 'c':
		if f.count == 4 {
			return "weekdaysStandAlone", nil
		}
	case 'a':
		if f.count <= 3 {
			return "dayPeriods", nil
		}
	case 'B':
		if f.count <= 3 {
			return "flexibleDayPeriods", nil
		}
	case 'z':
		if f.count <= 4 {
			return "utc", nil
		}
	}
	return "", unsupported
}

// flexibleDayPeriods returns the name of the day period of each hour in the locale k.
// As in ICU, the rules come from k or its nearest parent by truncation,
// midnight is ignored, and a period without a name falls back to AM or PM.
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
	periods := make([]string, 24)
	for _, period := range slices.Sorted(maps.Keys(rules)) {
		r := rules[period]
		if r.At != "" {
			// ICU ignores midnight.
			if period == "midnight" {
				continue
			}
			return nil, fmt.Errorf("%w: day period %s at %s",
				errUnsupported, period, r.At)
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
	for h, period := range periods {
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
