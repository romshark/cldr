package locale

import (
	"cmp"
	"slices"
)

// Maximize adds the [likely subtags] of t:
//
//	locale.MustParse("zh-TW").Maximize()  // zh-Hant-TW
//	locale.MustParse("und-AF").Maximize() // fa-Arab-AF
//
// If CLDR has none, as for qaa (the first language code for private use), it returns t.
//
// [likely subtags]: https://www.unicode.org/reports/tr35/#Likely_Subtags
func (t Tag) Maximize() Tag {
	if l, ok := t.lsr.maximize(); ok {
		t.lsr = l
	}
	return t
}

// maximize adds the likely subtags of l and reports whether CLDR has any.
func (l lsr) maximize() (lsr, bool) {
	// Zzzz and ZZ mean unknown.
	if l&scriptMask == zzzzScript {
		l &^= scriptMask
	}
	if l&regionMask == zzRegion {
		l &^= regionMask
	}
	if l&longLanguage != 0 {
		return l, false
	}
	language, script, region := l&languageMask, l&scriptMask, l&regionMask
	if language != 0 && script != 0 && region != 0 {
		return l, true
	}
	if language != 0 {
		// Look up language_script or language_region, since l has at most one
		// of them, and then language. likelySubtags has few such keys.
		m, more, ok := likelyOfLanguage(language)
		if more && (script != 0 || region != 0) {
			if found, ok2 := likely(l); ok2 {
				m, ok = found, true
			}
		}
		if ok && script == 0 {
			l |= m & scriptMask
		}
		if ok && region == 0 {
			l |= m & regionMask
		}
		return l, ok
	}
	// Look up und_script_region, und_script, und_region and und.
	// A key that lacks an empty subtag equals an earlier one.
	for i := range 4 {
		var key lsr
		if i < 2 {
			key |= script
		} else if script == 0 {
			continue
		}
		if i%2 == 0 {
			key |= region
		} else if region == 0 {
			continue
		}
		if m, ok := likely(key); ok {
			l = m&languageMask | script | region
			if script == 0 {
				l |= m & scriptMask
			}
			if region == 0 {
				l |= m & regionMask
			}
			return l, true
		}
	}
	return l, false
}

// Minimize removes the [likely subtags] of t, those that [Tag.Maximize] adds:
//
//	locale.MustParse("en-Latn-US").Minimize() // en
//	locale.MustParse("zh-Hant-TW").Minimize() // zh-TW
//
// The region wins over the script, though zh-Hant (Traditional Chinese) would also
// maximize to zh-Hant-TW (Traditional Chinese in Taiwan).
// If CLDR has none, as for qaa (the first language code for private use), it returns t.
//
// [likely subtags]: https://www.unicode.org/reports/tr35/#Likely_Subtags
func (t Tag) Minimize() Tag {
	if l, ok := t.lsr.minimize(); ok {
		t.lsr = l
	}
	return t
}

// minimize removes the likely subtags of l and reports whether CLDR has any.
func (l lsr) minimize() (lsr, bool) {
	full, ok := l.maximize()
	if !ok {
		return l, false
	}
	for _, trial := range [...]lsr{
		full & languageMask,
		full & (languageMask | regionMask),
		full & (languageMask | scriptMask),
	} {
		if m, ok := trial.maximize(); ok && m == full {
			return trial, true
		}
	}
	return full, true
}

// likelyID is like likely, for an unpacked id.
func likelyID(id languageID) (languageID, bool) {
	p := id.packed()
	if p.long != "" {
		return languageID{}, false
	}
	l, ok := likely(p.lsr)
	if !ok {
		return languageID{}, false
	}
	return packedID{lsr: l}.unpacked(), true
}

// likely looks up l in the tables of likely subtags.
func likely(l lsr) (lsr, bool) {
	if l&longLanguage != 0 {
		return 0, false
	}
	if l&languageMask != 0 && l&(scriptMask|regionMask) == 0 {
		m, _, ok := likelyOfLanguage(l)
		return m, ok
	}
	i, ok := slices.BinarySearchFunc(likelyTable[:], l, func(p [2]lsr, l lsr) int {
		return cmp.Compare(p[0], l)
	})
	if !ok {
		return 0, false
	}
	return likelyTable[i][1], true
}

// likelyLanguage holds the likely script and region of a language, such as Latn
// and US for en. The language is packed by [packSlots], and subtags is
// more<<15 | script<<8 | region. more marks the languages that [likelySubtags]
// has with a script or region, such as zh for zh-TW. script and region are
// indexes of the 4-byte scripts of [likelyScripts] and the 3-byte regions
// of [likelyRegions].
type likelyLanguage struct{ language, subtags uint16 }

// likelyOfLanguage looks up the language of l in [likelyLanguages],
// and reports whether [likelySubtags] has it too.
func likelyOfLanguage(l lsr) (m lsr, more, ok bool) {
	k := uint16(l >> 35)
	lo, hi := 0, len(likelyLanguages)
	for lo < hi {
		h := int(uint(lo+hi) >> 1)
		if likelyLanguages[h].language < k {
			lo = h + 1
		} else {
			hi = h
		}
	}
	if lo == len(likelyLanguages) || likelyLanguages[lo].language != k {
		return 0, false, false
	}
	subtags := likelyLanguages[lo].subtags
	s, r := int(subtags>>8&0x7f), int(subtags&0xff)
	m = l&languageMask | packScript(likelyScripts[4*s:4*s+4]) |
		packRegion(likelyRegions[3*r:3*r+3])
	return m, subtags>>15 != 0, true
}

// isLikelyScript reports whether the script of l is the likely script
// of its language. A language without likely subtags, such as und,
// the language of [Root], has none.
func (l lsr) isLikelyScript() bool {
	if l&languageMask == 0 {
		return false
	}
	m, _, ok := likelyOfLanguage(l & languageMask)
	return ok && m&scriptMask == l&scriptMask
}

// table holds sorted records of width bytes, each starting with a key of keyWidth bytes.
type table struct {
	keyWidth, width int
	records         string
}
