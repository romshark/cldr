// Command go-playground writes numbers with go-playground/locales.
// See package size.
package main

import (
	"fmt"
	"math"
	"os"
	"strconv"

	"github.com/go-playground/locales/currency"

	"github.com/romshark/cldr/bench/size/internal/translator"
)

func main() {
	if len(os.Args) != 3 || translator.New(os.Args[1]) == nil {
		fmt.Fprintln(os.Stderr, "usage: go-playground locale number")
		os.Exit(2)
	}
	x, err := strconv.ParseFloat(os.Args[2], 64)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	t := translator.New(os.Args[1])
	fmt.Println(t.FmtNumber(x, 2))
	// FmtPercent doesn't multiply by 100.
	fmt.Println(t.FmtPercent(x*100, 0))
	fmt.Println(t.FmtCurrency(x, 2, currency.EUR))
	n := math.Trunc(math.Abs(x))
	fmt.Println(t.CardinalPluralRule(n, 0), t.OrdinalPluralRule(n, 0))
}
