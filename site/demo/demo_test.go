package demo

import (
	"context"
	"html"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
	"github.com/romshark/cldr/unit"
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
		{"pluralgrid", `{"locale":"cy"}`, `<span class="cat k-zero">zero</span>`},
		{
			"pluralgrid", `{"locale":"en","kind":"ordinal"}`,
			`title="other">13</span>`,
		},
		{
			"pluralrange", `{"locale":"ka","from":"1","to":"5"}`,
			`<span class="ret"> // one</span>`,
		},
		{"pluralrange", `{"from":"x"}`, `class="err"`},
		{"number", `{"locale":"de","value":"1234.5","skeleton":""}`, "1.234,5"},
		{"number", `{"locale":"en","nu":"thai","value":"7"}`, "en-u-nu-thai"},
		{
			"number", `{"locale":"ru","value":"5","currency":"RUB","digits":"0"}`,
			`currency.RUB.PluralName(tag, &#34;many&#34;)<span class="ret"> // ` +
				`&#34;российских рублей&#34;`,
		},
		{
			"datetime", `{"locale":"de","time":"2026-12-05T15:04:05"}`,
			"Samstag, 5. Dezember 2026",
		},
		{"datetime", `{"locale":"en"}`, "Central European Standard Time"},
		{"datetime", `{"locale":"en","zone":"+01:00"}`, "GMT+01:00"},
		{"datetime", `{"zone":"Mars/Olympus"}`, `class="err"`},
		{"dateskeleton", `{"locale":"de","skeleton":"yQQQQ"}`, "4. Quartal 2026"},
		{"dateskeleton", `{"locale":"de","skeleton":"yD"}`, "Tag des Jahres: 339"},
		{
			"dateskeleton", `{"locale":"de","skeleton":"jmVVVV"}`,
			"15:04 Frankreich (Ortszeit)",
		},
		{"dateskeleton", `{"locale":"de","skeleton":"Cm"}`, "unsupported field C"},
		{
			"dateskeleton",
			`{"locale":"de","zone":"America/Los_Angeles","skeleton":"jmv"}`,
			"15:04 Los Angeles (Ortszeit)",
		},
		{
			"unit", `{"locale":"en","unit":"gigabyte-per-second","amount":"2"}`,
			"2 gigabytes per second",
		},
		{"unitplural", `{}`, "часы"},
		{"ordinal", `{"locale":"en","number":"22"}`, "22nd"},
		{
			"spellout", `{"locale":"en","number":"1234"}`,
			"one thousand two hundred thirty-four",
		},
		{"spellout", `{"locale":"en","number":"3661"}`, "1:01:01"},
		{"spellout", `{"locale":"en","number":"3.5"}`, "Format(3.5)"},
		{"spellout", `{"locale":"en","number":"3.0"}`, "Format(3.0)"},
		{"spellout", `{"locale":"de","number":"1"}`, "eine"},
		{"spellout", `{"number":"x"}`, "&#34;x&#34; isn&#39;t a number"},
		{"display", `{"in":"en","tags":"de-CH"}`, "Swiss High German"},
		{"codes", `{"in":"en","codes":"Hans"}`, "Simplified Han"},
		{"codes", `{"in":"en","codes":"BU"}`, "Myanmar (Burma)"},
		{
			"casing", `{"context":"Menu","locales":"fr"}`,
			`display.In(tag).For(casing.Menu).Name(tag)<span class="ret"> // Français`,
		},
		{
			"casing", `{"context":"Menu","locales":"pl"}`,
			`display.In(tag).For(casing.Menu).Name(tag)<span class="ret"> // polski`,
		},
		{"casing", `{"context":"SentenceStart","locales":"pl"}`, ">Wczoraj<"},
		{"casing", `{"context":"StandAlone","locales":"fr"}`, `class="up"`},
		{"casing", `{"context":"Upper"}`, `class="err"`},
		{"casing", `{"locales":"en--US"}`, `class="err"`},
		{"region", `{"region":"MX","in":"en"}`, "Latin America"},
		{"region", `{"region":"su"}`, "<code>RU</code>"},
		{"region", `{"region":"Europe"}`, `isn&#39;t a region`},
		{
			"currency", `{"locale":"de","time":"1995-06-01T12:00"}`,
			`currency.ForLocale(tag, t)<span class="ret"> // DEM, true`,
		},
		{
			"currency", `{"locale":"de","time":"1995-06-01T12:00"}`,
			`c.Name(tag)<span class="ret"> // &#34;Deutsche Mark&#34;`,
		},
		{"currency", `{"locale":"bg"}`, `<span lang="bg" dir="ltr">Български лев</span>`},
		{
			"currency", `{"locale":"hr","time":"2022-12-31T23:00"}`,
			`currency.ForLocale(tag, t)<span class="ret"> // EUR, true`,
		},
		{"currency", `{"locale":"es-419"}`, "No currency"},
		{"prefer", `{}`, "5 ft, 11 in"},
		{
			"prefer",
			`{"amount":"20","unit":"celsius","usage":"weather","locales":"en-PR"}`,
			"68°F",
		},
		{
			"system", `{"locales":"en-PR"}`,
			`unit.TemperatureSystemOf(tag)<span class="ret"> // ussystem`,
		},
		{
			"convert", `{"amount":"100","unit":"celsius"}`,
			`unit.Convert(100, u, to)<span class="ret"> // 212, nil`,
		},
		{"convert", `{"unit":"pixel"}`, "No suggested unit converts"},
		{
			"quote", `{"locales":"de"}`,
			"m.Alternate().Quote(&#34;CLDR&#34;)<span class=\"ret\"> // " +
				"‚CLDR‘", // ‚CLDR‘
		},
		{"quote", `{"locales":"ja","text":"Unicode"}`, ">「Unicode」<"},
		{"quote", `{"locales":"ja","text":"Unicode"}`, ">『Unicode』<"},
		{"quote", `{"locales":"en--US"}`, `class="err"`},
		{
			"list", `{"locales":"en","items":"Anna, Ben, Carl","type":"and"}`,
			"list.And(tag, list.Wide).Format(" +
				"&#34;Anna&#34;, &#34;Ben&#34;, &#34;Carl&#34;)" +
				`<span class="ret"> // Anna, Ben, and Carl`,
		},
		{"list", `{"locales":"es","items":"Pedro, Inés"}`, ">Pedro e Inés<"},
		{"list", `{"locales":"en","items":"5 ft, 11 in","type":"unit"}`, ">5 ft 11 in<"},
		{"list", `{"type":"xor"}`, `class="err"`},
		{"list", `{"locales":"en--US"}`, `class="err"`},
		{
			"week", `{"locales":"en-US","date":"2027-01-01"}`,
			`datetime.WeekOf(tag, t)<span class="ret"> // 2027, 1`,
		},
		{"week", `{"locales":"de","date":"2027-01-01"}`, "<code>2026-W53</code>"},
		{
			"week", `{"locales":"de","fw":"sun"}`,
			`datetime.FirstDayOf(tag)<span class="ret"> // Sunday`,
		},
		{
			"week", `{"locales":"he-IL"}`,
			`<li class="we">ו׳</li><li class="we">ש׳</li></ol>`,
		},
		{"week", `{"date":"x"}`, `class="err"`},
		{"week", `{"locales":"en--US"}`, `class="err"`},
		{
			"reltime", `{"locales":"de","offset":"2","unit":"day"}`,
			`reltime.Long(tag, reltime.Day).Format(2)<span class="ret"> // übermorgen`,
		},
		{
			"reltime", `{"locales":"de","offset":"2","method":"FormatNumeric"}`,
			`<span lang="de" dir="ltr">in 2 Tagen</span>`,
		},
		{"reltime", `{"locales":"en","offset":"-1.5","unit":"hour"}`, ">1.5 hours ago<"},
		{"reltime", `{"locales":"en","offset":"3","unit":"month"}`, ">in 3mo<"},
		{"reltime", `{"offset":"x"}`, `class="err"`},
		{"reltime", `{"unit":"days"}`, `class="err"`},
		{"reltime", `{"method":"Numeric"}`, `class="err"`},
		{"reltime", `{"locales":"en--US"}`, `class="err"`},
		{
			"collate", `{"locale":"sv","words":"ö, z"}`,
			`<li><b>1</b>z</li><li><b>2</b>ö</li>`,
		},
		{"ledger", `{"tags":"en, de","prefer":"de-AT, en;q=0.5"}`, `class="pref"`},
		{
			"translit", `{"id":"Greek-Latin","text":"Αθήνα"}`,
			`t.Apply(&#34;Αθήνα&#34;)<span class="ret"> // Athḗna`,
		},
		// A compound ID lists its steps, and a global filter none.
		{"translit", `{"id":"Any-Latin; Lower","text":"Αθήνα"}`, `<td>athḗna</td>`},
		{"translit", `{"id":"Greek-Klingon"}`, `translit: unknown ID`},
		{
			"translitrules", `{"rules":"a > b;","text":"cat"}`,
			"translit.Compile(`a &gt; b;`)",
		},
		{"translitrules", `{"rules":"a > b;","text":"cat"}`, "// cbt"},
		{"translitrules", `{"rules":"a {"}`, `class="err"`},
	} {
		var b strings.Builder
		test.RequireNoErr(t, RenderJSON(&b, tc.id, tc.state), tc.id, tc.state)
		test.RequireTrue(t, strings.Contains(b.String(), tc.contains),
			tc.id, tc.state, b.String())
	}
}

