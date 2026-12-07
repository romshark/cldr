package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/locale"
)

type ModelCurrencies struct {
	Version ModelVersion                   `json:"version"`
	Locales map[string]ModelCurrencyLocale `json:"locales"`
}

// ModelCurrencyLocale holds the texts of currencies that differ from those of the
// truncation parent, such as de for de-CH: the unit patterns by plural category,
// such as {0} {1} for one, and the names by code and plural category, with the
// display name as name, such as US dollar for USD and one. null removes an
// inherited text.
type ModelCurrencyLocale struct {
	Patterns map[string]string            `json:"patterns"`
	Names    map[string]map[string]string `json:"names"`
}

// categories holds the plural categories, the fields of a record after the display
// name and the per unit pattern.
var categories = [6]string(fieldNames[zeroField:])

// zeroField is the index in fieldNames of the first plural category.
const zeroField = 2

// other is the index of the plural category other in categories.
const other = len(categories) - 1

// currencyName is a name that a locale gives a currency in a plural category,
// keyed by code index*8 + category index.
type currencyName struct {
	key  int
	text string
}

// buildCurrencies adds to t the currency texts of own, which holds those of each
// locale that differ from those of its truncation parent. As ICU's
// ucurr_getPluralName does, a locale names a currency in a plural category by
// the name in that category, or else in other, or else by its display name,
// or else by its code. Package unit looks the name up in the category and then
// in other, each through the parents of the locale, so a locale keeps the names
// by which that lookup would differ.
func buildCurrencies(t *tables, own map[string]ModelCurrencyLocale) error {
	if _, ok := own["und"]; !ok {
		return errors.New("no currencies of the root locale und")
	}
	resolved := make(map[string]ModelCurrencyLocale, len(own))
	var currenciesOf func(l string) ModelCurrencyLocale
	currenciesOf = func(l string) ModelCurrencyLocale {
		if r, ok := resolved[l]; ok {
			return r
		}
		var parent ModelCurrencyLocale
		if l != "und" {
			parent = currenciesOf(truncate(l, own))
		}
		r := mergeCurrencies(parent, own[l])
		resolved[l] = r
		return r
	}
	byTag := make(map[string]ModelCurrencyLocale, len(own))
	for k := range own {
		tag, err := locale.Parse(k)
		if err != nil {
			return err
		}
		byTag[tag.String()] = currenciesOf(k)
	}
	indexes := make(map[string]int, len(t.locales))
	for i, l := range t.locales {
		indexes[l.tag] = i
	}
	codes := make(map[string]bool)
	for tag, l := range byTag {
		if _, ok := indexes[tag]; !ok {
			return fmt.Errorf("%s: currencies, but no units", tag)
		}
		for c := range l.Names {
			if len(c) != 3 || strings.Trim(c, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
				return fmt.Errorf("%s: invalid currency code %q", tag, c)
			}
			codes[c] = true
		}
	}
	t.currencyCodes = slices.Sorted(maps.Keys(codes))
	if len(t.currencyCodes)*8 > 1<<16 {
		return errors.New("too many currencies for the keys of their names")
	}

	t.currencyNames = make([][]currencyName, len(t.locales))
	t.currencyPatternsOf = make([]int, len(t.locales))
	patternIndex := make(map[[len(categories)]string]int)
	// stored tells whether the names of each locale are in t.currencyNames.
	stored := make([]bool, len(t.locales))
	var store func(i int) error
	store = func(i int) error {
		l := &t.locales[i]
		if stored[i] {
			return nil
		}
		stored[i] = true
		if i != 0 {
			if err := store(l.parent); err != nil {
				return err
			}
		}
		data, ok := byTag[l.tag]
		if !ok {
			// Without texts of its own, a locale has those of its parent.
			p := nearest(locale.MustParse(l.tag).Parent(), indexes)
			data = byTag[t.locales[p].tag]
		}
		var patterns [len(categories)]string
		for k, c := range categories {
			p := cmp.Or(data.Patterns[c], data.Patterns["other"])
			if !isPattern(p, true, true) {
				return fmt.Errorf("%s: invalid currency pattern %q", l.tag, p)
			}
			patterns[k] = p
		}
		j, ok := patternIndex[patterns]
		if !ok {
			j = len(t.currencyPatterns)
			patternIndex[patterns] = j
			t.currencyPatterns = append(t.currencyPatterns, patterns)
		}
		t.currencyPatternsOf[i] = j

		for ci, code := range t.currencyCodes {
			names := data.Names[code]
			otherName := cmp.Or(names["other"], names["name"], code)
			// inherited returns the name in category k that the parents of l give,
			// and reports whether one gives it.
			inherited := func(k int) (string, bool) {
				if i == 0 {
					return "", false
				}
				return t.lookupName(l.parent, ci*8+k)
			}
			parentOther, ok := inherited(other)
			if !ok {
				parentOther = code
			}
			for k, c := range categories {
				name := cmp.Or(names[c], otherName)
				p := strings.Replace(patterns[k], "{1}", name, 1)
				if !isPattern(p, true, false) {
					return fmt.Errorf("%s: invalid name %q of %s", l.tag, name, code)
				}
				found := parentOther
				if k != other {
					if found, ok = inherited(k); !ok {
						// The lookup falls back to other, which l gives as otherName.
						found = otherName
					}
				}
				if found != name {
					t.currencyNames[i] = append(t.currencyNames[i],
						currencyName{ci*8 + k, name})
				}
			}
		}
		return nil
	}
	for i := range t.locales {
		if err := store(i); err != nil {
			return err
		}
	}
	if len(t.currencyPatterns) > 1<<8 {
		return errors.New("too many currency patterns")
	}
	return nil
}

