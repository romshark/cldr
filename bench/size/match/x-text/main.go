// Command x-text matches Accept-Language headers with x/text. See package size.
package main

import (
	"fmt"
	"os"

	"golang.org/x/text/language"

	"github.com/romshark/cldr/bench/size"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: x-text header")
		os.Exit(2)
	}
	desired, _, err := language.ParseAcceptLanguage(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	supported := make([]language.Tag, len(size.Locales))
	for i, l := range size.Locales {
		supported[i] = language.MustParse(l)
	}
	_, i, conf := language.NewMatcher(supported).Match(desired...)
	if conf == language.No {
		fmt.Fprintln(os.Stderr, "no match")
		os.Exit(1)
	}
	fmt.Println(size.Locales[i], conf)
}
