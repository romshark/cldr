package main

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// zoneInput holds the parts of timezone.json, metaZones.json and
// primaryZones.json that differ between tests.
type zoneInput struct{ keys, goldens, usages, primary string }

// testZones holds Europe/Berlin and Europe/Busingen in DE, of which Berlin
// is primary, Asia/Calcutta with its alias Asia/Kolkata, Etc/UTC without
// a region, and Europe/Dublin with the offsets of its metazone.
var testZones = zoneInput{
	keys: `"_description": "Time zone key", "_alias": "timezone",
		"aqams": {"_deprecated": true, "_preferred": "aqmcm"},
		"atvie": {"_alias": "Europe/Vienna"},
		"chzrh": {"_alias": "Europe/Zurich"},
		"deber": {"_alias": "Europe/Berlin"},
		"debsngn": {"_alias": "Europe/Busingen", "_region": "DE"},
		"iedub": {"_alias": "Europe/Dublin"},
		"inccu": {"_alias": "Asia/Calcutta Asia/Kolkata", "_iana": "Asia/Kolkata"},
		"uslax": {"_alias": "America/Los_Angeles US/Pacific"},
		"utc": {"_alias": "Etc/UTC UTC"}`,
	goldens: `
		{"mapZone": {"_other": "Europe_Central", "_type": "Europe/Zurich",
			"_territory": "CH"}},
		{"mapZone": {"_other": "Europe_Central", "_type": "Europe/Berlin",
			"_territory": "001"}},
		{"mapZone": {"_other": "Europe_Central", "_type": "Europe/Vienna",
			"_territory": "AT"}},
		{"mapZone": {"_other": "India", "_type": "Asia/Calcutta", "_territory": "001"}},
		{"mapZone": {"_other": "Irish", "_type": "Europe/Dublin", "_territory": "001"}},
		{"mapZone": {"_other": "America_Pacific", "_type": "America/Los_Angeles",
			"_territory": "001"}}`,
	usages: `
		"America": {"Los_Angeles": [{"usesMetazone": {"_mzone": "America_Pacific"}}]},
		"Asia": {"Calcutta": [{"usesMetazone": {"_mzone": "India"}}]},
		"Europe": {
			"Berlin": [{"usesMetazone": {"_mzone": "Europe_Central"}}],
			"Dublin": [{"usesMetazone": {"_mzone": "Irish",
				"_stdOffset": "+00", "_dstOffset": "+01", "_from": "1971-10-31 02:00"}}]
		}`,
	primary: `"DE": "Europe/Berlin"`,
}

// with returns in with x appended to its parts.
func (in zoneInput) with(x zoneInput) zoneInput {
	add := func(a, b string) string {
		if b == "" {
			return a
		}
		return a + ", " + b
	}
	return zoneInput{
		add(in.keys, x.keys), add(in.goldens, x.goldens),
		add(in.usages, x.usages), add(in.primary, x.primary),
	}
}

// tables returns the zone tables of in.
func (in zoneInput) tables(t *testing.T) (*zoneTables, error) {
	t.Helper()
	var keys ModelTimeZoneKeys
	var meta ModelMetaZones
	var primary ModelPrimaryZones
	for _, x := range [...]struct {
		data string
		v    any
	}{
		{`{"keyword": {"u": {"tz": {` + in.keys + `}}}}`, &keys},
		{`{"supplemental": {"metaZones": {"metazoneInfo": {"timezone": {` + in.usages +
			`}}, "metazones": [` + in.goldens + `]}}}`, &meta},
		{`{"supplemental": {"primaryZones": {` + in.primary + `}}}`, &primary},
	} {
		test.RequireNoErr(t, json.Unmarshal([]byte(x.data), x.v))
	}
	return newZoneTables(&keys, &meta, &primary)
}

