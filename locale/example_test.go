package locale_test

import (
	"fmt"

	"github.com/romshark/cldr/locale"
)

func ExampleParse() {
	for _, s := range []string{"en_US", "iw-FX", "zh-cmn-TW", "root", "en-"} {
		tag, err := locale.Parse(s)
		if err != nil {
			fmt.Println("ERR:", err)
			continue
		}
		fmt.Println(s, tag)
	}
	// Output:
	// en_US en-US
	// iw-FX he-FR
	// zh-cmn-TW zh-TW
	// root und
	// ERR: locale: parsing "en-": invalid syntax: subtag ""
}

func ExampleTag_Validate() {
	fmt.Println(locale.MustParse("en-US").Validate())
	fmt.Println(locale.MustParse("en-YY").Validate())
	// Output:
	// <nil>
	// locale: validating "en-YY": invalid region "YY"
}

func ExampleTag_Maximize() {
	for _, s := range []string{"en", "zh-TW", "und-AF", "sr-ME"} {
		fmt.Println(s, locale.MustParse(s).Maximize())
	}
	// Output:
	// en en-Latn-US
	// zh-TW zh-Hant-TW
	// und-AF fa-Arab-AF
	// sr-ME sr-Latn-ME
}

func ExampleTag_Minimize() {
	for _, s := range []string{"en-Latn-US", "zh-Hant-TW", "zh-Hans-CN", "sr-Latn-ME"} {
		fmt.Println(s, locale.MustParse(s).Minimize())
	}
	// Output:
	// en-Latn-US en
	// zh-Hant-TW zh-TW
	// zh-Hans-CN zh
	// sr-Latn-ME sr-ME
}

func ExampleTag_Parent() {
	for t := locale.MustParse("es-MX"); t != locale.Root; t = t.Parent() {
		fmt.Println(t)
	}
	// Output:
	// es-MX
	// es-419
	// es
}

func ExampleTag_Direction() {
	for _, s := range []string{"en", "ar", "pa", "pa-PK"} {
		fmt.Printf("<p lang=%q dir=%q>\n", s, locale.MustParse(s).Direction())
	}
	// Output:
	// <p lang="en" dir="ltr">
	// <p lang="ar" dir="rtl">
	// <p lang="pa" dir="ltr">
	// <p lang="pa-PK" dir="rtl">
}

func ExampleParseAcceptLanguage() {
	fmt.Println(locale.ParseAcceptLanguage("fr;q=0.9, fr-CH, en;q=0.8, *;q=0.5, de;q=0"))
	// Output:
	// [fr-CH fr en]
}

func ExampleMatcher_Match() {
	supported := []locale.Tag{
		locale.MustParse("en"),
		locale.MustParse("es-419"),
		locale.MustParse("pt-PT"),
	}
	m := locale.NewMatcher(supported...)
	for _, header := range []string{"es-AR, en;q=0.8", "pt-BR", "fr"} {
		i, _, conf := m.Match(locale.ParseAcceptLanguage(header)...)
		fmt.Printf("%s: %s %s\n", header, supported[i], conf)
	}
	// Output:
	// es-AR, en;q=0.8: es-419 High
	// pt-BR: pt-PT High
	// fr: en No
}
