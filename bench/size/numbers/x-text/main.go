// Command x-text writes numbers with x/text. See package size.
package main

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"

	"golang.org/x/text/currency"
	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"

	"github.com/romshark/cldr/bench/size"
)

func main() {
	if len(os.Args) != 3 || !slices.Contains(size.Locales[:], os.Args[1]) {
		fmt.Fprintln(os.Stderr, "usage: x-text locale number")
		os.Exit(2)
	}
	x, err := strconv.ParseFloat(os.Args[2], 64)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	tag := language.MustParse(os.Args[1])
	p := message.NewPrinter(tag)
	fmt.Println(p.Sprint(number.Decimal(x, number.Scale(2))))
	fmt.Println(p.Sprint(number.Percent(x)))
	fmt.Println(p.Sprint(currency.Symbol(currency.EUR.Amount(x))))
	n := int(math.Abs(x))
	fmt.Println(
		plural.Cardinal.MatchPlural(tag, n, 0, 0, 0, 0),
		plural.Ordinal.MatchPlural(tag, n, 0, 0, 0, 0))
}
