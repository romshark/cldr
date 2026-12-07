package unit

import (
	"slices"
	"strconv"
)

// A Case is a [grammatical case] of long unit names, such as [Dative]
// for 5 Kilometern in de. The zero value is [Nominative].
//
// [grammatical case]: https://www.unicode.org/reports/tr35/tr35-general.html#Grammatical_Features
type Case uint8

// The cases of CLDR.
const (
	Nominative Case = iota
	Abessive
	Ablative
	Accusative
	Adessive
	Allative
	Causal
	Comitative
	Dative
	Delative
	Elative
	Ergative
	Essive
	Genitive
	Illative
	Inessive
	Instrumental
	Locative
	LocativeCopulative
	Oblique
	Partitive
	Prepositional
	Sociative
	Sublative
	Superessive
	Terminative
	Translative
	Vocative
)

var caseNames = [...]string{
	"nominative", "abessive", "ablative", "accusative", "adessive", "allative", "causal",
	"comitative", "dative", "delative", "elative", "ergative", "essive", "genitive",
	"illative", "inessive", "instrumental", "locative", "locativecopulative", "oblique",
	"partitive", "prepositional", "sociative", "sublative", "superessive", "terminative",
	"translative", "vocative",
}

// String returns the name of c in CLDR, such as dative.
func (c Case) String() string {
	if int(c) < len(caseNames) {
		return caseNames[c]
	}
	return "Case(" + strconv.Itoa(int(c)) + ")"
}

// A Gender is the [grammatical gender] of a unit name, such as [Masculine]
// for Tag in de. The zero value means none, as for every unit in en.
//
// [grammatical gender]: https://www.unicode.org/reports/tr35/tr35-general.html#Grammatical_Features
type Gender uint8

// The genders of CLDR.
const (
	Animate Gender = iota + 1
	Common
	Feminine
	Inanimate
	Masculine
	Neuter
	Personal
)

var genderNames = [...]string{
	"", "animate", "common", "feminine", "inanimate", "masculine", "neuter", "personal",
}

// String returns the name of g in CLDR, such as masculine, or "" for none.
func (g Gender) String() string {
	if int(g) < len(genderNames) {
		return genderNames[g]
	}
	return "Gender(" + strconv.Itoa(int(g)) + ")"
}

// WithCase returns f with long names in case c, such as 5 Tagen in the dative in de.
// Short and narrow names, and forms that the locale lacks in c, stay in the
// nominative. In a unit per another, only the first takes c, as in
// 5 Kilometern pro Stunde.
func (f Format) WithCase(c Case) Format {
	if f.usage != nil {
		u := *f.usage
		u.candidates = slices.Clone(u.candidates)
		for i := range u.candidates {
			cd := &u.candidates[i]
			cd.last = cd.last.WithCase(c)
			cd.first = cd.first.WithCase(c)
		}
		f.usage = &u
		return f
	}
	if f.unit.u != 0 && f.width == long {
		f.setTexts(c)
	}
	return f
}

// Gender returns the gender of the unit's long name, whatever the width of f,
// such as [Feminine] for hours in de. Units without one in CLDR, such as
// square-yard and liter-per-megabyte, take that of a part by the [derivations]
// of CLDR, as in ICU. Mixed units and currencies have none. For a skeleton with
// a usage, Gender returns the gender that all the units it can choose share,
// or else none, such as for durations in de, which can be in Tage or Stunden.
//
// [derivations]: https://www.unicode.org/reports/tr35/tr35-general.html#Grammatical_Derivations
func (f Format) Gender() Gender {
	switch {
	case f.usage != nil:
		return f.usage.gender()
	case f.unit.u == 0:
		return 0
	}
	return Gender(find(f.locale, long*(ids.Len()+1)+int(f.unit.u)) >> 8 & 7)
}

// gender returns the gender that all the candidates of u share, or else none.
func (u *usageFormat) gender() Gender {
	var g Gender
	for i := range u.candidates {
		c := &u.candidates[i]
		var cg Gender
		if !c.mixed {
			cg = c.last.Gender()
		}
		if i > 0 && cg != g {
			return 0
		}
		g = cg
	}
	return g
}

// findCase returns the case record of unit u ([Unit].u) in case c from locale l
// or its nearest parent with one, or 0. It holds only the patterns that differ
// from the nominative ones.
func findCase(l, u uint16, c Case) uint32 {
	if c == Nominative || int(c) >= len(caseNames) {
		return 0
	}
	key := uint16(int(c)*(ids.Len()+1) + int(u))
	for {
		start, end := caseStarts[l], caseStarts[l+1]
		if i, ok := slices.BinarySearch(caseKeys[start:end], key); ok {
			return caseRecords[int(start)+i]
		}
		if l == 0 {
			return 0
		}
		l = locales[l].parent
	}
}
