package locale

import (
	"cmp"
	"sort"
	"strings"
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
	if id, ok := maximize(t.id); ok {
		t.id = id
	}
	return t
}

// maximize adds the likely subtags of id and reports whether CLDR has any.
func maximize(id languageID) (languageID, bool) {
	// Zzzz and ZZ mean unknown.
	if id.script == "Zzzz" {
		id.script = ""
	}
	if id.region == "ZZ" {
		id.region = ""
	}
	if id.language != "" && id.script != "" && id.region != "" {
		return id, true
	}
	if id.language != "" {
		// Look up language_script or language_region, since id has at most one
		// of them, and then language. likelySubtags has few such keys.
		m, more, ok := likelyOfLanguage(id.language)
		if more && (id.script != "" || id.region != "") {
			key := languageID{language: id.language, script: id.script, region: id.region}
			if l, found := likely(key); found {
				m, ok = l, true
			}
		}
		if ok {
			id.script = cmp.Or(id.script, m.script)
			id.region = cmp.Or(id.region, m.region)
		}
		return id, ok
	}
	// Look up und_script_region, und_script, und_region and und.
	// A key that lacks an empty subtag equals an earlier one.
	for i := range 4 {
		var key languageID
		if i < 2 {
			key.script = id.script
		} else if id.script == "" {
			continue
		}
		if i%2 == 0 {
			key.region = id.region
		} else if id.region == "" {
			continue
		}
		if m, ok := likely(key); ok {
			id.language = m.language
			id.script = cmp.Or(id.script, m.script)
			id.region = cmp.Or(id.region, m.region)
			return id, true
		}
	}
	return id, false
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
	if id, ok := minimize(t.id); ok {
		t.id = id
	}
	return t
}

// minimize removes the likely subtags of id and reports whether CLDR has any.
func minimize(id languageID) (languageID, bool) {
	maximized, ok := maximize(id)
	if !ok {
		return id, false
	}
	full := languageID{
		language: maximized.language,
		script:   maximized.script,
		region:   maximized.region,
	}
	for _, trial := range [...]languageID{
		{language: full.language},
		{language: full.language, region: full.region},
		{language: full.language, script: full.script},
	} {
		if m, ok := maximize(trial); ok && m == full {
			trial.variants = id.variants
			return trial, true
		}
	}
	return maximized, true
}

// likely looks up id, which has no variants, in the tables of likely subtags.
func likely(id languageID) (languageID, bool) {
	width := likelySubtags.keyWidth - 4 - 3 // The script and region take 4 and 3 bytes.
	if len(id.language) > width {
		return languageID{}, false
	}
	if id.language != "" && id.script == "" && id.region == "" {
		id, _, ok := likelyOfLanguage(id.language)
		return id, ok
	}
	var buf [32]byte
	key := appendPadded(buf[:0], id.language, width)
	key = appendPadded(key, id.script, 4)
	key = appendPadded(key, id.region, 3)
	r, ok := likelySubtags.find(key)
	if !ok {
		return languageID{}, false
	}
	return languageID{
		language: strings.TrimRight(r[:width], " "),
		script:   r[width : width+4],
		region:   strings.TrimRight(r[width+4:], " "),
	}, true
}

// likelyLanguage holds the likely script and region of a language, such as Latn
// and US for en. The language is packed by [packSlots], and subtags is
// more<<15 | script<<8 | region. more marks the languages that [likelySubtags]
// has with a script or region, such as zh for zh-TW. script and region are
// indexes of the 4-byte scripts of [likelyScripts] and the 3-byte regions
// of [likelyRegions].
type likelyLanguage struct{ language, subtags uint16 }

// likelyOfLanguage looks up language in [likelyLanguages], and reports whether
// [likelySubtags] has it too.
func likelyOfLanguage(language string) (id languageID, more, ok bool) {
	if len(language) > 3 {
		return languageID{}, false, false
	}
	k := uint16(packSlots(0, language, 3))
	lo, hi := 0, len(likelyLanguages)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if likelyLanguages[m].language < k {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo == len(likelyLanguages) || likelyLanguages[lo].language != k {
		return languageID{}, false, false
	}
	subtags := likelyLanguages[lo].subtags
	s, r := int(subtags>>8&0x7f), int(subtags&0xff)
	return languageID{
		language: language,
		script:   likelyScripts[4*s : 4*s+4],
		region:   strings.TrimRight(likelyRegions[3*r:3*r+3], " "),
	}, subtags>>15 != 0, true
}

// appendPadded appends s to b, padded with spaces to width bytes.
func appendPadded(b []byte, s string, width int) []byte {
	b = append(b, s...)
	for range width - len(s) {
		b = append(b, ' ')
	}
	return b
}

// table holds sorted records of width bytes, each starting with a key of keyWidth bytes.
type table struct {
	keyWidth, width int
	records         string
}

// find returns the rest of the record with key and reports whether t has it.
func (t table) find(key []byte) (string, bool) {
	n := len(t.records) / t.width
	i := sort.Search(n, func(i int) bool {
		return t.records[i*t.width:i*t.width+t.keyWidth] >= string(key)
	})
	if i == n || t.records[i*t.width:i*t.width+t.keyWidth] != string(key) {
		return "", false
	}
	return t.records[i*t.width+t.keyWidth : (i+1)*t.width], true
}
