# Benchmarks

These benchmarks compare cldr with [x/text](https://pkg.go.dev/golang.org/x/text)
and [go-playground/locales](https://github.com/go-playground/locales) where they
do the same, on an Apple M4 Pro with Go 1.27.4. An empty cell means the library
can't do it. Percentages compare with romshark/cldr: +100% means twice the time
or size. See [bench_test.go](bench_test.go) for how to run them.

| Operation | x/text | go-playground | romshark/cldr |
|:-|-:|-:|-:|
| Parse `en` | 126 ns (+142%), 3 allocs | | 52 ns, 0 allocs |
| Parse `en-US` | 160 ns (+196%), 3 allocs | | 54 ns, 0 allocs |
| Parse `pt-BR` | 155 ns (+182%), 3 allocs | | 55 ns, 0 allocs |
| Parse `es-419` | 198 ns (+200%), 5 allocs | | 66 ns, 0 allocs |
| Parse `zh-Hant-TW` | 183 ns (+69%), 3 allocs | | 108 ns, 0 allocs |
| Parse `en-us` | 161 ns (+144%), 3 allocs | | 66 ns, 0 allocs |
| Parse `en_US` | 157 ns (+191%), 3 allocs | | 54 ns, 0 allocs |
| Parse an Accept-Language header of 1 language | 149 ns (+303%), 6 allocs | | 37 ns, 0 allocs |
| Parse an Accept-Language header of 2 languages | 380 ns (+363%), 10 allocs | | 82 ns, 0 allocs |
| Parse an Accept-Language header of 5 languages | 964 ns (+363%), 23 allocs | | 208 ns, 0 allocs |
| Match `de` to 20 locales | 56 ns (+56%), 0 allocs | | 36 ns, 0 allocs |
| Match `de-CH` to 20 locales | 179 ns (+371%), 4 allocs | | 38 ns, 0 allocs |
| Match `es-419, es` to 20 locales | 103 ns (+34%), 0 allocs | | 77 ns, 0 allocs |
| Match `sv-SE, sv, en-US, en` to 20 locales | 209 ns (+132%), 4 allocs | | 90 ns, 0 allocs |
| Cardinal plural category of 1 in English | 4.2 ns (+133%), 0 allocs | 1.7 ns (-6%), 0 allocs | 1.8 ns, 0 allocs |
| Cardinal plural category of 0 in French | 3.5 ns (+106%), 0 allocs | 1.7 ns (±0%), 0 allocs | 1.7 ns, 0 allocs |
| Cardinal plural category of 22 in Russian | 7.0 ns (+289%), 0 allocs | 1.8 ns (±0%), 0 allocs | 1.8 ns, 0 allocs |
| Cardinal plural category of 25 in Polish | 9.2 ns (+441%), 0 allocs | 1.8 ns (+6%), 0 allocs | 1.7 ns, 0 allocs |
| Cardinal plural category of 11 in Arabic | 8.9 ns (+394%), 0 allocs | 3.0 ns (+67%), 0 allocs | 1.8 ns, 0 allocs |
| Ordinal plural category of 1 in French | 3.5 ns (+94%), 0 allocs | 1.7 ns (-6%), 0 allocs | 1.8 ns, 0 allocs |
| Ordinal plural category of 11 in Italian | 3.7 ns (+106%), 0 allocs | 1.7 ns (-6%), 0 allocs | 1.8 ns, 0 allocs |
| Ordinal plural category of 22 in English | 6.1 ns (+239%), 0 allocs | 7.0 ns (+289%), 0 allocs | 1.8 ns, 0 allocs |
| Ordinal plural category of 3 in Welsh | 7.2 ns (+324%), 0 allocs | 1.7 ns (±0%), 0 allocs | 1.7 ns, 0 allocs |
| Plural category of the range 0–1 in English | | 1.6 ns (-34%), 0 allocs | 2.5 ns, 0 allocs |
| Plural category of the range 0–1 in French | | 1.7 ns (-42%), 0 allocs | 2.9 ns, 0 allocs |
| Plural category of the range 2–5 in Russian | | 4.0 ns (+51%), 0 allocs | 2.7 ns, 0 allocs |
| Plural category of the range 0–1 in Arabic | | 6.4 ns (+83%), 0 allocs | 3.5 ns, 0 allocs |
| Format 1234567.891 in English with 2 fraction digits | 261 ns (+537%), 12 allocs | 42 ns (+2%), 2 allocs | 41 ns, 1 alloc |
| Format 1234567.891 in German with 2 fraction digits | 259 ns (+532%), 12 allocs | 42 ns (+2%), 2 allocs | 41 ns, 1 alloc |
| Format 1234567.891 in Indian English with 2 fraction digits | 264 ns (+544%), 12 allocs | 45 ns (+10%), 2 allocs | 41 ns, 1 alloc |
| Format 1234567.891 US dollars in English | 412 ns (+836%), 13 allocs | 44 ns (±0%), 2 allocs | 44 ns, 1 alloc |
| Format 1234567.891 euros in German | 416 ns (+824%), 13 allocs | 45 ns (±0%), 2 allocs | 45 ns, 1 alloc |
| Format a date in the full date format of German | | 36 ns (-8%), 1 alloc | 39 ns, 1 alloc |
| Format a date in the short date format of German | | 46 ns (+77%), 2 allocs | 26 ns, 1 alloc |
| Format a time in the full time format of German | | 44 ns (+29%), 1 alloc | 34 ns, 1 alloc |
| Format a time in the short time format of German | | 26 ns (+30%), 1 alloc | 20 ns, 1 alloc |
| Format a date in the full date format of Japanese | | 37 ns (-10%), 1 alloc | 41 ns, 1 alloc |
| Format a date in the short date format of Japanese | | 39 ns (+39%), 1 alloc | 28 ns, 1 alloc |
| Format a time in the full time format of Japanese | | 37 ns (-3%), 1 alloc | 38 ns, 1 alloc |
| Format a time in the short time format of Japanese | | 24 ns (+26%), 1 alloc | 19 ns, 1 alloc |
| Name `de` in English | 49 ns (+405%), 0 allocs | | 9.7 ns, 0 allocs |
| Name `de-CH` in English | 46 ns (+130%), 0 allocs | | 20 ns, 0 allocs |
| Name `fr-BE` in English | 155 ns (+177%), 3 allocs | | 56 ns, 1 alloc |
| Name `de` in itself | 62 ns (+158%), 0 allocs | | 24 ns, 0 allocs |
| Name `de-CH` in itself | 112 ns (+173%), 0 allocs | | 41 ns, 0 allocs |
| Compare `apple` and `Apple` in English | 221 ns (+179%), 2 allocs | | 79 ns, 0 allocs |
| Compare `Müller` and `Mueller` in German | 109 ns (+108%), 1 alloc | | 52 ns, 0 allocs |
| Compare `がっこう` and `カタカナ` in Japanese | 288 ns (+480%), 4 allocs | | 50 ns, 0 allocs |
| Compare `中文` and `漢字` in Chinese | 20 ns (-20%), 0 allocs | | 25 ns, 0 allocs |
| Compare `The quick brown fox jumps` and `…jumped` in English | 393 ns (+795%), 0 allocs | | 44 ns, 0 allocs |
| Sort key of `apple` in English | 135 ns (+63%), 1 alloc | | 83 ns, 0 allocs |
| Sort key of `Müller` in German | 201 ns (+92%), 2 allocs | | 105 ns, 0 allocs |
| Sort key of `がっこう` in Japanese | 299 ns (+222%), 4 allocs | | 93 ns, 0 allocs |
| Sort key of `中文` in Chinese | 36 ns (-30%), 0 allocs | | 51 ns, 0 allocs |
| Sort key of `The quick brown fox jumps` in English | 346 ns (+16%), 0 allocs | | 299 ns, 0 allocs |

The formats are looked up and the matchers and collators built before the timing:
`number.Currency` takes another 26 ns to look up the format and symbol,
`datetime.Date` and `datetime.Time` 10 ns, `locale.NewMatcher` 19 µs for the
20 locales, as long as x/text, and `collate.New` 120 ns, where x/text takes 620 ns
and 2 allocs.
The times of ranges include selecting the categories of the start and end,
which go-playground skips in English, where every range is other.
x/text puts the currency symbol first in every locale, as in € 1.234.567,89.
In UTC, go-playground writes 15:04:05 UTC in every locale, where cldr writes
15:04:05 Koordinierte Weltzeit in German.

## Binary size

Each program of [size](size) does one task in 20 common locales with each library
that can:

| Program | x/text | go-playground | romshark/cldr |
|:-|-:|-:|-:|
| Format numbers, percentages and euros, and select plural categories | 3.07 MB (+3%) | 2.97 MB (-1%) | 2.99 MB |
| Format dates and times in their 4 lengths | | 3.15 MB (+5%) | 2.99 MB |
| Name locales | 5.10 MB (±0%) | | 5.12 MB |
| Match Accept-Language headers | 2.77 MB (-2%) | | 2.83 MB |
| Sort words | 4.27 MB (-12%) | | 4.85 MB |

Go's runtime and fmt take about 2.4 MB of each. go-playground links only the 20
locales, which need a package each. x/text has 261 locales from CLDR 32,
and cldr 657 from CLDR 49.
