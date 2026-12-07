// Package locale implements the [Unicode locale identifiers] of [CLDR 49],
// such as en-US, sr-Latn or de-u-co-phonebk.
//
// [Parse] reads a [BCP 47] language tag, such as zh-cmn-TW,
// or a [Unicode CLDR locale identifier], such as pt_PT or root,
// and returns a [Tag] in canonical form according to [Annex C] of TR35.
// The [canonical form] replaces aliases with the subtags that CLDR prefers:
//
//	// iw and FX are the deprecated codes of Hebrew and Metropolitan France.
//	locale.MustParse("iw-FX") // he-FR
//
//	// imperial is the old-syntax name of the UK measurement system.
//	locale.MustParse("en-u-ms-imperial") // en-u-ms-uksystem
//
// Before that, Parse converts a Unicode CLDR locale identifier to the syntax
// of BCP 47, which TR35 calls a conversion:
//
//	// root is CLDR's identifier of the root locale.
//	locale.MustParse("root") // und
//
//	// en_US_POSIX is English (US) with the legacy variant POSIX.
//	locale.MustParse("en_US_POSIX") // en-US-u-va-posix
//
// Parse accepts xx-YY although no language xx or region YY exists, because it
// checks only that an identifier is well-formed. [Tag.Validate] checks that
// its subtags are valid, according to TR35 and the data of CLDR.
// Parse doesn't add likely subtags, so en and en-Latn-US remain different tags.
// [Tag.Maximize] adds them and [Tag.Minimize] removes them:
//
//	locale.MustParse("zh-TW").Maximize()      // zh-Hant-TW
//	locale.MustParse("zh-Hant-TW").Minimize() // zh-TW
//
// [Tag.Parent] returns the locale from which a locale inherits data:
//
//	locale.MustParse("en-IN").Parent() // en-001
//
// [Tag.Direction] returns the direction in which a locale is written:
//
//	locale.MustParse("he").Direction() // RightToLeft
//
// A [Matcher] finds the supported locale that best matches desired ones,
// such as those of an HTTP header that [ParseAcceptLanguage] parses:
//
//	m := locale.NewMatcher(locale.MustParse("en"), locale.MustParse("es-419"))
//	m.Match(locale.ParseAcceptLanguage("es-AR, en;q=0.8")...) // 1 (es-419), 0, High
//
// [RegionContains] and [Subregions] tell which regions contain which,
// such as Latin America (419) and Western Europe (155):
//
//	locale.RegionContains("419", "MX")       // true
//	slices.Collect(locale.Subregions("155")) // [AT BE CH DE FR LI LU MC NL]
//
// [Unicode locale identifiers]: https://www.unicode.org/reports/tr35/#Unicode_locale_identifier
// [BCP 47]: https://www.rfc-editor.org/info/bcp47
// [Unicode CLDR locale identifier]: https://www.unicode.org/reports/tr35/#unicode_cldr_locale_id
// [Annex C]: https://www.unicode.org/reports/tr35/#LocaleId_Canonicalization
// [canonical form]: https://www.unicode.org/reports/tr35/#Canonical_Unicode_Locale_Identifiers
// [CLDR 49]: https://cldr.unicode.org/downloads/cldr-49
package locale
