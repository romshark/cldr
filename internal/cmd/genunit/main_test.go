package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/test"
)

// TestGenerate ensures that unit_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unit_gen.go")
	test.RequireNoErr(t, generate(path, "unit", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../unit/unit_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("unit/unit_gen.go is outdated, run go generate ./unit")
	}
}

// units returns a locale with units in every width.
func units(units map[string]map[string]string) ModelLocale {
	l := make(ModelLocale)
	for _, w := range widths {
		l[w] = make(map[string]map[string]string)
		for u, fields := range units {
			l[w][u] = maps.Clone(fields)
		}
	}
	return l
}

// root returns the units of the root locale und.
func root() ModelLocale {
	return units(map[string]map[string]string{
		"per":          {"compoundUnitPattern": "{0}/{1}"},
		"length-meter": {"displayName": "m", "other": "{0} m"},
		"duration-hour": {
			"displayName": "h", "perUnitPattern": "{0}/h", "other": "{0} h",
		},
	})
}

// TestWrite ensures that [write] lays out units, texts, records and locales.
func TestWrite(t *testing.T) {
	tables, err := build(map[string]ModelLocale{
		"und": root(),
		"en": {"long": {
			"per": {"compoundUnitPattern": "{0} per {1}"},
			"length-meter": {
				"displayName": "meters", "one": "{0} meter", "other": "{0} meters",
			},
			"duration-hour": {
				"displayName": "hours", "perUnitPattern": "{0} per hour",
				"one": "{0} hour", "other": "{0} hours",
			},
		}},
		"en-GB": {"long": {
			"length-meter": {
				"displayName": "metres", "one": "{0} metre", "other": "{0} metres",
			},
		}},
	}, nil)
	test.RequireNoErr(t, err)
	test.RequireNoErr(t, buildCurrencies(tables, map[string]ModelCurrencyLocale{
		"und": {Patterns: map[string]string{"other": "{0} {1}"}},
		"en": {Names: map[string]map[string]string{
			"USD": {"one": "US dollar", "other": "US dollars"},
		}},
	}))
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "unit", "49", tables))
	out := b.String()
	for _, s := range [...]string{
		"// CLDR Version: 49\n",
		"package unit\n",
		"import \"github.com/romshark/cldr/internal/phash\"\n",
		// A unit is 1 + its index in ids.
		"var ids = phash.Table{\nKeys: \"\" +\n\"meterhour\",\n",
		"\t// duration\nHour = Unit{u: 2} // hour\n\n" +
			"\t// length\nMeter = Unit{u: 1} // meter\n",
		// m, {0} m and {0} meter are inside {0} meters.
		"const texts = \"\" +\n" +
			"\"{0}/{1}{0}/h{0} per {1}{0} meters{0} per hour{0} hours{0} metres\"\n",
		// offset<<10 | length, such as 7 for {0}/{1} at 0 and 27649 for m at 27.
		"var fields = [...]text{\n7,\n27649,23557,\n11265,7173,46085,\n12299,\n",
		// first<<11 | gender<<8 | mask, such as 0x881 for meter, whose name and
		// other start at field 1.
		"var records = [...]uint32{\n0x2,0x881,0x1883,0x3002,0x3889,0x508b,0x7089,\n}",
		// en-GB falls back to en, as en-001 is missing.
		"var entries = [...]uint16{\n0,1,2,0,1,2,0,1,2,\n3,4,5,\n6,\n}",
		"var keys = [...]uint16{\n0,1,2,\n1,\n}",
		"var bitmaps = [...]uint64{\n0x1ff,\n}",
		"var ranks = [...]uint16{\n0,\n}",
		"{first: 0, keys: 0, dense: true, parent: 0}, // und\n",
		"{first: 9, keys: 0, n: 3, parent: 0}, // en\n",
		"{first: 12, keys: 3, n: 1, parent: 1}, // en-GB\n",
		"var caseKeys = [...]uint16{\n}",
		"var caseRecords = [...]uint32{\n}",
		"var caseStarts = [...]uint16{\n0,0,0,\n0,\n}",
		"var localesByID = [...]uint16{\n",
		"1, // en-US\n",
		"2, // en-GB\n",
		"const currencyCodes = \"USD\"\n",
		"var currencyPatterns = [...][6]string{\n" +
			`{"{0} {1}","{0} {1}","{0} {1}","{0} {1}","{0} {1}","{0} {1}",},` + "\n",
		"var currencyPatternsOf = [...]uint8{\n0,0,0,\n}",
		"const currencyTexts = \"\" +\n\"US dollars\"\n",
		// und and en-GB have no names of their own, and en has 2.
		"var currencyStarts = [...]uint32{\n0,0,2,2,\n}",
		// The keys of USD, 0, in one and other, 1 and 5.
		"var currencyKeys = [...]uint16{\n1,5,\n}",
		// US dollar is inside US dollars.
		"var currencyNames = [...]currencyText{\n9,10,\n}",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
	test.RequireFalse(t, strings.Contains(out, "// und-US\n"))
}

