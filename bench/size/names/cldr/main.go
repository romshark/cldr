// Command cldr names tags with cldr. See package size.
package main

import (
	"fmt"
	"os"
	"slices"

	"github.com/romshark/cldr/bench/size"
	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/locale"
)

func main() {
	if len(os.Args) != 3 || !slices.Contains(size.Locales[:], os.Args[1]) {
		fmt.Fprintln(os.Stderr, "usage: cldr locale tag")
		os.Exit(2)
	}
	tag, err := locale.Parse(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Println(display.In(locale.MustParse(os.Args[1])).Name(tag))
}
