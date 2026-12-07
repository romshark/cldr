package demo

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/romshark/cldr/internal/test"
)

// TestDefaults ensures that every demo renders its default state without errors.
func TestDefaults(t *testing.T) {
	for _, d := range All() {
		var b strings.Builder
		test.RequireNoErr(t, d.Render(nil).Render(context.Background(), &b), d.ID)
		test.RequireFalse(t,
			strings.Contains(b.String(), `class="err"`),
			"%s: %s", d.ID, b.String())
	}
}

// TestRenderJSON ensures that RenderJSON renders the states that the page sends.
func TestRenderJSON(t *testing.T) {
	for _, tc := range []struct {
		id, state, contains string
	}{
		{"tag", `{"tag":"sh"}`, "sr-Latn-RS"},
		{"tag", `{"tag":"en--US"}`, `class="err"`},
		{"tag", `{"tag":"en-YY"}`, `<td class="bad">locale: validating`},
		{"match", `{"header":"pt-PT"}`, "pt-BR"},
		{"match", `{"header":"es-TGHGH"}`, "invalid variant"},
		{
			"plural", `{"locale":"en","number":"1.0"}`,
			`cardinal(o)<span class="ret"> // other`,
		},
		{
			"plural", `{"locale":"fr","number":"1.2","c":"6"}`,
			`cardinal(o)<span class="ret"> // many`,
		},
		{"number", `{"locale":"de","value":"1234.5","skeleton":""}`, "1.234,5"},
		{"number", `{"locale":"en","nu":"thai","value":"7"}`, "en-u-nu-thai"},
		{"datetime", `{"locale":"de","skeleton":"yQQQ"}`, "unsupported field Q"},
		{
			"unit", `{"locale":"en","unit":"gigabyte-per-second","amount":"2"}`,
			"2 gigabytes per second",
		},
		{"ordinal", `{"locale":"en","number":"22"}`, "22nd"},
		{"display", `{"in":"en","tags":"de-CH"}`, "Swiss High German"},
		{
			"collate", `{"locale":"sv","words":"ö, z"}`,
			`<li><b>1</b>z</li><li><b>2</b>ö</li>`,
		},
		{"ledger", `{"tags":"en, de","prefer":"de-AT, en;q=0.5"}`, `class="pref"`},
	} {
		var b strings.Builder
		test.RequireNoErr(t, RenderJSON(&b, tc.id, tc.state), tc.id, tc.state)
		test.RequireTrue(t, strings.Contains(b.String(), tc.contains),
			tc.id, tc.state, b.String())
	}
}

// TestSkippedEntries ensures that skippedEntries finds the entries that
// locale.ParseAcceptLanguage skips, and why.
func TestSkippedEntries(t *testing.T) {
	got := skippedEntries(
		"es-TGHGH, e, *;q=0.1, de;Q=0.00, it;q=00, fr;q=abc, en;q=0.8")
	test.RequireDeepEqual(t, []skipped{
		{
			Entry:     "e",
			Reason:    `locale: parsing "e": invalid syntax: language "e"`,
			IllFormed: true,
		},
		{
			Entry:  "*;q=0.1",
			Reason: "the wildcard, which the default of the matcher covers",
		},
		{Entry: "de;Q=0.00", Reason: "a weight of 0 makes it unacceptable"},
		{Entry: "it;q=00", Reason: `ill-formed weight "q=00"`, IllFormed: true},
		{Entry: "fr;q=abc", Reason: `ill-formed weight "q=abc"`, IllFormed: true},
	}, got)
}

// TestRenderJSONErr ensures that RenderJSON fails on unknown demos and broken states.
func TestRenderJSONErr(t *testing.T) {
	var b strings.Builder
	test.RequireErrContains(t, RenderJSON(&b, "nope", `{}`), `unknown demo "nope"`)
	test.RequireErrContains(t, RenderJSON(&b, "tag", `{`), "decoding state")
}

// TestWithKeyword ensures that withKeyword adds keywords before private use subtags.
func TestWithKeyword(t *testing.T) {
	for _, tc := range []struct {
		in, key, value, expect string
	}{
		{"en-IN", "nu", "deva", "en-IN-u-nu-deva"},
		{"de-u-co-phonebk", "nu", "thai", "de-u-nu-thai-co-phonebk"},
		{"en-x-foo", "nu", "arab", "en-u-nu-arab-x-foo"},
		{"ar-u-nu-latn", "nu", "arab", "ar-u-nu-latn"},
		{" fr ", "hc", "", "fr"},
	} {
		test.RequireEqual(t, tc.expect, withKeyword(tc.in, tc.key, tc.value), tc.in)
	}
}

// TestParseTime ensures that parseTime reads datetime-local values and
// applies zone offsets.
func TestParseTime(t *testing.T) {
	for _, tc := range []struct {
		zone   string
		offset int
	}{
		{"UTC", 0}, {"+00:00", 0}, {"+05:30", 19800}, {"-08:00", -28800},
	} {
		tm, err := parseTime("2026-12-05 15:04", tc.zone)
		test.RequireNoErr(t, err, tc.zone)
		_, offset := tm.Zone()
		test.RequireEqual(t, tc.offset, offset, tc.zone)
		test.RequireEqual(t, tc.zone == "UTC", tm.Location() == time.UTC, tc.zone)
	}
	tm, err := parseTime("2026-12-05T15:04:05", "UTC")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, time.Date(2026, 12, 5, 15, 4, 5, 0, time.UTC), tm)
	_, err = parseTime("2026-12-05", "+1")
	test.RequireErrContains(t, err, "isn't a zone offset")
	_, err = parseTime("tomorrow", "UTC")
	test.RequireErrContains(t, err, "isn't a time")
}
