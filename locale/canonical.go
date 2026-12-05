package locale

import (
	"slices"
	"strings"
)

// aliasRule is an alias rule of Annex C of TR35:
// it replaces the subtags of from in a language identifier with those of to.
type aliasRule struct{ from, to subtags }

// subtags holds the language, script, region and variants of a languageID,
// each as offset<<8 | length in [aliasSubtags]. The region of a territory alias
// with more than one replacement holds them all, separated by spaces,
// in the order of the alias data, such as RU AM AZ for SU.
type subtags [4]uint32

func (s *subtags) field(i int) string {
	return aliasSubtags[s[i]>>8 : s[i]>>8+s[i]&0xff]
}

func (s *subtags) language() string { return s.field(0) }
func (s *subtags) script() string   { return s.field(1) }
func (s *subtags) region() string   { return s.field(2) }
func (s *subtags) variants() string { return s.field(3) }

// ruleIndex holds the positions in aliasRules of the rules whose first
// nonempty field, in the order language, script, region and variants,
// has a subtag. A rule can match only language identifiers that have that subtag.
type ruleIndex struct {
	language, script, region, variant subtagIndex
}

var rulesBySubtag = indexRules()

func indexRules() ruleIndex {
	var x ruleIndex
	for i := range aliasRules {
		from := &aliasRules[i].from
		switch {
		case from.language() != "":
			x.language.add(from.language(), i)
		case from.script() != "":
			x.script.add(from.script(), i)
		case from.region() != "":
			x.region.add(from.region(), i)
		default:
			v, _, _ := strings.Cut(from.variants(), "-")
			x.variant.add(v, i)
		}
	}
	return x
}

// subtagIndex maps subtags to the positions of rules. Most subtags have none,
// such as en and US, and pairs tells those of two letters apart faster than the map.
type subtagIndex struct {
	positions map[string][]int
	// pairs has the bit of pairBit for each subtag of two letters in positions.
	pairs [26*26/64 + 1]uint64
}

func (x *subtagIndex) add(subtag string, i int) {
	if x.positions == nil {
		x.positions = make(map[string][]int)
	}
	x.positions[subtag] = append(x.positions[subtag], i)
	if word, bit, ok := pairBit(subtag); ok {
		x.pairs[word] |= bit
	}
}

// get returns the positions of the rules of subtag.
func (x *subtagIndex) get(subtag string) []int {
	word, bit, ok := pairBit(subtag)
	if subtag == "" || ok && x.pairs[word]&bit == 0 {
		return nil
	}
	return x.positions[subtag]
}

// pairBit returns the word and the bit of subtag in a bitmap of the subtags
// of two letters, ignoring case, and reports whether subtag has two letters.
func pairBit(subtag string) (int, uint64, bool) {
	if len(subtag) != 2 {
		return 0, 0, false
	}
	a, b := (subtag[0]|0x20)-'a', (subtag[1]|0x20)-'a'
	if a >= 26 || b >= 26 {
		return 0, 0, false
	}
	i := int(a)*26 + int(b)
	return i / 64, 1 << (i % 64), true
}

// canonicalizeID replaces id with its canonical form according to
// the section Processing LanguageIds of Annex C of TR35:
// it applies the first alias rule that matches id until none does.
func canonicalizeID(id *languageID) {
	for {
		r := firstRule(id)
		if r == nil {
			return
		}
		*id = r.apply(*id)
	}
}

// firstRule returns the first rule of aliasRules that matches id, or nil if none does.
func firstRule(id *languageID) *aliasRule {
	first := len(aliasRules)
	find := func(positions []int) {
		for _, i := range positions {
			if i >= first {
				return
			}
			if aliasRules[i].matches(id) {
				first = i
				return
			}
		}
	}
	find(rulesBySubtag.language.get(id.language))
	find(rulesBySubtag.script.get(id.script))
	find(rulesBySubtag.region.get(id.region))
	if id.variants != "" {
		for v := range strings.SplitSeq(id.variants, "-") {
			find(rulesBySubtag.variant.get(v))
		}
	}
	if first == len(aliasRules) {
		return nil
	}
	return &aliasRules[first]
}

// matches reports whether each field of id includes the subtags of that field of r.from.
func (r *aliasRule) matches(id *languageID) bool {
	from := &r.from
	// Variants first: most rules of a language have some, such as zh-guoyu,
	// and most identifiers have none.
	if from[3] != 0 && (id.variants == "" || !hasVariants(id.variants, from.variants())) {
		return false
	}
	return (from[0] == 0 || from.language() == id.language) &&
		(from[1] == 0 || from.script() == id.script) &&
		(from[2] == 0 || from.region() == id.region)
}

// hasVariants reports whether the variants in set include each of those in subset.
// Both join their variants with "-".
func hasVariants(set, subset string) bool {
	if subset == "" {
		return true
	}
	for v := range strings.SplitSeq(subset, "-") {
		if !hasVariant(set, v) {
			return false
		}
	}
	return true
}

// hasVariant reports whether variants, joined by "-", include v.
func hasVariant(variants, v string) bool {
	for s := range strings.SplitSeq(variants, "-") {
		if s == v {
			return true
		}
	}
	return false
}

// apply returns id with the subtags of r.from replaced by those of r.to.
// A field that r.from lacks gets the subtags of r.to only if it is empty in id.
// r must match id, so id has the subtags of each field of r.from.
func (r *aliasRule) apply(id languageID) languageID {
	from, to := &r.from, &r.to
	if from[0] != 0 || id.language == "" {
		id.language = to.language()
	}
	if from[1] != 0 || id.script == "" {
		id.script = to.script()
	}
	if from[2] != 0 || id.region == "" {
		id.region = to.region()
		if len(id.region) > 3 { // More than one, as a region has 2 letters or 3 digits.
			id.region = likelyRegion(id, id.region)
		}
	}
	if from[3] != 0 || to[3] != 0 {
		id.variants = replaceVariants(id.variants, from.variants(), to.variants())
	}
	return id
}

// replaceVariants returns the variants of source without those of from,
// and with those of to, sorted. Each joins its variants with "-".
// If from is "", it returns the variants of to only if source has none.
func replaceVariants(source, from, to string) string {
	if from == "" {
		if source == "" {
			return to
		}
		return source
	}
	var buf [8]string
	variants := buf[:0]
	for v := range strings.SplitSeq(source, "-") {
		if !hasVariant(from, v) {
			variants = append(variants, v)
		}
	}
	if to != "" {
		for v := range strings.SplitSeq(to, "-") {
			if !slices.Contains(variants, v) {
				variants = append(variants, v)
			}
		}
	}
	slices.Sort(variants)
	return strings.Join(variants, "-")
}

// likelyRegion returns the replacement region of a territory alias with regions,
// separated by spaces, according to the territory exception of Annex C of TR35:
// the likely region of the language and script of id if regions holds it,
// or else the first of regions.
func likelyRegion(id languageID, regions string) string {
	m, _ := maximize(languageID{language: id.language, script: id.script})
	for region := range strings.SplitSeq(regions, " ") {
		if region == m.region {
			return region
		}
	}
	first, _, _ := strings.Cut(regions, " ")
	return first
}
