package currency_test

import (
	"fmt"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/locale"
)

func ExampleParse() {
	c, err := currency.Parse("eur")
	fmt.Println(c, err)

	_, err = currency.Parse("EURO")
	fmt.Println("ERR:", err)
	// Output:
	// EUR <nil>
	// ERR: currency: parsing "EURO": invalid syntax
}

func ExampleCode_Digits() {
	fmt.Println(currency.USD.Digits(), currency.JPY.Digits(), currency.BHD.Digits())
	// Output: 2 0 3
}

func ExampleCode_Symbol() {
	for _, tag := range []string{"en", "en-CA", "fr", "ja"} {
		l := locale.MustParse(tag)
		fmt.Println(tag, currency.USD.Symbol(l), currency.USD.NarrowSymbol(l))
	}
	// Output:
	// en $ $
	// en-CA US$ $
	// fr $US $
	// ja $ $
}
