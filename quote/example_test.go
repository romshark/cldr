package quote_test

import (
	"fmt"

	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/quote"
)

func ExampleMarksOf() {
	for _, tag := range []string{"en", "de", "fr", "fr-CH", "ja", "zh-Hant-TW", "he"} {
		m := quote.MarksOf(locale.MustParse(tag))
		fmt.Printf("%s %s %s %s %s\n", tag, m.Start, m.End, m.AltStart, m.AltEnd)
	}
	// Output:
	// en “ ” ‘ ’
	// de „ “ ‚ ‘
	// fr « » « »
	// fr-CH « » ‹ ›
	// ja 「 」 『 』
	// zh-Hant-TW 「 」 『 』
	// he ” ” ’ ’
}

func ExampleMarks_Quote() {
	for _, tag := range []string{"en", "de", "fr", "ja"} {
		fmt.Println(quote.MarksOf(locale.MustParse(tag)).Quote("Hello"))
	}
	// Output:
	// “Hello”
	// „Hello“
	// «Hello»
	// 「Hello」
}

func ExampleMarks_Alternate() {
	m := quote.MarksOf(locale.MustParse("de"))
	s := m.Quote("Ja")
	s = m.Alternate().Quote("Sie sagte " + s)
	s = m.Quote("Er sagte " + s)
	fmt.Println(s)
	// Output:
	// „Er sagte ‚Sie sagte „Ja“‘“
}
