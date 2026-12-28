<a href="https://pkg.go.dev/github.com/romshark/cldr">
    <img src="https://godoc.org/github.com/romshark/cldr?status.svg" alt="GoDoc">
</a>
<a href='https://coveralls.io/github/romshark/cldr?branch=main'>
    <img src='https://coveralls.io/repos/github/romshark/cldr/badge.svg?branch=main&service=github' alt='Coverage Status' />
</a>

# cldr

This Go module provides locale data generated from the [Unicode CLDR](https://cldr.unicode.org/), version 49 (October 22, 2026).

| Package | Provides |
|:-|:-|
| [casing](https://pkg.go.dev/github.com/romshark/cldr/casing) | The [capitalization contexts](https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements) that display, datetime, spellout and reltime take, such as menus, where French capitalizes français, and the start of a sentence, as ICU capitalizes them. |
| [collate](https://pkg.go.dev/github.com/romshark/cldr/collate) | Comparison and sort keys of strings in the [collation order](https://www.unicode.org/reports/tr35/tr35-collation.html) of locales, as ICU sorts them, with their collation types, such as the phonebook order of German, and settings, such as numeric order. |
| [currency](https://pkg.go.dev/github.com/romshark/cldr/currency) | [ISO 4217](https://www.iso.org/iso-4217-currency-codes.html) currency codes, with their fraction digits and their symbols and names in locales, and the currencies that regions use or used. |
| [datetime](https://pkg.go.dev/github.com/romshark/cldr/datetime) | The full, long, medium and short [date and time formats](https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Format_Patterns) of locales in the Gregorian calendar, those that [skeletons](https://www.unicode.org/reports/tr35/tr35-dates.html#availableFormats_appendItems) such as yMMMd select as ICU does, [patterns](https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Field_Symbol_Table) such as yyyy-MM-dd and [ranges](https://www.unicode.org/reports/tr35/tr35-dates.html#intervalFormats) such as Dec 3–5, 2026, with UTC by name and other time zones as [offsets from GMT](https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology), or with the package [datetime/zonenames](https://pkg.go.dev/github.com/romshark/cldr/datetime/zonenames), which takes about 3 MB, by [name](https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Names) and city, such as Pacific Standard Time and Los Angeles Time. The [week data](https://www.unicode.org/reports/tr35/tr35-dates.html#Week_Data) of regions, such as weeks from Sunday in the US, and week numbers by it. |
| [display](https://pkg.go.dev/github.com/romshark/cldr/display) | Locale names, such as Swiss High German for de-CH in English and Schweizer Hochdeutsch in German, following the [locale display name algorithm](https://www.unicode.org/reports/tr35/tr35-general.html#locale_display_name_algorithm), and the names of regions and scripts. |
| [locale](https://pkg.go.dev/github.com/romshark/cldr/locale) | The [Unicode locale identifiers](https://www.unicode.org/reports/tr35/#Unicode_locale_identifier): parsing of BCP 47 language tags and Unicode CLDR locale identifiers into canonical tags, with the aliases of CLDR replaced, validation of their subtags against the data of CLDR, their [parent locales](https://www.unicode.org/reports/tr35/#Parent_Locales), [likely subtags](https://www.unicode.org/reports/tr35/#Likely_Subtags) and text direction, [language matching](https://www.unicode.org/reports/tr35/#LanguageMatching), such as for HTTP Accept-Language headers, and the [regions that contain others](https://www.unicode.org/reports/tr35/tr35-info.html#Supplemental_Territory_Containment), such as continents. |
| [list](https://pkg.go.dev/github.com/romshark/cldr/list) | Lists of all items, of alternatives or of measurements by the [list patterns](https://www.unicode.org/reports/tr35/tr35-general.html#ListPatterns) of locales, such as A, B, and C in English and Pedro e Inés in Spanish, in wide, short and narrow forms. |
| [number](https://pkg.go.dev/github.com/romshark/cldr/number) | The decimal, scientific, percent, currency and accounting [number formats](https://www.unicode.org/reports/tr35/tr35-numbers.html#Number_Formats) of locales, with their symbols, digits and grouping, [patterns](https://www.unicode.org/reports/tr35/tr35-numbers.html#Number_Patterns) such as #,##0.00, ranges such as 3–5, and the plural operands of the numbers they write. |
| [ordinal](https://pkg.go.dev/github.com/romshark/cldr/ordinal) | Integers as ordinals in digits by the [rule-based number formats](https://www.unicode.org/reports/tr35/tr35-numbers.html#Rule-Based_Number_Formatting) of locales, such as 1st and 1er, also in their genders and cases. |
| [plural](https://pkg.go.dev/github.com/romshark/cldr/plural) | The [plural rules](https://www.unicode.org/reports/tr35/tr35-numbers.html#Language_Plural_Rules) and [plural ranges](https://www.unicode.org/reports/tr35/tr35-numbers.html#Plural_Ranges): the plural categories of a locale and the category of a number or of a range, such as 1–3. |
| [quote](https://pkg.go.dev/github.com/romshark/cldr/quote) | The [quotation marks](https://www.unicode.org/reports/tr35/tr35-general.html#Delimiter_Elements) of locales, such as „ and “ in German, and ‚ and ‘ for quotations within quotations. |
| [reltime](https://pkg.go.dev/github.com/romshark/cldr/reltime) | The [relative times](https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Fields) of locales, such as 3 days ago and vor 3 Tagen, with phrases such as yesterday and übermorgen, in long, short and narrow forms. |
| [spellout](https://pkg.go.dev/github.com/romshark/cldr/spellout) | Numbers in words by the [spellout rules](https://www.unicode.org/reports/tr35/tr35-numbers.html#SpelloutRules) of locales, such as one thousand two hundred thirty-four, twenty-second and nineteen ninety-nine, also in their genders and cases, and durations such as 1:01:01 and 1 hour, 1 minute, 1 second, as ICU formats them. |
| [translit](https://pkg.go.dev/github.com/romshark/cldr/translit) | Text in other scripts by the [transforms](https://www.unicode.org/reports/tr35/tr35-general.html#Transforms) of CLDR, such as Αθήνα, Москва and 東京 as Athḗna, Moskva and dōng jīng, and Crème brûlée as Creme brulee, as ICU transliterates them, also by rules of your own. |
| [unit](https://pkg.go.dev/github.com/romshark/cldr/unit) | Amounts in the [units](https://www.unicode.org/reports/tr35/tr35-general.html#Unit_Elements) of locales, such as 5 km/h and 5 Kilometer pro Stunde, in their long, short and narrow forms, in grammatical cases, such as 5 Kilometern in the dative, and in the units that locales prefer, such as 5 ft, 11 in for 1.8 m in en-US. The genders of units, conversions between units, and the [measurement systems](https://www.unicode.org/reports/tr35/tr35-general.html#Measurement_System_Data) and paper sizes of locales, such as the UK system and A4 for en-GB. |

```go
tag, err := locale.Parse("iw_IL")
if err != nil {
	return err
}
fmt.Println(tag) // he-IL

// Parse accepts unknown subtags; Validate rejects them.
err = locale.MustParse("en-YY").Validate()
fmt.Println(err) // locale: validating "en-YY": invalid region "YY"

for t := locale.MustParse("en-IN"); t != locale.Root; t = t.Parent() {
	fmt.Println(t) // en-IN, en-001, en
}

fmt.Println(locale.MustParse("zh-TW").Maximize())      // zh-Hant-TW
fmt.Println(locale.MustParse("zh-Hant-TW").Minimize()) // zh-TW

// The likely script, Arab for pa-PK, decides the direction.
fmt.Println(locale.MustParse("pa-PK").Direction()) // rtl

m := locale.NewMatcher(locale.MustParse("en"), locale.MustParse("es-419"))
i, _, conf := m.Match(locale.ParseAcceptLanguage("es-AR, en;q=0.8")...)
fmt.Println(i, conf) // 1 High: es-419 matches es-AR closely

fmt.Println(locale.RegionContains("EU", "AT")) // true

// The countries of Western Europe.
fmt.Println(slices.Collect(locale.Subregions("155"))) // [AT BE CH DE FR LI LU MC NL]

cardinal, ordinal := plural.LocaleFuncs(locale.MustParse("en"))

fmt.Println(cardinal(plural.Operands{I: 1})) // one
fmt.Println(ordinal(plural.Operands{I: 2}))  // two

o, _ := plural.ParseOperands("1.0")
fmt.Println(cardinal(o)) // other

// 0–1 is other, although 1 is one.
selectRange := plural.LocaleRangeFunc(locale.MustParse("en"))
fmt.Println(selectRange(plural.Other, plural.One)) // other

s, _ := number.Decimal(locale.MustParse("de")).Format(1234567.891)
fmt.Println(s) // 1.234.567,891

s, _ = number.Percent(locale.MustParse("tr")).Format(0.25)
fmt.Println(s) // %25

s, _ = number.Scientific(locale.MustParse("en")).Format(6.02214076e23)
fmt.Println(s) // 6.02214076E23

s, _ = number.Currency(locale.MustParse("de"), currency.EUR).Format(1234.5)
fmt.Println(s) // 1.234,50 €

s, _ = number.Accounting(locale.MustParse("en"), currency.USD).Format(-5)
fmt.Println(s) // ($5.00)

p, _ := number.Pattern(locale.MustParse("de"), "#,##0.00 'kg'")
s, _ = p.Format(1234.5)
fmt.Println(s) // 1.234,50 kg

c, _ := currency.ForLocale(locale.MustParse("de-CH"), time.Now())
fmt.Println(c)                              // CHF
fmt.Println(c.Name(locale.MustParse("fr"))) // franc suisse

// The operands of the number as written select its plural category.
s, o = number.Decimal(locale.MustParse("en")).WithFractionDigits(1, 1).Format(1)
fmt.Println(s, cardinal(o)) // 1.0 other

fmt.Println(ordinal.New(locale.MustParse("en")).Format(22)) // 22nd
fmt.Println(ordinal.New(locale.MustParse("fr")).Format(1))  // 1er

fmt.Println(spellout.New(locale.MustParse("en")).Format(1234)) // one thousand two hundred thirty-four
y, _ := spellout.WithRuleSet(locale.MustParse("en"), "spellout-numbering-year")
fmt.Println(y.Format(1999)) // nineteen ninety-nine

de := locale.MustParse("de")
t := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("", 3600))
fmt.Println(datetime.Date(de, datetime.Full).Format(t)) // Samstag, 5. Dezember 2026
fmt.Println(datetime.Time(de, datetime.Full).Format(t)) // 15:04:05 GMT+01:00
f, _ := datetime.Skeleton(de, "yMMMdjm")
fmt.Println(f.Format(t)) // 5. Dez. 2026, 15:04
f, _ = datetime.Pattern(de, "d. MMMM y, HH:mm 'Uhr'")
fmt.Println(f.Format(t)) // 5. Dezember 2026, 15:04 Uhr
r, _ := datetime.Interval(de, "yMMMd")
fmt.Println(r.Format(t, t.AddDate(0, 0, 2))) // 5.–7. Dez. 2026

fmt.Println(datetime.FirstDayOf(locale.MustParse("en-US")))         // Sunday
fmt.Println(datetime.IsWeekend(locale.MustParse("he"), time.Friday)) // true
fmt.Println(datetime.WeekOf(de, t))                                  // 2026 49

fmt.Println(reltime.Long(de, reltime.Day).Format(-3)) // vor 3 Tagen
fmt.Println(reltime.Long(de, reltime.Day).Format(-2)) // vorgestern

s, _ = unit.Short(de, unit.KilometerPerHour).Format(120)
fmt.Println(s) // 120 km/h
s, _ = unit.Long(de, unit.Day).Format(2.5)
fmt.Println(s) // 2,5 Tage

fmt.Println(unit.SystemOf(locale.MustParse("en-GB")))    // uksystem
fmt.Println(unit.PaperSizeOf(locale.MustParse("es-MX"))) // US-Letter

en := display.In(locale.MustParse("en"))
fmt.Println(en.Name(locale.MustParse("fr-BE")))      // French (Belgium)
fmt.Println(en.Region("CH"))                         // Switzerland
fmt.Println(display.Self(locale.MustParse("de-CH"))) // Schweizer Hochdeutsch

fr := locale.MustParse("fr")
fmt.Println(display.Self(fr))                         // français
fmt.Println(display.In(fr).For(casing.Menu).Name(fr)) // Français

fmt.Println(quote.MarksOf(de).Quote("Hallo")) // „Hallo“

fmt.Println(list.And(de, list.Wide).Format("Anna", "Ben", "Carl")) // Anna, Ben und Carl

words := []string{"ångström", "zebra", "apple"}
slices.SortFunc(words, collate.New(locale.MustParse("sv")).Compare)
fmt.Println(words) // [apple zebra ångström]

tr, _ := translit.New("Any-Latin; Latin-ASCII; Lower")
fmt.Println(tr.Apply("Αθήνα, Москва, 東京")) // athena, moskva, dong jing
```

## Features

Compared with [x/text](https://pkg.go.dev/golang.org/x/text)
and [go-playground/locales](https://github.com/go-playground/locales):

| Feature | x/text | go-playground | romshark/cldr |
|:-|:-:|:-:|:-:|
| [Parse language tags](https://www.unicode.org/reports/tr35/#Unicode_locale_identifier) | ✅ | ❌ | ✅ |
| [Replace aliases](https://www.unicode.org/reports/tr35/#LocaleId_Canonicalization) | partial* | ❌ | ✅ |
| [Validate subtags](https://www.unicode.org/reports/tr35/#Validity_Data) | ✅ | ❌ | ✅ |
| [Parent locales](https://www.unicode.org/reports/tr35/#Parent_Locales) | ✅ | ❌ | ✅ |
| [Likely subtags](https://www.unicode.org/reports/tr35/#Likely_Subtags) | partial* | ❌ | ✅ |
| [Text direction](https://www.unicode.org/reports/tr35/tr35-general.html#Layout_Elements) | ❌ | ❌ | ✅ |
| [Language matching](https://www.unicode.org/reports/tr35/#LanguageMatching) | ✅ | ❌ | ✅ |
| [Territory containment](https://www.unicode.org/reports/tr35/tr35-info.html#Supplemental_Territory_Containment) | ✅ | ❌ | ✅ |
| [Plural rules](https://www.unicode.org/reports/tr35/tr35-numbers.html#Language_Plural_Rules) | ✅ | ✅ | ✅ |
| [Plural ranges](https://www.unicode.org/reports/tr35/tr35-numbers.html#Plural_Ranges) | ❌ | ✅ | ✅ |
| [Decimal and percent formats](https://www.unicode.org/reports/tr35/tr35-numbers.html#Number_Formats) | ✅ | ✅ | ✅ |
| [Scientific notation](https://www.unicode.org/reports/tr35/tr35-numbers.html#Scientific_Notation) | ✅ | ❌ | ✅ |
| [Currency formats](https://www.unicode.org/reports/tr35/tr35-numbers.html#Currency_Formats) | partial* | ✅ | ✅ |
| [Accounting currency formats](https://www.unicode.org/reports/tr35/tr35-numbers.html#Currency_Formats) | ❌ | ✅ | ✅ |
| [Currency names](https://www.unicode.org/reports/tr35/tr35-numbers.html#Currencies) | ❌ | ❌ | ✅ |
| [Currencies of regions](https://www.unicode.org/reports/tr35/tr35-numbers.html#Supplemental_Currency_Data) | ✅ | ❌ | ✅ |
| [Cash rounding](https://www.unicode.org/reports/tr35/tr35-numbers.html#Supplemental_Currency_Data) | ✅ | ❌ | ✅ |
| [Numbering systems](https://www.unicode.org/reports/tr35/tr35-numbers.html#Numbering_Systems) of the keyword nu | partial* | ❌ | ✅ |
| [Compact decimal formats](https://www.unicode.org/reports/tr35/tr35-numbers.html#Compact_Number_Formats) | ❌ | ❌ | ✅ |
| [Number ranges](https://www.unicode.org/reports/tr35/tr35-numbers.html#Number_Range_Formatting) | ❌ | ❌ | ✅ |
| [Number patterns](https://www.unicode.org/reports/tr35/tr35-numbers.html#Number_Patterns) | ❌ | ❌ | partial* |
| [Number parsing](https://www.unicode.org/reports/tr35/tr35-numbers.html#Parsing_Numbers) | ❌ | ❌ | ❌ |
| [Date and time formats](https://www.unicode.org/reports/tr35/tr35-dates.html#dateFormats) | ❌ | ✅ | ✅ |
| [Calendars](https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Elements) other than Gregorian | ❌ | ❌ | ❌ |
| [Week data](https://www.unicode.org/reports/tr35/tr35-dates.html#Week_Data) | ❌ | ❌ | ✅ |
| [Flexible day periods](https://www.unicode.org/reports/tr35/tr35-dates.html#Day_Period_Rule_Sets) | ❌ | ❌ | ✅ |
| [Hour cycles](https://www.unicode.org/reports/tr35/#UnicodeHourCycleIdentifier) of the keyword hc | ❌ | ❌ | ✅ |
| [Skeletons](https://www.unicode.org/reports/tr35/tr35-dates.html#availableFormats_appendItems) | ❌ | ❌ | partial* |
| [Date format patterns](https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Field_Symbol_Table) | ❌ | ❌ | partial* |
| [Date intervals](https://www.unicode.org/reports/tr35/tr35-dates.html#intervalFormats) | ❌ | ❌ | partial* |
| [Relative times](https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Fields) | ❌ | ❌ | partial* |
| [Time zone names](https://www.unicode.org/reports/tr35/tr35-dates.html#Using_Time_Zone_Names) | ❌ | partial* | ✅ |
| [Date parsing](https://www.unicode.org/reports/tr35/tr35-dates.html#Parsing_Dates_Times) | ❌ | ❌ | ❌ |
| [Locale display names](https://www.unicode.org/reports/tr35/tr35-general.html#locale_display_name_algorithm) | ✅ | ❌ | ✅ |
| [Region and script names](https://www.unicode.org/reports/tr35/tr35-general.html#Display_Name_Elements) | ✅ | ❌ | ✅ |
| [Keyword names](https://www.unicode.org/reports/tr35/tr35-general.html#Display_Name_Elements) | ❌ | ❌ | ❌ |
| [Units](https://www.unicode.org/reports/tr35/tr35-general.html#Unit_Elements) | ❌ | ❌ | ✅ |
| [Unit conversion](https://www.unicode.org/reports/tr35/tr35-info.html#Unit_Conversion) | ❌ | ❌ | ✅ |
| [Unit preferences](https://www.unicode.org/reports/tr35/tr35-info.html#Unit_Preferences) | ❌ | ❌ | ✅ |
| [Measurement systems](https://www.unicode.org/reports/tr35/tr35-general.html#Measurement_System_Data) and paper sizes | ❌ | ❌ | ✅ |
| [Grammatical case and gender](https://www.unicode.org/reports/tr35/tr35-general.html#Grammatical_Features) of units | ❌ | ❌ | ✅ |
| [Ordinals in digits](https://www.unicode.org/reports/tr35/tr35-numbers.html#Rule-Based_Number_Formatting) | ❌ | ❌ | ✅ |
| [Spellout rules](https://www.unicode.org/reports/tr35/tr35-numbers.html#SpelloutRules) | ❌ | ❌ | ✅ |
| [Collation](https://www.unicode.org/reports/tr35/tr35-collation.html) | ✅ | ❌ | ✅ |
| [Lists](https://www.unicode.org/reports/tr35/tr35-general.html#ListPatterns) | ❌ | ❌ | ✅ |
| [Exemplar characters](https://www.unicode.org/reports/tr35/tr35-general.html#Exemplars) | ❌ | ❌ | ❌ |
| [Quotation marks](https://www.unicode.org/reports/tr35/tr35-general.html#Delimiter_Elements) | ❌ | ❌ | ✅ |
| [Capitalization in context](https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements) | ❌ | ❌ | ✅ |
| [Segmentation](https://www.unicode.org/reports/tr35/tr35-general.html#Segmentations) | ❌ | ❌ | ❌ |
| [Transliteration](https://www.unicode.org/reports/tr35/tr35-general.html#Transforms) | ❌ | ❌ | partial* |
| [Emoji names and keywords](https://www.unicode.org/reports/tr35/tr35-general.html#Annotations) | ❌ | ❌ | ❌ |
| [Person names](https://www.unicode.org/reports/tr35/tr35-personNames.html) | ❌ | ❌ | ❌ |
| [Keyboards](https://www.unicode.org/reports/tr35/tr35-keyboards.html) | ❌ | ❌ | ❌ |
| [MessageFormat 2](https://www.unicode.org/reports/tr35/tr35-messageFormat.html) | ❌ | ❌ | ❌ |

\* Partial support:

- x/text replaces some aliases, such as iw with he, but keeps others, such as cmn-TW for zh-TW and en-SU for en-RU.
- x/text guesses the missing language, script or region of a tag with `Tag.Base`, `Tag.Script` and `Tag.Region`, but can't maximize or minimize a tag.
- x/text puts the currency symbol first in every locale, as in € 1.234,50 in German.
- cldr fails on number patterns that mix currency signs of different lengths, such as ¤¤¤ 0 ¤.
- x/text writes numbers in the digits of nu, as in en-u-nu-arab, but ignores native, as in hi-u-nu-native, and hanidec.
- cldr fails on the skeleton field C, the hours that the region allows first, such as h:mm a for Cm in en, in skeletons and date intervals.
- cldr fails on the day of the month ddd, which ICU writes as an ordinal, such as 5th, in patterns, and in skeletons and date intervals whose pattern has it, such as yMMMddd.
- cldr writes relative times in years to seconds, but not relative weekdays, such as last Sunday.
- go-playground names a time zone by its abbreviation in Go, so it writes Eastern Standard Time for EST in New York, but CET in Berlin and UTC in every locale.
- cldr lacks the transforms Any-Name, Name-Any, Any-FCD and Any-FCC of ICU, and doesn't break Thai and other scripts without spaces into words, as ICU does with dictionaries.

x/text uses the data of CLDR 32, go-playground of CLDR 36 and cldr of CLDR 49.

## Performance

`romshark/cldr` aims for high performance and zero allocations at little cost in binary size. Convenient functions have non-allocating counterparts, such as `locale.ParseTag` for `locale.Parse` and `number.Format.Append` for `number.Format.Format`.

Compared with [x/text](https://pkg.go.dev/golang.org/x/text) and [go-playground/locales](https://github.com/go-playground/locales) on an Apple M4 Pro with Go 1.27.4:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="bench/charts/summary-dark.svg">
  <img alt="The time per operation of x/text, go-playground and romshark/cldr on a log scale, for 10 operations of bench/README.md." src="bench/charts/summary.svg">
</picture>

See [bench](bench/README.md) for more benchmarks and binary sizes.

## Updating CLDR

The generators under [internal/cmd](internal/cmd) embed the CLDR data they generate code from; see:
- [genlocale](internal/cmd/genlocale/doc.go) for updating the data of locale identifiers,
- [genplural](internal/cmd/genplural/doc.go) for the plural rules and ranges,
- [gennumber](internal/cmd/gennumber/doc.go) for the number formats,
- [gencurrency](internal/cmd/gencurrency/doc.go) for the currencies,
- [gendatetime](internal/cmd/gendatetime/doc.go) for the date and time formats and the week data,
- [gendisplay](internal/cmd/gendisplay/doc.go) for the locale names,
- [genunit](internal/cmd/genunit/doc.go) for the units, their conversions and preferences,
- [genordinal](internal/cmd/genordinal/doc.go) for the ordinals,
- [genspellout](internal/cmd/genspellout/doc.go) for the numbers in words and durations,
- [genquote](internal/cmd/genquote/doc.go) for the quotation marks,
- [genreltime](internal/cmd/genreltime/doc.go) for the relative times,
- [genlist](internal/cmd/genlist/doc.go) for the list patterns,
- [gencollate](internal/cmd/gencollate/doc.go) for the collations and
- [gentranslit](internal/cmd/gentranslit/doc.go) for the transforms.
