package spellout_test

import (
	"fmt"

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
	fmt.Println(o.Format(22))
	y, _ := spellout.WithRuleSet(en, "spellout-numbering-year")
	fmt.Println(y.Format(1999))
	f, _ := spellout.WithRuleSet(locale.MustParse("de"), "spellout-cardinal-feminine")
	fmt.Println(f.Format(1))
	_, err := spellout.WithRuleSet(en, "spellout-cardinal-feminine")
	fmt.Println(err)
	// Output:
	// twenty-second
	// nineteen ninety-nine
	// eine
	// spellout: en has no rule set "spellout-cardinal-feminine"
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
	fmt.Println(d.Format(5))
	fmt.Println(d.Format(62))
	fmt.Println(d.Format(3661))
	// Output:
	// 5 sec.
	// 1:02
	// 1:01:01
}

func ExampleFormat_Append() {
	f := spellout.New(locale.MustParse("en"))
	b := f.Append([]byte("Answer: "), 42)
	fmt.Println(string(b))
	// Output: Answer: forty-two
}
