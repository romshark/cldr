<a href="https://pkg.go.dev/github.com/romshark/cldr">
    <img src="https://godoc.org/github.com/romshark/cldr?status.svg" alt="GoDoc">
</a>
<a href='https://coveralls.io/github/romshark/cldr?branch=main'>
    <img src='https://coveralls.io/repos/github/romshark/cldr/badge.svg?branch=main&service=github' alt='Coverage Status' />
</a>

# cldr

This Go module provides locale data generated from the
[Unicode CLDR](https://cldr.unicode.org/), version 49 (October 22, 2026).

| Package | Provides |
|:-|:-|
| [locale](https://pkg.go.dev/github.com/romshark/cldr/locale) | The [Unicode locale identifiers](https://www.unicode.org/reports/tr35/#Unicode_locale_identifier): parsing of BCP 47 language tags and Unicode CLDR locale identifiers into canonical tags, with the aliases of CLDR replaced, validation of their subtags against the data of CLDR, their [parent locales](https://www.unicode.org/reports/tr35/#Parent_Locales) and [likely subtags](https://www.unicode.org/reports/tr35/#Likely_Subtags), and [language matching](https://www.unicode.org/reports/tr35/#LanguageMatching), such as for HTTP Accept-Language headers. |
| [plural](https://pkg.go.dev/github.com/romshark/cldr/plural) | The [plural rules](https://www.unicode.org/reports/tr35/tr35-numbers.html#Language_Plural_Rules): the plural categories of a locale and the category of a number. |

The module has no dependencies.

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

m := locale.NewMatcher(locale.MustParse("en"), locale.MustParse("es-419"))
i, _, conf := m.Match(locale.ParseAcceptLanguage("es-AR, en;q=0.8")...)
fmt.Println(i, conf) // 1 High: es-419 matches es-AR closely

cardinal, ordinal := plural.LocaleFuncs(locale.MustParse("en"))

fmt.Println(cardinal(plural.Operands{I: 1})) // one
fmt.Println(ordinal(plural.Operands{I: 2}))  // two

o, _ := plural.ParseOperands("1.0")
fmt.Println(cardinal(o)) // other
```

## Updating CLDR

The generators under [internal/cmd](internal/cmd) embed the CLDR data
they generate code from. See
[genlocale](internal/cmd/genlocale/doc.go) for updating the data of locale identifiers and
[genplural](internal/cmd/genplural/doc.go) for updating the plural rules.
