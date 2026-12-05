// Command cldr writes numbers with cldr. See package size.
package main

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"

	"github.com/romshark/cldr/bench/size"
	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

func main() {
	if len(os.Args) != 3 || !slices.Contains(size.Locales[:], os.Args[1]) {
		fmt.Fprintln(os.Stderr, "usage: cldr locale number")
		os.Exit(2)
	}
	x, err := strconv.ParseFloat(os.Args[2], 64)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	tag := locale.MustParse(os.Args[1])
	s, _ := number.Decimal(tag).WithFractionDigits(2, 2).Format(x)
	fmt.Println(s)
	s, _ = number.Percent(tag).Format(x)
	fmt.Println(s)
	s, _ = number.Currency(tag, currency.MustParse("EUR")).Format(x)
	fmt.Println(s)
	cardinal, ordinal := plural.LocaleFuncs(tag)
	o := plural.Operands{I: uint64(math.Abs(x))}
	fmt.Println(cardinal(o), ordinal(o))
}
