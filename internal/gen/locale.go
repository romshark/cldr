package gen

import (
	"iter"

	"github.com/romshark/cldr/locale"
)

// LikelyRegion returns tag with the region that [locale.Tag.Maximize] adds,
// such as en-US for en and zh-Hant-TW for zh-Hant. It reports false for the root
// locale, a tag with subtags other than a language and a script,
// or a tag without a likely region.
func LikelyRegion(tag locale.Tag) (locale.Tag, bool) {
	base := tag.Language()
	if s := tag.Script(); s != "" {
		base += "-" + s
	}
	r := tag.Maximize().Region()
	if tag == locale.Root || r == "" || locale.MustParse(base) != tag {
		return locale.Tag{}, false
	}
	return locale.MustParse(base + "-" + r), true
}

// LikelyTags returns the tags that a table of the locales has besides theirs,
// each with the tag whose data it takes, so that a lookup finds them at once:
//
//   - Those with the likely region of a locale, such as en-US for en.
//   - Those whose data differs from that of their [locale.Tag.Parent], because
//     locales has their [likely script], such as sr-Latn-ME for sr-ME.
//
// ICU gives a tag whose likely script has no data, such as az-IR, that of the root
// locale, but LikelyTags leaves it out, so that it inherits from az. ICU also
// ignores that the likely script of sr-RO and sr-TR is Latn.
//
// [likely script]: https://www.unicode.org/reports/tr35/#Likely_Subtags
func LikelyTags(locales iter.Seq[string]) map[string]locale.Tag {
	has := make(map[string]bool)
	for s := range locales {
		has[s] = true
	}
	likely := make(map[string]locale.Tag)
	languages := make(map[string]bool)
	for s := range has {
		tag := locale.MustParse(s)
		if t, ok := LikelyRegion(tag); ok && !has[t.String()] {
			likely[t.String()] = t
		}
		if tag.Script() != "" {
			languages[tag.Language()] = true
		}
	}
	for l := range languages {
		script := locale.MustParse(l).Maximize().Script()
		for i := range 26 * 26 {
			s := l + "-" + string([]byte{byte('A' + i/26), byte('A' + i%26)})
			tag := locale.MustParse(s)
			// Parse replaces deprecated regions.
			if has[s] || tag.String() != s {
				continue
			}
			t := tag.Maximize()
			if has[t.String()] || t.Script() != script && has[l+"-"+t.Script()] {
				likely[s] = t
			}
		}
	}
	return likely
}
