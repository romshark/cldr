package locale

import (
	"cmp"
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/romshark/cldr/internal/localehook"
	"github.com/romshark/cldr/internal/test"
)

// TestPackedCodes ensures that undLanguage, zzzzScript and zzRegion are what
// [packLanguage], [packScript] and [packRegion] return.
func TestPackedCodes(t *testing.T) {
	test.RequireEqual(t, packLanguage("und"), undLanguage)
	test.RequireEqual(t, packScript("Zzzz"), zzzzScript)
	test.RequireEqual(t, packRegion("ZZ"), zzRegion)
}

// TestPackHook ensures that [localehook.Pack] reads the packed subtags of a tag.
func TestPackHook(t *testing.T) {
	test.RequireEqual(t, 0, unsafe.Offsetof(Tag{}.lsr))
	for _, s := range [...]string{"und", "en", "zh-Hant-TW", "es-419", "abcdef", "xyz"} {
		tag := MustParse(s)
		k, ok := localehook.Pack(unsafe.Pointer(&tag))
		test.RequireEqual(t, uint64(tag.lsr), k, "%s", s)
		test.RequireEqual(t, tag.lsr&longLanguage == 0, ok, "%s", s)
	}
}

// TestIsScriptHook ensures that [localehook.IsScript] knows
// the scripts of CLDR in any case.
func TestIsScriptHook(t *testing.T) {
	f := func(t *testing.T, code string, expect bool) {
		t.Helper()
		test.RequireEqual(t, expect, localehook.IsScript(code), "%q", code)
	}
	f(t, "Latn", true)
	f(t, "latn", true)
	f(t, "Latf", true)
	f(t, "Xxxx", false)
	f(t, "true", false)
	f(t, "1234", false)
	f(t, "lat", false)
	f(t, "latin", false)
	f(t, "", false)
}

// TestLongLanguage ensures that a tag with a language of 5 to 8 letters,
// which doesn't pack, keeps it before its variants and extensions.
func TestLongLanguage(t *testing.T) {
	tag := MustParse("ABCDEFG-latn-us-fonipa-u-ca-gregory-x-foo")
	test.RequireEqual(t, "abcdefg-Latn-US-fonipa-u-ca-gregory-x-foo", tag.String())
	test.RequireEqual(t, "abcdefg", tag.Language())
	test.RequireEqual(t, "Latn", tag.Script())
	test.RequireEqual(t, "US", tag.Region())
	test.RequireDeepEqual(t, []string{"fonipa"}, tag.Variants())
	test.RequireEqual(t, "gregory", tag.Keyword("ca"))
	test.RequireEqual(t, tag, tag.Maximize())
	test.RequireEqual(t, MustParse("abcdefg-Latn-US-u-ca-gregory-x-foo"), tag.Parent())
	test.RequireEqual(t, MustParse("und-u-ca-gregory-x-foo"),
		tag.Parent().Parent().Parent())
	test.RequireEqual(t,
		`locale: validating "abcdefg-Latn-US-fonipa-u-ca-gregory-x-foo": `+
			`invalid language "abcdefg"`,
		tag.Validate().Error())
}

// TestUnlistedSubtags ensures that subtags that CLDR doesn't list
// unpack in canonical case.
func TestUnlistedSubtags(t *testing.T) {
	tag := MustParse("XYZ-ABCD-YY")
	test.RequireEqual(t, "xyz-Abcd-YY", tag.String())
	test.RequireEqual(t, "xyz", tag.Language())
	test.RequireEqual(t, "Abcd", tag.Script())
	test.RequireEqual(t, "YY", tag.Region())
	test.RequireEqual(t, `locale: validating "xyz-Abcd-YY": invalid language "xyz"`,
		tag.Validate().Error())
	test.RequireEqual(t, `locale: validating "en-Abcd": invalid script "Abcd"`,
		MustParse("en-abcd").Validate().Error())
	test.RequireEqual(t, "555", MustParse("en-555").Region())

	tag = MustParse("abcdef-abcd-fonipa-1994-u-ca-buddhist")
	test.RequireEqual(t, "abcdef-Abcd-1994-fonipa-u-ca-buddhist", tag.String())
	test.RequireEqual(t, "abcdef", tag.Language())
	test.RequireEqual(t, "Abcd", tag.Script())
	test.RequireDeepEqual(t, []string{"1994", "fonipa"}, tag.Variants())
	test.RequireEqual(t, "buddhist", tag.Keyword("ca"))
	test.RequireEqual(t, MustParse("abcdef-Abcd-1994-u-ca-buddhist"), tag.Parent())
	test.RequireEqual(t, 0.0, testing.AllocsPerRun(10, func() { _ = tag.Script() }))

	tag = MustParse("en-Abcd-1994")
	test.RequireEqual(t, "Abcd", tag.Script())
	test.RequireEqual(t, MustParse("en-Abcd"), tag.Parent())
	test.RequireEqual(t, "en-Abcd-US-1994", tag.Maximize().String())
	test.RequireEqual(t, "en-Abcd-1994", tag.Maximize().Minimize().String())
	test.RequireEqual(t, Root, tag.Parent().Parent())
}

