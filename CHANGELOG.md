# Changelog

This file records the notable changes of each release in the format of
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). The release
workflow publishes the section of a version as its GitHub release notes.

## [Unreleased]

### Added

- Add the package `keyboard` with the 13 keyboard layouts of CLDR. `keyboard.New` returns a `keyboard.Keyboard`, whose `Layers`, `Layer` and `KeyAt` give its touch and hardware layers and the key of a scan code, and `Keyboard.NewInput` returns a `keyboard.Input`, which types with `Press`, `LongPress`, `MultiTap`, `Flick`, `Emit` and `Backspace`, such as ê for the dead key ^ and e in fr. Keystrokes don't allocate, and the package takes about 270 KB of a binary.

## [0.6.3] - 2026-12-28

Security fixes for long language tags and long runs of combining marks, and fixes for sort keys.

### Fixed

- Make `collate.Collator.Compare` agree with the sort keys of `collate.Collator.Key` for strings with a common prefix in th and fr-CA, and in tags with the keyword ka-shifted (ignore punctuation) or kb (compare accents from the end). In en-u-ka-shifted, * sorted before the keycap *️⃣, though both have the same key, so that the result of sorting could depend on the order of the input. With the strength ks-identic, `collate.Collator.Compare` now also treats combining marks in different but equivalent orders as equal, as the keys do.
- Put uppercase first in the sort keys of `collate.Collator.Key` with the keyword kc (case level) after or before more than 13 characters without an uppercase letter, if uppercase sorts first, as with kf-upper and in da and mt. In de-u-kc-kf-upper, the key of InterCityverbindung sorted after that of Intercityverbindung, unlike in `collate.Collator.Compare`. ICU has the same bug, so these keys now differ from those of ICU. Write stored keys of such tags again.

### Security

- Reject tags with more than 32 variants in `locale.Parse`, `locale.ParseTag` and `locale.MustParse`, and skip them in `locale.ParseAcceptLanguage` and `locale.AppendAcceptLanguage`. A long Accept-Language header, still within the default limit of `net/http`, kept `locale.ParseAcceptLanguage` busy for 7.7 seconds. Creating formats and collators for tags with many variants, as with `datetime.Time`, `unit.Skeleton` or `collate.New`, was slow too. This affects v0.1.0 through v0.6.2 in applications that parse Accept-Language headers, or tags from URLs, cookies and other untrusted text. Upgrade to v0.6.3, or ignore headers and tags of more than 1000 bytes before parsing them.
- Avoid quadratic time in `collate.Collator.Compare` and `collate.Collator.Key` for texts with long runs of combining marks. 48 KB of the Tibetan vowel sign U+0F71 kept `collate.Collator.Key` busy for 1 second in every locale. 58 KB of mixed accents took 0.2 seconds in locales that normalize by default, such as vi, th, hi, he, el and fa, or with the keyword kk or the strength ks-identic, and twice the length took 4 times as long. This affects v0.1.0 through v0.6.2 in applications that sort untrusted texts, such as the names of users or files. Upgrade to v0.6.3, or reject texts of more than 1000 bytes before sorting. Contractions now skip at most 30 combining marks, which only changes the order of texts with more in a row.

## [0.6.2] - 2026-12-28

The 12 or 24 hours of the region in times of tags such as de-US and en-RU.

### Fixed

- Take the 12 or 24 hours of `datetime.Time` from the region of tags that CLDR has no locale for, as ICU and skeletons with j do, such as 3:04 PM instead of 15:04 in de-US and ru-US, and 15:04 instead of 3:04 PM in en-RU. In zh-US and zh-GB, times also lose the time of day of Traditional Chinese, such as 清晨 (early morning). For the old hours, use the keyword hc (hour cycle), as in de-US-u-hc-h23.

## [0.6.1] - 2026-12-27

Traditional Chinese for zh-TW, fixes for locale keywords and units, and a security fix for skeletons.

