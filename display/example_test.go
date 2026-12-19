package display_test

import (
	"fmt"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/locale"
)

func ExampleNamer_Name() {
	en := display.In(locale.MustParse("en"))
	de := display.In(locale.MustParse("de"))
	for _, tag := range []string{"de", "de-CH", "fr-BE", "pt-BR", "en-MM", "xyz"} {
		l := locale.MustParse(tag)
		fmt.Printf("%s %q %q\n", tag, en.Name(l), de.Name(l))
	}
	// Output:
	// de "German" "Deutsch"
	// de-CH "Swiss High German" "Schweizer Hochdeutsch"
	// fr-BE "French (Belgium)" "Französisch (Belgien)"
	// pt-BR "Brazilian Portuguese" "Portugiesisch (Brasilien)"
	// en-MM "English (Myanmar [Burma])" "Englisch (Myanmar)"
	// xyz "" ""
}

func ExampleNamer_Region() {
	en := display.In(locale.MustParse("en"))
	de := display.In(locale.MustParse("de"))
	for _, code := range []string{"CH", "419", "MM", "BU", "XY"} {
		fmt.Printf("%s %q %q\n", code, en.Region(code), de.Region(code))
	}
	// Output:
	// CH "Switzerland" "Schweiz"
	// 419 "Latin America" "Lateinamerika"
	// MM "Myanmar (Burma)" "Myanmar"
	// BU "Myanmar (Burma)" "Myanmar"
	// XY "" ""
}

func ExampleNamer_Script() {
	en := display.In(locale.MustParse("en"))
	de := display.In(locale.MustParse("de"))
	for _, code := range []string{"Latn", "Cyrl", "Hans", "Xyzw"} {
		fmt.Printf("%s %q %q\n", code, en.Script(code), de.Script(code))
	}
	// Output:
	// Latn "Latin" "Lateinisch"
	// Cyrl "Cyrillic" "Kyrillisch"
	// Hans "Simplified Han" "Vereinfachtes Chinesisch"
	// Xyzw "" ""
}

func ExampleSelf() {
	for _, tag := range []string{"de", "fr-CA", "ja", "ru", "sr-Latn"} {
		fmt.Println(tag, display.Self(locale.MustParse(tag)))
	}
	// Output:
	// de Deutsch
	// fr-CA français canadien
	// ja 日本語
	// ru русский
	// sr-Latn srpski (latinica)
}

func ExampleNamer_For() {
	de := locale.MustParse("de")
	for _, tag := range []string{"en", "fr", "pl", "ru"} {
		n := display.In(locale.MustParse(tag))
		fmt.Printf("%s %q %q\n", tag, n.Name(de), n.For(casing.Menu).Name(de))
	}
	// Output:
	// en "German" "German"
	// fr "allemand" "Allemand"
	// pl "niemiecki" "niemiecki"
	// ru "немецкий" "Немецкий"
}
