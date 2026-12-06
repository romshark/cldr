package main

import (
	"bytes"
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
	})
	test.RequireNoErr(t, err)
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
		// first<<8 | mask, such as 0x181 for meter, whose name and other start
		// at field 1.
		"var records = [...]uint32{\n0x2,0x181,0x383,0x602,0x789,0xa8b,0xe89,\n}",
		// en-GB falls back to en, as en-001 is missing.
		"var entries = [...]uint16{\n0,1,2,0,1,2,0,1,2,\n3,4,5,\n6,\n}",
		"var keys = [...]uint16{\n0,1,2,\n1,\n}",
		"var bitmaps = [...]uint64{\n0x1ff,\n}",
		"var ranks = [...]uint16{\n0,\n}",
		"{first: 0, keys: 0, dense: true, parent: 0}, // und\n",
		"{first: 9, keys: 0, n: 3, parent: 0}, // en\n",
		"{first: 12, keys: 3, n: 1, parent: 1}, // en-GB\n",
		"var localesByID = [...]uint16{\n",
		"1, // en-US\n",
		"2, // en-GB\n",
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
		tables, err := build(map[string]ModelLocale{"und": und})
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
		_, err := build(locales)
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
	})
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
		record{"", "", "", "", "", "", "", "{0} م"},
		tables.records[byTag["pa-Arab"].records[0]])
	test.RequireEqual(t, "pa", tables.locales[byTag["pa-Guru"].parent].tag)
	test.RequireEqual(t, 0, len(byTag["pa-Guru"].keys))
	test.RequireDeepEqual(t, []int{key(0, "graphics-dot")}, byTag["bs"].keys)
	test.RequireEqual(t,
		record{"tačke", "", "", "", "", "", "", "{0} px"},
		tables.records[byTag["bs"].records[0]])
	// The records of per, meter, hour and pixel, which dot shares,
	// then those of pa, pa-Arab and bs.
	test.RequireEqual(t, 7, len(tables.records))
}

// TestRecordOf ensures that [recordOf] places fields and rejects invalid ones.
func TestRecordOf(t *testing.T) {
	r, err := recordOf("length-meter", map[string]string{
		"displayName": "meters", "perUnitPattern": "{0} per meter",
		"one": "{0} meter", "other": "{0} meters",
	})
	test.RequireNoErr(t, err)
	test.RequireEqual(t,
		record{"meters", "{0} per meter", "", "{0} meter", "", "", "", "{0} meters"},
		r)
	r, err = recordOf("per", map[string]string{"compoundUnitPattern": "{1}당 {0}"})
	test.RequireNoErr(t, err)
	test.RequireEqual(t, record{"", "{1}당 {0}"}, r)
	// A pattern may lack the number, as يوم does in ar.
	_, err = recordOf("duration-day", map[string]string{"one": "يوم", "other": "{0} يوم"})
	test.RequireNoErr(t, err)

	f := func(t *testing.T, u string, fields map[string]string, expect string) {
		t.Helper()
		_, err := recordOf(u, fields)
		test.RequireErrContains(t, err, expect)
	}
	f(t, "length-meter", map[string]string{"other": "{0} m", "gender": "masculine"},
		`field "gender"`)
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
			"long": {"energy-kilocalorie": {"displayName": "kcal", "other": "{0} kcal"}},
		},
		"en": {
			"long":  {"length-meter": {"displayName": "meters", "other": "{0} meters"}},
			"short": {"energy-kilocalorie": {"displayName": "kcal", "other": "{0} kcal"}},
		},
		// en-Latn-GB inherits from en, as en-Latn isn't there.
		"en-Latn-GB": {
			"long": {
				"length-meter":       {"displayName": "", "other": "{0} metres"},
				"energy-foodcalorie": {"displayName": "Cal"},
			},
			"short": {"energy-kilocalorie": {"displayName": "", "other": ""}},
		},
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, ModelLocale{"long": {
		"length-meter":       {"other": "{0} metres"},
		"energy-kilocalorie": {"displayName": "kcal", "other": "{0} kcal"},
		"energy-foodcalorie": {"displayName": "Cal", "other": "{0} kcal"},
	}}, resolved["en-Latn-GB"])
	test.RequireDeepEqual(t,
		map[string]string{"displayName": "kcal", "other": "{0} kcal"},
		resolved["und"]["long"]["energy-foodcalorie"])
	test.RequireDeepEqual(t,
		map[string]string{"displayName": "meters", "other": "{0} meters"},
		resolved["en"]["long"]["length-meter"])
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
	f(t, fstest.MapFS{"units.json": file("{}")}, "no units of the root locale und")
}