### Fixed

- Write tags whose region has another likely script than their language in that script: subota, 5. decembar 2026. instead of субота, 5. децембар 2026. in sr-ME, and Traditional instead of Simplified Chinese in zh-TW and zh-HK. This changes `currency`, `datetime`, `display`, `list`, `number`, `quote`, `reltime`, `spellout` and `unit` for 36 tags of a language and a region, such as uz-AF, pa-PK, kk-CN and zh-US, and also gives sr-BA, zh-SG and ff-GM the data of their region. For the old texts, use sr-Cyrl instead of sr-ME and zh-Hans instead of zh-TW.
- Ignore the keywords rg (region override) and sd (regional subdivision) without a value, as in en-US-u-rg-gb, a slip for en-US-u-rg-gbzzzz. They used to stand for Turkey, so that `currency.ForLocale` returned TRY instead of USD, `datetime.FirstDayOf` Monday instead of Sunday, `unit.PaperSizeOf` A4 instead of US-Letter, and `unit.Skeleton` with a usage wrote kilometers instead of miles.
- Take the 12 or 24 hours of `datetime.Time`, `datetime.Interval` and skeletons with j from the region of the keyword rg (region override), as ICU does, such as 15:04 instead of 3:04 PM in en-US-u-rg-gbzzzz and 3:04 PM instead of 15:04 in de-u-rg-uszzzz. The keyword hc (hour cycle) still comes first.
- Write the same digits in the ranges of `unit.Format.FormatRange` and `unit.Format.AppendRange` as in single amounts for skeletons with both a usage and a precision, such as 4.685–29.207 ft instead of 4.6850000000000005–29.207 ft with unit/foot usage/road precision-unlimited in en-US. With 20 fraction digits or more, ranges used to show other numbers, such as 5.05–20.05 ft for 5.5–20.5 ft.
- Ignore private use subtags in `collate.New`, as `locale.Tag.Keyword` does: de-x-u-co-phonebk now sorts as de, not as de-u-co-phonebk.
- Take the shortest decimal of a float32 in formats of `unit.Skeleton` with a usage, as all other formats do: float32(0.9) is now 0,9 km instead of 900 m, and float32(1.15) is 1,2 km instead of 1,1 km, with unit/kilometer usage/road in de.
- Ignore an invalid keyword cu (currency) or rg (region override) in the currency of `number.Pattern`: ¤#,##0.00 now writes ¤5.00 in en-u-cu-zzz and en-u-rg-zzzzzz, as in en, instead of $5.00.
- Ignore the keyword kr (script order) with an unknown script or without a value in `collate.New`: ru-u-kr-xxxx and ru-u-kr now sort я before z, as ru does. They used to drop the script order of the locale.
- Stop `datetime/zonenames` from naming a `time.FixedZone` after a zone with another offset whose ID is the same abbreviation: EST at UTC+10 (Australia) is now GMT+10:00 instead of Eastern Standard Time. This affects EST, MST, HST, CET, MET, EET, WET, GMT, UTC and UCT, also in times from `time.Parse`, which puts abbreviations that it doesn't know at UTC+0.

### Security

- Limit the power of 10 of a scale in the skeletons of `number.Skeleton` and `unit.Skeleton` to -999 through 999, and fail with `number.ErrUnsupported` beyond. The short skeleton scale/1E9999999 made every call of `number.Format.Format` or `unit.Format.Format` write 13 MB of text. This affects v0.1.0 through v0.6.0 in applications that take skeletons from untrusted text, such as {n, number, ::scale/1E9999999} in the translations of ICU messages. Upgrade to v0.6.1, or reject skeletons with an exponent after scale/ before passing them on.

## [0.6.0] - 2026-12-20

Patterns, intervals, currency names and capitalization.

### Added

