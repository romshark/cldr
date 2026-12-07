package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// derivation returns the derivations of locales with the gender rules per, times,
// power and prefix, and perCase, the case of denominators, if any.
func derivation(locales, per, times, power, prefix, perCase string) ModelDerivations {
	d := ModelDerivations{Locales: locales}
	for _, r := range [...][2]string{
		{"per", per}, {"times", times}, {"power", power}, {"prefix", prefix},
	} {
		d.Compounds = append(d.Compounds,
			ModelDerivation{Feature: "gender", Structure: r[0], Value: r[1]})
	}
	d.Components = append(d.Components,
		ModelDerivation{
			Feature: "plural", Structure: "per", Value0: "compound", Value1: "one",
		},
		ModelDerivation{
			Feature: "case", Structure: "times", Value0: "nominative", Value1: "compound",
		})
	if perCase != "" {
		d.Components = append(d.Components, ModelDerivation{
			Feature: "case", Structure: "per", Value0: "compound", Value1: perCase,
		})
	}
	return d
}

// grammarOf returns a grammar with the rules of root, de and fr in CLDR,
// which sr shares with de.
func grammarOf(t *testing.T) *grammar {
	t.Helper()
	conv, err := newConversionData(supplemental())
	test.RequireNoErr(t, err)
	g, err := newGrammar(&ModelGrammar{
		Features: []ModelFeatures{{
			Cases:   []ModelValues{{Values: "nominative accusative dative genitive"}},
			Genders: []ModelValues{{Values: "masculine feminine neuter"}},
		}},
		Derivations: []ModelDerivations{
			derivation("root", "0", "1", "0", "0", "nominative"),
			derivation("de sr", "0", "1", "0", "0", "accusative"),
			derivation("fr", "0", "0", "0", "0", ""),
		},
	}, conv)
	test.RequireNoErr(t, err)
	return g
}

// TestNewGrammar ensures that [newGrammar] keeps the gender rules and the case
// of the denominator of each language.
func TestNewGrammar(t *testing.T) {
	g := grammarOf(t)
	test.RequireTrue(t, g.rules["de"] != g.rules["root"])
	test.RequireTrue(t, g.rules["fr"] != g.rules["root"])
	test.RequireEqual(t, g.rules["de"], g.rules["sr"])
	test.RequireEqual(t, "1", g.rules["de"].gender["times"])
	test.RequireEqual(t, "0", g.rules["fr"].gender["times"])
	test.RequireEqual(t, slices.Index(cases[:], "accusative"), g.rules["de"].perCase)
	test.RequireEqual(t, 0, g.rules["root"].perCase)
	// fr names no case of denominators.
	test.RequireEqual(t, 0, g.rules["fr"].perCase)
}

// TestNewGrammarErr ensures that [newGrammar] fails on features and derivations
// that package unit can't follow.
func TestNewGrammarErr(t *testing.T) {
	f := func(t *testing.T, m ModelGrammar, expect string) {
		t.Helper()
		_, err := newGrammar(&m, nil)
		test.RequireErrContains(t, err, expect)
	}
	root := derivation("root", "0", "1", "0", "0", "nominative")
	f(t, ModelGrammar{
		Features: []ModelFeatures{{
			Cases: []ModelValues{{Values: "nominative aorist"}},
		}},
		Derivations: []ModelDerivations{root},
	}, `unsupported: case "aorist"`)
	f(t, ModelGrammar{
		Features: []ModelFeatures{{
			Genders: []ModelValues{{Values: "masculine none"}},
		}},
		Derivations: []ModelDerivations{root},
	}, `unsupported: gender "none"`)
	f(t, ModelGrammar{
		Derivations: []ModelDerivations{
			root, derivation("xx yy", "1", "1", "0", "0", ""),
		},
	}, `unsupported: gender "1" of per units in xx yy`)
	f(t, ModelGrammar{
		Derivations: []ModelDerivations{derivation("root", "", "1", "0", "0", "")},
	}, `unsupported: gender "" of per units in root`)
	f(t, ModelGrammar{
		Derivations: []ModelDerivations{
			root, derivation("xx", "0", "1", "0", "0", "aorist"),
		},
	}, `unsupported: cases "compound" and "aorist" of per units in xx`)
	d := derivation("xx", "0", "1", "0", "0", "")
	d.Components = append(d.Components, ModelDerivation{
		Feature: "case", Structure: "per", Value0: "nominative", Value1: "nominative",
	})
	f(t, ModelGrammar{Derivations: []ModelDerivations{root, d}},
		`unsupported: cases "nominative" and "nominative" of per units in xx`)
	f(t, ModelGrammar{}, "no derivations of root")
}

