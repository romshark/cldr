package currency

import (
	"testing"
	"time"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// at returns the time of s, such as 2023-01-01T00:00:00Z.
func at(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	test.RequireNoErr(t, err)
	return v
}

// now is a time after the last transition of CLDR 49.
const now = "2026-12-07T00:00:00Z"

// TestForRegion ensures that [ForRegion] picks the first legal tender in use
// at a time.
func TestForRegion(t *testing.T) {
	f := func(t *testing.T, region, time string, expect Code, expectOK bool) {
		t.Helper()
		actual, ok := ForRegion(region, at(t, time))
		test.RequireEqual(t, expect, actual, "%s at %s", region, time)
		test.RequireEqual(t, expectOK, ok, "%s at %s", region, time)
	}

	f(t, "DE", now, EUR, true)
	f(t, "de", now, EUR, true)
	f(t, "CH", now, CHF, true)
	f(t, "DE", "1995-01-01T00:00:00Z", MustParse("DEM"), true)
	// DE lists EUR first, from 1999, while DEM was still in use.
	f(t, "DE", "2000-01-01T00:00:00Z", EUR, true)
	f(t, "DE", "1948-06-19T23:59:59Z", XXX, false)
	// The euro came to HR at midnight in Europe/Zagreb, and to BG in UTC.
	f(t, "HR", "2022-12-31T22:59:59Z", MustParse("HRK"), true)
	f(t, "HR", "2022-12-31T23:00:00Z", EUR, true)
	f(t, "BG", "2025-12-31T23:59:59Z", MustParse("BGN"), true)
	f(t, "BG", "2026-01-01T00:00:00Z", EUR, true)
	// PA and LS have two legal tenders.
	f(t, "PA", now, PAB, true)
	f(t, "LS", now, ZAR, true)
	// The funds USN aren't legal tender, and USD started in 1792.
	f(t, "US", now, USD, true)
	f(t, "US", "1791-12-31T00:00:00Z", XXX, false)
	// ZR, now CD, used currencies until 1998.
	f(t, "ZR", "1995-01-01T00:00:00Z", MustParse("ZRN"), true)
	f(t, "ZR", now, XXX, false)
	// AQ has only XXX, which isn't legal tender.
	f(t, "AQ", now, XXX, false)
	f(t, "XY", now, XXX, false)
	f(t, "419", now, XXX, false)
	f(t, "", now, XXX, false)
	f(t, "D", now, XXX, false)
	f(t, "DEU", now, XXX, false)
	f(t, "D3", now, XXX, false)
}

// TestForLocale ensures that [ForLocale] prefers the keyword cu, and finds
// the region of a tag as ICU does.
func TestForLocale(t *testing.T) {
	f := func(t *testing.T, tag string, expect Code, expectOK bool) {
		t.Helper()
		actual, ok := ForLocale(locale.MustParse(tag), at(t, now))
		test.RequireEqual(t, expect, actual, "%s", tag)
		test.RequireEqual(t, expectOK, ok, "%s", tag)
	}

	f(t, "de-CH", CHF, true)
	f(t, "en-GB", GBP, true)
	f(t, "de-u-cu-chf", CHF, true)
	f(t, "de-DE-u-cu-dem", MustParse("DEM"), true)
	// xyz isn't a currency.
	f(t, "de-CH-u-cu-xyz", CHF, true)
	f(t, "en-GB-u-rg-uszzzz", USD, true)
	// EZ isn't a regular region.
	f(t, "de-CH-u-rg-ezzzzz", CHF, true)
	// Keywords without a value name no region: rg-gb is the keywords rg and gb.
	f(t, "en-US-u-rg-gb", USD, true)
	f(t, "de-u-sd", EUR, true)
	f(t, "en-US-u-rg-trzzzz", MustParse("TRY"), true)
	// The keyword sd counts only without a region.
	f(t, "de-u-sd-chzh", CHF, true)
	f(t, "de-AT-u-sd-chzh", EUR, true)
	// Likely regions.
	f(t, "en", USD, true)
	f(t, "und", USD, true)
	f(t, "sr-Latn", MustParse("RSD"), true)
	f(t, "zh-Hant", MustParse("TWD"), true)
	f(t, "es-419", XXX, false)
	f(t, "en-AQ", XXX, false)

	c, ok := ForLocale(locale.MustParse("hr"), at(t, "2022-12-31T22:00:00Z"))
	test.RequireEqual(t, MustParse("HRK"), c)
	test.RequireTrue(t, ok)
}

// TestUses ensures that [Uses] lists the currencies of a region in the order
// of CLDR, with the times of their transitions in UTC.
func TestUses(t *testing.T) {
	test.RequireDeepEqual(t, []Use{
		{Code: EUR, From: at(t, "1999-01-01T00:00:00Z"), Tender: true},
		{
			Code:   MustParse("DEM"),
			From:   at(t, "1948-06-20T00:00:00Z"),
			To:     at(t, "2002-03-01T00:00:00Z"),
			Tender: true,
		},
	}, Uses("de"))

	// HRK ended at the end of 2023-01-14 in Europe/Zagreb.
	hr := Uses("HR")
	test.RequireEqual(t, MustParse("HRK"), hr[1].Code)
	test.RequireEqual(t, at(t, "2023-01-14T23:00:00Z"), hr[1].To)

	// USN and USS are funds.
	test.RequireDeepEqual(t, []Use{
		{Code: USD, From: at(t, "1792-01-01T00:00:00Z"), Tender: true},
		{Code: MustParse("USN")},
		{Code: MustParse("USS"), To: at(t, "2014-03-02T00:00:00Z")},
	}, Uses("US"))

	test.RequireDeepEqual(t, []Use(nil), Uses("XY"))
	test.RequireDeepEqual(t, []Use(nil), Uses("DEU"))
}

// TestRegionAllocs ensures that [ForRegion] and [ForLocale] don't allocate,
// and [Uses] allocates only its result.
func TestRegionAllocs(t *testing.T) {
	tag, tm := locale.MustParse("de"), at(t, now)
	allocs := testing.AllocsPerRun(100, func() {
		_, _ = ForRegion("DE", tm)
		_, _ = ForLocale(tag, tm)
	})
	test.RequireEqual(t, 0.0, allocs)
	test.RequireEqual(t, 1.0, testing.AllocsPerRun(100, func() { _ = Uses("DE") }))
}

// BenchmarkForLocale measures [ForLocale] for a tag with a region,
// one without, and one with the keyword cu.
func BenchmarkForLocale(b *testing.B) {
	tm := time.Now()
	for _, s := range [...]string{"de-CH", "de", "de-u-cu-chf"} {
		tag := locale.MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_, _ = ForLocale(tag, tm)
			}
		})
	}
}
