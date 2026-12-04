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
	// Look up language_script_region, language_script, language_region and language.
	// A key that lacks an empty subtag equals an earlier one.
	for i := range 4 {
		key := languageID{language: id.language}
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
			id.language = cmp.Or(id.language, m.language)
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
	width := likelyLanguages.keyWidth
	if len(id.language) > width {
		return languageID{}, false
	}
	var buf [32]byte
	if id.language != "" && id.script == "" && id.region == "" {
		r, ok := likelyLanguages.find(appendPadded(buf[:0], id.language, width))
		if !ok {
			return languageID{}, false
		}
		return languageID{
			language: id.language,
			script:   r[:4],
			region:   strings.TrimRight(r[4:], " "),
		}, true
	}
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
