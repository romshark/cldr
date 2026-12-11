package plural

import (
	"strings"

	"github.com/romshark/cldr/internal/localehook"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

//go:generate go run ../internal/cmd/genplural

// The names of the CLDR plural categories.
const (
	Zero  = "zero"
	One   = "one"
	Two   = "two"
	Few   = "few"
	Many  = "many"
	Other = "other"
)

// Categories marks the plural categories a locale uses.
type Categories struct{ Zero, One, Two, Few, Many, Other bool }

// localeRules holds the cardinal and ordinal plural rules of a locale:
// the categories they use and the indexes in [selects] of the functions
// that select one, and the index in [selectRanges] of its range function.
// [ruleEntries] holds those of each canonical tag of [ruleIDs], such as pt-PT,
// at its index.
type localeRules struct {
	cardinal, ordinal         Categories
	cardinalFunc, ordinalFunc uint8
	rangeFunc                 uint8
}

// LocaleCategories returns the categories of the cardinal and ordinal rules
// of the locale that tag identifies.
// As in CLDR, the extensions and private use subtags of tag don't select rules.
// If the locale has no rules of its own, it uses those of its nearest parent with rules:
// CLDR lists no [parent locales] for plural rules, so the parent of a locale
// is the locale without its last subtag, down to the root locale [locale.Root],
// which has only "other". No language is inferred.
// So pt-PT-u-nu-latn uses the rules of pt-PT, und-UA those of the root,
// and pt-AO those of pt, although its main locale data inherits from pt-PT.
//
// [parent locales]: https://www.unicode.org/reports/tr35/#Parent_Locales
func LocaleCategories(tag locale.Tag) (cardinal, ordinal Categories) {
	r := lookup(tag)
	return r.cardinal, r.ordinal
}

// LocaleFuncs returns the functions that select the cardinal and ordinal
// plural category of a number, by its operands, in the locale that tag identifies:
// [Zero], [One], [Two], [Few], [Many] or [Other]. A function selects only
// categories that [LocaleCategories] marks. LocaleFuncs finds the rules
// of the locale as [LocaleCategories] does.
func LocaleFuncs(tag locale.Tag) (cardinal, ordinal func(Operands) string) {
	r := lookup(tag)
	return selects[r.cardinalFunc], selects[r.ordinalFunc]
}

// LocaleRangeFunc returns the function that selects the plural category of a range,
// such as 1–3, by the cardinal categories of its start and end in the locale
// that tag identifies. In English, 0–1 is other, although 1 is one:
//
//	selectRange := plural.LocaleRangeFunc(locale.MustParse("en"))
//	selectRange(plural.Other, plural.One) // "other"
//
// The [plural ranges] of CLDR assume that the start is less than the end
// and that neither is negative. Where they have no data, as in Breton,
// the function returns end, as TR35 specifies, where ICU returns [Other].
// LocaleRangeFunc finds the ranges of the locale as [LocaleCategories] finds its rules.
//
// [plural ranges]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Plural_Ranges
func LocaleRangeFunc(tag locale.Tag) func(start, end string) string {
	return selectRanges[lookup(tag).rangeFunc]
}

// Locales returns the locales with rules of their own, sorted by their tags,
// including the root locale [locale.Root].
// Other locales fall back to one of them. Locales omits the deprecated
// and legacy codes under which CLDR also lists rules, such as mo,
// which parses as ro, and sh, which parses as sr-Latn and falls back to sr.
func Locales() []locale.Tag {
	ids := strings.Fields(localeIDs)
	tags := make([]locale.Tag, len(ids))
	for i, id := range ids {
		tags[i] = locale.MustParse(id)
	}
	return tags
}

// pack returns the language, script and region of a tag packed,
// as the keys of [ruleIDs] are, and reports whether they fit.
var pack = localehook.Pack.(func(locale.Tag) (uint64, bool))

// lookup returns the rules of tag without its extensions and private use subtags,
// or of its nearest parent with rules, which it finds by removing the last subtag:
// a variant, then the region, the script and the language.
// No locale with rules has variants, or a language that doesn't pack.
func lookup(tag locale.Tag) *localeRules {
	k, ok := pack(tag)
	if !ok {
		return &ruleEntries[und]
	}
	for _, drop := range [...]uint64{
		0, localehook.Region, localehook.Region | localehook.Script,
	} {
		if i, ok := phash.FindUint64(&ruleIDs, k&^drop); ok {
			return &ruleEntries[i]
		}
	}
	return &ruleEntries[und]
}