// TestListPresets ensures that each of ListPresets renders without errors.
func TestListPresets(t *testing.T) {
	for _, p := range ListPresets {
		s := State{"type": p.Type, "items": p.Items, "locales": p.Locales}
		var b strings.Builder
		test.RequireNoErr(t, listDemo.Render(s).Render(context.Background(), &b), p.Label)
		test.RequireFalse(t, strings.Contains(b.String(), `class="err"`), p.Label)
	}
}

// TestTranslitPresets ensures that each of TranslitPresets and
// TranslitRulePresets changes its text.
func TestTranslitPresets(t *testing.T) {
	f := func(t *testing.T, d Demo, s State, label, text string) {
		t.Helper()
		var b strings.Builder
		test.RequireNoErr(t, d.Render(s).Render(context.Background(), &b), label)
		out := b.String()
		test.RequireFalse(t, strings.Contains(out, `class="err"`), label)
		same := `<span class="ret"> // ` + html.EscapeString(text) + "<"
		test.RequireFalse(t, strings.Contains(out, same), label)
	}
	for _, p := range TranslitPresets {
		f(t, translitDemo, State{"id": p.ID, "text": p.Text}, p.Label, p.Text)
	}
	for _, p := range TranslitRulePresets {
		f(t, translitRulesDemo, State{"rules": p.Rules, "text": p.Text}, p.Label, p.Text)
	}
}

