package unit

import (
	"math"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestConvert ensures that [Convert] converts by the factors and offsets
// of CLDR, exactly where they are integers.
func TestConvert(t *testing.T) {
	for _, c := range [...]struct {
		x        float64
		from, to string
		expect   float64
	}{
		{1, "foot", "inch", 12},
		{24, "inch", "foot", 2},
		{1, "mile", "foot", 5280},
		{1, "inch", "centimeter", 2.54},
		{1, "kilometer", "meter", 1000},
		{1, "acre", "square-foot", 43560},
		{1, "gallon", "cubic-inch", 231},
		{1, "pound", "ounce", 16},
		{1, "stone", "pound", 14},
		{1, "hour", "second", 3600},
		{90, "degree", "revolution", 0.25},
		{1, "kilobyte", "bit", 8000},
		{36, "kilometer-per-hour", "meter-per-second", 10},
		{100, "celsius", "fahrenheit", 212},
		{-40, "celsius", "fahrenheit", -40},
		{212, "fahrenheit", "celsius", 100},
		{0, "kelvin", "celsius", -273.15},
		{32, "fahrenheit", "kelvin", 273.15},
		// One unit per another, without offsets.
		{1, "liter-per-kilometer", "liter-per-100-kilometer", 100},
		{1, "kilometer-per-second", "kilometer-per-hour", 3600},
		{1, "celsius-per-second", "kelvin-per-second", 1},
		// Reciprocal units.
		{2, "liter-per-kilometer", "kilometer-per-liter", 0.5},
		{0, "liter-per-kilometer", "kilometer-per-liter", math.Inf(1)},
		{math.Inf(1), "liter-per-kilometer", "kilometer-per-liter", 0},
		// As in ICU, beaufort takes the middle of the speeds of the nearest force,
		// and the force of a speed, without signs.
		{5, "beaufort", "meter-per-second", 9.4},
		{-4.6, "beaufort", "meter-per-second", 9.4},
		{10, "beaufort", "meter-per-second", 26.5},
		{20, "beaufort", "beaufort", 17},
		{9.4, "meter-per-second", "beaufort", 5},
		{-9.4, "meter-per-second", "beaufort", 5},
		{100, "meter-per-second", "beaufort", 17},
		{0, "meter-per-second", "beaufort", 0},
		{4, "beaufort", "beaufort", 4},
	} {
		y, err := Convert(c.x, MustParse(c.from), MustParse(c.to))
		test.RequireNoErr(t, err, "%v %s %s", c.x, c.from, c.to)
		test.RequireEqual(t, c.expect, y, "%v %s %s", c.x, c.from, c.to)
	}
}

// TestConvertNaN ensures that [Convert] converts NaN to NaN.
func TestConvertNaN(t *testing.T) {
	for _, c := range [...][2]Unit{
		{Foot, Inch},
		{Celsius, Fahrenheit},
		{LiterPer100Kilometer, MilePerGallon},
		{Beaufort, KilometerPerHour},
		{KilometerPerHour, Beaufort},
	} {
		y, err := Convert(math.NaN(), c[0], c[1])
		test.RequireNoErr(t, err, "%s %s", c[0], c[1])
		if !math.IsNaN(y) {
			t.Fatalf("%s %s: %v", c[0], c[1], y)
		}
	}
}

// TestConvertRoundTrip ensures that converting to each unit of the same base unit
// and back returns about the amount.
func TestConvertRoundTrip(t *testing.T) {
	count := 0
	for i := range len(conversions) {
		from := Unit{u: uint16(i + 1)}
		for j := range len(conversions) {
			to := Unit{u: uint16(j + 1)}
			y, err := Convert(12.5, from, to)
			if err != nil || from == Beaufort || to == Beaufort {
				continue
			}
			x, err := Convert(y, to, from)
			test.RequireNoErr(t, err, "%s %s", to, from)
			if math.Abs(x-12.5) > 1e-12 {
				t.Fatalf("%s %s: %v", from, to, x)
			}
			count++
		}
	}
	if count < 1000 {
		t.Fatalf("only %d conversions", count)
	}
}

// TestConvertErr ensures that [Convert] rejects units of other base units,
// beaufort per another unit, and units without a conversion.
func TestConvertErr(t *testing.T) {
	for _, c := range [...]struct {
		from, to Unit
		err      error
	}{
		{Meter, Kilogram, errIncompatible},
		{Meter, MustParse("meter-per-second"), errIncompatible},
		{MustParse("meter-per-second"), MustParse("second-per-meter"), nil},
		{Beaufort, MustParse("second-per-meter"), errIncompatible},
		{
			MustParse("beaufort-per-second"), MustParse("meter-per-square-second"),
			errNoConversion,
		},
		{Generic, Celsius, errNoConversion},
		{Celsius, Generic, errNoConversion},
		{Unit{}, Meter, errNoConversion},
		{MustParse("meter-per-generic"), Meter, errNoConversion},
	} {
		_, err := Convert(1, c.from, c.to)
		if c.err == nil {
			test.RequireNoErr(t, err, "%s %s", c.from, c.to)
		} else {
			test.RequireErrIs(t, c.err, err, "%s %s", c.from, c.to)
		}
	}
	_, err := Convert(1, Meter, Kilogram)
	test.RequireEqual(t,
		"unit: converting meter to kilogram: incompatible units",
		err.Error())
}

// TestConvertibleTo ensures that [Unit.ConvertibleTo] reports whether [Convert]
// succeeds, without allocating.
func TestConvertibleTo(t *testing.T) {
	units := []Unit{
		{},
		Generic, Beaufort, MustParse("beaufort-per-second"),
		MustParse("meter-per-second"), MustParse("second-per-meter"),
		LiterPer100Kilometer, MilePerGallon,
	}
	for i := range len(conversions) {
		units = append(units, Unit{u: uint16(i + 1)})
	}
	count := 0
	for _, from := range units {
		for _, to := range units {
			_, err := Convert(1, from, to)
			test.RequireEqual(t, err == nil, from.ConvertibleTo(to), "%s %s", from, to)
			if err == nil {
				count++
			}
		}
	}
	if count < 1000 {
		t.Fatalf("only %d convertible pairs", count)
	}
	allocs := testing.AllocsPerRun(100, func() {
		_ = Meter.ConvertibleTo(Kilogram)
		_ = Generic.ConvertibleTo(Celsius)
	})
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkConvert measures [Convert].
func BenchmarkConvert(b *testing.B) {
	from, to := MustParse("kilometer-per-hour"), MustParse("mile-per-hour")
	for b.Loop() {
		_, _ = Convert(100, from, to)
	}
}
