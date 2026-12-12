package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/romshark/cldr/internal/skeleton"
	"github.com/romshark/cldr/locale"
)

// mapEntry is a pattern of ICU's pattern map with its skeleton, which comes from
// an [available format] if specified, or else from the pattern.
//
// [available format]: https://www.unicode.org/reports/tr35/tr35-dates.html#availableFormats_appendItems
type mapEntry struct {
	skeleton, pattern string
	specified         bool
}

// ptnElem is ICU's PtnElem.
type ptnElem struct {
	base      string
	skel      skeleton.Skeleton
	pattern   string
	specified bool
}

// ptnMap is ICU's PatternMap, which buckets elements by the first letter of their
// base skeleton, A to Z and a to z, in the order added.
type ptnMap [52][]*ptnElem

// bucket returns the bucket of letter c in a ptnMap, or -1 if c is no letter.
func bucket(c byte) int {
	switch {
	case 'A' <= c && c <= 'Z':
		return int(c - 'A')
	case 'a' <= c && c <= 'z':
		return 26 + int(c-'a')
	}
	return -1
}

// byBase returns the first element with the base skeleton base, or nil if none,
// as getPatternFromBasePattern does.
func (m *ptnMap) byBase(base string) *ptnElem {
	if b := bucket(base[0]); b >= 0 {
		for _, e := range m[b] {
			if e.base == base {
				return e
			}
		}
	}
	return nil
}

// bySkeleton returns the first element with the fields of s, or nil if none,
// as getPatternFromSkeleton does.
func (m *ptnMap) bySkeleton(s *skeleton.Skeleton) *ptnElem {
	if b := bucket(s.FirstLetter()); b >= 0 {
		for _, e := range m[b] {
			if e.skel.Fields == s.Fields {
				return e
			}
		}
	}
	return nil
}

// add adds pattern with the skeleton key, or the skeleton of pattern if key is "",
// as addPatternWithOptionalSkeleton does. Without override, it skips patterns
// whose skeleton or base skeleton the map has, and an available format never
// replaces another with the same skeleton.
func (m *ptnMap) add(pattern, key string, override bool) error {
	s := skeleton.Parse(cmp.Or(key, pattern))
	base := s.BaseString()
	if base == "" || bucket(base[0]) < 0 {
		return fmt.Errorf("%w: pattern %q without fields", errPattern, pattern)
	}
	if e := m.byBase(base); e != nil && !override && (!e.specified || key != "") {
		return nil
	}
	if e := m.bySkeleton(&s); e != nil && (!override || key != "" && e.specified) {
		return nil
	}
	b := &m[bucket(base[0])]
	for _, e := range *b {
		// PatternMap::add replaces an element of the same base skeleton and types.
		if e.base == base && e.skel.Types == s.Types {
			e.pattern, e.specified = pattern, key != ""
			return nil
		}
	}
	*b = append(*b, &ptnElem{base: base, skel: s, pattern: pattern, specified: key != ""})
	return nil
}

// canonicalItems holds the fields that ICU adds first, each as a pattern.
const canonicalItems = "GyQMwWEDFdaHmsSv"