// TestRelTimePresets ensures that each of RelTimePresets renders without errors
// with each method.
func TestRelTimePresets(t *testing.T) {
	for _, p := range RelTimePresets {
		for _, m := range []string{"Format", "FormatNumeric"} {
			s := State{
				"offset": p.Offset, "unit": p.Unit, "method": m, "locales": p.Locales,
			}
			var b strings.Builder
			err := relTimeDemo.Render(s).Render(context.Background(), &b)
			test.RequireNoErr(t, err, p.Label)
			test.RequireFalse(t, strings.Contains(b.String(), `class="err"`), p.Label, m)
		}
	}
}

// TestWeekPresets ensures that each of WeekPresets renders without errors
// on each of WeekDates.
func TestWeekPresets(t *testing.T) {
	for _, p := range WeekPresets {
		for _, d := range WeekDates {
			s := State{"locales": p.Locales, "date": d}
			var b strings.Builder
			err := weekDemo.Render(s).Render(context.Background(), &b)
			test.RequireNoErr(t, err, p.Label)
			test.RequireFalse(t, strings.Contains(b.String(), `class="err"`), p.Label, d)
		}
	}
}

// TestPluralRangePresets ensures that the range of each of PluralRangePresets
// takes another category than its end.
func TestPluralRangePresets(t *testing.T) {
	for _, p := range PluralRangePresets {
		tag := locale.MustParse(p[0])
		cardinal, _ := plural.LocaleFuncs(tag)
		from, err := plural.ParseOperands(p[1])
		test.RequireNoErr(t, err, p)
		to, err := plural.ParseOperands(p[2])
		test.RequireNoErr(t, err, p)
		end := cardinal(to)
		test.RequireTrue(t,
			plural.LocaleRangeFunc(tag)(cardinal(from), end) != end,
			p)
	}
}

// TestPluralAmounts ensures that pluralAmounts take every cardinal category
// of each of UnitPluralLocales.
func TestPluralAmounts(t *testing.T) {
	for _, l := range UnitPluralLocales {
		tag := locale.MustParse(l)
		cardinal, _ := plural.LocaleFuncs(tag)
		taken := map[string]bool{}
		for _, a := range pluralAmounts {
			o, err := plural.ParseOperands(a)
			test.RequireNoErr(t, err, a)
			taken[cardinal(o)] = true
		}
		cats, _ := plural.LocaleCategories(tag)
		for _, c := range categories(cats) {
			test.RequireTrue(t, taken[c], l, c)
		}
	}
}

