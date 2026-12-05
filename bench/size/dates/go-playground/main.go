// Command go-playground writes dates and times with go-playground/locales.
// See package size.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/romshark/cldr/bench/size/internal/translator"
)

func main() {
	if len(os.Args) != 3 || translator.New(os.Args[1]) == nil {
		fmt.Fprintln(os.Stderr, "usage: go-playground locale time")
		os.Exit(2)
	}
	t, err := time.Parse(time.RFC3339, os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	tr := translator.New(os.Args[1])
	for _, format := range [...]func(time.Time) string{
		tr.FmtDateFull, tr.FmtDateLong, tr.FmtDateMedium, tr.FmtDateShort,
		tr.FmtTimeFull, tr.FmtTimeLong, tr.FmtTimeMedium, tr.FmtTimeShort,
	} {
		fmt.Println(format(t))
	}
}
