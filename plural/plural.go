package plural

import (
	"bytes"
	"maps"
	"slices"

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
// the categories they use and the functions that select one.
type localeRules struct {
	cardinal, ordinal         Categories
	cardinalFunc, ordinalFunc func(Operands) string
}

// ruleEntry holds the rules of the locale with the canonical tag id
// in [ruleEntries], with the indexes of their functions in [selects].
type ruleEntry struct {
	id                        string
	cardinal, ordinal         Categories
	cardinalFunc, ordinalFunc uint8
}

// rulesByID maps the canonical tag of each locale with rules,
// such as pt-PT, to its rules.
var rulesByID = func() map[string]localeRules {
	m := make(map[string]localeRules, len(ruleEntries))
	for _, e := range ruleEntries {
		m[e.id] = localeRules{
			e.cardinal, e.ordinal, selects[e.cardinalFunc], selects[e.ordinalFunc],
		}
	}
	return m
}()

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
	return r.cardinalFunc, r.ordinalFunc
}

// Locales returns the locales with rules of their own, sorted by their tags,
// including the root locale [locale.Root].
// Other locales fall back to one of them. Locales omits the deprecated
// and legacy codes under which CLDR also lists rules, such as mo,
// which parses as ro, and sh, which parses as sr-Latn and falls back to sr.
func Locales() []locale.Tag {
	ids := slices.Sorted(maps.Keys(rulesByID))
	tags := make([]locale.Tag, len(ids))
	for i, id := range ids {
		tags[i] = locale.MustParse(id)
	}
	return tags
}

// lookup returns the rules of tag without its extensions and private use
// subtags, or of its nearest parent with rules, which it finds by removing
// the last subtag: a variant, then the region, the script and the language.
func lookup(tag locale.Tag) localeRules {
	// The key stays on the stack unless it outgrows buf,
	// and a map index with string(key) doesn't allocate.
	var buf [64]byte
	key, _ := tag.AppendText(buf[:0])
	// The extensions and private use subtags start with a subtag of one character.
	for i := 0; i+2 < len(key); i++ {
		if key[i] == '-' && key[i+2] == '-' {
			key = key[:i]
			break
		}
	}
	for {
		if r, ok := rulesByID[string(key)]; ok {
			return r
		}
		i := bytes.LastIndexByte(key, '-')
		if i < 0 {
			return rulesByID["und"]
		}
		key = key[:i]
	}
}
