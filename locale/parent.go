package locale

import "strings"

// Parent returns the locale from which t inherits the locale data it lacks,
// according to the [parent locales] of CLDR:
//
//	locale.MustParse("es-MX").Parent()   // es-419
//	locale.MustParse("sr-Latn").Parent() // und
//	locale.MustParse("sr-Cyrl").Parent() // sr
//
// Parent doesn't infer missing subtags, so the parent of zh-TW (Chinese in Taiwan)
// is zh, which is Simplified Chinese. To inherit Traditional Chinese, start from
// zh-Hant-TW (Traditional Chinese in Taiwan). Extensions and private use subtags stay,
// so de-CH-u-co-phonebk (German in Switzerland with phonebook sorting) has the parent
// de-u-co-phonebk (German with phonebook sorting).
// The parents of every tag lead to [Root], which is its own parent.
//
// [parent locales]: https://www.unicode.org/reports/tr35/#Parent_Locales
func (t Tag) Parent() Tag {
	if t.id == (languageID{}) {
		return Root
	}
	return Tag{id: t.id.parent(), extensions: t.extensions}
}

// parent returns the parent of id, which isn't the root locale.
func (id languageID) parent() languageID {
	if k, ok := packID(id); ok {
		if p, ok := parents[k]; ok {
			return p
		}
	}
	switch {
	case id.variants != "":
		// Remove the last variant, or the only one.
		id.variants = id.variants[:max(strings.LastIndexByte(id.variants, '-'), 0)]
	case id.region != "":
		id.region = ""
	case id.script != "" && !isLikelyScript(id.language, id.script):
		// The rule nonlikelyScript.
		return languageID{}
	case id.script != "":
		id.script = ""
	default:
		id.language = ""
	}
	return id
}

// parents is parentLocales by the keys of packID, which hash faster
// than the four strings of a languageID. TestParentLocales checks
// that every key of parentLocales packs, and into a key of its own.
var parents = func() map[uint64]languageID {
	m := make(map[uint64]languageID, len(parentLocales))
	for id, p := range parentLocales {
		if k, ok := packID(id); ok {
			m[k] = p
		}
	}
	return m
}()

// packID returns the subtags of id in 5 bits per character, if it has no variants
// and a language of at most 3 letters, as do the keys of parentLocales.
func packID(id languageID) (uint64, bool) {
	if len(id.language) > 3 || id.variants != "" {
		return 0, false
	}
	k := packSlots(0, id.language, 3)
	k = packSlots(k, id.script, 4)
	return packSlots(k, id.region, 3), true
}

// packSlots appends s to k in n slots of 5 bits, which are 0 past the end of s.
// The last 5 bits of a letter, in either case, or of a digit aren't 0.
// A region of 2 letters and one of 3 digits differ in length, so they pack apart.
func packSlots(k uint64, s string, n int) uint64 {
	for i := range n {
		k <<= 5
		if i < len(s) {
			k |= uint64(s[i] & 31)
		}
	}
	return k
}

// isLikelyScript reports whether script is the likely script of language.
// A language without likely subtags, such as und, the language of [Root], has none.
func isLikelyScript(language, script string) bool {
	if language == "" {
		return false
	}
	l, ok := likely(languageID{language: language})
	return ok && l.script == script
}