// patternMap returns the pattern map that ICU builds for the locale k, in the order
// that ICU tries the entries. ICU adds the canonical items, the time and date
// formats of k, and then the available formats of k and its parents, each
// locale's by key, keeping the first pattern of a key. Without std, patternMap
// leaves out the time and date formats, as createInstanceNoStdPat does.
func patternMap(
	k string, resolved map[string]ModelDates, tags map[string]string, std bool,
) ([]mapEntry, error) {
	d := resolved[k]
	var m ptnMap
	for _, c := range []byte(canonicalItems) {
		if err := m.add(string(c), "", false); err != nil {
			return nil, err
		}
	}
	for _, formats := range [...]map[string]ModelPattern{d.TimeFormats, d.DateFormats} {
		if !std {
			break
		}
		for _, length := range lengths {
			if err := m.add(formats[length].Value, "", false); err != nil {
				return nil, err
			}
		}
	}
	added := make(map[string]bool)
	chain := parents(k, tags)
	for i, l := range chain {
		formats := resolved[l].AvailableFormats
		var parent map[string]string
		if i+1 < len(chain) {
			parent = resolved[chain[i+1]].AvailableFormats
		}
		for _, key := range slices.Sorted(maps.Keys(formats)) {
			// resolved also holds the inherited formats, which the parent adds.
			if added[key] || parent != nil && parent[key] == formats[key] {
				continue
			}
			added[key] = true
			if err := m.add(formats[key], key, true); err != nil {
				return nil, fmt.Errorf("available format %s: %w", key, err)
			}
		}
	}

	var entries []mapEntry
	for _, b := range m {
		for _, e := range b {
			s := e.skel.String()
			// Package datetime parses the skeletons again, so they must round-trip.
			if skeleton.Parse(s) != e.skel {
				return nil, fmt.Errorf("skeleton %s parses differently", s)
			}
			entries = append(entries, mapEntry{s, e.pattern, e.specified})
		}
	}
	return entries, nil
}

// parents returns the key of the locale k and those of its [parent locales],
// ending with und.
//
// [parent locales]: https://www.unicode.org/reports/tr35/#Parent_Locales
func parents(k string, tags map[string]string) []string {
	keys := []string{k}
	for tag := locale.MustParse(k); tag != locale.Root; {
		tag = tag.Parent()
		if p, ok := tags[tag.String()]; ok {
			keys = append(keys, p)
		}
	}
	if keys[len(keys)-1] != "und" {
		keys = append(keys, "und")
	}
	return keys
}

// timeSkeletons holds the skeletons that SimpleDateFormat matches for the time
// formats with the keyword hc, by length.
var timeSkeletons = [...]string{"jmmsszzzz", "jmmssz", "jmmss", "jmm"}

// hourCycles holds the hour fields of the hour cycles h11, h12, h23 and h24.
const hourCycles = "KhHk"

// hourCycleTimes returns the time formats of the locale k for [timeSkeletons],
// by hour cycle and length. ICU leaves the time and date formats of k out of
// the pattern map for them.
func hourCycleTimes(
	k string, resolved map[string]ModelDates, tags map[string]string,
) ([4][4]string, error) {
	entries, err := patternMap(k, resolved, tags, false)
	if err != nil {
		return [4][4]string{}, err
	}
	d := resolved[k]
	m := &mapLocale{
		entries:  entries,
		parsed:   make([]skeleton.Skeleton, len(entries)),
		dateTime: d.DateTimeFormats,
		decimal:  decimal(&d, d.NumberingSystems["default"]),
	}
	m.items, m.names = fieldItems(&d)
	for i, e := range entries {
		m.parsed[i] = skeleton.Parse(e.skeleton)
	}
	var times [4][4]string
	for c := range hourCycles {
		for i, s := range timeSkeletons {
			g := skeleton.Generator[*mapLocale]{Locale: m}
			times[c][i] = g.BestPattern(s, hourCycles[c])
		}
	}
	return times, nil
}

// mapLocale is the pattern map of a locale, for [skeleton.Generator].
type mapLocale struct {
	entries      []mapEntry
	parsed       []skeleton.Skeleton
	dateTime     map[string]string
	items, names []string
	decimal      string
}

func (m *mapLocale) Skeleton(i int) *skeleton.Skeleton {
	if i < len(m.parsed) {
		return &m.parsed[i]
	}
	return nil
}

func (m *mapLocale) Pattern(i int) (string, bool) {
	return m.entries[i].pattern, m.entries[i].specified
}

func (m *mapLocale) DateTime(length int) string { return m.dateTime[lengths[length]] }
func (m *mapLocale) AppendItem(f int) string    { return m.items[f] }
func (m *mapLocale) FieldName(f int) string     { return m.names[f] }
func (m *mapLocale) Decimal() string            { return m.decimal }
