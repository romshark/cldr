package number_test

import (
	"fmt"

	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

func ExampleDecimal() {
	for _, tag := range []string{"en", "de", "de-CH", "es", "en-IN", "ar-EG"} {
		f := number.Decimal(locale.MustParse(tag))
		i, _ := f.Format(1234)
		x, _ := f.Format(1234567.891)
		fmt.Println(tag, i, x)
	}
	// Output:
	// en 1,234 1,234,567.891
	// de 1.234 1.234.567,891
	// de-CH 1'234 1'234'567.891
	// es 1234 1.234.567,891
	// en-IN 1,234 12,34,567.891
	// ar-EG ١٬٢٣٤ ١٬٢٣٤٬٥٦٧٫٨٩١
}

func ExamplePercent() {
	for _, tag := range []string{"en", "tr", "en-IN"} {
		f := number.Percent(locale.MustParse(tag))
		x, _ := f.Format(0.256)
		y, _ := f.Format(-12345.67)
		fmt.Println(tag, x, y)
	}
	// Output:
	// en 26% -1,234,567%
	// tr %26 -%1.234.567
	// en-IN 26% -12,34,567%
}

func ExampleFormat_WithFractionDigits() {
	f := number.Decimal(locale.MustParse("en")).WithFractionDigits(2, 2)
	for _, x := range []float64{1.5, 1.005, 1.015, 1234.5678} {
		s, _ := f.Format(x)
		fmt.Println(s)
	}
	// Output:
	// 1.50
	// 1.00
	// 1.02
	// 1,234.57
}

func ExampleFormat_Format() {
	type celsius float64
	f := number.Decimal(locale.MustParse("en")).WithFractionDigits(0, 9)
	i, _ := f.Format(uint8(255))
	c, _ := f.Format(celsius(-1.5))
	x, _ := f.Format(float32(0.1))
	y, _ := f.Format(float64(float32(0.1)))
	fmt.Println(i, c, x, y)
	// Output: 255 -1.5 0.1 0.100000001
}

func ExampleFormat_Append() {
	en := locale.MustParse("en")
	cardinal, _ := plural.LocaleFuncs(en)
	f := number.Decimal(en)
	var b []byte
	for _, x := range []float64{1.0004, 1.5} {
		var o plural.Operands
		b, o = f.Append(b[:0], x)
		fmt.Printf("%s: %s\n", b, cardinal(o))
	}
	// Output:
	// 1: one
	// 1.5: other
}
