package casing_test

import (
	"fmt"
	"time"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/datetime"
	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/spellout"
)

func Example() {
	fr := locale.MustParse("fr")
	t := time.Date(2026, time.June, 3, 0, 0, 0, 0, time.UTC)
	month, _ := datetime.Pattern(fr, "LLLL")
	contexts := []struct {
		name string
		c    casing.Context
	}{
		{"MidSentence", casing.MidSentence},
		{"SentenceStart", casing.SentenceStart},
		{"Menu", casing.Menu},
		{"StandAlone", casing.StandAlone},
	}
	for _, c := range contexts {
		fmt.Printf("%-13s %-8s %-4s %s\n", c.name, display.In(fr).For(c.c).Name(fr),
			month.For(c.c).Format(t), spellout.New(fr).For(c.c).Format(22))
	}
	// Output:
	// MidSentence   français juin vingt-deux
	// SentenceStart Français Juin Vingt-deux
	// Menu          Français juin vingt-deux
	// StandAlone    français Juin vingt-deux
}