// BenchmarkAccessors measures [Tag.Language], [Tag.Script] and [Tag.Region].
func BenchmarkAccessors(b *testing.B) {
	for _, s := range [...]string{"en", "zh-Hant-TW", "yue-Hant-HK", "es-419"} {
		tag := MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_, _, _ = tag.Language(), tag.Script(), tag.Region()
			}
		})
	}
}

// BenchmarkTagMap measures looking up tags in a map, as a cache of formats does.
func BenchmarkTagMap(b *testing.B) {
	m := make(map[Tag]int)
	for i, s := range [...]string{
		"en", "en-GB", "de", "de-CH", "fr", "fr-CA", "es", "es-419", "pt-BR", "pt-PT",
		"zh-Hans", "zh-Hant-TW", "ja", "ko", "ar", "hi", "ru", "tr", "pl", "uk",
	} {
		m[MustParse(s)] = i
	}
	for _, s := range [...]string{"en", "zh-Hant-TW"} {
		tag := MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = m[tag]
			}
		})
	}
}

func newSlotIndex(keys []uint64) (x slotIndex) {
	for _, k := range keys {
		x.bits[k/64] |= 1 << (k % 64)
	}
	n := 0
	for w, word := range x.bits {
		x.ranks[w] = uint16(n)
		n += bits.OnesCount64(word)
	}
	return x
}

// codeSlots returns the codes of c, of up to 3 characters, packed.
func codeSlots(c *codeSet) []uint64 {
	keys := make([]uint64, 0, len(c.codes)/c.width)
	for i := 0; i < len(c.codes); i += c.width {
		keys = append(keys, packSlots(c.codes[i:i+c.width], 3))
	}
	return keys
}

// TestCodeIndexes ensures that languageCodes, regionCodes and scriptCodes
// find the codes of languages, regions and scripts, the first two at their indexes.
func TestCodeIndexes(t *testing.T) {
	keys := codeSlots(&languages)
	test.RequireEqual(t, newSlotIndex(keys), languageCodes)
	for i, k := range keys {
		test.RequireEqual(t, i, languageCodes.rank(k))
	}
	test.RequireEqual(t, newSlotIndex(codeSlots(&regions)), regionCodes)

	n := 0
	for i := 0; i < len(scripts.codes); i += 4 {
		e, ok := scriptEntry(packScript(scripts.codes[i : i+4]))
		test.RequireTrue(t, ok, "%s", scripts.codes[i:i+4])
		test.RequireEqual(t, i/4, int(e&scriptIndex))
		if e&rightToLeft != 0 {
			n++
		}
	}
	test.RequireEqual(t, len(rightToLeftScripts.codes)/4, n)
	for i := 0; i < len(rightToLeftScripts.codes); i += 4 {
		e, _ := scriptEntry(packScript(rightToLeftScripts.codes[i : i+4]))
		test.RequireTrue(t, e&rightToLeft != 0, "%s", rightToLeftScripts.codes[i:i+4])
	}
	count := 0
	for _, e := range scriptCodes {
		if e != 0 {
			count++
		}
	}
	test.RequireEqual(t, len(scripts.codes)/4, count)
	_, ok := scriptEntry(0)
	test.RequireFalse(t, ok)
}

// TestCodesBySlots ensures that language and region return every code
// of 2 letters and of 3 digits from its slots.
func TestCodesBySlots(t *testing.T) {
	for a := 'a'; a <= 'z'; a++ {
		for b := 'a'; b <= 'z'; b++ {
			s := string([]rune{a, b})
			test.RequireEqual(t, s, packLanguage(s).language())
			s = strings.ToUpper(s)
			test.RequireEqual(t, s, packRegion(s).region())
		}
	}
	for i := range 1000 {
		s := fmt.Sprintf("%03d", i)
		test.RequireEqual(t, s, packRegion(s).region())
	}
}

