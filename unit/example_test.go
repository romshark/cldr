package unit_test

import (
	"fmt"

	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/unit"
)

func ExampleLong() {
	for _, tag := range []string{"en", "de", "ru", "ar"} {
		f := unit.Long(locale.MustParse(tag), unit.Day)
		one, _ := f.Format(1)
		two, _ := f.Format(2)
		five, _ := f.Format(5)
		fmt.Println(tag, one, "|", two, "|", five)
	}
	// Output:
	// en 1 day | 2 days | 5 days
	// de 1 Tag | 2 Tage | 5 Tage
	// ru 1 день | 2 дня | 5 дней
	// ar يوم | يومان | 5 أيام
}

func ExampleShort() {
	for _, tag := range []string{"en", "de", "ja", "ar-EG"} {
		s, _ := unit.Short(locale.MustParse(tag), unit.KilometerPerHour).Format(120)
		fmt.Println(tag, s)
	}
	// Output:
	// en 120 km/h
	// de 120 km/h
	// ja 120 km/h
	// ar-EG ١٢٠ كم/س
}

func ExampleNarrow() {
	en := locale.MustParse("en")
	for _, u := range []unit.Unit{unit.Kilogram, unit.Celsius, unit.Hour} {
		s, _ := unit.Narrow(en, u).Format(5)
		fmt.Println(s)
	}
	// Output:
	// 5kg
	// 5°C
	// 5h
}

func ExampleParse() {
	en := locale.MustParse("en")
	for _, id := range []string{
		"kilometer-per-hour", "furlong-per-fortnight", "furlong-per-hour-per-hour",
	} {
		u, err := unit.Parse(id)
		if err != nil {
			fmt.Println(err)
			continue
		}
		s, _ := unit.Long(en, u).Format(2)
		fmt.Println(s)
	}
	// Output:
	// 2 kilometers per hour
	// 2 furlongs per fortnight
	// unit: parsing "furlong-per-hour-per-hour": unknown unit
}

func ExampleFormat_Name() {
	for _, tag := range []string{"en", "de", "fr"} {
		f := unit.Long(locale.MustParse(tag), unit.MustParse("liter-per-second"))
		fmt.Println(tag, f.Name())
	}
	// Output:
	// en liters per second
	// de Liter pro Sekunde
	// fr litres par seconde
}

func ExampleFormat_WithFractionDigits() {
	f := unit.Long(locale.MustParse("en"), unit.Day)
	g := f.WithFractionDigits(1, 1)
	// The plural category follows the number as written, so 1.0 takes days.
	for _, x := range []float64{1, 1.04, 2.5} {
		s, _ := f.Format(x)
		t, _ := g.Format(x)
		fmt.Println(s, "|", t)
	}
	// Output:
	// 1 day | 1.0 days
	// 1.04 days | 1.0 days
	// 2.5 days | 2.5 days
}

func ExampleSkeleton() {
	en := locale.MustParse("en")
	for _, s := range []string{
		"measure-unit/length-meter unit-width-full-name",
		"unit/kilometer-per-hour compact-short",
		"measure-unit/digital-gigabyte per-measure-unit/duration-second " +
			"unit-width-narrow",
		"percent unit-width-full-name .0",
	} {
		f, _ := unit.Skeleton(en, s)
		x, _ := f.Format(12345.678)
		fmt.Println(x)
	}
	// Output:
	// 12,345.678 meters
	// 12K km/h
	// 12,345.678GB/s
	// 12,345.7 percent
}
