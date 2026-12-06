package plural_test

import (
	"fmt"

	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

func ExampleLocaleFuncs() {
	cardinal, _ := plural.LocaleFuncs(locale.MustParse("ru"))
	for _, s := range []string{"1", "2", "5", "21", "1.5"} {
		o, _ := plural.ParseOperands(s)
		fmt.Println(s, cardinal(o))
	}
	// Output:
	// 1 one
	// 2 few
	// 5 many
	// 21 one
	// 1.5 other
}

func ExampleLocaleFuncs_ordinal() {
	_, ordinal := plural.LocaleFuncs(locale.MustParse("en"))
	suffix := map[string]string{
		plural.One: "st", plural.Two: "nd", plural.Few: "rd", plural.Other: "th",
	}
	for _, i := range []uint64{1, 2, 3, 4, 11, 21} {
		fmt.Printf("%d%s\n", i, suffix[ordinal(plural.Operands{I: i})])
	}
	// Output:
	// 1st
	// 2nd
	// 3rd
	// 4th
	// 11th
	// 21st
}

func ExampleLocaleRangeFunc() {
	// A range that ends in 1 takes the plural in English, the singular in German.
	hours := map[string]map[string]string{
		"en": {plural.One: "hour", plural.Other: "hours"},
		"de": {plural.One: "Stunde", plural.Other: "Stunden"},
	}
	for _, id := range []string{"en", "de"} {
		tag := locale.MustParse(id)
		cardinal, _ := plural.LocaleFuncs(tag)
		selectRange := plural.LocaleRangeFunc(tag)
		f := number.Decimal(tag)
		for _, r := range [][2]float64{{0.5, 1}, {1, 2}} {
			start, startOperands := f.Format(r[0])
			end, endOperands := f.Format(r[1])
			category := selectRange(cardinal(startOperands), cardinal(endOperands))
			fmt.Printf("%s-%s %s\n", start, end, hours[id][category])
		}
	}
	// Output:
	// 0.5-1 hours
	// 1-2 hours
	// 0,5-1 Stunde
	// 1-2 Stunden
}

func ExampleLocaleCategories() {
	cardinal, ordinal := plural.LocaleCategories(locale.MustParse("en"))
	fmt.Printf("%+v\n%+v\n", cardinal, ordinal)
	// Output:
	// {Zero:false One:true Two:false Few:false Many:false Other:true}
	// {Zero:false One:true Two:true Few:true Many:false Other:true}
}

func ExampleParseOperands() {
	for _, s := range []string{"1", "-1.50", "1.2c6", "1."} {
		o, err := plural.ParseOperands(s)
		if err != nil {
			fmt.Println("ERR:", err)
			continue
		}
		fmt.Printf("%s %+v\n", s, o)
	}
	// Output:
	// 1 {I:1 V:0 F:0 T:0 C:0}
	// -1.50 {I:1 V:2 F:50 T:5 C:0}
	// 1.2c6 {I:1200000 V:0 F:0 T:0 C:6}
	// ERR: plural: parsing "1.": invalid syntax
}
