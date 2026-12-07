package main

import (
	"bytes"
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/test"
)

// TestParseFactor ensures that [parseFactor] multiplies numbers and constants,
// and divides by all that follow /.
func TestParseFactor(t *testing.T) {
	constants := map[string]*big.Rat{"ft_to_m": big.NewRat(3048, 10000)}
	f := func(t *testing.T, s string, expect *big.Rat) {
		t.Helper()
		r, err := parseFactor(s, constants)
		test.RequireNoErr(t, err, "%q", s)
		test.RequireEqual(t, expect.String(), r.String(), "%q", s)
	}
	f(t, "12", big.NewRat(12, 1))
	f(t, "ft_to_m*5280", big.NewRat(3048*5280, 10000))
	f(t, "ft_to_m/12", big.NewRat(3048, 120000))
	f(t, "1/360*60", big.NewRat(1, 21600))
	f(t, "1.5E-3", big.NewRat(3, 2000))

	for _, s := range [...]string{"", "x", "1/0", "2*", "1//2"} {
		_, err := parseFactor(s, constants)
		test.RequireErr(t, err, "%q", s)
	}
}

// TestFloats ensures that [floats] keeps exact numerators and denominators.
func TestFloats(t *testing.T) {
	num, den := floats(big.NewRat(381, 1250))
	test.RequireEqual(t, [2]float64{381, 1250}, [2]float64{num, den})
	third := new(big.Rat).SetFrac(
		new(big.Int).Lsh(big.NewInt(1), 60), new(big.Int).Lsh(big.NewInt(3), 60))
	num, den = floats(new(big.Rat).Add(third, big.NewRat(1, 1<<60)))
	test.RequireEqual(t, 1.0, den)
	test.RequireTrue(t, num > 0.333 && num < 0.334)
}

// supplemental returns conversion data of a few units, with preferences
// of lengths.
func supplemental() *ModelSupplemental {
	return &ModelSupplemental{
		Prefixes: []ModelPrefix{
			{Type: "kilo", Power10: "3"}, {Type: "centi", Power10: "-2"},
			{Type: "kibi", Power2: "10"},
		},
		Constants: []ModelConstant{{Name: "ft_to_m", Value: "0.3048"}},
		Quantities: []ModelQuantity{
			{BaseUnit: "meter", Quantity: "length"},
			{BaseUnit: "second", Quantity: "duration"},
			{BaseUnit: "meter-per-second", Quantity: "speed"},
			{BaseUnit: "cubic-meter-per-meter", Quantity: "consumption"},
			{BaseUnit: "square-meter", Quantity: "area"},
			{BaseUnit: "kelvin", Quantity: "temperature"},
		},
		Conversions: []ModelConversion{
			{Source: "meter", BaseUnit: "meter", Systems: "si metric"},
			{Source: "foot", BaseUnit: "meter", Factor: "ft_to_m", Systems: "ussystem uksystem"},
			{Source: "inch", BaseUnit: "meter", Factor: "ft_to_m/12",
				Systems: "ussystem uksystem"},
			{Source: "second", BaseUnit: "second", Systems: "si metric"},
			{Source: "hour", BaseUnit: "second", Factor: "3600", Systems: "metric_adjacent"},
			{Source: "liter", BaseUnit: "cubic-meter", Factor: "0.001", Systems: "metric"},
			{Source: "kelvin", BaseUnit: "kelvin", Systems: "si metric"},
			{Source: "celsius", BaseUnit: "kelvin", Offset: "273.15", Systems: "metric"},
			{Source: "beaufort", BaseUnit: "meter-per-second", Special: "beaufort",
				Systems: "metric_adjacent"},
		},
		Preferences: []ModelPreferences{
			{Category: "length", Usage: "default", Preferences: []ModelPreference{
				{Regions: "001", Geq: "1000", Unit: "kilometer"},
				{Regions: "001", Unit: "meter", Skeleton: "precision-increment/10"},
				{Regions: "US", Unit: "foot-and-inch"},
				{Regions: "GB", Unit: "foot-and-inch"},
			}},
			{Category: "consumption", Usage: "default", Preferences: []ModelPreference{
				{Regions: "001", Unit: "liter-per-100-kilometer"},
			}},
		},
	}
}

// convertible returns the tables of the units of supplemental.
func convertible(t *testing.T) *tables {
	t.Helper()
	names := make(map[string]map[string]string)
	names["per"] = map[string]string{"compoundUnitPattern": "{0}/{1}"}
	for _, u := range [...]string{
		"length-meter", "length-kilometer", "length-foot", "length-inch",
		"duration-second", "duration-hour", "volume-liter", "temperature-celsius",
		"temperature-kelvin", "speed-beaufort", "consumption-liter-per-100-kilometer",
	} {
		names[u] = map[string]string{"other": "{0} x"}
	}
	tables, err := build(map[string]ModelLocale{"und": units(names)})
	test.RequireNoErr(t, err)
	return tables
}