// TestWriteErr ensures that [write] fails on texts that it can't pack or index.
func TestWriteErr(t *testing.T) {
	f := func(t *testing.T, other, expect string) {
		t.Helper()
		und := root()
		und["long"]["length-meter"]["other"] = other
		tables, err := build(map[string]ModelLocale{"und": und}, nil)
		test.RequireNoErr(t, err)
		test.RequireErrContains(t, write(new(bytes.Buffer), "unit", "49", tables), expect)
	}
	f(t, "{0} m\x00", "holds NUL")
	f(t, "{0} "+strings.Repeat("m", 1020), "too long")
}

// TestBuildErr ensures that [build] fails on data that package unit can't use.
func TestBuildErr(t *testing.T) {
	f := func(t *testing.T, locales map[string]ModelLocale, expect string) {
		t.Helper()
		_, err := build(locales, nil)
		test.RequireErrContains(t, err, expect)
	}
	// with returns the units of root and unit u.
	with := func(u string) ModelLocale {
		l := root()
		for _, w := range widths {
			l[w][u] = map[string]string{"other": "{0} ft"}
		}
		return l
	}
	foot := map[string]string{"other": "{0} ft"}

	f(t, map[string]ModelLocale{"en": {}}, "no units of the root locale und")
	f(t, map[string]ModelLocale{"und": units(map[string]map[string]string{
		"per": {"compoundUnitPattern": "{0}/{1}"},
	})}, "no units in the root locale und")
	f(t, map[string]ModelLocale{"und": with("foot")}, `invalid unit "foot"`)
	f(t, map[string]ModelLocale{"und": with("length-Foot")}, `invalid unit "length-Foot"`)
	f(t, map[string]ModelLocale{"und": with("other-meter")},
		`units "length-meter" and "other-meter" have the same identifier`)
	// A language subtag has at least 2 letters.
	f(t, map[string]ModelLocale{"und": root(), "e": {}}, `"e"`)
	// iw parses as he.
	f(t, map[string]ModelLocale{"und": root(), "he": {}, "iw": {}},
		`locales "he" and "iw" have the same tag`)
	l := root()
	delete(l["narrow"], "length-meter")
	f(t, map[string]ModelLocale{"und": l}, "und: no narrow unit length-meter")
	f(t, map[string]ModelLocale{
		"und": root(),
		"en":  {"short": {"length-foot": foot}},
	}, "en: short unit length-foot, which und lacks")
	f(t, map[string]ModelLocale{
		"und": root(),
		"en":  {"long": {"length-meter": {"one": "{1} meter"}}},
	}, `en: long unit length-meter: invalid pattern "{1} meter"`)
	f(t, map[string]ModelLocale{
		"und": root(),
		"en":  {"long": {"length-meter": {"other": ""}}},
	}, "en: long unit length-meter: no pattern other")
}

