package locale

import (
	"cmp"
	"slices"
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
	// candidates maps desired languages, packed, to the supported locales that can
	// match them, in order: those of the language and of rules for it. The others
	// are at the default language distance, beyond the threshold. otherCandidates
	// maps those that lsr can't hold, as maximized.other does.
	candidates      map[lsr][]candidate
	otherCandidates map[string][]candidate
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
	en := maximized{
		lsr:      packLanguage("en") | packScript("Latn") | packRegion("US"),
		explicit: explicitAll,
	}
	enGB := en
	enGB.lsr = enGB.lsr&^regionMask | packRegion("GB")
	supportedGB := newSupportedLocale(enGB)
	m.demotion = distance(&desiredLocale{maximized: en}, &supportedGB, 0, maxDistance)
	paradigms := make([]maximized, len(paradigmLocales))
	for i, id := range paradigmLocales {
		paradigms[i] = maximizeForMatch(id.packed(), "")
	}
	maxDef := maximizeForMatch(def.id())
	all := make([]maximized, len(supported))
	order := make([]int, len(supported))
	for i, t := range supported {
		all[i] = maximizeForMatch(t.id())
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
	m.candidates = make(map[lsr][]candidate)
	m.otherCandidates = make(map[string][]candidate)
	for j := range m.supported {
		s := &m.supported[j]
		if s.other != "" {
			c := m.otherCandidates[s.other]
			m.otherCandidates[s.other] = append(c, candidate{index: j})
		} else {
			l := s.lsr & languageMask
			m.candidates[l] = append(m.candidates[l], candidate{index: j})
		}
	}
	// The rules have languages of up to 3 letters.
	for _, r := range languageRules {
		desired, supported := packLanguage(r.desired), packLanguage(r.supported)
		for _, s := range m.candidates[supported] {
			if m.supported[s.index].lsr&languageMask != supported {
				continue
			}
			// Insert in order.
			c := m.candidates[desired]
			c = append(c, candidate{s.index, r.distance})
			for i := len(c) - 1; i > 0 && c[i-1].index > c[i].index; i-- {
				c[i-1], c[i] = c[i], c[i-1]
			}
			m.candidates[desired] = c
		}
	}
	return m
}

// candidatesOf returns the supported locales that can match the language of d.
func (m *Matcher) candidatesOf(d *maximized) []candidate {
	if d.other != "" {
		return m.otherCandidates[d.other]
	}
	return m.candidates[d.lsr&languageMask]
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
		id, extensions := t.id()
		language := maximized{lsr: id.lsr & languageMask, other: id.long}
		if language == (maximized{}) {
			d.maximized = maximizeForMatch(id, extensions)
			language = d.maximized
		}
		candidates := m.candidatesOf(&language)
		if len(candidates) > 0 && id.lsr&(languageMask|longLanguage) != 0 {
			// Maximizing keeps the language, so skip it when nothing can match.
			d.maximized = maximizeForMatch(id, extensions)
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
	// lsr holds the language, script and region.
	lsr lsr
	// other holds a language of more than 3 letters, which lsr marks,
	// or the private use subtags of a tag without lsr.
	other string
	// pseudo is 'A', 'B' or 'C' for a pseudolocale, such as en-XA or en-PSACCENT.
	pseudo byte
	// explicit has a bit for each subtag that the locale itself has.
	explicit uint8
}

// sameLanguage reports whether m and o have the same language.
func (m *maximized) sameLanguage(o *maximized) bool {
	return (m.lsr^o.lsr)&(languageMask|longLanguage) == 0 && m.other == o.other
}

// The bits of maximized.explicit.
const (
	explicitRegion = 1 << iota
	explicitScript
	explicitLanguage

	explicitAll = explicitLanguage | explicitScript | explicitRegion
)

// maximizeForMatch maximizes the tag of id and extensions like ICU, which leaves
// und, private use tags and pseudolocales alone and gives unknown languages
// the likely subtags of und.
func maximizeForMatch(id packedID, extensions string) maximized {
	if id == (packedID{}) && (extensions == "" || strings.HasPrefix(extensions, "x-")) {
		return maximized{other: extensions, explicit: explicitAll}
	}
	// The region XA, XB or XC: X is 24, and A to C are 1 to 3.
	r := id.lsr & regionMask
	if c := r >> 5 & 31; r>>10 == 24 && 1 <= c && c <= 3 && r&31 == 0 {
		return maximized{
			lsr:      id.lsr,
			other:    id.long,
			pseudo:   byte('A' - 1 + c),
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
		m := maximized{lsr: id.lsr, other: id.long, pseudo: pseudo, explicit: explicitAll}
		if r == 0 {
			m.lsr |= packRegion(region)
			m.explicit = explicitLanguage | explicitScript
		}
		return m
	}
	m := maximized{other: id.long}
	if id.lsr&(languageMask|longLanguage) != 0 {
		m.explicit |= explicitLanguage
	}
	if s := id.lsr & scriptMask; s != 0 && s != zzzzScript {
		m.explicit |= explicitScript
	}
	if r != 0 && r != zzRegion {
		m.explicit |= explicitRegion
	}
	full, ok := id.lsr.maximize()
	if !ok {
		// Keep the language, which has no likely subtags.
		full, _ = (id.lsr & (scriptMask | regionMask)).maximize()
		full = full&^languageMask | id.lsr&(languageMask|longLanguage)
	}
	m.lsr = full
	return m
}

// equivalent reports whether m and o differ at most in their explicit subtags.
func (m maximized) equivalent(o maximized) bool {
	return m.lsr == o.lsr && m.other == o.other && m.pseudo == o.pseudo
}

// moreLikelyThan reports whether m wins a tie with o, as in ICU, by having
// the likely script of their language or, with the same script, its likely region.
func (m *maximized) moreLikelyThan(o *maximized) bool {
	if !m.sameLanguage(o) || m.pseudo != o.pseudo {
		return false
	}
	l, ok := likely(m.lsr & (languageMask | longLanguage))
	if !ok || m.pseudo != 0 {
		l, _ = likely(0)
	}
	switch {
	case (m.lsr^o.lsr)&scriptMask != 0:
		return m.pseudo == 0 && m.lsr&scriptMask == l&scriptMask
	case (m.lsr^o.lsr)&regionMask != 0:
		return m.lsr&regionMask == l&regionMask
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
	// rules holds the region rules from the first to the last
	// that can match the locale.
	rules []packedRegionRule
}

// newSupportedLocale returns m as distance compares it.
func newSupportedLocale(m maximized) supportedLocale {
	s := supportedLocale{maximized: m, partitions: regionPartitionsOf(m.lsr)}
	rules := packedRegionRules[:]
	first, end := len(rules), 0
	for i := range rules {
		r := &rules[i]
		if r.supported.matches(&m, s.partitions) ||
			!r.oneway && r.desired.matches(&m, s.partitions) {
			first, end = min(first, i), i+1
		}
	}
	if first < end {
		s.rules = rules[first:end]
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
		if !d.sameLanguage(s) || d.pseudo != s.pseudo {
			dist += defaultLanguageDistance
		}
		if (d.lsr^s.lsr)&scriptMask != 0 || d.pseudo != s.pseudo {
			dist += defaultScriptDistance
		}
		if (d.lsr^s.lsr)&regionMask != 0 {
			dist += defaultRegionDistance
		}
	} else {
		dist = languageDist
		if dist<<microBits <= limit && (d.lsr^s.lsr)&scriptMask != 0 {
			dist += scriptDistance(d, s)
		}
		if dist<<microBits <= limit && (d.lsr^s.lsr)&regionMask != 0 {
			dist += regionDistance(desired, supported, limit>>microBits-dist)
		}
	}
	if dist == 0 {
		return int(d.explicit ^ s.explicit)
	}
	return dist << microBits
}

// scriptDistance returns the distance from desired to supported, whose scripts differ.
func scriptDistance(desired, supported *maximized) int {
	// A language that lsr can't hold matches no rule: the mask keeps its mark.
	const mask = languageMask | longLanguage | scriptMask
	key := packedScriptRule{desired: desired.lsr & mask, supported: supported.lsr & mask}
	if i, ok := slices.BinarySearchFunc(packedScriptRules[:], key, comparePairs); ok {
		return packedScriptRules[i].distance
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
		desired.partitions = regionPartitionsOf(desired.lsr)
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
	rules []packedRegionRule, desired, supported *maximized, d, s uint64,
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

// regionPartitionsOf returns the partitions of the region of l, or partition 0
// for an unknown region.
func regionPartitionsOf(l lsr) uint64 {
	if k := uint64(l & regionMask); partitionRegions.has(k) {
		return packedPartitions[partitionRegions.rank(k)]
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

// regionPartition holds the partitions that a region intersects.
type regionPartition struct {
	region     string
	partitions uint64
}

// packedScriptRule is a scriptRule with the language and script of each side packed.
type packedScriptRule struct {
	desired, supported lsr
	distance           int
}

// comparePairs compares a and b by their desired and then supported subtags.
func comparePairs(a, b packedScriptRule) int {
	return cmp.Or(cmp.Compare(a.desired, b.desired),
		cmp.Compare(a.supported, b.supported))
}

// packedRegionRule is a regionRule with its sides packed.
type packedRegionRule struct {
	desired, supported packedRegionSubtags
	distance           int
	oneway             bool
}

// packedRegionSubtags is a side of a packedRegionRule: mask has the slots
// of the language and the script of lsr, unless they're "*".
type packedRegionSubtags struct {
	lsr, mask  lsr
	partitions uint64
}

// matches reports whether r matches m with a region in the partition p.
func (r *packedRegionSubtags) matches(m *maximized, p uint64) bool {
	return r.partitions&p != 0 && m.lsr&r.mask == r.lsr
}
