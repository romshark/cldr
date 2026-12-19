package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/romshark/cldr/internal/skeleton"
)

// intervalFields holds the fields that interval formats have patterns for,
// in the order of the intervalEntry of package datetime.
const intervalFields = "GyMdahm"

// intervalPatterns holds the patterns of an interval format in the order
// of intervalFields, each empty if none.
type intervalPatterns [len(intervalFields)]string

// intervalEntry mirrors the intervalEntry of package datetime.
type intervalEntry struct {
	skeleton int
	patterns [len(intervalFields)]int
}

// intervalsOf returns the patterns of the interval formats of a locale.
// Like ICU, it takes the keys in ASCII order and keeps the first pattern
// of a field, so B wins over a, and H over h.
func intervalsOf(
	formats map[string]map[string]string,
) (map[string]intervalPatterns, error) {
	m := make(map[string]intervalPatterns, len(formats))
	for s, patterns := range formats {
		var p intervalPatterns
		for _, key := range slices.Sorted(maps.Keys(patterns)) {
			c := key[0]
			switch c {
			case 'B':
				c = 'a'
			case 'H':
				c = 'h'
			}
			i := strings.IndexByte(intervalFields, c)
			if len(key) != 1 || i < 0 {
				return nil, fmt.Errorf("interval format %s: unknown field %s", s, key)
			}
			if p[i] == "" {
				p[i] = patterns[key]
			}
		}
		m[s] = p
	}
	return m, nil
}

// inheritIntervals sets *m to a new map with the patterns of parent that *m
// lacks, by skeleton and field.
func inheritIntervals(
	m *map[string]intervalPatterns, parent map[string]intervalPatterns,
) {
	merged := make(map[string]intervalPatterns, len(parent)+len(*m))
	maps.Copy(merged, parent)
	for s, p := range *m {
		q := merged[s]
		for i, x := range p {
			if x != "" {
				q[i] = x
			}
		}
		merged[s] = q
	}
	*m = merged
}

// addIntervals adds the interval formats of d, their fallback and the standard
// date-time format to t, and sets their indexes in l.
func addIntervals(d *ModelDates, t *tables, l *localeData) error {
	// Package datetime only replaces {0} and {1} in them, which SimpleFormatter
	// does for patterns without apostrophes.
	for _, p := range [...]struct{ name, pattern string }{
		{"interval fallback", d.IntervalFallback},
		{"standard date-time format", d.StandardDateTime},
	} {
		if strings.Count(p.pattern, "{0}") != 1 || strings.Count(p.pattern, "{1}") != 1 ||
			strings.Contains(p.pattern, "'") {
			return fmt.Errorf("%w: %s %q", errUnsupported, p.name, p.pattern)
		}
	}
	list := make([]string, 0, len(d.Intervals)+1)
	for _, s := range slices.Sorted(maps.Keys(d.Intervals)) {
		if strings.IndexFunc(s, func(r rune) bool { return !isASCIILetter(r) }) >= 0 {
			return fmt.Errorf("interval format %s: invalid skeleton", s)
		}
		e := intervalEntry{skeleton: t.intervalNames.add(s)}
		for i, p := range d.Intervals[s] {
			if p == "" {
				continue
			}
			if err := checkIntervalPattern(p); err != nil {
				return fmt.Errorf("interval format %s of %c %q: %w",
					s, intervalFields[i], p, err)
			}
			e.patterns[i] = t.intervalNames.add(p)
		}
		list = append(list, strconv.Itoa(t.intervalEntries.add(e)))
	}
	l.intervals = t.intervalLists.add(append(list, "0")...)
	l.intervalFallback = t.intervalNames.add(d.IntervalFallback)
	l.intervalDateTime = t.intervalNames.add(d.StandardDateTime)
	return nil
}

// checkIntervalPattern returns an error if the formats of skeletons don't
// support a field of the interval pattern p, which may start with
// latestFirst: or earliestFirst:.
func checkIntervalPattern(p string) error {
	p, ok := strings.CutPrefix(p, "latestFirst:")
	if !ok {
		p, _ = strings.CutPrefix(p, "earliestFirst:")
	}
	fields, err := fieldsOf(p)
	if err != nil {
		return err
	}
	for _, f := range fields {
		if !skeleton.Supported(f.letter, f.count) {
			return fmt.Errorf("%w: field %s",
				errUnsupported, strings.Repeat(string(f.letter), f.count))
		}
	}
	return nil
}

func isASCIILetter(r rune) bool { return 'a' <= r|0x20 && r|0x20 <= 'z' }
