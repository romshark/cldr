// Command cldr matches Accept-Language headers with cldr. See package size.
package main

import (
	"fmt"
	"os"

	"github.com/romshark/cldr/bench/size"
	"github.com/romshark/cldr/locale"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: cldr header")
		os.Exit(2)
	}
	supported := make([]locale.Tag, len(size.Locales))
	for i, l := range size.Locales {
		supported[i] = locale.MustParse(l)
	}
	m := locale.NewMatcher(supported...)
	i, _, conf := m.Match(locale.ParseAcceptLanguage(os.Args[1])...)
	if conf == locale.No {
		fmt.Fprintln(os.Stderr, "no match")
		os.Exit(1)
	}
	fmt.Println(size.Locales[i], conf)
}