// TestParseUnit ensures that [conversionData.parse] combines prefixes, powers,
// constants and denominators, with offsets only of simple units.
func TestParseUnit(t *testing.T) {
	c, err := newConversionData(supplemental())
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []string{"meter", "second", "kelvin"}, c.bases)
	f := func(t *testing.T, id string, factor *big.Rat, offset *big.Rat, base string) {
		t.Helper()
		u, err := c.parse(id)
		test.RequireNoErr(t, err, "%q", id)
		test.RequireEqual(t, factor.String(), u.factor.String(), "%q", id)
		test.RequireEqual(t, offset.String(), u.offset.String(), "%q", id)
		b, err := c.parseBase(base)
		test.RequireNoErr(t, err, "%q", base)
		test.RequireTrue(t, u.base.equal(b), "%q: %v", id, u.base)
	}
	zero := new(big.Rat)
	f(t, "kilometer", big.NewRat(1000, 1), zero, "meter")
	f(t, "square-foot", big.NewRat(3048*3048, 10000*10000), zero, "square-meter")
	f(t, "kilometer-per-hour", big.NewRat(1000, 3600), zero, "meter-per-second")
	f(t, "liter-per-100-kilometer", big.NewRat(1, 100000000), zero,
		"cubic-meter-per-meter")
	f(t, "kibisecond", big.NewRat(1024, 1), zero, "second")
	f(t, "per-hour", big.NewRat(1, 3600), zero, "per-second")
	f(t, "celsius", big.NewRat(1, 1), big.NewRat(27315, 100), "kelvin")
	// Only a simple unit has an offset.
	f(t, "celsius-per-second", big.NewRat(1, 1), zero, "kelvin-per-second")
	f(t, "kilocelsius", big.NewRat(1000, 1), zero, "kelvin")

	for _, c2 := range [...]struct{ id, expect string }{
		{"", "invalid unit"},
		{"meter-per-second-per-hour", "invalid unit"},
		{"square", "unknown unit"},
		{"meterx", "unknown unit"},
		{"liter-per-0-kilometer", "invalid constant"},
		{"square-100-meter", "invalid constant"},
		{"beaufort-per-second", "unsupported: beaufort"},
	} {
		_, err := c.parse(c2.id)
		test.RequireErrContains(t, err, c2.expect, "%q", c2.id)
	}
}

// TestNewConversionDataErr ensures that [newConversionData] fails on data
// that package unit can't use.
func TestNewConversionDataErr(t *testing.T) {
	f := func(t *testing.T, change func(m *ModelSupplemental), expect string) {
		t.Helper()
		m := supplemental()
		change(m)
		_, err := newConversionData(m)
		test.RequireErrContains(t, err, expect)
	}
	f(t, func(m *ModelSupplemental) { m.Prefixes[0].Power10 = "x" }, `invalid prefix "kilo"`)
	f(t, func(m *ModelSupplemental) { m.Constants[0].Value = "x" }, "constant ft_to_m")
	f(t, func(m *ModelSupplemental) { m.Conversions[1].Source = "meter" },
		`invalid or repeated conversion of "meter"`)
	f(t, func(m *ModelSupplemental) { m.Conversions[1].Factor = "1/0" }, "foot: division")
	f(t, func(m *ModelSupplemental) { m.Conversions[7].Offset = "x" }, "celsius: invalid")
	f(t, func(m *ModelSupplemental) { m.Conversions[1].BaseUnit = "meter-square" },
		`foot: invalid base unit "meter-square"`)
	f(t, func(m *ModelSupplemental) { m.Conversions[0].Factor = "2" },
		`base unit "meter" isn't a unit of its own`)
}

