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
	if p, ok := parentLocales[id]; ok {
		return p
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

// isLikelyScript reports whether script is the likely script of language.
// A language without likely subtags, such as und, the language of [Root], has none.
func isLikelyScript(language, script string) bool {
	if language == "" {
		return false
	}
	l, ok := likely(languageID{language: language})
	return ok && l.script == script
}