// TestBuild ensures that [build] keeps the records by which locales differ.
func TestBuild(t *testing.T) {
	und := root()
	for _, w := range widths {
		und[w]["graphics-pixel"] = map[string]string{
			"displayName": "px", "other": "{0} px",
		}
	}
	tables, err := build(map[string]ModelLocale{
		"und": und,
		// The parent of pa-Arab in CLDR is und.
		"pa":      {"long": {"length-meter": {"displayName": "ਮੀਟਰ", "other": "{0} ਮੀ"}}},
		"pa-Arab": {"long": {"length-meter": {"displayName": "", "other": "{0} م"}}},
		// pa-Guru inherits from pa.
		"pa-Guru": {},
		// bs names its own dots, with the patterns of pixels.
		"bs": {"long": {"graphics-dot": {"displayName": "tačke"}}},
	}, nil)
	test.RequireNoErr(t, err)

	test.RequireDeepEqual(t,
		[]string{"duration-hour", "graphics-dot", "graphics-pixel", "length-meter"},
		slices.Sorted(slices.Values(tables.units)))
	for i, u := range tables.units {
		_, id, _ := strings.Cut(u, "-")
		test.RequireEqual(t, id, tables.ids.Key(i))
	}
	key := func(w int, u string) int {
		return w*(len(tables.units)+1) + slices.Index(tables.units, u) + 1
	}
	byTag := make(map[string]localeRecords)
	for _, l := range tables.locales {
		byTag[l.tag] = l
	}
	test.RequireEqual(t, "und", tables.locales[0].tag)
	test.RequireEqual(t, 15, len(tables.locales[0].keys))
	test.RequireDeepEqual(t, []int{key(0, "length-meter")}, byTag["pa"].keys)
	test.RequireEqual(t, 0, byTag["pa-Arab"].parent)
	test.RequireDeepEqual(t, []int{key(0, "length-meter")}, byTag["pa-Arab"].keys)
	test.RequireEqual(t,
		record{texts: [len(fieldNames)]string{"", "", "", "", "", "", "", "{0} م"}},
		tables.records[byTag["pa-Arab"].records[0]])
	test.RequireEqual(t, "pa", tables.locales[byTag["pa-Guru"].parent].tag)
	test.RequireEqual(t, 0, len(byTag["pa-Guru"].keys))
	test.RequireDeepEqual(t, []int{key(0, "graphics-dot")}, byTag["bs"].keys)
	test.RequireEqual(t,
		record{texts: [len(fieldNames)]string{"tačke", "", "", "", "", "", "", "{0} px"}},
		tables.records[byTag["bs"].records[0]])
	// The records of per, meter, hour and pixel, which dot shares,
	// then those of pa, pa-Arab and bs.
	test.RequireEqual(t, 7, len(tables.records))
}

