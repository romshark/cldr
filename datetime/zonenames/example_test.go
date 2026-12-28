package zonenames_test

import (
	"fmt"
	"time"

	"github.com/romshark/cldr/datetime"
	_ "github.com/romshark/cldr/datetime/zonenames"
	"github.com/romshark/cldr/locale"
)

func Example() {
	for _, zone := range []string{"America/Los_Angeles", "Europe/Berlin"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			panic(err)
		}
		t := time.Date(2026, time.December, 5, 15, 4, 5, 0, loc)
		for _, tag := range []string{"en", "de", "ja"} {
			l := locale.MustParse(tag)
			generic, err := datetime.Skeleton(l, "jmv")
			if err != nil {
				panic(err)
			}
			for _, f := range []datetime.Format{
				datetime.Time(l, datetime.Full), datetime.Time(l, datetime.Long), generic,
			} {
				fmt.Printf("%s %s %q\n", zone, tag, f.Format(t))
			}
		}
	}
	// Output:
	// America/Los_Angeles en "3:04:05\u202fPM Pacific Standard Time"
	// America/Los_Angeles en "3:04:05\u202fPM PST"
	// America/Los_Angeles en "3:04\u202fPM PT"
	// America/Los_Angeles de "15:04:05 Nordamerikanische Westküsten-Normalzeit"
	// America/Los_Angeles de "15:04:05 GMT-8"
	// America/Los_Angeles de "15:04 Los Angeles (Ortszeit)"
	// America/Los_Angeles ja "15時04分05秒 米国太平洋標準時"
	// America/Los_Angeles ja "15:04:05 GMT-8"
	// America/Los_Angeles ja "15:04 ロサンゼルス時間"
	// Europe/Berlin en "3:04:05\u202fPM Central European Standard Time"
	// Europe/Berlin en "3:04:05\u202fPM GMT+1"
	// Europe/Berlin en "3:04\u202fPM Germany Time"
	// Europe/Berlin de "15:04:05 Mitteleuropäische Normalzeit"
	// Europe/Berlin de "15:04:05 MEZ"
	// Europe/Berlin de "15:04 MEZ"
	// Europe/Berlin ja "15時04分05秒 中央ヨーロッパ標準時"
	// Europe/Berlin ja "15:04:05 GMT+1"
	// Europe/Berlin ja "15:04 ドイツ時間"
}

// The fields V write the IDs of zones, their exemplar cities and their generic
// location formats.
func Example_zoneIDs() {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		panic(err)
	}
	t := time.Date(2026, time.December, 5, 15, 4, 5, 0, loc)
	for _, tag := range []string{"en", "de", "ja"} {
		f, err := datetime.Pattern(locale.MustParse(tag), "V | VV | VVV | VVVV")
		if err != nil {
			panic(err)
		}
		fmt.Println(tag, f.Format(t))
	}
	// Output:
	// en inccu | Asia/Kolkata | Kolkata | India Time
	// de inccu | Asia/Kolkata | Kalkutta | Indien (Ortszeit)
	// ja inccu | Asia/Kolkata | コルカタ | インド時間
}
