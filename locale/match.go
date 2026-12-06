package locale

import (
	"cmp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Matcher finds the supported locale that best matches desired locales,
// according to the [language matching] of TR35.
// Details it leaves open follow the [LocaleMatcher] of ICU.
//
// [language matching]: https://www.unicode.org/reports/tr35/#LanguageMatching
// [LocaleMatcher]: https://unicode-org.github.io/icu-docs/apidoc/released/icu4j/com/ibm/icu/util/LocaleMatcher.html
type Matcher struct {
	// supported holds the maximized supported locales without duplicates,
	// the default and the paradigm locales first.
	supported []supportedLocale
	// indexes holds the index of each of supported in the arguments of NewMatcher.
	indexes []int
	// candidates maps desired languages to the supported locales that can match
	// them, in order: those of the language and of rules for it. The others are
	// at the default language distance, beyond the threshold.
	candidates map[string][]candidate
	// demotion lowers the threshold after each desired locale.
	demotion int
}

// candidate is a supported locale that can match a desired language.
type candidate struct {
	// index is the index of the locale in Matcher.supported.
	index int
	// distance is the distance between the languages.
	distance int
}

// NewMatcher returns a Matcher for the supported locales,
// the first of which is the default.
func NewMatcher(supported ...Tag) *Matcher {
	var def Tag
	if len(supported) > 0 {
		def = supported[0]
	}
	return newMatcher(def, supported)
}

// newMatcher is NewMatcher with the default def,
// which ICU lets differ from the first supported locale.
func newMatcher(def Tag, supported []Tag) *Matcher {
	m := &Matcher{
		supported: make([]supportedLocale, 0, len(supported)),
		indexes:   make([]int, 0, len(supported)),
	}
	en := maximized{language: "en", script: "Latn", region: "US", explicit: explicitAll}
	enGB := en
	enGB.region = "GB"
	supportedGB := newSupportedLocale(enGB)
	m.demotion = distance(&desiredLocale{maximized: en}, &supportedGB, 0, maxDistance)
	paradigms := make([]maximized, len(paradigmLocales))
	for i, id := range paradigmLocales {
		paradigms[i] = maximizeForMatch(Tag{id: id})
	}
	maxDef := maximizeForMatch(def)
	all := make([]maximized, len(supported))
	order := make([]int, len(supported))
	for i, t := range supported {
		all[i] = maximizeForMatch(t)
		switch {
		case all[i].equivalent(maxDef):
			order[i] = 0
		case slices.ContainsFunc(paradigms, all[i].equivalent):
			order[i] = 1
		default:
			order[i] = 2
		}
	}
	seen := make(map[maximized]bool, len(supported))
	for o := range 3 {
		for i := range all {
			if order[i] == o && !seen[all[i]] {
				seen[all[i]] = true
				m.supported = append(m.supported, newSupportedLocale(all[i]))
				m.indexes = append(m.indexes, i)
			}
		}
	}
	m.candidates = make(map[string][]candidate)
	for j := range m.supported {
		l := m.supported[j].language
		m.candidates[l] = append(m.candidates[l], candidate{index: j})
	}
	for _, r := range languageRules {
		for _, s := range m.candidates[r.supported] {
			if m.supported[s.index].language != r.supported {
				continue
			}
			// Insert in order.
			c := m.candidates[r.desired]
			c = append(c, candidate{s.index, r.distance})
			for i := len(c) - 1; i > 0 && c[i-1].index > c[i].index; i-- {
				c[i-1], c[i] = c[i], c[i-1]
			}
			m.candidates[r.desired] = c
		}
	}
	return m
}

// Match returns the index of the supported locale that best matches desired,
// in order of preference, the index of the desired locale it matched and how
// well it matched. If none matches closely enough, it returns 0, the default,
// -1 and [No], or -1, -1 and No without supported locales.
// Match is safe for concurrent use.
func (m *Matcher) Match(desired ...Tag) (index, matched int, conf Confidence) {
	index, matched, conf = m.match(desired)
	if index < 0 && len(m.supported) > 0 {
		index = 0
	}
	return index, matched, conf
}

// match is like Match, but returns -1, -1 and No if nothing matches.
func (m *Matcher) match(desired []Tag) (index, matched int, conf Confidence) {
	best, matched, bestDist := -1, -1, 0
	threshold := defaultScriptDistance << microBits
	for i, t := range desired {
		var d desiredLocale
		language := t.id.language
		if language == "" {
			d.maximized = maximizeForMatch(t)
			language = d.language
		}
		candidates := m.candidates[language]
		if len(candidates) > 0 && t.id.language != "" {
			// Maximizing keeps the language, so skip it when nothing can match.
			d.maximized = maximizeForMatch(t)
		}
		found := false
		for _, c := range candidates {
			s := &m.supported[c.index]
			dist := distance(&d, s, c.distance, threshold)
			switch {
			case dist == 0:
				// An exact match.
				return m.indexes[c.index], i, Exact
			case dist < threshold:
				best, matched, threshold, found = c.index, i, dist, true
				bestDist = dist
			case dist == threshold && found && dist >= 1<<microBits &&
				s.moreLikelyThan(&m.supported[best].maximized):
				// Like ICU, break ties within one desired locale,
				// but not those of a micro distance.
				best = c.index
			}
		}
		// A later desired locale must match better by more than the demotion.
		if threshold -= m.demotion; threshold <= 0 {
			break
		}
	}
	if best < 0 {
		return -1, -1, No
	}
	return m.indexes[best], matched, confidence(bestDist)
}

// Confidence tells how well a supported locale matches a desired one,
// by their distance in the [language matching] of TR35.
// Its levels are those of [golang.org/x/text/language.Confidence].
//
// [language matching]: https://www.unicode.org/reports/tr35/#LanguageMatching
type Confidence int

const (
	// No means that nothing matched.
	No Confidence = iota
	// Low is a match at a distance above 10, such as nb for nn.
	Low
	// High is a match at a distance of up to 10,
	// such as en-GB for en-AU or bs for hr.
	High
	// Exact means that the locales are the same with likely subtags,
	// such as en-US for en.
	Exact
)

// highDistance is the largest distance of a High match.
const highDistance = 10

// confidence returns the Confidence of a match at the shifted distance dist.
func confidence(dist int) Confidence {
	switch dist >>= microBits; {
	case dist == 0:
		return Exact
	case dist <= highDistance:
		return High
	}
	return Low
}

func (c Confidence) String() string {
	switch c {
	case No:
		return "No"
	case Low:
		return "Low"
	case High:
		return "High"
	case Exact:
		return "Exact"
	}
	return "Confidence(" + strconv.Itoa(int(c)) + ")"
}

// maximized is a locale as the matcher compares it.
type maximized struct {
	language, script, region string
	// pseudo is 'A', 'B' or 'C' for a pseudolocale, such as en-XA or en-PSACCENT.
	pseudo byte
	// explicit has a bit for each subtag that the locale itself has.
	explicit uint8
}

// The bits of maximized.explicit.
const (
	explicitRegion = 1 << iota
	explicitScript
	explicitLanguage

	explicitAll = explicitLanguage | explicitScript | explicitRegion
)

// maximizeForMatch maximizes t like ICU, which leaves und, private use tags
// and pseudolocales alone and gives unknown languages the likely subtags of und.
func maximizeForMatch(t Tag) maximized {
	id := t.id
	if id.language == "" && id.script == "" && id.region == "" && id.variants == "" &&
		(t.extensions == "" || strings.HasPrefix(t.extensions, "x-")) {
		return maximized{language: t.extensions, explicit: explicitAll}
	}
	if r := id.region; len(r) == 2 && r[0] == 'X' && 'A' <= r[1] && r[1] <= 'C' {
		return maximized{
			language: id.language,
			script:   id.script,
			region:   id.region,
			pseudo:   id.region[1],
			explicit: explicitAll,
		}
	}
	var pseudo byte
	var region string
	switch id.variants {
	case "psaccent":
		pseudo, region = 'A', "XA"
	case "psbidi":
		pseudo, region = 'B', "XB"
	case "pscrack":
		pseudo, region = 'C', "XC"
	}
	if pseudo != 0 {
		m := maximized{
			language: id.language,
			script:   id.script,
			region:   id.region,
			pseudo:   pseudo,
			explicit: explicitAll,
		}
		if id.region == "" {
			m.region = region
			m.explicit = explicitLanguage | explicitScript
		}
		return m
	}
	var m maximized
	if id.language != "" {
		m.explicit |= explicitLanguage
	}
	if id.script != "" && id.script != "Zzzz" {
		m.explicit |= explicitScript
	}
	if id.region != "" && id.region != "ZZ" {
		m.explicit |= explicitRegion
	}
	full, ok := maximize(id)
	if !ok {
		full, _ = maximize(languageID{script: id.script, region: id.region})
		full.language = id.language
	}
	m.language, m.script, m.region = full.language, full.script, full.region
	return m
}

// equivalent reports whether m and o differ at most in their explicit subtags.
func (m maximized) equivalent(o maximized) bool {
	return m.language == o.language && m.script == o.script && m.region == o.region &&
		m.pseudo == o.pseudo
}

// moreLikelyThan reports whether m wins a tie with o, as in ICU, by having
// the likely script of their language or, with the same script, its likely region.
func (m *maximized) moreLikelyThan(o *maximized) bool {
	if m.language != o.language || m.pseudo != o.pseudo {
		return false
	}
	l, ok := likely(languageID{language: m.language})
	if !ok || m.pseudo != 0 {
		l, _ = likely(languageID{})
	}
	switch {
	case m.script != o.script:
		return m.pseudo == 0 && m.script == l.script
	case m.region != o.region:
		return m.region == l.region
	}
	return false
}

// Distances are shifted by microBits to make room for ICU's micro distance,
// which tells apart locales that maximize alike by their explicit subtags.
const microBits = 3

// The threshold of Match, the default script distance, rejects the default
// language distance, so Match.candidates can leave out such locales.
const _ = uint(defaultLanguageDistance - defaultScriptDistance)

// maxDistance exceeds any distance.
const maxDistance = (defaultLanguageDistance + defaultScriptDistance +
	defaultRegionDistance + 1) << microBits

// desiredLocale is a desired locale as distance compares it.
type desiredLocale struct {
	maximized
	// partitions holds the region partitions, or 0 until looked up.
	partitions uint64
}

// supportedLocale is a supported locale as distance compares it.
type supportedLocale struct {
	maximized
	// partitions holds the region partitions.
	partitions uint64
	// rules holds regionRules from the first to the last that can match the locale.
	rules []regionRule
}

// newSupportedLocale returns m as distance compares it.
func newSupportedLocale(m maximized) supportedLocale {
	s := supportedLocale{maximized: m, partitions: regionPartitionsOf(m.region)}
	first, end := len(regionRules), 0
	for i := range regionRules {
		r := &regionRules[i]
		if r.supported.matches(&m, s.partitions) ||
			!r.oneway && r.desired.matches(&m, s.partitions) {
			first, end = min(first, i), i+1
		}
	}
	if first < end {
		s.rules = regionRules[first:end]
	}
	return s
}

// distance returns the shifted distance from desired to supported, given the
// distance between their languages. It stops early once the distance exceeds limit.
func distance(
	desired *desiredLocale, supported *supportedLocale, languageDist, limit int,
) int {
	d, s := &desired.maximized, &supported.maximized
	var dist int
	if d.pseudo != 0 || s.pseudo != 0 {
		// No rule mentions pseudolocales.
		if d.language != s.language || d.pseudo != s.pseudo {
			dist += defaultLanguageDistance
		}
		if d.script != s.script || d.pseudo != s.pseudo {
			dist += defaultScriptDistance
		}
		if d.region != s.region {
			dist += defaultRegionDistance
		}
	} else {
		dist = languageDist
		if dist<<microBits <= limit && d.script != s.script {
			dist += scriptDistance(d, s)
		}
		if dist<<microBits <= limit && d.region != s.region {
			dist += regionDistance(desired, supported, limit>>microBits-dist)
		}
	}
	if dist == 0 {
		return int(d.explicit ^ s.explicit)
	}
	return dist << microBits
}

// scriptDistance returns the distance from desired to supported,
// whose scripts differ.
func scriptDistance(desired, supported *maximized) int {
	l := scriptRules
	i := sort.Search(len(l), func(i int) bool {
		return cmp.Or(strings.Compare(l[i].desiredLanguage, desired.language),
			strings.Compare(l[i].desiredScript, desired.script),
			strings.Compare(l[i].supportedLanguage, supported.language),
			strings.Compare(l[i].supportedScript, supported.script)) >= 0
	})
	if i < len(l) && l[i].desiredLanguage == desired.language &&
		l[i].desiredScript == desired.script &&
		l[i].supportedLanguage == supported.language &&
		l[i].supportedScript == supported.script {
		return l[i].distance
	}
	return defaultScriptDistance
}

// regionDistance returns the distance from desired to supported, whose regions
// differ, and stops early once it exceeds limit. Like ICU, it takes the largest
// distance between the partitions of the regions. A macroregion has several.
func regionDistance(desired *desiredLocale, supported *supportedLocale, limit int) int {
	if len(supported.rules) == 0 {
		return defaultRegionDistance
	}
	if desired.partitions == 0 {
		desired.partitions = regionPartitionsOf(desired.region)
	}
	dist := 0
	for d := desired.partitions; d != 0; d &= d - 1 {
		for s := supported.partitions; s != 0; s &= s - 1 {
			dist = max(dist, regionRuleDistance(supported.rules,
				&desired.maximized, &supported.maximized, d&-d, s&-s))
			if dist > limit {
				return dist
			}
		}
	}
	return dist
}

// regionRuleDistance returns the distance of the first of rules that matches
// desired and supported with regions in the partitions d and s.
func regionRuleDistance(
	rules []regionRule, desired, supported *maximized, d, s uint64,
) int {
	for i := range rules {
		r := &rules[i]
		if r.desired.matches(desired, d) && r.supported.matches(supported, s) ||
			!r.oneway && r.desired.matches(supported, s) &&
				r.supported.matches(desired, d) {
			return r.distance
		}
	}
	return defaultRegionDistance
}

// regionPartitionsOf returns the partitions of region, or partition 0
// for an unknown region.
func regionPartitionsOf(region string) uint64 {
	l := regionPartitions
	i := sort.Search(len(l), func(i int) bool { return l[i].region >= region })
	if i < len(l) && l[i].region == region {
		return l[i].partitions
	}
	return 1
}

// languageRule is a matching rule for languages.
type languageRule struct {
	desired, supported string
	distance           int
}

// scriptRule is a matching rule for scripts.
type scriptRule struct {
	desiredLanguage, desiredScript     string
	supportedLanguage, supportedScript string
	distance                           int
}

// regionRule is a matching rule for regions.
type regionRule struct {
	desired, supported regionSubtags
	distance           int
	oneway             bool
}

// regionSubtags is one side of a regionRule. Its language and script may be "*".
type regionSubtags struct {
	language, script string
	partitions       uint64
}

// matches reports whether r matches m with a region in the partition p.
func (r *regionSubtags) matches(m *maximized, p uint64) bool {
	return r.partitions&p != 0 && (r.language == "*" || r.language == m.language) &&
		(r.script == "*" || r.script == m.script)
}

// regionPartition holds the partitions that a region intersects.
type regionPartition struct {
	region     string
	partitions uint64
}
