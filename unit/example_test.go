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

func ExampleFormat_WithCase() {
	de := locale.MustParse("de")
	for _, u := range []unit.Unit{unit.Day, unit.Meter, unit.KilometerPerHour} {
		f := unit.Long(de, u)
		s, _ := f.Format(5)
		t, _ := f.WithCase(unit.Dative).Format(5)
		fmt.Println(s, "|", t)
	}
	// Output:
	// 5 Tage | 5 Tagen
	// 5 Meter | 5 Metern
	// 5 Kilometer pro Stunde | 5 Kilometern pro Stunde
}

func ExampleFormat_Gender() {
	for _, tag := range []string{"de", "fr", "ru"} {
		l := locale.MustParse(tag)
		hour, meter := unit.Long(l, unit.Hour), unit.Long(l, unit.Meter)
		fmt.Println(tag, hour.Gender(), meter.Gender())
	}
	// Output:
	// de feminine masculine
	// fr feminine masculine
	// ru masculine masculine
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

func ExampleSkeleton_usage() {
	for _, tag := range []string{"en-US", "en-GB", "de", "de-u-ms-ussystem"} {
		road, _ := unit.Skeleton(locale.MustParse(tag), "unit/meter usage/road")
		height, _ := unit.Skeleton(locale.MustParse(tag),
			"unit/meter usage/person-height")
		r1, _ := road.Format(150)
		r2, _ := road.Format(25000)
		h, _ := height.Format(1.8)
		fmt.Println(tag, r1, "|", r2, "|", h)
	}
	// Output:
	// en-US 500 ft | 16 mi | 5 ft, 11 in
	// en-GB 150 yd | 16 mi | 5 ft, 11 in
	// de 150 m | 25 km | 180 cm
	// de-u-ms-ussystem 500 ft | 16 mi | 5 ft, 11 in
}

func ExampleConvert() {
	for _, c := range []struct {
		x        float64
		from, to unit.Unit
	}{
		{100, unit.Celsius, unit.Fahrenheit},
		{1, unit.Mile, unit.Kilometer},
		{5, unit.LiterPer100Kilometer, unit.MilePerGallon},
		{1, unit.Meter, unit.Second},
	} {
		x, err := unit.Convert(c.x, c.from, c.to)
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Printf("%v %s = %.6g %s\n", c.x, c.from, x, c.to)
	}
	// Output:
	// 100 celsius = 212 fahrenheit
	// 1 mile = 1.60934 kilometer
	// 5 liter-per-100-kilometer = 47.0429 mile-per-gallon
	// unit: converting meter to second: incompatible units
}

func ExampleUnit_ConvertibleTo() {
	for _, c := range []struct{ from, to unit.Unit }{
		{unit.KilometerPerHour, unit.Knot},
		{unit.LiterPer100Kilometer, unit.MilePerGallon},
		{unit.Celsius, unit.Fahrenheit},
		{unit.Beaufort, unit.MeterPerSecond},
		{unit.KilowattHour, unit.Joule},
		{unit.MustParse("gigabyte-per-second"), unit.MustParse("megabit-per-second")},
		{unit.Meter, unit.Second},
		{unit.Kilogram, unit.Newton},
		{unit.Generic, unit.Meter},
	} {
		fmt.Printf("%s -> %s: %t\n", c.from, c.to, c.from.ConvertibleTo(c.to))
	}
	// Output:
	// kilometer-per-hour -> knot: true
	// liter-per-100-kilometer -> mile-per-gallon: true
	// celsius -> fahrenheit: true
	// beaufort -> meter-per-second: true
	// kilowatt-hour -> joule: true
	// gigabyte-per-second -> megabit-per-second: true
	// meter -> second: false
	// kilogram -> newton: false
	// generic -> meter: false
}

func ExampleSystemOf() {
	for _, tag := range []string{"en-US", "en-GB", "en-PR", "de", "de-u-ms-ussystem"} {
		l := locale.MustParse(tag)
		fmt.Printf("%s:\n", tag)
		fmt.Printf("  - system: %s\n", unit.SystemOf(l))
		fmt.Printf("  - temperature: %s\n", unit.TemperatureSystemOf(l))
		fmt.Printf("  - paper: %s\n", unit.PaperSizeOf(l))
	}
	// Output:
	// en-US:
	//   - system: ussystem
	//   - temperature: ussystem
	//   - paper: US-Letter
	// en-GB:
	//   - system: uksystem
	//   - temperature: uksystem
	//   - paper: A4
	// en-PR:
	//   - system: metric
	//   - temperature: ussystem
	//   - paper: US-Letter
	// de:
	//   - system: metric
	//   - temperature: metric
	//   - paper: A4
	// de-u-ms-ussystem:
	//   - system: ussystem
	//   - temperature: ussystem
	//   - paper: A4
}

func ExampleFormat_FormatRange() {
	for _, tag := range []string{"en", "de", "ru"} {
		f := unit.Long(locale.MustParse(tag), unit.Day)
		a, _, _ := f.FormatRange(1, 3)
		b, _, _ := f.FormatRange(2, 5)
		c, _, _ := f.FormatRange(1, 1)
		fmt.Println(tag, a, "|", b, "|", c)
	}
	road, _ := unit.Skeleton(locale.MustParse("en-US"), "unit/meter usage/road")
	for _, r := range [][2]float64{{2, 5}, {100, 5000}} {
		s, _, _ := road.FormatRange(r[0], r[1])
		fmt.Println(s)
	}
	// Output:
	// en 1–3 days | 2–5 days | ~1 day
	// de 1–3 Tage | 2–5 Tage | ≈1 Tag
	// ru 1–3 дня | 2–5 дней | ≈1 день
	// 7–20 ft
	// 350 ft – 3.1 mi
}
