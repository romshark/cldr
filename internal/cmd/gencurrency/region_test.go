package main

import (
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestBuildUses ensures that [buildUses] keeps the order of CLDR in each region,
// and turns days into minutes in UTC, in the time zones of tz and to-tz.
func TestBuildUses(t *testing.T) {
	codes := []code{{code: "XXX"}, {code: "EUR"}, {code: "HRK"}, {code: "USN"}}
	uses, err := buildUses(codes, map[string][]ModelUse{
		"US": {{"USN": {"_tender": "false"}}},
		"HR": {
			{"EUR": {"_from": "2023-01-01", "_tz": "Europe/Zagreb"}},
			{"HRK": {
				"_from": "1994-05-30", "_to": "2023-01-14", "_to-tz": "Europe/Zagreb",
			}},
		},
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []use{
		// 2022-12-31 23:00 in UTC.
		{"HR", 1, 27875460, noEnd, true, "from=2023-01-01 tz=Europe/Zagreb"},
		// 1994-05-30 00:00 and 2023-01-14 23:00 in UTC.
		{
			"HR", 2, 12837600, 27895620, true,
			"from=1994-05-30 to=2023-01-14 to-tz=Europe/Zagreb",
		},
		{"US", 3, noStart, noEnd, false, ""},
	}, uses)
}

// TestBuildUsesErr ensures that [buildUses] fails on unknown regions, currencies,
// attributes and time zones, and on invalid dates and periods.
func TestBuildUsesErr(t *testing.T) {
	f := func(t *testing.T, region string, u ModelUse, expect string) {
		t.Helper()
		codes := []code{{code: "XXX"}, {code: "EUR"}}
		_, err := buildUses(codes, map[string][]ModelUse{region: {u}})
		test.RequireErrContains(t, err, expect)
	}

	f(t, "001", ModelUse{"EUR": {}}, `unsupported: region "001"`)
	f(t, "de", ModelUse{"EUR": {}}, `unsupported: region "de"`)
	f(t, "DE", ModelUse{}, "DE: 0 currencies in one element")
	f(t, "DE", ModelUse{"EUR": {}, "XXX": {}}, "DE: 2 currencies in one element")
	f(t, "DE", ModelUse{"DEM": {}}, "DE DEM: unknown currency")
	f(t, "DE", ModelUse{"EUR": {"_tender": "no"}}, `DE EUR: invalid tender "no"`)
	f(t, "DE", ModelUse{"EUR": {"_till": "2002-01-01"}},
		`DE EUR: unsupported: attribute "_till"`)
	f(t, "DE", ModelUse{"EUR": {"_from": "1999-1-1"}}, `DE EUR: parsing time "1999-1-1"`)
	f(t, "DE", ModelUse{"EUR": {"_from": "1999-01-01", "_tz": "Europe/Nowhere"}},
		"DE EUR: unknown time zone Europe/Nowhere")
	f(t, "DE", ModelUse{"EUR": {"_from": "9999-01-01"}},
		"DE EUR: unsupported: date 9999-01-01 in UTC")
	f(t, "DE", ModelUse{"EUR": {"_from": "2002-01-01", "_to": "2001-12-31"}},
		"DE EUR: ends before it starts: from=2002-01-01 to=2001-12-31")
}