// TestRecordOf ensures that [recordOf] places fields and rejects invalid ones.
func TestRecordOf(t *testing.T) {
	r, cased, err := recordOf("length-meter", map[string]string{
		"displayName": "meters", "perUnitPattern": "{0} per meter",
		"one": "{0} meter", "other": "{0} meters",
	})
	test.RequireNoErr(t, err)
	test.RequireEqual(t,
		record{texts: [len(fieldNames)]string{
			"meters", "{0} per meter", "", "{0} meter", "", "", "", "{0} meters",
		}},
		r)
	test.RequireEqual(t, 0, len(cased))
	r, _, err = recordOf("per", map[string]string{"compoundUnitPattern": "{1}당 {0}"})
	test.RequireNoErr(t, err)
	test.RequireEqual(t, record{texts: [len(fieldNames)]string{"", "{1}당 {0}"}}, r)
	// A pattern may lack the number, as يوم does in ar.
	_, _, err = recordOf("duration-day", map[string]string{
		"one": "يوم", "other": "{0} يوم",
	})
	test.RequireNoErr(t, err)

	// Case forms equal to the nominative are dropped, and so are cases left empty.
	r, cased, err = recordOf("duration-day", map[string]string{
		"gender": "masculine", "one": "{0} Tag", "other": "{0} Tage",
		"dative-one": "{0} Tag", "dative-other": "{0} Tagen",
		"accusative-one": "{0} Tag", "accusative-other": "{0} Tage",
	})
	test.RequireNoErr(t, err)
	test.RequireEqual(t, slices.Index(genders[:], "masculine"), r.gender)
	test.RequireDeepEqual(t,
		map[int]record{slices.Index(cases[:], "dative"): {
			texts: [len(fieldNames)]string{7: "{0} Tagen"},
		}},
		cased)

	f := func(t *testing.T, u string, fields map[string]string, expect string) {
		t.Helper()
		_, _, err := recordOf(u, fields)
		test.RequireErrContains(t, err, expect)
	}
	f(t, "length-meter", map[string]string{"other": "{0} m", "gender": "unknown"},
		`unsupported: gender "unknown"`)
	f(t, "length-meter", map[string]string{"other": "{0} m", "gender": ""},
		`unsupported: gender ""`)
	f(t, "length-meter", map[string]string{"other": "{0} m", "nominative-other": "{0} m"},
		`field "nominative-other"`)
	f(t, "length-meter", map[string]string{"other": "{0} m", "unknown-other": "{0} m"},
		`field "unknown-other"`)
	f(t, "length-meter", map[string]string{"other": "{0} m", "dative-plural": "{0} m"},
		`field "dative-plural"`)
	f(t, "length-meter", map[string]string{"other": "{0} m", "dative-other": "{0} {1}"},
		`invalid pattern "{0} {1}" in the dative`)
	f(t, "per", map[string]string{"displayName": "per"}, `field "displayName"`)
	f(t, "per", map[string]string{}, `invalid compound pattern ""`)
	f(t, "per", map[string]string{"compoundUnitPattern": "{0}/"},
		`invalid compound pattern "{0}/"`)
	f(t, "length-meter", map[string]string{"displayName": "{m}", "other": "{0} m"},
		`unsupported: display name "{m}"`)
	f(t, "length-meter", map[string]string{"perUnitPattern": "/m", "other": "{0} m"},
		`invalid per unit pattern "/m"`)
	f(t, "length-meter", map[string]string{"other": "{0} {1}"},
		`invalid pattern "{0} {1}"`)
	f(t, "length-meter", map[string]string{"displayName": "m"}, "no pattern other")
}

// TestIsPattern ensures that [isPattern] checks placeholders, braces and quoting.
func TestIsPattern(t *testing.T) {
	f := func(t *testing.T, s string, arg0, arg1, expect bool) {
		t.Helper()
		test.RequireEqual(t, expect, isPattern(s, arg0, arg1), "%q", s)
	}
	f(t, "{0} m", false, false, true)
	f(t, "m", false, false, true)
	f(t, "m", true, false, false)
	f(t, "{0} m {0}", false, false, false)
	f(t, "{0}/{1}", true, true, true)
	f(t, "{1}/{0}", true, true, true)
	f(t, "{0}/", true, true, false)
	f(t, "{0}/{1}/{1}", true, true, false)
	f(t, "{0} {1}", false, false, false)
	f(t, "{0} {2}", false, false, false)
	f(t, "{0} }", false, false, false)
	f(t, "{0} l'heure", false, false, true)
	f(t, "{0} ''", false, false, false)
	f(t, "'{'0}", false, false, false)
	f(t, "{0}'}'", false, false, false)
}

// TestIsID ensures that [isID] accepts identifiers such as liter-per-100-kilometer.
func TestIsID(t *testing.T) {
	for _, s := range [...]string{"meter", "liter-per-100-kilometer", "cup-jp"} {
		test.RequireTrue(t, isID(s), "%q", s)
	}
	for _, s := range [...]string{
		"", "-meter", "meter-", "kilo--meter", "Meter", "meter_2",
	} {
		test.RequireFalse(t, isID(s), "%q", s)
	}
}