// TestUnits ensures that unit.Parse accepts every suggested unit.
func TestUnits(t *testing.T) {
	for _, id := range Units {
		_, err := unit.Parse(id)
		test.RequireNoErr(t, err, id)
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

// TestRegionPath ensures that regionPath descends from 001 to the container
// of a region.
func TestRegionPath(t *testing.T) {
	for _, tc := range []struct {
		code   string
		expect []string
	}{
		{"DE", []string{"001", "150", "155"}},
		{"AQ", []string{"001", "009", "QO"}},
		{"419", []string{"001", "019"}},
		{"EU", []string{"001"}},
		{"001", nil},
		{"ZZ", nil},
	} {
		test.RequireDeepEqual(t, tc.expect, regionPath(tc.code), tc.code)
	}
}

// TestRegions ensures that Regions is sorted, holds countries and groupings,
// and that the region demo renders each of them without errors.
func TestRegions(t *testing.T) {
	test.RequireTrue(t, slices.IsSorted(Regions))
	for _, r := range []string{"001", "150", "DE", "419", "EU"} {
		test.RequireTrue(t, slices.Contains(Regions, r), r)
	}
	for _, r := range Regions {
		var b strings.Builder
		err := renderRegion(State{"region": r, "in": "en"}).
			Render(context.Background(), &b)
		test.RequireNoErr(t, err, r)
		test.RequireFalse(t, strings.Contains(b.String(), `class="err"`), r)
	}
}

// TestCurrencyRegion ensures that currencyRegion finds the region whose
// currency currency.ForLocale returns.
func TestCurrencyRegion(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		tag, expect string
	}{
		{"de-CH", "CH"},
		{"en", "US"},
		{"en-GB-u-rg-uszzzz", "US"},
		{"en-GB-u-rg-zzzzzz", "GB"},
		{"en-GB-u-rg-euzzzz", "GB"},
		{"en-u-rg-aqzzzz", "AQ"},
		{"en-US-u-rg-gb", "US"},
		{"en-u-sd", "US"},
		{"fr-u-sd-caqc", "CA"},
		{"es-419", "419"},
	} {
		tag := locale.MustParse(tc.tag)
		r := currencyRegion(tag)
		test.RequireEqual(t, tc.expect, r, tc.tag)
		c, ok := currency.ForLocale(tag, now)
		d, dok := currency.ForRegion(r, now)
		test.RequireEqual(t, c, d, tc.tag)
		test.RequireEqual(t, ok, dok, tc.tag)
	}
}

// TestWithKeyword ensures that withKeyword adds keywords before private use subtags.
func TestWithKeyword(t *testing.T) {
	for _, tc := range []struct {
		in, key, value, expect string
	}{
		{"en-IN", "nu", "deva", "en-IN-u-nu-deva"},
		{"de-u-co-phonebk", "nu", "thai", "de-u-nu-thai-co-phonebk"},
		{"en-x-foo", "nu", "arab", "en-u-nu-arab-x-foo"},
		{"en-x-u-kn", "nu", "arab", "en-u-nu-arab-x-u-kn"},
		{"en_U_kn_X_u_foo", "nu", "arab", "en_U_nu-arab-kn_X_u_foo"},
		{"x-u-kn", "nu", "arab", "und-u-nu-arab-x-u-kn"},
		// Lower case changes the length of invalid tags.
		{
			"\u0130\u0130\u0130\u0130\u0130-u-kn", "nu", "arab",
			"\u0130\u0130\u0130\u0130\u0130-u-nu-arab-kn",
		},
		{"ar-u-nu-latn", "nu", "arab", "ar-u-nu-latn"},
		{" fr ", "hc", "", "fr"},
	} {
		test.RequireEqual(t, tc.expect, withKeyword(tc.in, tc.key, tc.value), tc.in)
	}
}

// TestParseTime ensures that parseTime reads datetime-local values in zones
// by ID and by offset.
func TestParseTime(t *testing.T) {
	for _, tc := range []struct {
		zone   string
		offset int
	}{
		{"UTC", 0},
		{"+00:00", 0},
		{"+05:30", 19800},
		{"-08:00", -28800},
		{"Europe/Paris", 3600},
		{" Asia/Calcutta ", 19800},
		{"America/Los_Angeles", -28800},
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
	for _, zone := range []string{"+1", "+0a:00", "", "Local", "Mars/Olympus"} {
		_, err = parseTime("2026-12-05", zone)
		test.RequireErrContains(t, err, "isn't a zone like Europe/Paris", zone)
	}
	_, err = parseTime("tomorrow", "UTC")
	test.RequireErrContains(t, err, "isn't a time")
}
