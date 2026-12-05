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
| [number](https://pkg.go.dev/github.com/romshark/cldr/number) | The decimal and percent [number formats](https://www.unicode.org/reports/tr35/tr35-numbers.html#Number_Formats) of locales, with their symbols, digits and grouping, and the plural operands of the numbers they write. |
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

s, _ := number.Decimal(locale.MustParse("de")).Format(1234567.891)
fmt.Println(s) // 1.234.567,891

s, _ = number.Percent(locale.MustParse("tr")).Format(0.25)
fmt.Println(s) // %25

// The operands of the number as written select its plural category.
s, o = number.Decimal(locale.MustParse("en")).WithFractionDigits(1, 1).Format(1)
fmt.Println(s, cardinal(o)) // 1.0 other
```

## Performance

cldr aims for high performance and zero allocations. Convenient functions have
non-allocating counterparts, such as `locale.ParseTag` for `locale.Parse`
and `number.Format.Append` for `number.Format.Format`.

Compared with [x/text](https://pkg.go.dev/golang.org/x/text)
and [go-playground/locales](https://github.com/go-playground/locales)
on an Apple M4 Pro with Go 1.27.4:

| Operation | x/text | go-playground | cldr |
|:-|-:|-:|-:|
| Parse `en-US` | 151 ns, 3 allocs | | 54 ns, 0 allocs |
| Parse an Accept-Language header of 5 languages | 984 ns, 23 allocs | | 280 ns, 1 alloc |
| Cardinal plural category of 11 in Arabic | 9.2 ns, 0 allocs | 3.1 ns, 0 allocs | 1.8 ns, 0 allocs |
| Format 1234567.891 in German with 2 fraction digits | 269 ns, 12 allocs | 44 ns, 2 allocs | 50 ns, 1 alloc |

See [bench](bench/bench_test.go) for the benchmarks.

## Updating CLDR

The generators under [internal/cmd](internal/cmd) embed the CLDR data
they generate code from. See
[genlocale](internal/cmd/genlocale/doc.go) for updating the data of locale identifiers,
[genplural](internal/cmd/genplural/doc.go) for the plural rules and
[gennumber](internal/cmd/gennumber/doc.go) for the number formats.