// TestBuildConversions ensures that [buildConversions] converts each unit,
// finds the quantities as ICU does, and shares lists of preferences.
func TestBuildConversions(t *testing.T) {
	tables := convertible(t)
	test.RequireNoErr(t, buildConversions(tables, supplemental()))
	conversion := func(id string) conversion {
		for i := range tables.units {
			if tables.ids.Key(i) == id {
				return tables.conversions[i]
			}
		}
		t.Fatalf("no unit %s", id)
		return conversion{}
	}
	test.RequireEqual(t, [2]float64{381, 1250},
		[2]float64{conversion("foot").num, conversion("foot").den})
	test.RequireEqual(t, [2]float64{5463, 20}, tables.offsets[conversion("celsius").offset])
	test.RequireEqual(t, 0, conversion("kelvin").offset)
	test.RequireEqual(t, 0.0, conversion("beaufort").num)

	c, err := newConversionData(supplemental())
	test.RequireNoErr(t, err)
	quantity := func(id string) string {
		u, err := c.parse(id)
		test.RequireNoErr(t, err, "%q", id)
		if q := tables.quantityOf(u.base); q >= 0 {
			return tables.quantities[q].name
		}
		return ""
	}
	test.RequireEqual(t, "consumption", quantity("liter-per-100-kilometer"))
	test.RequireEqual(t, "consumption", quantity("kilometer-per-liter"))
	test.RequireEqual(t, "area", quantity("square-foot"))
	test.RequireEqual(t, "length", quantity("square-meter-per-meter"))
	test.RequireEqual(t, "length", quantity("liter-per-square-meter"))
	// ICU keeps a base unit that cancels out, so it finds no quantity.
	test.RequireEqual(t, "", quantity("meter-per-meter"))
	test.RequireEqual(t, "", quantity("hour-per-second"))

	// The lists sort by quantity, usage and region, and GB shares the
	// preferences of US.
	var keys []string
	for _, l := range tables.preferenceLists {
		keys = append(keys, tables.quantities[l.quantity].name+" "+l.usage+" "+l.region)
	}
	test.RequireDeepEqual(t, []string{
		"consumption default 001", "length default 001", "length default GB",
		"length default US",
	}, keys)
	gb, us := tables.preferenceLists[2], tables.preferenceLists[3]
	test.RequireEqual(t, gb.first, us.first)
	test.RequireEqual(t, 1, us.n)
	test.RequireEqual(t, 0b110, us.systems)
	test.RequireEqual(t, 0b1, tables.preferenceLists[1].systems)
	p := tables.preferences[us.first]
	test.RequireEqual(t, [2]string{"foot", "inch"}, p.ids)
	test.RequireEqual(t, 1.0, p.geq)
	km := tables.preferences[tables.preferenceLists[1].first]
	test.RequireEqual(t, 1000.0, km.geq)
	test.RequireEqual(t, "precision-increment/10",
		tables.preferences[tables.preferenceLists[1].first+1].precision)
}

// TestBuildConversionsErr ensures that [buildConversions] fails on conversions
// and preferences that package unit can't use.
func TestBuildConversionsErr(t *testing.T) {
	f := func(t *testing.T, change func(m *ModelSupplemental), expect string) {
		t.Helper()
		m := supplemental()
		change(m)
		test.RequireErrContains(t, buildConversions(convertible(t), m), expect)
	}
	length := func(m *ModelSupplemental) *ModelPreference {
		return &m.Preferences[0].Preferences[0]
	}
	f(t, func(m *ModelSupplemental) { m.Prefixes = nil }, `unknown unit "kilometer"`)
	f(t, func(m *ModelSupplemental) { m.Conversions[8].Special = "other" },
		`unit beaufort: unsupported: special conversion "other"`)
	f(t, func(m *ModelSupplemental) { m.Conversions[8].Factor = "2" },
		"beaufort with a factor or an offset")
	f(t, func(m *ModelSupplemental) {
		m.Quantities = append(m.Quantities, ModelQuantity{"meter", "distance"})
	}, "quantities length and distance of the same name or base unit")
	f(t, func(m *ModelSupplemental) { m.Quantities[0].BaseUnit = "metre" },
		`base unit "metre" isn't a unit of its own`)
	f(t, func(m *ModelSupplemental) { m.Preferences[0].Category = "distance" },
		`preferences of unknown quantity "distance"`)
	f(t, func(m *ModelSupplemental) {
		for i := range m.Preferences[0].Preferences {
			m.Preferences[0].Preferences[i].Regions = "US"
		}
	}, "length default: no preferences of 001")
	f(t, func(m *ModelSupplemental) { length(m).Regions = "usa" },
		`length default: invalid region "usa"`)
	f(t, func(m *ModelSupplemental) { length(m).Geq = "0" }, `invalid geq "0"`)
	f(t, func(m *ModelSupplemental) { length(m).Skeleton = "precision-integer" },
		`unsupported: skeleton "precision-integer"`)
	f(t, func(m *ModelSupplemental) { length(m).Unit = "second" },
		`unit "second" of another quantity`)
	f(t, func(m *ModelSupplemental) { length(m).Unit = "inch-and-foot" },
		`mixed unit "inch-and-foot" without the larger unit first`)
	f(t, func(m *ModelSupplemental) { length(m).Unit = "foot-and-inch-and-meter" },
		"unsupported: unit \"foot-and-inch-and-meter\" of more than two units")
	f(t, func(m *ModelSupplemental) { length(m).Unit = "centimeter" },
		`unit "centimeter" without names`)
	f(t, func(m *ModelSupplemental) { length(m).Unit = "xyz" }, `unknown unit "xyz"`)
}