// TestRulesOf ensures that [grammar.rulesOf] picks the rules of the language
// of a tag, or else those of root.
func TestRulesOf(t *testing.T) {
	g := grammarOf(t)
	test.RequireEqual(t, g.rules["de"], g.rulesOf("de"))
	test.RequireEqual(t, g.rules["de"], g.rulesOf("de-CH"))
	test.RequireEqual(t, g.rules["sr"], g.rulesOf("sr-Latn-ME"))
	test.RequireEqual(t, g.rules["root"], g.rulesOf("en"))
	test.RequireEqual(t, g.rules["root"], g.rulesOf("und"))
}

// TestDerivedGender ensures that [grammar.derivedGender] derives the gender
// of a unit as ICU's calculateGenderForUnit does.
func TestDerivedGender(t *testing.T) {
	g := grammarOf(t)
	genderOf := func(id string) string {
		return map[string]string{
			"meter": "masculine", "second": "feminine",
			"hour": "feminine", "liter": "neuter",
		}[id]
	}
	f := func(t *testing.T, r *rules, id, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, g.derivedGender(r, id, genderOf), "%q", id)
	}
	de, fr := g.rules["de"], g.rules["fr"]
	f(t, de, "meter", "masculine")
	f(t, de, "inch", "")
	f(t, de, "meterx", "")
	f(t, de, "foot-and-inch", "")
	// A unit per another takes the gender of the first, without its prefix.
	f(t, de, "kilometer-per-hour", "masculine")
	f(t, de, "liter-per-100-kilometer", "neuter")
	f(t, de, "per-hour", "")
	// A product takes the gender of its last part in de, and of its first in fr.
	f(t, de, "meter-second", "feminine")
	f(t, fr, "meter-second", "masculine")
	f(t, de, "meter-second-per-hour", "feminine")
	f(t, de, "square-kilometer", "masculine")

	fixed := &rules{gender: map[string]string{
		"per": "0", "times": "common", "power": "neuter", "prefix": "feminine",
	}}
	f(t, fixed, "meter-second", "common")
	f(t, fixed, "kilometer-per-hour", "masculine")
	f(t, fixed, "square-meter", "neuter")
	// Like ICU, derivedGender takes the prefix rule for powers only.
	fixed.gender["power"] = "0"
	f(t, fixed, "square-kilometer", "feminine")
	f(t, fixed, "kilometer", "masculine")
}

// TestDeriveGenders ensures that [grammar.deriveGenders] gives genders to the long
// names without one in the locales where meter has one.
func TestDeriveGenders(t *testing.T) {
	g := grammarOf(t)
	resolved := map[string]ModelLocale{
		"de": {
			"long": {
				"length-meter":             {"gender": "masculine", "other": "{0} Meter"},
				"length-kilometer":         {"other": "{0} Kilometer"},
				"speed-kilometer-per-hour": {"other": "{0} km/h"},
				"duration-hour":            {"gender": "feminine", "other": "{0} Std."},
				// The gender in the data wins over the derived one.
				"area-square-meter": {"gender": "neuter", "other": "{0} m²"},
			},
			"short": {"length-kilometer": {"other": "{0} km"}},
		},
		// Without a gender of meter, fr gets no derived genders.
		"en": {"long": {"length-kilometer": {"other": "{0} kilometers"}}},
		"fr": {"long": {
			"length-kilometer": {"other": "{0} kilomètres"},
			"duration-hour":    {"gender": "feminine", "other": "{0} heures"},
		}},
	}
	g.deriveGenders(resolved, []string{
		"length-meter", "length-kilometer", "speed-kilometer-per-hour", "duration-hour",
		"area-square-meter", "length-inch",
	})
	long := resolved["de"]["long"]
	test.RequireEqual(t, "masculine", long["length-kilometer"]["gender"])
	test.RequireEqual(t, "masculine", long["speed-kilometer-per-hour"]["gender"])
	test.RequireEqual(t, "neuter", long["area-square-meter"]["gender"])
	_, ok := long["length-inch"]
	test.RequireFalse(t, ok)
	test.RequireDeepEqual(t,
		map[string]string{"other": "{0} km"},
		resolved["de"]["short"]["length-kilometer"])
	test.RequireDeepEqual(t,
		map[string]string{"other": "{0} kilometers"},
		resolved["en"]["long"]["length-kilometer"])
	test.RequireDeepEqual(t,
		map[string]string{"other": "{0} kilomètres"},
		resolved["fr"]["long"]["length-kilometer"])
}

