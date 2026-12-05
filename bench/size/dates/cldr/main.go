// Command cldr writes dates and times with cldr. See package size.
package main

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/romshark/cldr/bench/size"
	"github.com/romshark/cldr/datetime"
	"github.com/romshark/cldr/locale"
)

func main() {
	if len(os.Args) != 3 || !slices.Contains(size.Locales[:], os.Args[1]) {
		fmt.Fprintln(os.Stderr, "usage: cldr locale time")
		os.Exit(2)
	}
	t, err := time.Parse(time.RFC3339, os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	tag := locale.MustParse(os.Args[1])
	lengths := [...]datetime.Length{
		datetime.Full, datetime.Long, datetime.Medium, datetime.Short,
	}
	for _, format := range [...]func(locale.Tag, datetime.Length) datetime.Format{
		datetime.Date, datetime.Time,
	} {
		for _, l := range lengths {
			fmt.Println(format(tag, l).Format(t))
		}
	}
}