// lookupName returns the name of key in locale i or its nearest parent with one,
// and reports whether one has it.
func (t *tables) lookupName(i, key int) (string, bool) {
	for {
		names := t.currencyNames[i]
		j, ok := slices.BinarySearchFunc(names, key, func(n currencyName, key int) int {
			return n.key - key
		})
		if ok {
			return names[j].text, true
		}
		if i == 0 {
			return "", false
		}
		i = t.locales[i].parent
	}
}

// mergeCurrencies returns a new locale with the texts of l and those of parent
// that l lacks, without empty texts.
func mergeCurrencies(parent, l ModelCurrencyLocale) ModelCurrencyLocale {
	merged := ModelCurrencyLocale{
		Patterns: make(map[string]string),
		Names:    make(map[string]map[string]string),
	}
	for _, m := range [...]ModelCurrencyLocale{parent, l} {
		maps.Copy(merged.Patterns, m.Patterns)
		for c, names := range m.Names {
			if merged.Names[c] == nil {
				merged.Names[c] = make(map[string]string)
			}
			maps.Copy(merged.Names[c], names)
		}
	}
	maps.DeleteFunc(merged.Patterns, func(_, text string) bool { return text == "" })
	for c, names := range merged.Names {
		maps.DeleteFunc(names, func(_, text string) bool { return text == "" })
		if len(names) == 0 {
			delete(merged.Names, c)
		}
	}
	return merged
}

// writeCurrencies writes the codes, unit patterns and names of the currencies.
func writeCurrencies(writef func(string, ...any), t *tables) error {
	writef("const currencyCodes = %q\n\n", strings.Join(t.currencyCodes, ""))
	writef("var currencyPatterns = [...][%d]string{\n", len(categories))
	for _, p := range t.currencyPatterns {
		writef("{")
		for _, s := range p {
			writef("%q,", s)
		}
		writef("},\n")
	}
	writef("}\n\n")
	writef("var currencyPatternsOf = [...]uint8{")
	for i, j := range t.currencyPatternsOf {
		if i%32 == 0 {
			writef("\n")
		}
		writef("%d,", j)
	}
	writef("\n}\n\n")

	var all []string
	for _, names := range t.currencyNames {
		for _, n := range names {
			all = append(all, n.text)
		}
	}
	texts, offsets, err := gen.Pack(all)
	if err != nil {
		return err
	}
	if len(texts) > 1<<textOffsetBits {
		return errors.New("currency texts too long for the offsets of names")
	}
	writef("const currencyTexts = %s\n\n", gen.LongString(texts))

	writef("var currencyStarts = [...]uint32{")
	n := 0
	for i, names := range t.currencyNames {
		if i%16 == 0 {
			writef("\n")
		}
		writef("%d,", n)
		n += len(names)
	}
	writef("%d,\n}\n\n", n)
	writef("var currencyKeys = [...]uint16{\n")
	for _, names := range t.currencyNames {
		for _, name := range names {
			writef("%d,", name.key)
		}
		if len(names) > 0 {
			writef("\n")
		}
	}
	writef("}\n\n")
	writef("var currencyNames = [...]currencyText{\n")
	for _, names := range t.currencyNames {
		for _, name := range names {
			if len(name.text) >= 1<<textLengthBits {
				return fmt.Errorf("currency name %q too long", name.text)
			}
			writef("%d,", offsets[name.text]<<textLengthBits|len(name.text))
		}
		if len(names) > 0 {
			writef("\n")
		}
	}
	writef("}\n")
	return nil
}