// buildCases returns tables in which meters have a gender and a dative in de.
func buildCases(t *testing.T) *tables {
	t.Helper()
	tables, err := build(map[string]ModelLocale{
		"und": root(),
		"de": {"long": {
			"length-meter": {
				"gender": "masculine", "displayName": "Meter",
				"other": "{0} Meter", "dative-other": "{0} Metern",
			},
			"duration-hour": {
				"gender": "feminine", "other": "{0} Stunden",
				"genitive-other": "{0} Stunden",
			},
		}},
		"de-AT": {},
		// The dative of de-CH is its nominative, so it drops that of de.
		"de-CH": {"long": {"length-meter": {"other": "{0} Metern"}}},
		"fr": {"long": {
			"length-meter": {"gender": "masculine", "other": "{0} mètres"},
		}},
	}, grammarOf(t))
	test.RequireNoErr(t, err)
	return tables
}

// TestBuildCases ensures that [build] keeps the genders, the case records by which
// locales differ and the case of the denominator of each locale.
func TestBuildCases(t *testing.T) {
	tables := buildCases(t)
	byTag := make(map[string]localeRecords)
	for _, l := range tables.locales {
		byTag[l.tag] = l
	}
	meter := slices.Index(tables.units, "length-meter") + 1
	dative := slices.Index(cases[:], "dative")
	key := dative*(len(tables.units)+1) + meter

	test.RequireEqual(t, 2, len(tables.caseRecords))
	test.RequireEqual(t, record{}, tables.caseRecords[0])
	test.RequireEqual(t,
		record{texts: [len(fieldNames)]string{7: "{0} Metern"}},
		tables.caseRecords[1])
	test.RequireEqual(t, 0, len(byTag["und"].caseKeys))
	// The genitive of hours equals the nominative, so it has no record.
	test.RequireDeepEqual(t, []int{key}, byTag["de"].caseKeys)
	test.RequireDeepEqual(t, []int{1}, byTag["de"].caseRecords)
	test.RequireEqual(t, 0, len(byTag["de-AT"].caseKeys))
	test.RequireDeepEqual(t, []int{key}, byTag["de-CH"].caseKeys)
	test.RequireDeepEqual(t, []int{0}, byTag["de-CH"].caseRecords)
	test.RequireEqual(t, 0, len(byTag["fr"].caseKeys))

	test.RequireEqual(t, slices.Index(cases[:], "accusative"), byTag["de"].perCase)
	test.RequireEqual(t, slices.Index(cases[:], "accusative"), byTag["de-CH"].perCase)
	test.RequireEqual(t, 0, byTag["fr"].perCase)
	test.RequireEqual(t, 0, byTag["und"].perCase)

	gender := func(tag, u string) int {
		k := slices.Index(byTag[tag].keys, slices.Index(tables.units, u)+1)
		if k < 0 {
			return -1
		}
		return tables.records[byTag[tag].records[k]].gender
	}
	masculine := slices.Index(genders[:], "masculine")
	test.RequireEqual(t, masculine, gender("de", "length-meter"))
	test.RequireEqual(t, slices.Index(genders[:], "feminine"), gender("de", "duration-hour"))
	test.RequireEqual(t, masculine, gender("fr", "length-meter"))
}

// TestBuildCasesErr ensures that [build] fails on genders and cases
// outside long names.
func TestBuildCasesErr(t *testing.T) {
	f := func(t *testing.T, fields map[string]string) {
		t.Helper()
		_, err := build(map[string]ModelLocale{
			"und": root(),
			"de":  {"short": {"length-meter": fields}},
		}, nil)
		test.RequireErrContains(t, err,
			"de: short unit length-meter: unsupported: gender or cases")
	}
	f(t, map[string]string{"gender": "masculine", "other": "{0} m"})
	f(t, map[string]string{"other": "{0} m", "dative-other": "{0} ms"})
}

// TestWriteCases ensures that [write] lays out the genders, the case records
// and the case of the denominator of each locale.
func TestWriteCases(t *testing.T) {
	tables := buildCases(t)
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "unit", "49", tables))
	out := b.String()
	meter := slices.Index(tables.units, "length-meter") + 1
	dative := slices.Index(cases[:], "dative")
	key := dative*(len(tables.units)+1) + meter
	for _, s := range [...]string{
		// first<<11 | gender<<8 | mask, such as 0x3581 for meter in de,
		// masculine (5), whose name and other start at field 6.
		"var records = [...]uint32{\n0x2,0x881,0x1883,0x3581,0x4383,0x5d81,0x6d81,\n}",
		"{first: 9, keys: 0, n: 2, perCase: 3, parent: 0}, // de\n",
		"{first: 12, keys: 3, n: 1, parent: 0}, // fr\n",
		fmt.Sprintf("var caseKeys = [...]uint16{\n%d,\n%d,\n}", key, key),
		// The dative of meter in de starts at field 15, after those of records,
		// and de-CH has the empty record.
		"var caseRecords = [...]uint32{\n0x7880,\n0,\n}",
		// und, de, de-AT, de-CH and fr.
		"var caseStarts = [...]uint16{\n0,0,1,1,2,\n2,\n}",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}