// TestBuildLists ensures that [buildLists] gives each locale the list patterns
// of its own or of its nearest parent.
func TestBuildLists(t *testing.T) {
	tables, err := build(map[string]ModelLocale{
		"und": root(), "en": {}, "en-GB": {}, "fr": {}, "fr-CA": {},
	})
	test.RequireNoErr(t, err)
	test.RequireNoErr(t, buildLists(tables, map[string]ModelList{
		"und": {"long": "{0}, {1}", "short": "{0}, {1}", "narrow": "{0}, {1}"},
		"en":  {"narrow": "{0} {1}"},
		"fr":  {"long": "{0} et {1}", "short": "{0} et {1}", "narrow": "{0} {1}"},
	}))
	lists := make(map[string][3]string)
	for i, l := range tables.locales {
		lists[l.tag] = tables.listPatterns[tables.listsOf[i]]
	}
	test.RequireEqual(t, [3]string{"{0}, {1}", "{0}, {1}", "{0}, {1}"}, lists["und"])
	test.RequireEqual(t, [3]string{"{0}, {1}", "{0}, {1}", "{0} {1}"}, lists["en-GB"])
	test.RequireEqual(t, [3]string{"{0} et {1}", "{0} et {1}", "{0} {1}"}, lists["fr-CA"])
	test.RequireEqual(t, 3, len(tables.listPatterns))

	f := func(t *testing.T, own map[string]ModelList, expect string) {
		t.Helper()
		test.RequireErrContains(t, buildLists(tables, own), expect)
	}
	und := ModelList{"long": "{0}, {1}", "short": "{0}, {1}", "narrow": "{0}, {1}"}
	f(t, map[string]ModelList{"en": {}}, "no list patterns of the root locale und")
	f(t, map[string]ModelList{"und": und, "e": {}}, `"e"`)
	f(t, map[string]ModelList{"und": und, "de": {}}, "de: list patterns, but no units")
	f(t, map[string]ModelList{"und": {"long": "{0}, {1}"}}, `und: invalid short list pattern ""`)
	f(t, map[string]ModelList{"und": und, "en": {"long": "{0}"}},
		`en: invalid long list pattern "{0}"`)
}

// TestBuildRegions ensures that [buildRegions] marks the regular regions
// of two letters.
func TestBuildRegions(t *testing.T) {
	regions := new(tables)
	test.RequireNoErr(t, buildRegions(regions, gen.ModelValidity{IDs: []gen.ModelID{
		{Type: "region", IDStatus: "regular", Codes: "AD~F 001 US"},
		{Type: "region", IDStatus: "private_use", Codes: "AA"},
		{Type: "language", IDStatus: "regular", Codes: "aa"},
	}}))
	bit := func(r string) bool {
		i := int(r[0]-'A')*26 + int(r[1]-'A')
		return regions.regions[i/64]>>(i%64)&1 != 0
	}
	for _, r := range [...]string{"AD", "AE", "AF", "US"} {
		test.RequireTrue(t, bit(r), r)
	}
	for _, r := range [...]string{"AA", "AG", "UT"} {
		test.RequireFalse(t, bit(r), r)
	}
	test.RequireErrContains(t, buildRegions(new(tables), gen.ModelValidity{}),
		"no regular regions")
	test.RequireErrContains(t, buildRegions(new(tables), gen.ModelValidity{IDs: []gen.ModelID{
		{Type: "region", IDStatus: "regular", Codes: "AD~"},
	}}), "AD~")
}

// TestWriteConversions ensures that [writeConversions] writes the tables of
// conversions and preferences that package unit reads.
func TestWriteConversions(t *testing.T) {
	tables := convertible(t)
	test.RequireNoErr(t, buildConversions(tables, supplemental()))
	test.RequireNoErr(t, buildRegions(tables, gen.ModelValidity{IDs: []gen.ModelID{
		{Type: "region", IDStatus: "regular", Codes: "AA US"},
	}}))
	var b bytes.Buffer
	writef := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	test.RequireNoErr(t, writeConversions(writef, tables))
	out := b.String()
	for _, s := range [...]string{
		"// dims holds the powers of the base units meter, second, kelvin.\n",
		"type dims [3]uint8\n",
		"{381, 1250, [2]uint8{",
		"var offsets = [...][2]float64{\n{0, 1},\n{5463, 20},\n}",
		"var precisions = [...]string{\"\", \"precision-increment/10\"}",
		"var usages = [...]string{\"default\"}",
		"[2]byte{0, 0}, ",
		"[2]byte{'U', 'S'}, ",
		"var regularRegions = [...]uint64{\n0x1,\n",
		"0,\n}",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q in\n%s", s, out)
	}
}
