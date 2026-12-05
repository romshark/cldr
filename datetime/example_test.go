package datetime_test

import (
	"fmt"
	"time"

	"github.com/romshark/cldr/datetime"
	"github.com/romshark/cldr/locale"
)

func ExampleDate() {
	t := time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
	for _, tag := range []string{"en", "en-GB", "de", "ja", "ar-EG"} {
		l := locale.MustParse(tag)
		fmt.Printf("%s %q %q\n", tag,
			datetime.Date(l, datetime.Full).Format(t),
			datetime.Date(l, datetime.Short).Format(t))
	}
	// Output:
	// en "Saturday, December 5, 2026" "12/5/26"
	// en-GB "Saturday, 5 December 2026" "05/12/2026"
	// de "Samstag, 5. Dezember 2026" "05.12.26"
	// ja "2026年12月5日土曜日" "2026/12/05"
	// ar-EG "السبت، ٥ ديسمبر ٢٠٢٦" "٥\u200f/١٢\u200f/٢٠٢٦"
}

func ExampleTime() {
	t := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("", -8*3600))
	for _, tag := range []string{"en", "de", "fr", "zh-Hant"} {
		l := locale.MustParse(tag)
		fmt.Printf("%s %q %q\n", tag,
			datetime.Time(l, datetime.Full).Format(t),
			datetime.Time(l, datetime.Short).Format(t))
	}
	// Output:
	// en "3:04:05\u202fPM GMT-08:00" "3:04\u202fPM"
	// de "15:04:05 GMT-08:00" "15:04"
	// fr "15:04:05 UTC−08:00" "15:04"
	// zh-Hant "下午3:04:05 [GMT-08:00]" "下午3:04"
}

func ExampleTime_utc() {
	t := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("", -8*3600)).UTC()
	for _, tag := range []string{"en", "de", "fr", "ja"} {
		l := locale.MustParse(tag)
		fmt.Printf("%s %q %q\n", tag,
			datetime.Time(l, datetime.Full).Format(t),
			datetime.Time(l, datetime.Long).Format(t))
	}
	// Output:
	// en "11:04:05\u202fPM Coordinated Universal Time" "11:04:05\u202fPM UTC"
	// de "23:04:05 Koordinierte Weltzeit" "23:04:05 UTC"
	// fr "23:04:05 temps universel coordonné" "23:04:05 TU"
	// ja "23時04分05秒 協定世界時" "23:04:05 UTC"
}