// TestNewZoneTables ensures that [newZoneTables] sorts the zones, metazones
// and regions, and finds the regions, primary zones, golden zones and usages
// of zones as ICU does.
func TestNewZoneTables(t *testing.T) {
	z, err := testZones.tables(t)
	test.RequireNoErr(t, err)
	var ids, regions, cities []string
	var primary []bool
	for _, d := range z.zones {
		ids = append(ids, d.id)
		regions = append(regions, d.region)
		cities = append(cities, d.derivedCity)
		primary = append(primary, d.primary)
	}
	test.RequireDeepEqual(t, []string{
		"America/Los_Angeles", "Asia/Calcutta", "Etc/UTC", "Europe/Berlin",
		"Europe/Busingen", "Europe/Dublin", "Europe/Vienna", "Europe/Zurich",
	}, ids)
	test.RequireDeepEqual(t,
		[]string{"US", "IN", "", "DE", "DE", "IE", "AT", "CH"},
		regions)
	test.RequireDeepEqual(t, []string{
		"Los Angeles", "Calcutta", "", "Berlin", "Busingen", "Dublin", "Vienna", "Zurich",
	}, cities)
	test.RequireDeepEqual(t,
		[]bool{true, true, false, true, false, true, true, true},
		primary)
	test.RequireDeepEqual(t, []string{"AT", "CH", "DE", "IE", "IN", "US"}, z.regions)
	test.RequireDeepEqual(t,
		[]string{"America_Pacific", "Europe_Central", "India", "Irish"}, z.metazones)
	test.RequireEqual(t, 11, len(z.aliases))

	kolkata := z.zones[z.zoneIndex["Asia/Kolkata"]]
	test.RequireEqual(t, "Asia/Calcutta", kolkata.id)
	test.RequireEqual(t, "Asia/Kolkata", kolkata.iana)
	test.RequireEqual(t, 4, kolkata.regionName)
	test.RequireEqual(t, -1, z.zones[z.zoneIndex["UTC"]].regionName)

	berlin, dublin := z.zoneIndex["Europe/Berlin"], z.zoneIndex["Europe/Dublin"]
	test.RequireDeepEqual(t, []golden{
		{zone: berlin},
		{zone: z.zoneIndex["Europe/Vienna"], region: "AT"},
		{zone: z.zoneIndex["Europe/Zurich"], region: "CH"},
	}, z.goldens[z.mzIndex["Europe_Central"]])
	test.RequireDeepEqual(t,
		[]usageData{{to: math.MaxUint32, metazone: 1}},
		z.zones[berlin].usages)
	test.RequireDeepEqual(t, []usageData{{
		from: 962040, to: math.MaxUint32,
		std: 0, dst: 60, metazone: 3, hinted: true,
	}}, z.zones[dublin].usages)
	test.RequireEqual(t, 0, len(z.zones[z.zoneIndex["Europe/Busingen"]].usages))
}

// TestNewZoneTablesErr ensures that [newZoneTables] fails on invalid
// or inconsistent zones.
func TestNewZoneTablesErr(t *testing.T) {
	f := func(t *testing.T, x zoneInput, expect string) {
		t.Helper()
		_, err := testZones.with(x).tables(t)
		test.RequireErrContains(t, err, expect)
	}
	f(t, zoneInput{keys: `"xxfoo": 1`}, "zone key xxfoo: json")
	f(t, zoneInput{keys: `"xxfoo": {"_alias": " "}`}, "zone key xxfoo without IDs")
	f(t, zoneInput{keys: `"xxfoo": {"_alias": "Foo/Bar", "_region": "Q"}`},
		`zone Foo/Bar: invalid region "Q"`)
	f(t, zoneInput{keys: `"xxfoo": {"_alias": "Foo/Bar Europe/Berlin"}`},
		"zone ID Europe/Berlin twice")
	f(t, zoneInput{goldens: `{"mapZone": {"_other": "India", "_type": "Asia/Kolkata",
		"_territory": "IN"}}`}, "golden zone Asia/Kolkata of India isn't a CLDR ID")
	f(t, zoneInput{goldens: `{"mapZone": {"_other": "India", "_type": "Asia/Calcutta",
		"_territory": "Q"}}`}, `golden zone Asia/Calcutta of India: invalid region "Q"`)
	f(t, zoneInput{goldens: `{"mapZone": {"_other": "GMT", "_type": "Europe/Dublin",
		"_territory": "IE"}}`}, "metazone GMT without one golden zone for 001")
	f(t, zoneInput{goldens: `{"mapZone": {"_other": "India", "_type": "Asia/Calcutta",
		"_territory": "001"}}`}, "metazone India without one golden zone for 001")
	f(t, zoneInput{usages: `"US": {"Pacific": [{"usesMetazone": {"_mzone": "Irish"}}]}`},
		"metazones of US/Pacific, which isn't a CLDR ID")

	usage := func(t *testing.T, u, expect string) {
		t.Helper()
		f(t, zoneInput{usages: `"Etc": {"UTC": [{"usesMetazone": ` + u + `}]}`},
			"metazones of Etc/UTC: "+expect)
	}
	usage(t, `{"_mzone": "GMT"}`, `unknown metazone "GMT"`)
	usage(t, `{"_mzone": "Irish", "_from": "1971-10-31"}`, `invalid time "1971-10-31"`)
	usage(t, `{"_mzone": "Irish", "_from": "1969-12-31 23:59:59"}`,
		`invalid time "1969-12-31 23:59:59"`)
	usage(t, `{"_mzone": "Irish", "_to": "1971"}`, `invalid time "1971"`)
	usage(t, `{"_mzone": "Irish", "_from": "1980-01-01 00:00",
		"_to": "1980-01-01 00:00"}`,
		"Irish from 1980-01-01 00:00 to 1980-01-01 00:00")
	usage(t, `{"_mzone": "Irish", "_stdOffset": "+00"}`, `invalid offset ""`)
	usage(t, `{"_mzone": "Irish", "_stdOffset": "1", "_dstOffset": "+01"}`,
		`invalid offset "1"`)

	f(t, zoneInput{primary: `"IE": "Europe/Berlin"`},
		"primary zone Europe/Berlin of IE isn't in the region")
	f(t, zoneInput{primary: `"XX": "Foo/Bar"`},
		"primary zone Foo/Bar of XX isn't in the region")
}

