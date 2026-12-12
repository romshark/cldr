package locale

import (
	"strings"

	"github.com/romshark/cldr/internal/phash"
)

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
	id, extensions := t.id()
	if id == (packedID{}) {
		return Root
	}
	p := id.parent()
	// rest may hold an unlisted script, so keep it only if the script stays.
	if p.long == id.long && p.variants == id.variants &&
		(t.rest == "" || p.lsr&scriptMask == id.lsr&scriptMask) {
		return Tag{lsr: p.lsr, rest: t.rest}
	}
	return newTag(p, extensions, t.rest)
}

// parent returns the parent of id, which isn't the root locale.
func (id packedID) parent() packedID {
	// children is keyed by lsr, and no child has variants or a long language.
	if id.variants == "" && id.long == "" {
		if i, ok := phash.FindUint64(&children, uint64(id.lsr)); ok {
			return packedID{lsr: parentLSRs[parents[i]]}
		}
	}
	switch {
	case id.variants != "":
		// Remove the last variant, or the only one.
		id.variants = id.variants[:max(strings.LastIndexByte(id.variants, '-'), 0)]
	case id.lsr&regionMask != 0:
		id.lsr &^= regionMask
	case id.lsr&scriptMask != 0 && !id.lsr.isLikelyScript():
		// The rule nonlikelyScript.
		return packedID{}
	case id.lsr&scriptMask != 0:
		id.lsr &^= scriptMask
	default:
		return packedID{}
	}
	return id
}
