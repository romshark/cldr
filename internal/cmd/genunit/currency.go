package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"

	"github.com/romshark/cldr/locale"
)

type ModelCurrencies struct {
	Version ModelVersion                   `json:"version"`
	Locales map[string]ModelCurrencyLocale `json:"locales"`
}

// ModelCurrencyLocale holds the unit patterns of currencies by plural category,
// such as {0} {1} for one, that differ from those of the truncation parent.
// null removes an inherited pattern.
type ModelCurrencyLocale struct {
	Patterns map[string]string `json:"patterns"`
}

// categories holds the plural categories, the fields of a record after the display
// name and the per unit pattern.
var categories = [6]string(fieldNames[zeroField:])

// zeroField is the index in fieldNames of the first plural category.
const zeroField = 2

// buildCurrencies adds to t the unit patterns of currencies of own, which holds
// those that differ from the truncation parent. A plural category without
// a pattern takes that of other.
func buildCurrencies(t *tables, own map[string]ModelCurrencyLocale) error {
	if _, ok := own["und"]; !ok {
		return errors.New("no currencies of the root locale und")
	}
	resolved := make(map[string]map[string]string, len(own))
	var patternsOf func(l string) map[string]string
	patternsOf = func(l string) map[string]string {
		if r, ok := resolved[l]; ok {
			return r
		}
		r := make(map[string]string)
		if l != "und" {
			maps.Copy(r, patternsOf(truncate(l, own)))
		}
		maps.Copy(r, own[l].Patterns)
		maps.DeleteFunc(r, func(_, p string) bool { return p == "" })
		resolved[l] = r
		return r
	}
	indexes := make(map[string]int, len(t.locales))
	for i, l := range t.locales {
		indexes[l.tag] = i
	}
	byTag := make(map[string]map[string]string, len(own))
	for k := range own {
		tag, err := locale.Parse(k)
		if err != nil {
			return err
		}
		if _, ok := indexes[tag.String()]; !ok {
			return fmt.Errorf("%s: currencies, but no units", tag)
		}
		byTag[tag.String()] = patternsOf(k)
	}

	t.currencyPatternsOf = make([]int, len(t.locales))
	patternIndex := make(map[[len(categories)]string]int)
	for i, l := range t.locales {
		// Without patterns of its own, a locale has those of its parent.
		data, ok := byTag[l.tag]
		for p := i; !ok; {
			p = nearest(locale.MustParse(t.locales[p].tag).Parent(), indexes)
			data, ok = byTag[t.locales[p].tag]
		}
		var patterns [len(categories)]string
		for k, c := range categories {
			p := cmp.Or(data[c], data["other"])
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
	}
	if len(t.currencyPatterns) > 1<<8 {
		return errors.New("too many currency patterns")
	}
	return nil
}

// writeCurrencies writes the unit patterns of the currencies.
func writeCurrencies(writef func(string, ...any), t *tables) {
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
}