// TestGoName ensures that [goName] title-cases identifiers, keeping JP uppercase.
func TestGoName(t *testing.T) {
	test.RequireEqual(t, "KilometerPerHour", goName("kilometer-per-hour"))
	test.RequireEqual(t, "LiterPer100Kilometer", goName("liter-per-100-kilometer"))
	test.RequireEqual(t, "CupJP", goName("cup-jp"))
	test.RequireEqual(t, "ThermUS", goName("therm-us"))
	test.RequireEqual(t, "CalorieIT", goName("calorie-it"))
}

// TestResolve ensures that [resolve] inherits, drops empty texts and fills aliases.
func TestResolve(t *testing.T) {
	resolved, err := resolve(map[string]ModelLocale{
		"und": {
			"long": {"energy-kilocalorie": {
				"displayName": "kilocalories", "other": "{0} kilocalories",
			}},
			"short": {"energy-kilocalorie": {"displayName": "kcal", "other": "{0} kcal"}},
		},
		"en": {
			"long": {"length-meter": {"displayName": "meters", "other": "{0} meters"}},
		},
		// en-Latn-GB inherits from en, as en-Latn isn't there.
		"en-Latn-GB": {
			"long": {
				"length-meter":       {"displayName": "", "other": "{0} metres"},
				"energy-foodcalorie": {"displayName": "Cal"},
			},
			"short": {"energy-kilocalorie": {"displayName": "", "other": ""}},
		},
		"de": {
			"long": {
				"energy-kilocalorie": {
					"gender": "feminine", "displayName": "Kilokalorien",
					"other": "{0} Kilokalorien",
				},
				"duration-year": {
					"gender": "neuter", "other": "{0} Jahre",
					"dative-other": "{0} Jahren",
				},
				"duration-year-person": {
					"gender": "masculine", "other": "{0} J.", "genitive-other": "{0} J.",
				},
			},
			"short": {"energy-kilocalorie": {"other": "{0} kcal."}},
		},
	})
	test.RequireNoErr(t, err)
	// The long name of an alias takes the texts that it lacks from its short name,
	// which en-Latn-GB removes, and not from the target.
	test.RequireDeepEqual(t, ModelLocale{"long": {
		"length-meter": {"other": "{0} metres"},
		"energy-kilocalorie": {
			"displayName": "kilocalories", "other": "{0} kilocalories",
		},
		"energy-foodcalorie": {"displayName": "Cal"},
	}}, resolved["en-Latn-GB"])
	test.RequireDeepEqual(t,
		map[string]string{"displayName": "kcal", "other": "{0} kcal"},
		resolved["und"]["long"]["energy-foodcalorie"])
	test.RequireDeepEqual(t,
		map[string]string{"displayName": "kcal", "other": "{0} kcal"},
		resolved["und"]["narrow"]["energy-foodcalorie"])
	test.RequireDeepEqual(t,
		map[string]string{"displayName": "meters", "other": "{0} meters"},
		resolved["en"]["long"]["length-meter"])
	// Food calories take neither the long names of kilocalories nor their gender.
	test.RequireDeepEqual(t,
		map[string]string{"displayName": "kcal", "other": "{0} kcal."},
		resolved["de"]["long"]["energy-foodcalorie"])
	// A unit -person takes the gender and the cases of its target.
	test.RequireDeepEqual(t,
		map[string]string{
			"gender": "neuter", "other": "{0} J.", "dative-other": "{0} Jahren",
		},
		resolved["de"]["long"]["duration-year-person"])
}

