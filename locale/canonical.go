package locale

import (
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/phash"
)

// aliasRule is an alias rule of Annex C of TR35:
// it replaces the subtags of from in a language identifier with those of to.
type aliasRule struct{ from, to subtags }

// subtags holds the language, script, region and variants of a languageID,
// each as offset<<8 | length in [aliasSubtags]. The region of a territory alias
// with more than one replacement holds them all, separated by spaces,
// in the order of the alias data, such as RU AM AZ for SU.
type subtags [4]uint32

func (s *subtags) field(i int) string { return aliasSubtag(s[i]) }

func (s *subtags) language() string { return s.field(0) }
func (s *subtags) script() string   { return s.field(1) }
func (s *subtags) region() string   { return s.field(2) }
func (s *subtags) variants() string { return s.field(3) }

// aliasSubtag returns the subtags at offset<<8 | length r in [aliasSubtags].
func aliasSubtag(r uint32) string { return aliasSubtags[r>>8 : r>>8+r&0xff] }

// aliasTable maps aliases to their replacements.
type aliasTable struct {
	aliases phash.Table
	// replacements holds the replacement of each alias at its index,
	// as offset<<8 | length in [aliasSubtags].
	replacements []uint32
}

// replacement returns the replacement of alias in t, and reports whether t has it.
func replacement[K string | []byte](t *aliasTable, alias K) (string, bool) {
	i, ok := phash.Find(&t.aliases, alias)
	if !ok {
		return "", false
	}
	return aliasSubtag(t.replacements[i]), true
}

// ruleIndex holds the positions in aliasRules of the rules whose first
// nonempty field, in the order language, script, region and variants,
// has a subtag. A rule can match only language identifiers that have that subtag.
type ruleIndex struct {
	language, script, region, variant subtagIndex
}

// subtagIndex holds the positions of the rules of each subtag i of subtags
// in positions[starts[i]:starts[i+1]]. Most subtags have none, such as en
// and US, and pairs tells those of two letters apart faster than subtags.
type subtagIndex struct {
	subtags           phash.Table
	starts, positions []uint16
	// pairs has the bit of pairBit for each subtag of two letters in subtags.
	pairs [26*26/64 + 1]uint64
}

// slotRules finds the rules of packed languages or regions in a [subtagIndex].
// indexes[keys.rank(k)] is the index of k in the subtagIndex.
type slotRules struct {
	keys    slotIndex
	indexes []uint16
}

// rules returns the positions in x of the rules of the packed subtag k.
func (r *slotRules) rules(x *subtagIndex, k uint64) []uint16 {
	if !r.keys.has(k) {
		return nil
	}
	return x.positionsOf(int(r.indexes[r.keys.rank(k)]))
}

// positionsOf returns the positions of the rules of subtag i of x.
func (x *subtagIndex) positionsOf(i int) []uint16 {
	return x.positions[x.starts[i]:x.starts[i+1]]
}

// rulesOf returns the positions in x of the rules of subtag.
func rulesOf[S string | []byte](x *subtagIndex, subtag S) []uint16 {
	word, bit, ok := pairBit(subtag)
	if len(subtag) == 0 || ok && x.pairs[word]&bit == 0 {
		return nil
	}
	i, ok := phash.Find(&x.subtags, subtag)
	if !ok {
		return nil
	}
	return x.positionsOf(i)
}

// pairBit returns the word and the bit of subtag in a bitmap of the subtags
// of two letters, ignoring case, and reports whether subtag has two letters.
func pairBit[S string | []byte](subtag S) (int, uint64, bool) {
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

// canonicalizeID is [canonicalize] for an unpacked id.
func canonicalizeID(id *languageID) {
	p := id.packed()
	canonicalize(&p)
	*id = p.unpacked()
}

// canonicalize replaces id with its canonical form, as in the section
// Processing LanguageIds of Annex C of TR35, by applying the first alias rule
// that matches until none does.
func canonicalize(id *packedID) {
	for {
		i, ok := firstRule(id)
		if !ok {
			return
		}
		*id = packedRules[i].apply(&aliasRules[i], *id)
	}
}

// packedRule is an [aliasRule] with the language, script and region of each side
// packed, and mask covers those that from has. If a territory alias has more
// than one replacement region, regions is true and to has none.
type packedRule struct {
	from, to, mask lsr
	regions        bool
}

func (s *subtags) unpacked() languageID {
	return languageID{s.language(), s.script(), s.region(), s.variants()}
}

// firstRule returns the index of the first rule of aliasRules that matches id,
// and reports whether one does.
func firstRule(id *packedID) (int, bool) {
	first := len(aliasRules)
	find := func(positions []uint16) {
		for _, i := range positions {
			if int(i) >= first {
				return
			}
			if packedRules[i].matches(&aliasRules[i], id) {
				first = int(i)
				return
			}
		}
	}
	// No rule has a long language.
	if k := uint64(id.lsr>>35) & (1<<15 - 1); k != 0 {
		find(rulesByLanguage.rules(&rulesBySubtag.language, k))
	}
	if s := id.lsr & scriptMask; s != 0 {
		for i, k := range rulesByScript {
			if k == s {
				find(rulesBySubtag.script.positionsOf(i))
			}
		}
	}
	if k := uint64(id.lsr & regionMask); k != 0 {
		find(rulesByRegion.rules(&rulesBySubtag.region, k))
	}
	if id.variants != "" {
		for v := range strings.SplitSeq(id.variants, "-") {
			find(rulesOf(&rulesBySubtag.variant, v))
		}
	}
	return first, first < len(aliasRules)
}

// matches reports whether id has every subtag of r.from, which p packs.
func (p *packedRule) matches(r *aliasRule, id *packedID) bool {
	// Variants first: most rules of a language have some, such as zh-guoyu,
	// and most identifiers have none.
	if r.from[3] != 0 &&
		(id.variants == "" || !hasVariants(id.variants, r.from.variants())) {
		return false
	}
	return id.lsr&p.mask == p.from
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

// apply returns id with the subtags of r.from, which p packs, replaced by those
// of r.to. A field that r.from lacks takes that of r.to only if id lacks it too.
// r must match id.
func (p *packedRule) apply(r *aliasRule, id packedID) packedID {
	var replace lsr
	if p.mask&languageMask != 0 || id.lsr&(languageMask|longLanguage) == 0 {
		replace |= languageMask
	}
	if p.mask&scriptMask != 0 || id.lsr&scriptMask == 0 {
		replace |= scriptMask
	}
	if p.mask&regionMask != 0 || id.lsr&regionMask == 0 {
		replace |= regionMask
	}
	id.lsr = id.lsr&^replace | p.to&replace
	if p.regions && replace&regionMask != 0 {
		id.lsr |= likelyRegion(id.lsr, r.to.region())
	}
	if r.from[3] != 0 || r.to[3] != 0 {
		id.variants = replaceVariants(id.variants, r.from.variants(), r.to.variants())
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

// likelyRegion returns the replacement region of a territory alias with
// the space-separated regions, following the territory exception of Annex C
// of TR35. It's the likely region of l if regions holds it, or else the first.
func likelyRegion(l lsr, regions string) lsr {
	m, _ := (l &^ regionMask).maximize()
	for region := range strings.SplitSeq(regions, " ") {
		if r := packRegion(region); r == m&regionMask {
			return r
		}
	}
	first, _, _ := strings.Cut(regions, " ")
	return packRegion(first)
}
