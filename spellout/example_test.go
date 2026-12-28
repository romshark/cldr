package spellout_test

import (
	"fmt"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/spellout"
)

func ExampleNew() {
	for _, tag := range []string{"en", "fr", "pt", "es", "ru", "ja"} {
		f := spellout.New(locale.MustParse(tag))
		fmt.Printf("%s: %s; %s\n", tag, f.Format(1234), f.FormatFloat(3.5))
	}
	// Output:
	// en: one thousand two hundred thirty-four; three point five
	// fr: mille deux cent trente-quatre; trois virgule cinq
	// pt: mil duzentos e trinta e quatro; três vírgula cinco
	// es: mil doscientos treinta y cuatro; tres coma cinco
	// ru: одна тысяча двести тридцать четыре; три целых пять десятых
	// ja: 千二百三十四; 三・五
}

func ExampleWithRuleSet() {
	en := locale.MustParse("en")
	o, _ := spellout.WithRuleSet(en, "spellout-ordinal")
	fmt.Println("22 as an ordinal:", o.Format(22))
	y, _ := spellout.WithRuleSet(en, "spellout-numbering-year")
	fmt.Println("1999 as a year:", y.Format(1999))
	f, _ := spellout.WithRuleSet(locale.MustParse("de"), "spellout-cardinal-feminine")
	fmt.Println("1 in German feminine:", f.Format(1))
	_, err := spellout.WithRuleSet(en, "spellout-cardinal-feminine")
	fmt.Println("error:", err)
	// Output:
	// 22 as an ordinal: twenty-second
	// 1999 as a year: nineteen ninety-nine
	// 1 in German feminine: eine
	// error: spellout: en has no rule set "spellout-cardinal-feminine"
}

func ExampleRuleSets() {
	for _, name := range spellout.RuleSets(locale.MustParse("fr")) {
		fmt.Println(name)
	}
	// Output:
	// spellout-numbering
	// spellout-numbering-year
	// spellout-cardinal-masculine
	// spellout-cardinal-feminine
	// spellout-ordinal-masculine-plural
	// spellout-ordinal-masculine
	// spellout-ordinal-feminine-plural
	// spellout-ordinal-feminine
}

func ExampleDuration() {
	d := spellout.Duration(locale.MustParse("en"))
	for _, seconds := range []int{5, 62, 3661} {
		fmt.Printf("%d seconds: %s\n", seconds, d.Format(seconds))
	}
	// Output:
	// 5 seconds: 5 sec.
	// 62 seconds: 1:02
	// 3661 seconds: 1:01:01
}

func ExampleDurationWithRuleSet() {
	en := locale.MustParse("en")
	fmt.Println("rule sets:", spellout.DurationRuleSets(en))
	d, _ := spellout.DurationWithRuleSet(en, "with-words")
	for _, seconds := range []int{62, 3661} {
		fmt.Printf("%d seconds: %s\n", seconds, d.Format(seconds))
	}
	// Output:
	// rule sets: [duration with-words in-numerals]
	// 62 seconds: 1 minute, 2 seconds
	// 3661 seconds: 1 hour, 1 minute, 1 second
}

func ExampleFormat_Append() {
	f := spellout.New(locale.MustParse("en"))
	b := f.Append([]byte("Answer: "), 42)
	fmt.Println(string(b))
	// Output: Answer: forty-two
}

func ExampleFormat_For() {
	for _, tag := range []string{"en", "fr"} {
		f := spellout.New(locale.MustParse(tag))
		fmt.Printf("%s %q %q %q\n", tag, f.Format(22),
			f.For(casing.Menu).Format(22), f.For(casing.SentenceStart).Format(22))
	}
	// Output:
	// en "twenty-two" "Twenty-two" "Twenty-two"
	// fr "vingt-deux" "vingt-deux" "Vingt-deux"
}