// TestGenerateErrData ensures that [generate] fails on a missing or malformed file.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "unit_gen.go"), "unit", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

	f(t, fstest.MapFS{}, "open units.json")
	f(t, fstest.MapFS{"units.json": file("{")}, "units.json: unexpected end")
	fsys := fstest.MapFS{"units.json": file("{}")}
	f(t, fsys, "open units.xml")
	fsys["units.xml"] = file("<")
	f(t, fsys, "units.xml: ")
	fsys["units.xml"] = file(`<supplementalData><convertUnits>
		<convertUnit source="meter" baseUnit="meter"/>
		<convertUnit source="second" baseUnit="second"/>
		<convertUnit source="hour" baseUnit="second" factor="3600"/>
	</convertUnits></supplementalData>`)
	f(t, fsys, "open grammaticalFeatures.xml")
	fsys["grammaticalFeatures.xml"] = file("<")
	f(t, fsys, "grammaticalFeatures.xml: ")
	fsys["grammaticalFeatures.xml"] = file("<supplementalData/>")
	f(t, fsys, "no derivations of root")
	fsys["grammaticalFeatures.xml"] = file(`<supplementalData><grammaticalData>
		<grammaticalDerivations locales="root">
			<deriveCompound feature="gender" structure="per" value="0"/>
		</grammaticalDerivations>
	</grammaticalData></supplementalData>`)
	f(t, fsys, "no units of the root locale und")

	data, err := json.Marshal(ModelUnits{
		Version: ModelVersion{CLDRVersion: "49"},
		Locales: map[string]ModelLocale{"und": root()},
	})
	test.RequireNoErr(t, err)
	fsys["units.json"] = &fstest.MapFile{Data: data}
	f(t, fsys, "open measurementData.json")
	version := func(v string) *fstest.MapFile {
		return file(`{"supplemental": {"version": {"_cldrVersion": "` + v + `"}}}`)
	}
	fsys["measurementData.json"] = version("48")
	f(t, fsys, "measurementData.json is of CLDR 48, units.json of 49")
	fsys["measurementData.json"] = version("49")
	f(t, fsys, "no measurementSystem of 001")
	fsys["measurementData.json"] = file(`{"supplemental": {
		"version": {"_cldrVersion": "49"},
		"measurementData": {"measurementSystem": {"001": "metric"},
			"paperSize": {"001": "A4"}}}}`)
	f(t, fsys, "open currencies.json")
	fsys["currencies.json"] = file(`{"version": {"_cldrVersion": "48"}}`)
	f(t, fsys, "currencies.json is of CLDR 48, units.json of 49")
	fsys["currencies.json"] = file(`{"version": {"_cldrVersion": "49"}}`)
	f(t, fsys, "no currencies of the root locale und")
	fsys["currencies.json"] = file(`{"version": {"_cldrVersion": "49"},
		"locales": {"und": {"patterns": {"other": "{0} {1}"}}}}`)
	f(t, fsys, "open lists.json")
	fsys["lists.json"] = file(`{"version": {"_cldrVersion": "48"}}`)
	f(t, fsys, "lists.json is of CLDR 48, units.json of 49")
	fsys["lists.json"] = file(`{"version": {"_cldrVersion": "49"}}`)
	f(t, fsys, "no list patterns of the root locale und")
	fsys["lists.json"] = file(`{"version": {"_cldrVersion": "49"}, "locales": {"und": {
		"long": "{0}, {1}", "short": "{0}, {1}", "narrow": "{0}, {1}"}}}`)
	f(t, fsys, "no unit beaufort")
}