// TestModelUsages ensures that [ModelUsages] decodes the usages of zones,
// which cldr-json nests by the parts of their IDs.
func TestModelUsages(t *testing.T) {
	var u ModelUsages
	test.RequireNoErr(t, json.Unmarshal([]byte(`{"America": {
		"Indiana": {"Knox": [
			{"usesMetazone": {"_mzone": "America_Central", "_to": "1991-10-27 07:00"}},
			{"usesMetazone": {"_mzone": "America_Eastern", "_from": "1991-10-27 07:00"}}
		]},
		"Phoenix": [{"usesMetazone": {"_mzone": "America_Mountain"}}]
	}}`), &u))
	test.RequireDeepEqual(t, ModelUsages{
		"America/Indiana/Knox": {
			{Metazone: "America_Central", To: "1991-10-27 07:00"},
			{Metazone: "America_Eastern", From: "1991-10-27 07:00"},
		},
		"America/Phoenix": {{Metazone: "America_Mountain"}},
	}, u)
	test.RequireErr(t, json.Unmarshal([]byte(`{"America": 1}`), &u))
	test.RequireErr(t, json.Unmarshal([]byte(`{"America": {"Phoenix": [1]}}`), &u))
}

// TestMinutes ensures that [minutes] rounds seconds up, as ICU does
// for Africa/Monrovia.
func TestMinutes(t *testing.T) {
	f := func(t *testing.T, s string, expect uint32) {
		t.Helper()
		m, err := minutes(s)
		test.RequireNoErr(t, err)
		test.RequireEqual(t, expect, m, s)
	}
	f(t, "1970-01-01 00:00", 0)
	f(t, "1970-01-01 00:00:01", 1)
	f(t, "1971-10-31 02:00", 962040)
	f(t, "1972-01-07 00:44:30", 1059885)
	f(t, "1972-01-07 00:45", 1059885)

	_, err := minutes("1972-01-07T00:45:00Z")
	test.RequireErrContains(t, err, `invalid time "1972-01-07T00:45:00Z"`)
}

// TestOffsetMinutes ensures that [offsetMinutes] reads offsets in hours
// or in hours and minutes.
func TestOffsetMinutes(t *testing.T) {
	for s, expect := range map[string]int16{"+00": 0, "+01": 60, "-03:30": -210} {
		m, err := offsetMinutes(s)
		test.RequireNoErr(t, err)
		test.RequireEqual(t, expect, m, s)
	}
	_, err := offsetMinutes("+1")
	test.RequireErrContains(t, err, `invalid offset "+1"`)
}

