package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/romshark/cldr/locale"
)

// ModelGrammar holds grammaticalFeatures.xml, from common/supplemental of CLDR.
type ModelGrammar struct {
	Features    []ModelFeatures    `xml:"grammaticalData>grammaticalFeatures"`
	Derivations []ModelDerivations `xml:"grammaticalData>grammaticalDerivations"`
}

// ModelFeatures holds the grammatical cases and genders of some locales.
type ModelFeatures struct {
	Cases   []ModelValues `xml:"grammaticalCase"`
	Genders []ModelValues `xml:"grammaticalGender"`
}

// ModelValues holds the values of a feature, such as nominative accusative.
type ModelValues struct {
	Values string `xml:"values,attr"`
}

// ModelDerivations holds the derivations of the features of compound units,
// such as kilometer-per-hour, and of their parts in Locales.
type ModelDerivations struct {
	Locales    string            `xml:"locales,attr"`
	Compounds  []ModelDerivation `xml:"deriveCompound"`
	Components []ModelDerivation `xml:"deriveComponent"`
}

// ModelDerivation derives the Feature, such as gender, of a compound unit of the
// Structure, such as per, as Value, or that of its two parts as Value0 and Value1.
type ModelDerivation struct {
	Feature   string `xml:"feature,attr"`
	Structure string `xml:"structure,attr"`
	Value     string `xml:"value,attr"`
	Value0    string `xml:"value0,attr"`
	Value1    string `xml:"value1,attr"`
}

// cases holds the grammatical cases in the order of package unit, the nominative first.
var cases = [...]string{
	"nominative", "abessive", "ablative", "accusative", "adessive", "allative", "causal",
	"comitative", "dative", "delative", "elative", "ergative", "essive", "genitive",
	"illative", "inessive", "instrumental", "locative", "locativecopulative", "oblique",
	"partitive", "prepositional", "sociative", "sublative", "superessive", "terminative",
	"translative", "vocative",
}

// genders holds the grammatical genders in the order of package unit, after none.
var genders = [...]string{
	"", "animate", "common", "feminine", "inanimate", "masculine", "neuter", "personal",
}

// grammar holds the derivations of the languages, by which compound units take
// their genders and their parts their cases.
type grammar struct {
	rules map[string]*rules // By language, and root.
	conv  *conversionData   // Splits units into simple units.
}

// rules holds the derivations of a language that genunit follows.
type rules struct {
	// gender holds the gender rule of compound units by structure, such as 0,
	// the gender of the first part, for per.
	gender  map[string]string
	perCase int // The index in cases of the case of denominators.
}

// newGrammar returns the grammar of m, with conv to split units. It fails on
// cases and genders that package unit lacks, and on derivations of units per
// another that it can't follow, as it gives them the gender of the first
// and puts the first in the case of the whole.
func newGrammar(m *ModelGrammar, conv *conversionData) (*grammar, error) {
	for _, f := range m.Features {
		for _, v := range f.Cases {
			for c := range strings.FieldsSeq(v.Values) {
				if !slices.Contains(cases[:], c) {
					return nil, fmt.Errorf("%w: case %q", errUnsupported, c)
				}
			}
		}
		for _, v := range f.Genders {
			for g := range strings.FieldsSeq(v.Values) {
				if !slices.Contains(genders[1:], g) {
					return nil, fmt.Errorf("%w: gender %q", errUnsupported, g)
				}
			}
		}
	}
	g := &grammar{rules: make(map[string]*rules), conv: conv}
	for _, d := range m.Derivations {
		r := &rules{gender: make(map[string]string)}
		for _, c := range d.Compounds {
			if c.Feature == "gender" {
				r.gender[c.Structure] = c.Value
			}
		}
		if r.gender["per"] != "0" {
			return nil, fmt.Errorf("%w: gender %q of per units in %s",
				errUnsupported, r.gender["per"], d.Locales)
		}
		for _, c := range d.Components {
			if c.Feature != "case" || c.Structure != "per" {
				continue
			}
			r.perCase = slices.Index(cases[:], c.Value1)
			if c.Value0 != "compound" || r.perCase < 0 {
				return nil, fmt.Errorf("%w: cases %q and %q of per units in %s",
					errUnsupported, c.Value0, c.Value1, d.Locales)
			}
		}
		for l := range strings.FieldsSeq(d.Locales) {
			g.rules[l] = r
		}
	}
	if g.rules["root"] == nil {
		return nil, errors.New("no derivations of root")
	}
	return g, nil
}

// rulesOf returns the rules of the language of tag, or else those of root,
// as ICU picks them.
func (g *grammar) rulesOf(tag string) *rules {
	if r, ok := g.rules[locale.MustParse(tag).Language()]; ok {
		return r
	}
	return g.rules["root"]
}

// deriveGenders gives long names without a gender the one that ICU's
// calculateGenderForUnit derives, such as that of yard for square-yard. Like ICU,
// it does so only where meter has a gender, and derived genders don't feed others.
func (g *grammar) deriveGenders(resolved map[string]ModelLocale, units []string) {
	byID := make(map[string]string, len(units))
	for _, u := range units {
		_, id, _ := strings.Cut(u, "-")
		byID[id] = u
	}
	for tag, l := range resolved {
		long := l["long"]
		if long["length-meter"]["gender"] == "" {
			continue
		}
		genderOf := func(id string) string { return long[byID[id]]["gender"] }
		r := g.rulesOf(tag)
		derived := make(map[string]string)
		for _, u := range units {
			if long[u] != nil && long[u]["gender"] == "" {
				_, id, _ := strings.Cut(u, "-")
				if gender := g.derivedGender(r, id, genderOf); gender != "" {
					derived[u] = gender
				}
			}
		}
		for u, gender := range derived {
			long[u]["gender"] = gender
		}
	}
}

// derivedGender returns the gender of the unit id by the rules r as ICU's
// calculateGenderForUnit derives it, with genderOf the gender of a simple unit
// in the data. Like ICU, it applies the prefix rule only to powers.
func (g *grammar) derivedGender(
	r *rules, id string, genderOf func(string) string,
) string {
	u, err := g.conv.parse(id)
	if err != nil {
		return ""
	}
	// A unit per another takes the gender of the first, as newGrammar requires.
	start, end := 0, len(u.simples)-1
	for end >= 0 && u.powers[end] < 0 {
		end--
	}
	if end < 0 {
		return ""
	}
	if end > start {
		rule := r.gender["times"]
		switch {
		case len(rule) != 1:
			return rule
		case rule == "0":
			end = start
		default:
			start = end
		}
	}
	if p := u.powers[start]; p != 1 && p != -1 {
		for _, s := range [...]string{"power", "prefix"} {
			if rule := r.gender[s]; len(rule) != 1 {
				return rule
			}
		}
	}
	return genderOf(u.simples[start])
}
