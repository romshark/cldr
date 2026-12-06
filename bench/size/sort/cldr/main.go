// Command cldr sorts words with cldr. See package size.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/romshark/cldr/bench/size"
	"github.com/romshark/cldr/collate"
	"github.com/romshark/cldr/locale"
)

func main() {
	if len(os.Args) != 3 || !slices.Contains(size.Locales[:], os.Args[1]) {
		fmt.Fprintln(os.Stderr, "usage: cldr locale words")
		os.Exit(2)
	}
	c := collate.New(locale.MustParse(os.Args[1]))
	words := strings.Fields(os.Args[2])
	slices.SortFunc(words, c.Compare)
	fmt.Println(strings.Join(words, " "))
}
