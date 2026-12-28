package datetime_test

import (
	"fmt"
	"time"

	"github.com/romshark/cldr/casing"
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

func ExampleSkeleton() {
	t := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.UTC)
	for _, tag := range []string{"en", "en-GB", "de", "ja"} {
		l := locale.MustParse(tag)
		for _, skeleton := range []string{"yMMMd", "MMMMEEEEd", "jm"} {
			f, err := datetime.Skeleton(l, skeleton)
			if err != nil {
				panic(err)
			}
			fmt.Printf("%s %s %q\n", tag, skeleton, f.Format(t))
		}
	}
	// Output:
	// en yMMMd "Dec 5, 2026"
	// en MMMMEEEEd "Saturday, December 5"
	// en jm "3:04\u202fPM"
	// en-GB yMMMd "5 Dec 2026"
	// en-GB MMMMEEEEd "Saturday 5 December"
	// en-GB jm "15:04"
	// de yMMMd "5. Dez. 2026"
	// de MMMMEEEEd "Samstag, 5. Dezember"
	// de jm "15:04"
	// ja yMMMd "2026年12月5日"
	// ja MMMMEEEEd "12月5日土曜日"
	// ja jm "15:04"
}

func ExamplePattern() {
	t := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.UTC)
	for _, tag := range []string{"en", "de", "ar-EG"} {
		l := locale.MustParse(tag)
		for _, pattern := range []string{"yyyy-MM-dd HH:mm", "EEEE, d MMMM y"} {
			f, err := datetime.Pattern(l, pattern)
			if err != nil {
				panic(err)
			}
			fmt.Printf("%s %q %q\n", tag, pattern, f.Format(t))
		}
	}
	// Output:
	// en "yyyy-MM-dd HH:mm" "2026-12-05 15:04"
	// en "EEEE, d MMMM y" "Saturday, 5 December 2026"
	// de "yyyy-MM-dd HH:mm" "2026-12-05 15:04"
	// de "EEEE, d MMMM y" "Samstag, 5 Dezember 2026"
	// ar-EG "yyyy-MM-dd HH:mm" "٢٠٢٦-١٢-٠٥ ١٥:٠٤"
	// ar-EG "EEEE, d MMMM y" "السبت, ٥ ديسمبر ٢٠٢٦"
}

func ExampleInterval() {
	start := time.Date(2026, time.December, 3, 15, 4, 0, 0, time.UTC)
	for _, tag := range []string{"en", "de", "ja"} {
		l := locale.MustParse(tag)
		for _, c := range []struct {
			skeleton string
			end      time.Time
		}{
			{"yMMMd", start.AddDate(0, 0, 2)},
			{"yMMMd", start.AddDate(0, 1, 0)},
			{"jm", start.Add(2 * time.Hour)},
			{"yMMMdjm", start.Add(2 * time.Hour)},
		} {
			f, err := datetime.Interval(l, c.skeleton)
			if err != nil {
				panic(err)
			}
			fmt.Printf("%s %s %q\n", tag, c.skeleton, f.Format(start, c.end))
		}
	}
	// Output:
	// en yMMMd "Dec 3\u2009–\u20095, 2026"
	// en yMMMd "Dec 3, 2026\u2009–\u2009Jan 3, 2027"
	// en jm "3:04\u2009–\u20095:04\u202fPM"
	// en yMMMdjm "Dec 3, 2026, 3:04\u2009–\u20095:04\u202fPM"
	// de yMMMd "3.–5. Dez. 2026"
	// de yMMMd "3. Dez. 2026\u2009–\u20093. Jan. 2027"
	// de jm "15:04–17:04 Uhr"
	// de yMMMdjm "3. Dez. 2026, 15:04–17:04 Uhr"
	// ja yMMMd "2026年12月3日～5日"
	// ja yMMMd "2026年12月3日～2027年1月3日"
	// ja jm "15時04分～17時04分"
	// ja yMMMdjm "2026年12月3日 15時04分～17時04分"
}

func ExampleFirstDayOf() {
	for _, tag := range []string{"en-US", "de", "ar-EG", "en-US-u-fw-mon"} {
		fmt.Println(tag, datetime.FirstDayOf(locale.MustParse(tag)))
	}
	// Output:
	// en-US Sunday
	// de Monday
	// ar-EG Saturday
	// en-US-u-fw-mon Monday
}

func ExampleIsWeekend() {
	for _, tag := range []string{"en-US", "he-IL", "hi-IN"} {
		l := locale.MustParse(tag)
		var weekend []time.Weekday
		for d := time.Sunday; d <= time.Saturday; d++ {
			if datetime.IsWeekend(l, d) {
				weekend = append(weekend, d)
			}
		}
		fmt.Println(tag, weekend)
	}
	// Output:
	// en-US [Sunday Saturday]
	// he-IL [Friday Saturday]
	// hi-IN [Sunday]
}

func ExampleWeekOf() {
	t := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC) // A Friday.
	for _, tag := range []string{"en-US", "de", "pt-PT"} {
		year, week := datetime.WeekOf(locale.MustParse(tag), t)
		fmt.Printf("%s %d-W%02d\n", tag, year, week)
	}
	// Output:
	// en-US 2027-W01
	// de 2026-W53
	// pt-PT 2026-W52
}

func ExampleFormat_For() {
	t := time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
	fr := locale.MustParse("fr")
	full := datetime.Date(fr, datetime.Full)
	month, _ := datetime.Pattern(fr, "LLLL y")
	for _, c := range []casing.Context{
		casing.MidSentence, casing.SentenceStart, casing.Menu, casing.StandAlone,
	} {
		fmt.Printf("%q %q\n", full.For(c).Format(t), month.For(c).Format(t))
	}
	// Output:
	// "samedi 5 décembre 2026" "décembre 2026"
	// "Samedi 5 décembre 2026" "Décembre 2026"
	// "samedi 5 décembre 2026" "décembre 2026"
	// "Samedi 5 décembre 2026" "Décembre 2026"
}
