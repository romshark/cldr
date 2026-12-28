package reltime_test

import (
	"fmt"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/reltime"
)

func ExampleLong() {
	for _, tag := range []string{"en", "de", "fr", "es", "ja", "ar"} {
		f := reltime.Long(locale.MustParse(tag), reltime.Day)
		fmt.Printf("%s: %s, %s\n", tag, f.Format(-1), f.Format(-3))
	}
	// Output:
	// en: yesterday, 3 days ago
	// de: gestern, vor 3 Tagen
	// fr: hier, il y a 3 jours
	// es: ayer, hace 3 días
	// ja: 昨日, 3 日前
	// ar: أمس, قبل 3 أيام
}

func ExampleShort() {
	en := locale.MustParse("en")
	fmt.Println(reltime.Long(en, reltime.Hour).Format(-2))
	fmt.Println(reltime.Short(en, reltime.Hour).Format(-2))
	fmt.Println(reltime.Narrow(en, reltime.Hour).Format(-2))
	// Output:
	// 2 hours ago
	// 2 hr. ago
	// 2h ago
}

func ExampleFormat_Format() {
	en := locale.MustParse("en")
	for _, u := range []reltime.Unit{reltime.Week, reltime.Day, reltime.Hour} {
		f := reltime.Long(en, u)
		fmt.Printf("%s, %s, %s\n", f.Format(-1), f.Format(0), f.Format(1.5))
	}
	// Output:
	// last week, this week, in 1.5 weeks
	// yesterday, today, in 1.5 days
	// 1 hour ago, this hour, in 1.5 hours
}

func ExampleFormat_FormatNumeric() {
	f := reltime.Long(locale.MustParse("en"), reltime.Day)
	fmt.Println(f.FormatNumeric(-1))
	fmt.Println(f.FormatNumeric(0))
	fmt.Println(f.FormatNumeric(2))
	// Output:
	// 1 day ago
	// in 0 days
	// in 2 days
}

func ExampleFormat_Append() {
	f := reltime.Long(locale.MustParse("de"), reltime.Day)
	b := []byte("Geliefert: ")
	b = f.Append(b, -2)
	fmt.Println(string(b))
	// Output:
	// Geliefert: vorgestern
}

func ExampleFormat_For() {
	f := reltime.Long(locale.MustParse("de"), reltime.Day).For(casing.SentenceStart)
	fmt.Println(f.Format(-1) + " war es kalt.")
	fmt.Println(f.Format(3) + " wird es warm.")
	// Output:
	// Gestern war es kalt.
	// In 3 Tagen wird es warm.
}