// testTags maps the tags of the locales of testNames to their keys.
var testTags = map[string]string{
	"und": "und", "en": "en", "en-001": "en-001", "en-GB": "en-GB",
	"de": "de", "fr": "fr",
}

// testNames returns zone names. en repeats the fallback format of und and
// the exemplar city that ICU derives for Berlin. de has enough names for
// a bitmap, and fr has none of its own. Where [icuAbsentNames] says so, en-001
// hides a short name, which en-GB has again.
func testNames() map[string]ModelZoneNames {
	metazone := func(prefix string) ModelNameSet {
		return ModelNameSet{Long: ModelNameTypes{
			Generic: prefix + " Time", Standard: prefix + " Standard Time",
			Daylight: prefix + " Summer Time",
		}}
	}
	return map[string]ModelZoneNames{
		"und": {
			RegionFormat: "{0}", FallbackFormat: "{1} ({0})",
			Zones: map[string]ModelZoneNameSet{"Etc/UTC": {ModelNameSet: ModelNameSet{
				Long: ModelNameTypes{Standard: "Coordinated Universal Time"},
			}}},
		},
		"en": {
			RegionFormat: "{0} Time", FallbackFormat: "{1} ({0})",
			Metazones: map[string]ModelNameSet{
				"Europe_Central": {
					Long: ModelNameTypes{
						Generic:  "Central European Time",
						Standard: "Central European Standard Time",
					},
					Short: ModelNameTypes{Generic: "CET"},
				},
				"Irish": {Long: ModelNameTypes{
					Standard: "Irish Standard Time", Daylight: "Greenwich Mean Time",
				}},
			},
			Zones: map[string]ModelZoneNameSet{
				"Europe/Berlin": {ExemplarCity: "Berlin"},
				"Asia/Calcutta": {ExemplarCity: "Kolkata"},
				// Package datetime holds it, so the tables needn't have the zone.
				"Etc/Unknown": {ExemplarCity: "Unknown Location"},
			},
			Regions: map[string]string{"DE": "Germany"},
		},
		"en-001": {},
		"en-GB": {Metazones: map[string]ModelNameSet{
			"Europe_Central": {Short: ModelNameTypes{Generic: "CET"}},
		}},
		"de": {Metazones: map[string]ModelNameSet{
			"America_Pacific": metazone("Nordamerikanische Westküsten"),
			"Europe_Central":  metazone("Mitteleuropäische"),
			"India":           metazone("Indische"),
			"Irish":           metazone("Irische"),
		}},
		"fr": {},
	}
}

// setAbsentNames sets [icuAbsentNames] to m for the test.
func setAbsentNames(t *testing.T, m map[string][]string) {
	saved := icuAbsentNames
	icuAbsentNames = m
	t.Cleanup(func() { icuAbsentNames = saved })
}

// TestZoneLocales ensures that [zoneLocales] keeps the names that differ
// from those that locales inherit, hides those that ICU lacks, and orders
// the locales after their parents.
func TestZoneLocales(t *testing.T) {
	setAbsentNames(t, map[string][]string{"en-001": {"Europe_Central"}})
	z, err := testZones.tables(t)
	test.RequireNoErr(t, err)
	locales, index, err := zoneLocales(testNames(), testTags, z)
	test.RequireNoErr(t, err)

	var keys []string
	for _, l := range locales {
		keys = append(keys, l.key)
	}
	test.RequireDeepEqual(t, []string{"und", "de", "en", "en-001", "en-GB"}, keys)
	test.RequireDeepEqual(t,
		map[string]int{"und": 0, "de": 1, "en": 2, "en-001": 3, "en-GB": 4, "fr": 0},
		index)

	cet, irish := z.mzIndex["Europe_Central"], z.mzIndex["Irish"]
	kolkata := z.zoneIndex["Asia/Calcutta"]
	test.RequireDeepEqual(t, zoneLocale{
		key: "und",
		keys: []int{
			z.zoneKey(z.zoneIndex["Etc/UTC"], longStandard),
			z.regionFormatKey(), z.fallbackFormatKey(),
		},
		names: []string{"Coordinated Universal Time", "{0}", "{1} ({0})"},
	}, locales[0])
	// en lacks the long standard name of Irish, as in ICU, and inherits
	// the fallback format and the exemplar city of Berlin.
	test.RequireDeepEqual(t, zoneLocale{
		key: "en",
		keys: []int{
			z.metazoneKey(cet, longGeneric), z.metazoneKey(cet, longStandard),
			z.metazoneKey(cet, shortGeneric), z.metazoneKey(irish, longDaylight),
			z.zoneKey(kolkata, exemplarCity),
			z.firstRegionKey() + 2, z.regionFormatKey(),
		},
		names: []string{
			"Central European Time", "Central European Standard Time", "CET",
			"Greenwich Mean Time", "Kolkata", "Germany", "{0} Time",
		},
	}, locales[2])
	test.RequireDeepEqual(t, zoneLocale{
		key: "en-001", parent: 2,
		keys: []int{z.metazoneKey(cet, shortGeneric)}, names: []string{""},
	}, locales[3])
	test.RequireDeepEqual(t, zoneLocale{
		key: "en-GB", parent: 3,
		keys: []int{z.metazoneKey(cet, shortGeneric)}, names: []string{"CET"},
	}, locales[4])
	// de lacks the long standard name of Irish.
	test.RequireEqual(t, 11, len(locales[1].keys))
}

