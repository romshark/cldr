// Command x-text sorts words with x/text. See package size.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/romshark/cldr/bench/size"
)

func main() {
	if len(os.Args) != 3 || !slices.Contains(size.Locales[:], os.Args[1]) {
		fmt.Fprintln(os.Stderr, "usage: x-text locale words")
		os.Exit(2)
	}
	c := collate.New(language.MustParse(os.Args[1]))
	words := strings.Fields(os.Args[2])
	slices.SortFunc(words, c.CompareString)
	fmt.Println(strings.Join(words, " "))
}