- Add `datetime.Pattern`, which formats times by date format patterns as ICU message arguments such as {t, date, yyyy-MM-dd} do, such as 5. Dezember 2026, 15:04 Uhr for d. MMMM y, HH:mm 'Uhr' in de, with `datetime.ValidatePattern` and `datetime.PatternValidityError`, which doesn't allocate. Patterns take about 260 KB more of a binary than `datetime.Date`.
- Add `number.Pattern`, which formats numbers by number patterns as ICU message arguments such as {n, number, #,##0.00} do, such as 1.234,50 kg for #,##0.00 'kg' in de, with `number.ValidatePattern` and `number.PatternValidityError`, which doesn't allocate. ¤¤¤ writes currency names, such as 1 US dollar and 5 US dollars for #,##0 ¤¤¤ in en-US, but patterns that mix ¤ of different lengths fail with `number.ErrUnsupported`. Patterns take about 1.9 MB more of a binary than `number.Decimal`, 1.6 MB of it currency names shared with `currency.Code.PluralName` and `unit.Skeleton`.
- Add the zone fields V, VV, VVV and VVVV to the formats of `datetime.Skeleton` and `datetime.Pattern`, as ICU does. VV writes the name of the `time.Location`, such as America/Los_Angeles. With the package `datetime/zonenames`, V writes the BCP 47 ID of the zone, such as uslax, VVV its exemplar city, such as Los Angeles, and VVVV its generic location format, such as Los Angeles Time. Without it, they write zones as ICU writes those it doesn't know, such as unk. Skeletons with V used to fail with `datetime.ErrUnsupported`. The fields add about 11 KB to binaries that call `datetime.Skeleton` or `datetime.Pattern` and 1 KB to others.
- Add the Julian day g, the milliseconds in the day A, the numeric days of the week e and c, and the widths DDDD, FF, MMMMMM and BBBBBB to the formats of `datetime.Skeleton`, as ICU does, such as 2026 (day: 2461380) for yg in en. These skeletons used to fail with `datetime.ErrUnsupported`.
- Add `currency.Code.Name` and `currency.Code.PluralName`, which return currency names as ICU does, such as US Dollar, and US dollar and US dollars for amounts in en. They take about 1.6 MB of a binary, shared with `unit.Skeleton`, whose own currency names took 1.4 MB.
- Add `datetime.Interval`, which formats ranges of times by skeleton as ICU's DateIntervalFormat does, writing once what the start and end share, such as Dec 3–5, 2026 for yMMMd and 3:04–5:04 PM for jm in en. `datetime.IntervalFormat.Append` doesn't allocate, and intervals take about 170 KB more of a binary than `datetime.Skeleton`.
- Add the package `casing`, whose contexts `casing.SentenceStart`, `casing.Menu` and `casing.StandAlone` capitalize text for where it goes as ICU does, and `display.Namer.For`, `datetime.Format.For`, `datetime.IntervalFormat.For`, `spellout.Format.For` and `reltime.Format.For`, which take them, such as Français for fr in a language menu in French and Juin 2026 for LLLL y as a calendar title. Each locale capitalizes where its CLDR data says, such as language names in French menus but not in Polish ones, and relative times capitalize only at the start of a sentence, as in ICU. The Append methods don't allocate to capitalize, which adds 11 to 16 KB to binaries that use these packages.

### Fixed

- Write fields longer than TR35 defines, such as EEEEEEE and GGGGGG, in the formats of `datetime.Skeleton` as ICU and `datetime.Pattern` do, such as Sat and AD in en, instead of failing with `datetime.ErrUnsupported`.

## [0.5.0] - 2026-12-16

Relative times and more skeleton fields.

### Added

- Add the quarters Q and q, the weeks w, W and Y, the day of the year D, the weekday of the month F, the day period b and the ISO 8601 zones Z, X and x to the formats of `datetime.Skeleton`, as ICU does, such as 4. Quartal 2026 for yQQQQ in de and 12:00 noon for hmb in en. Weeks follow the week data of `datetime.WeekOf`. These skeletons used to fail with `datetime.ErrUnsupported`. They add about 49 KB to binaries that call `datetime.Skeleton` and under 1 KB to others.
- Add the package `reltime`, whose `reltime.Long`, `reltime.Short` and `reltime.Narrow` format the relative times of CLDR in years to seconds as ICU does. `reltime.Format.Format` writes the phrases of locales, such as yesterday and übermorgen, and else numbers, such as 3 days ago, and `reltime.Format.FormatNumeric` always writes numbers. `reltime.Format.Append` doesn't allocate, and the package takes about 300 KB of a binary.

## [0.4.0] - 2026-12-15

List formatting and week data.

### Added

- Add the package `list`, whose `list.And`, `list.Or` and `list.Unit` join items by the list patterns of CLDR, such as Anna, Ben, and Carl in en, in the widths `list.Wide`, `list.Short` and `list.Narrow`. As in ICU, Spanish y and o become e and u before /i/ and /o/ sounds, as in Pedro e Inés, and Hebrew ו takes a hyphen before items that don't start with a Hebrew letter. `list.Format.Append` doesn't allocate, and the package takes about 17 KB of a binary.
- Add `datetime.FirstDayOf`, `datetime.MinDaysOf` and `datetime.IsWeekend`, which return the week data of the region of a locale as ICU does, such as weeks from Sunday in en-US and the weekend of Friday and Saturday in he, and honor the keywords fw and rg, and `datetime.WeekOf`, which numbers weeks by it, such as week 53 of 2026 for January 1, 2027 in de. They don't allocate, and the data takes under 1 KB of a binary.

## [0.3.1] - 2026-12-12

Faster locales and plural rules, smaller tags and no work at init.

### Changed

- Speed up package `locale` by 42% (geomean) and `plural.LocaleFuncs` by up to 81%, and shrink `locale.Tag` from 80 to 24 bytes.
- Remove the work at init, which took 15-26 µs and 47 allocations.

## [0.3.0] - 2026-12-09

Skeleton validation, rule set checks and faster skeletons.

### Added

- Add `number.ValidateSkeleton`, `unit.ValidateSkeleton` and `datetime.ValidateSkeleton`, which check a skeleton without making a format, and `SkeletonValidityError` in each package, which does so without allocating, such as in 27 ns for yMMMd.
- Add `number.ErrSyntax`, `number.ErrUnsupported`, `datetime.ErrSyntax` and `datetime.ErrUnsupported`, which the errors of `number.Skeleton`, `unit.Skeleton` and `datetime.Skeleton` wrap, to tell invalid skeletons, such as y-M, from unsupported ones, such as yQQQ.
- Add `ordinal.HasRuleSet`, `spellout.HasRuleSet` and `spellout.HasDurationRuleSet`, which report whether a locale has a rule set, such as %digits-ordinal-feminine in fr, without allocating.

### Changed

- Speed up `number.Skeleton` by up to 61% and cut its allocations by up to 95%, such as from 89 to 11 for compact-short in de-CH.
- Speed up `unit.Skeleton` by up to 40% and cut its allocations by up to 78%, such as from 25 to 6 for unit/meter usage/road in en-US.
- Cut the allocations of `datetime.Skeleton` from 4-6 to 0 for skeletons such as yMMMd, jm and Hms in en, and from 22 to 4 for GyMMMEdhmsSSSvvvv.

### Fixed

- Quote a character outside ASCII whole in the errors of `datetime.Skeleton`, such as 'é', which was quoted as 'Ã'.

## [0.2.0] - 2026-12-08

Unit conversion and preferences, numbers in words, time zone names, ranges, grammatical cases and region data.

### Added

- Add `unit.Convert`, which converts amounts between units, such as 100 °C to 212 °F, and `unit.Unit.ConvertibleTo`, which reports whether it can.
- Support usage in `unit.Skeleton`, which formats amounts in the units that the locale prefers, such as 5 ft, 11 in for 1.8 m with usage/person-height in en-US, as ICU does.
- Add `display.Namer.Region` and `display.Namer.Script`, which name regions and scripts, such as Switzerland for CH, and Simplified Han for Hans, as CLDR names scripts on their own.
- Add `currency.ForRegion` and `currency.ForLocale`, which return the currency of a region or locale at a time, such as CHF for de-CH, and `currency.Uses`, which lists the currencies that a region uses or used, such as EUR and DEM for DE.
- Add `locale.RegionContains`, which reports whether a region contains another, as Latin America (419) contains Mexico, and `locale.Subregions`, which iterates over the regions that a region contains directly, such as the countries of Western Europe (155).
- Add `unit.SystemOf`, `unit.TemperatureSystemOf` and `unit.PaperSizeOf`, which return the measurement systems and paper size of a locale, such as the UK system and A4 for en-GB, and honor the keyword ms.
- Add the package `quote`, whose `quote.MarksOf` returns the quotation marks of a locale, such as „ and “ in de, and ‚ and ‘ for quotations within quotations.
- Add `unit.Format.WithCase`, which puts long unit names in a grammatical `unit.Case`, such as 5 Kilometern in the dative in de, and `unit.Format.Gender`, which returns the `unit.Gender` of a unit, such as feminine for hours in de, as ICU does. The data of `unit` grows from about 1.6 MB to 2 MB of a binary.
- Add `number.Format.FormatRange` and `unit.Format.FormatRange`, which format ranges as ICU does, such as 3–5, $3.00 – $5.00, ~5 and 1–3 days, with `AppendRange` variants, and `number.Format.RangePattern`.
- Add the package `datetime/zonenames`, whose import makes the zone fields z and v of `datetime` formats write zone names as ICU does, such as Pacific Standard Time and PT for America/Los_Angeles in en, instead of GMT-08:00. The names take about 3 MB of a binary.
- Add the package `spellout`, whose `spellout.New` formats numbers in words by the spellout rules of a locale, such as one thousand two hundred thirty-four, and `spellout.WithRuleSet` by another of its rule sets, such as twenty-second with spellout-ordinal and nineteen ninety-nine with spellout-numbering-year, as ICU does. `spellout.Duration` formats seconds, such as 1:01:01, and `spellout.DurationWithRuleSet` by another duration rule set, such as 1 hour, 1 minute, 1 second with with-words. `spellout.RuleSets` and `spellout.DurationRuleSets` list the rule sets of a locale. The rules take about 700 KB of a binary.

### Fixed

- Fix the long and narrow names of `unit.Dot`, `unit.DotPerCentimeter`, `unit.DotPerInch` and `unit.Foodcalorie` in locales that lack them, which now take their short names as in CLDR and ICU, such as 5 px in ak instead of 5 pixels.
- Put the denominator of units per another in the accusative in de with `unit.Long` when it has no per unit pattern, as ICU does, such as 5 Liter pro metrische Pint instead of 5 Liter pro metrisches Pint.

## [0.1.0] - 2026-12-07

First release, with locale data generated from CLDR 49.

### Added

- Add the packages `collate`, `currency`, `datetime`, `display`, `locale`, `number`, `ordinal`, `plural` and `unit`, generated from CLDR 49.

[Unreleased]: https://github.com/romshark/cldr/compare/v0.6.3...HEAD
[0.6.3]: https://github.com/romshark/cldr/compare/v0.6.2...v0.6.3
[0.6.2]: https://github.com/romshark/cldr/compare/v0.6.1...v0.6.2
[0.6.1]: https://github.com/romshark/cldr/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/romshark/cldr/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/romshark/cldr/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/romshark/cldr/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/romshark/cldr/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/romshark/cldr/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/romshark/cldr/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/romshark/cldr/commits/v0.1.0