// TestBuildCurrencies ensures that [buildCurrencies] keeps the names by which
// the lookup of package unit would differ from ICU's.
func TestBuildCurrencies(t *testing.T) {
	tables, err := build(map[string]ModelLocale{
		"und": root(), "en": {}, "en-AU": {}, "en-GB": {}, "fr": {}, "my": {},
	}, nil)
	test.RequireNoErr(t, err)
	test.RequireNoErr(t, buildCurrencies(tables, map[string]ModelCurrencyLocale{
		"und": {Patterns: map[string]string{"other": "{0} {1}"}},
		"en": {
			Patterns: map[string]string{"one": "{0} {1}"},
			Names: map[string]map[string]string{
				"EUR": {"name": "Euro", "one": "euro", "other": "euros"},
				"USD": {"name": "US Dollar", "one": "US dollar", "other": "US dollars"},
			},
		},
		// en-AU drops the name of USD in one, so it takes that in other.
		"en-AU": {Names: map[string]map[string]string{"USD": {"one": ""}}},
		// en-GB names EUR in other only, and keeps the name in one of en.
		"en-GB": {Names: map[string]map[string]string{"EUR": {"other": "euros!"}}},
		// fr names XAU by its display name only.
		"fr": {Names: map[string]map[string]string{"XAU": {"name": "or"}}},
		"my": {Patterns: map[string]string{"other": "{1} {0}"}},
	}))
	test.RequireDeepEqual(t, []string{"EUR", "USD", "XAU"}, tables.currencyCodes)
	names := make(map[string][]currencyName)
	patterns := make(map[string]int)
	for i, l := range tables.locales {
		names[l.tag] = tables.currencyNames[i]
		patterns[l.tag] = tables.currencyPatternsOf[i]
	}
	const eur, usd, xau = 0, 8, 16
	test.RequireEqual(t, 0, len(names["und"]))
	test.RequireDeepEqual(t, []currencyName{
		{eur + 1, "euro"},
		{eur + other, "euros"},
		{usd + 1, "US dollar"},
		{usd + other, "US dollars"},
	}, names["en"])
	test.RequireDeepEqual(t, []currencyName{{usd + 1, "US dollars"}}, names["en-AU"])
	test.RequireDeepEqual(t, []currencyName{{eur + other, "euros!"}}, names["en-GB"])
	test.RequireDeepEqual(t, []currencyName{{xau + other, "or"}}, names["fr"])
	test.RequireEqual(t, 0, len(names["my"]))
	test.RequireEqual(t, 2, len(tables.currencyPatterns))
	test.RequireEqual(t, patterns["und"], patterns["en"])
	test.RequireEqual(t, "{1} {0}", tables.currencyPatterns[patterns["my"]][other])
}

// TestBuildCurrenciesErr ensures that [buildCurrencies] fails on data
// that package unit can't use.
func TestBuildCurrenciesErr(t *testing.T) {
	f := func(t *testing.T, locales map[string]ModelCurrencyLocale, expect string) {
		t.Helper()
		tables, err := build(map[string]ModelLocale{"und": root(), "en": {}}, nil)
		test.RequireNoErr(t, err)
		test.RequireErrContains(t, buildCurrencies(tables, locales), expect)
	}
	und := ModelCurrencyLocale{Patterns: map[string]string{"other": "{0} {1}"}}
	names := func(names map[string]map[string]string) map[string]ModelCurrencyLocale {
		return map[string]ModelCurrencyLocale{"und": und, "en": {Names: names}}
	}
	f(t, map[string]ModelCurrencyLocale{"en": {}}, "no currencies of the root locale und")
	f(t, map[string]ModelCurrencyLocale{"und": und, "e": {}}, `"e"`)
	f(t, map[string]ModelCurrencyLocale{"und": und, "fr": {}},
		"fr: currencies, but no units")
	f(t, names(map[string]map[string]string{"usd": {"other": "$"}}),
		`en: invalid currency code "usd"`)
	f(t, map[string]ModelCurrencyLocale{"und": {}}, `und: invalid currency pattern ""`)
	f(t, map[string]ModelCurrencyLocale{
		"und": {Patterns: map[string]string{"other": "{0}"}},
	}, `und: invalid currency pattern "{0}"`)
	f(t, names(map[string]map[string]string{"USD": {"one": "{dollar}"}}),
		`en: invalid name "{dollar}" of USD`)
	f(t, names(map[string]map[string]string{"USD": {"other": "dollar''s"}}),
		`en: invalid name "dollar''s" of USD`)
}