// TestZoneLocalesErr ensures that [zoneLocales] fails on invalid names
// and on names of unknown zones, metazones, regions and locales.
func TestZoneLocalesErr(t *testing.T) {
	z, err := testZones.tables(t)
	test.RequireNoErr(t, err)
	f := func(t *testing.T, n ModelZoneNames, expect string) {
		t.Helper()
		names := testNames()
		names["fr"] = n
		_, _, err := zoneLocales(names, testTags, z)
		test.RequireErrContains(t, err, expect)
	}
	setAbsentNames(t, nil)
	f(t, ModelZoneNames{Metazones: map[string]ModelNameSet{
		"Irish": {Short: ModelNameTypes{Daylight: "{IST}"}},
	}}, `fr: name "{IST}" has braces`)
	f(t, ModelZoneNames{Zones: map[string]ModelZoneNameSet{
		"Etc/UTC": {ModelNameSet: ModelNameSet{Long: ModelNameTypes{Generic: "}"}}},
	}}, `fr: name "}" has braces`)
	f(t, ModelZoneNames{Zones: map[string]ModelZoneNameSet{
		"Europe/Dublin": {ExemplarCity: "{0}"},
	}}, `fr: name "{0}" has braces`)
	f(t, ModelZoneNames{Regions: map[string]string{"IE": "{0}"}},
		`fr: name "{0}" has braces`)
	f(t, ModelZoneNames{Metazones: map[string]ModelNameSet{"GMT": {}}},
		"fr: names of unknown metazone GMT")
	f(t, ModelZoneNames{Zones: map[string]ModelZoneNameSet{"Asia/Kolkata": {}}},
		"fr: names of Asia/Kolkata, which isn't a CLDR ID")
	f(t, ModelZoneNames{Zones: map[string]ModelZoneNameSet{"Foo/Bar": {}}},
		"fr: names of Foo/Bar, which isn't a CLDR ID")
	f(t, ModelZoneNames{Regions: map[string]string{"FR": "France"}},
		"fr: name of region FR without zones")
	f(t, ModelZoneNames{RegionFormat: "heure"}, `fr: pattern "heure" lacks {0}`)
	f(t, ModelZoneNames{RegionFormat: "{0} {1}"}, `fr: pattern "{0} {1}" lacks {0}`)
	f(t, ModelZoneNames{FallbackFormat: "{1}"}, `fr: pattern "{1}" lacks {0}{1}`)
	f(t, ModelZoneNames{FallbackFormat: "{1} {0} {2}"},
		`fr: pattern "{1} {0} {2}" lacks {0}{1}`)

	setAbsentNames(t, map[string][]string{"fr": {"GMT"}})
	f(t, ModelZoneNames{}, "fr: absent names of unknown metazone GMT")
	setAbsentNames(t, map[string][]string{"es": {"Irish"}})
	f(t, ModelZoneNames{}, "absent names of unknown locale es")

	setAbsentNames(t, nil)
	names := testNames()
	delete(names, "und")
	_, _, err = zoneLocales(names, testTags, z)
	test.RequireErrContains(t, err, "no zone names of the root locale und")
}

