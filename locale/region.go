package locale

import (
	"iter"
	"strings"

	"github.com/romshark/cldr/internal/phash"
)

// RegionContains reports whether the region group contains region, directly or not,
// according to the [territory containment] of CLDR:
//
//	locale.RegionContains("150", "DE") // true for Europe and Germany
//	locale.RegionContains("419", "MX") // true for Latin America and Mexico
//	locale.RegionContains("EU", "CH")  // false for the EU and Switzerland
//
// A region contains itself. Unlike in ICU, the World (001) contains groupings
// such as the EU, and the Americas (019) contain Latin America (419).
// Like [Parse], RegionContains ignores case and replaces deprecated codes,
// such as SU with RU.
//
// [territory containment]: https://www.unicode.org/reports/tr35/tr35-info.html#Supplemental_Territory_Containment
func RegionContains(group, region string) bool {
	i, ok1 := containmentIndex(region)
	j, ok2 := containmentIndex(group)
	if !ok1 || !ok2 {
		// A valid region outside the containment, such as ZZ, contains only itself.
		g, ok1 := canonicalRegion(group)
		r, ok2 := canonicalRegion(region)
		return ok1 && ok2 && g == r && regions.contains(r)
	}
	return i == j ||
		regionGroups[j] != 0 && regionContainers[i]>>(regionGroups[j]-1)&1 != 0
}

// Subregions returns an iterator over the regions that region contains directly,
// in sorted order, according to the [territory containment] of CLDR, such as
// the countries of Western Europe (155):
//
//	slices.Collect(locale.Subregions("155")) // [AT BE CH DE FR LI LU MC NL]
//
// Like ICU, Subregions omits groupings from larger regions, such as the EU
// from the World (001), so the subregions of 001 form a tree of continents,
// subcontinents and countries. Like [Parse], Subregions ignores case and replaces
// deprecated codes, such as QU with EU.
//
// [territory containment]: https://www.unicode.org/reports/tr35/tr35-info.html#Supplemental_Territory_Containment
func Subregions(region string) iter.Seq[string] {
	// Small enough to inline, so that ranging over it doesn't allocate.
	return strings.FieldsSeq(subregionsOf(region))
}

// subregionsOf returns the regions that [Subregions] yields, separated by spaces.
func subregionsOf(region string) string {
	i, ok := containmentIndex(region)
	if !ok || regionGroups[i] == 0 {
		return ""
	}
	g := regionGroups[i] - 1
	start := uint16(0)
	if g > 0 {
		start = subregionEnds[g-1]
	}
	return subregionCodes[start:subregionEnds[g]]
}

// containmentIndex returns the index in [containmentRegions] of the canonical form
// of the region subtag code, and reports whether it is there.
func containmentIndex(code string) (int, bool) {
	var b [3]byte
	switch {
	case len(code) == 2 && isAlpha(code):
		b[0], b[1] = code[0]&^0x20, code[1]&^0x20
	case len(code) == 3 && isDigit(code):
		copy(b[:], code)
	default:
		return 0, false
	}
	// The codes of containmentRegions are canonical, so a match needs no canonicalizeID.
	if i, ok := phash.Find(&containmentRegions, b[:len(code)]); ok {
		return i, true
	}
	r, _ := canonicalRegion(code)
	return phash.Find(&containmentRegions, r)
}

// canonicalRegion returns the region subtag code in canonical form,
// as [Parse] returns it, and reports whether code is well-formed.
func canonicalRegion(code string) (string, bool) {
	ok := len(code) == 2 && isAlpha(code) || len(code) == 3 && isDigit(code)
	if !ok {
		return "", false
	}
	r := packRegion(code)
	id := packedID{lsr: r}
	canonicalize(&id)
	if id.lsr == r {
		// Keep the case of a region that CLDR doesn't list, if canonical.
		return regions.canonical(code), true
	}
	return id.lsr.region(), true
}