// TestPackedRules ensures that packedRules holds the rules of aliasRules packed,
// and that rulesByLanguage, rulesByScript and rulesByRegion find the rules
// of rulesBySubtag.
func TestPackedRules(t *testing.T) {
	test.RequireEqual(t, len(aliasRules), len(packedRules))
	for i := range aliasRules {
		r := &aliasRules[i]
		from, to := r.from.unpacked(), r.to.unpacked()
		p := packedRule{regions: len(to.region) > 3}
		p.from = languageID{from.language, from.script, from.region, ""}.packed().lsr
		if p.regions {
			to.region = ""
		}
		p.to = languageID{to.language, to.script, to.region, ""}.packed().lsr
		for j, mask := range [...]lsr{languageMask, scriptMask, regionMask} {
			if r.from[j] != 0 {
				p.mask |= mask
			}
		}
		test.RequireEqual(t, p, packedRules[i], "%s", from.tag())
	}

	for _, c := range [...]struct {
		subtags *subtagIndex
		rules   *slotRules
	}{
		{&rulesBySubtag.language, &rulesByLanguage},
		{&rulesBySubtag.region, &rulesByRegion},
	} {
		var keys []uint64
		for i := range c.subtags.subtags.Len() {
			subtag := c.subtags.subtags.Key(i)
			// firstRule finds no rule of a long language.
			test.RequireTrue(t, len(subtag) <= 3, "%s", subtag)
			k := packSlots(subtag, 3)
			keys = append(keys, k)
			test.RequireDeepEqual(t,
				c.subtags.positionsOf(i),
				c.rules.rules(c.subtags, k),
			)
		}
		test.RequireEqual(t, newSlotIndex(keys), c.rules.keys)
		test.RequireEqual(t, len(keys), len(c.rules.indexes))
	}
	x := &rulesBySubtag.script
	test.RequireEqual(t, x.subtags.Len(), len(rulesByScript))
	for i, k := range rulesByScript {
		test.RequireEqual(t, packScript(x.subtags.Key(i)), k)
	}
}

// TestPackedLocales ensures that likelyTable holds likelySubtags packed
// and sorted, and that parentLSRs holds parentIDs packed.
func TestPackedLocales(t *testing.T) {
	// The language, script and region take 3, 4 and 3 bytes.
	// Spaces pack like the end of a subtag.
	pack := func(r string) lsr {
		return packLanguage(r[:3]) | packScript(r[3:7]) | packRegion(r[7:])
	}
	var pairs [][2]lsr
	w := likelySubtags.width
	for i := 0; i < len(likelySubtags.records); i += w {
		r := likelySubtags.records[i : i+w]
		pairs = append(pairs, [2]lsr{pack(r[:10]), pack(r[10:])})
	}
	slices.SortFunc(pairs, func(a, b [2]lsr) int { return cmp.Compare(a[0], b[0]) })
	test.RequireDeepEqual(t, pairs, likelyTable[:])

	test.RequireEqual(t, len(parentIDs), len(parentLSRs))
	for i, id := range parentIDs {
		test.RequireEqual(t, id.packed(), packedID{lsr: parentLSRs[i]}, "%s", id.tag())
	}
}

// TestPackedMatchRules ensures that packedScriptRules, packedRegionRules
// and the partitions of regionPartitionsOf hold scriptRules, regionRules
// and regionPartitions packed.
func TestPackedMatchRules(t *testing.T) {
	var scriptRulesPacked []packedScriptRule
	for _, r := range scriptRules {
		scriptRulesPacked = append(scriptRulesPacked, packedScriptRule{
			desired:   packLanguage(r.desiredLanguage) | packScript(r.desiredScript),
			supported: packLanguage(r.supportedLanguage) | packScript(r.supportedScript),
			distance:  r.distance,
		})
	}
	slices.SortFunc(scriptRulesPacked, comparePairs)
	test.RequireDeepEqual(t, scriptRulesPacked, packedScriptRules[:])

	pack := func(r regionSubtags) packedRegionSubtags {
		p := packedRegionSubtags{partitions: r.partitions}
		if r.language != "*" {
			p.lsr |= packLanguage(r.language)
			p.mask |= languageMask | longLanguage
		}
		if r.script != "*" {
			p.lsr |= packScript(r.script)
			p.mask |= scriptMask
		}
		return p
	}
	test.RequireEqual(t, len(regionRules), len(packedRegionRules))
	for i, r := range regionRules {
		test.RequireEqual(t,
			packedRegionRule{pack(r.desired), pack(r.supported), r.distance, r.oneway},
			packedRegionRules[i])
	}

	var keys []uint64
	for _, p := range regionPartitions {
		keys = append(keys, packSlots(p.region, 3))
		test.RequireEqual(t, p.partitions, regionPartitionsOf(packRegion(p.region)),
			"%s", p.region)
	}
	test.RequireEqual(t, newSlotIndex(keys), partitionRegions)
	test.RequireEqual(t, len(keys), len(packedPartitions))
}
