package gen

import "github.com/romshark/cldr/locale"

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