// TestWriteZones ensures that [writeZones] writes the locales of the tags
// of package datetime, listing or marking the keys of their names,
// and the zones with their IDs, usages and golden zones.
func TestWriteZones(t *testing.T) {
	setAbsentNames(t, map[string][]string{"en-001": {"Europe_Central"}})
	z, err := testZones.tables(t)
	test.RequireNoErr(t, err)
	ids := []string{"und", "de", "de-CH", "en", "en-GB", "en-US", "fr"}
	var b bytes.Buffer
	test.RequireNoErr(t, writeZones(&b, "49", testNames(), z, ids, testTags))
	out := b.String()
	for _, s := range [...]string{
		"// CLDR Version: 49\n",
		"package zonenames\n",
		// The keys of und, en, en-001 and en-GB. de marks its keys in a bitmap.
		"var keys = [...]uint16{\n39,86,87,\n6,7,9,20,37,82,86,\n9,\n9,\n}",
		"var bitmaps = [...]uint64{\n0x1471c7,0x0,\n}",
		"var ranks = [...]uint16{\n0,11,\n}",
		"{first: 0, keys: 0, n: 3, parent: 0, dense: false}, // und\n",
		"{first: 3, keys: 0, n: 11, parent: 0, dense: true}, // de\n",
		"{first: 14, keys: 3, n: 7, parent: 0, dense: false}, // en\n",
		"{first: 21, keys: 10, n: 1, parent: 2, dense: false}, // en-001\n",
		"{first: 22, keys: 11, n: 1, parent: 3, dense: false}, // en-GB\n",
		"1, // de-CH\n2, // en\n4, // en-GB\n2, // en-US\n0, // fr\n",
		// The regions of und and fr are US and FR.
		"var regionsByID = [...]uint16{\n539,83,60,539,158,539,148,\n}",
		"firstZoneKey = 24\n",
		"firstRegionKey = 80\n",
		"regionFormatKey = 86\n",
		"fallbackFormatKey = 87\n",
		"1, // Asia/Kolkata\n",
		"const shortIDs = \"\" +\n\"uslaxinccuutcdeberdebsngniedubatviechzrh\"\n",
		"{id: 5, iana: 10, short: 5, region: 222, regionName: 4, usages: 1, n: 1, " +
			"primary: true}, // Asia/Calcutta inccu\n",
		"{id: 1, iana: 1, short: 10, region: 0, regionName: 0, usages: 2, n: 0, " +
			"primary: false}, // Etc/UTC utc\n",
		"primary: false}, // Europe/Busingen debsngn\n",
		"{from: 962040, to: 4294967295, metazone: 3, std: 0, dst: 60, hinted: true}, " +
			"// Europe/Dublin Irish\n",
		"{zone: 3, region: 0}, // Europe_Central 001\n" +
			"{zone: 6, region: 20}, // Europe_Central AT\n" +
			"{zone: 7, region: 60}, // Europe_Central CH\n",
		"var metazoneGoldens = [...]uint16{\n0,1,4,5,6,\n}",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}

// TestWriteZonesErr ensures that [writeZones] fails on names that are too long
// and on IANA IDs that aren't aliases of zones.
func TestWriteZonesErr(t *testing.T) {
	setAbsentNames(t, nil)
	z, err := testZones.tables(t)
	test.RequireNoErr(t, err)
	var b bytes.Buffer
	names := testNames()
	long := strings.Repeat("a", 1024)
	names["fr"] = ModelZoneNames{Regions: map[string]string{"IE": long}}
	err = writeZones(&b, "49", names, z, []string{"und"}, testTags)
	test.RequireErrContains(t, err, "fr: zone name")

	z.zones[z.zoneIndex["Asia/Calcutta"]].iana = "Asia/Kolkata_"
	err = writeZones(&b, "49", testNames(), z, []string{"und"}, testTags)
	test.RequireErrContains(t,
		err,
		"zone Asia/Calcutta: IANA ID Asia/Kolkata_ isn't an alias")

	delete(names, "und")
	err = writeZones(&b, "49", names, z, []string{"und"}, testTags)
	test.RequireErrContains(t, err, "no zone names of the root locale und")
}
