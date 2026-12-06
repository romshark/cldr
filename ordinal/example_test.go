package ordinal_test

import (
	"fmt"

	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/ordinal"
)

func ExampleNew() {
	for _, tag := range []string{"en", "fr", "de", "es", "sv", "zh", "bn"} {
		f := ordinal.New(locale.MustParse(tag))
		fmt.Print(tag)
		for _, x := range []int{1, 2, 3, 11, 22} {
			fmt.Print(" ", f.Format(x))
		}
		fmt.Println()
	}
	// Output:
	// en 1st 2nd 3rd 11th 22nd
	// fr 1er 2e 3e 11e 22e
	// de 1. 2. 3. 11. 22.
	// es 1.º 2.º 3.º 11.º 22.º
	// sv 1:a 2:a 3:e 11:e 22:a
	// zh 第1 第2 第3 第11 第22
	// bn ১ম ২য় ৩য় ১১তম ২২তম
}

func ExampleNewRuleSet() {
	fr := locale.MustParse("fr")
	for _, name := range []string{
		"%digits-ordinal-masculine",
		"%digits-ordinal-feminine",
		"%digits-ordinal-feminine-plural",
	} {
		f, err := ordinal.NewRuleSet(fr, name)
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Println(f.Format(1), f.Format(2))
	}
	_, err := ordinal.NewRuleSet(locale.MustParse("en"), "%digits-ordinal-feminine")
	fmt.Println(err)
	// Output:
	// 1er 2e
	// 1re 2e
	// 1res 2es
	// ordinal: unknown rule set "%digits-ordinal-feminine" in en
}

func ExampleFormat_Append() {
	f := ordinal.New(locale.MustParse("en"))
	b := f.Append([]byte("Finished "), 3)
	fmt.Println(string(b))
	// Output: Finished 3rd
}
