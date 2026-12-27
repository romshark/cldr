package unit

import (
	"bufio"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

// TestICU ensures that formats match ICU on testdata/units.txt.
func TestICU(t *testing.T) {
	file, err := os.Open("testdata/units.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	widths := map[string]func(locale.Tag, Unit) Format{
		"long": Long, "short": Short, "narrow": Narrow,
	}
	count := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// The locale, the width and the unit, then pairs of a number and its format.
		fields := strings.Split(line, "\t")
		if len(fields)%2 != 1 || widths[fields[1]] == nil {
			t.Fatalf("line %q", line)
		}
		f := widths[fields[1]](locale.MustParse(fields[0]), MustParse(fields[2]))
		for i := 3; i < len(fields); i += 2 {
			x, err := strconv.ParseFloat(fields[i], 64)
			test.RequireNoErr(t, err)
			test.RequireEqual(t,
				fields[i+1],
				str(f.FormatFloat(x)),
				"%s %s %s %s", fields[0], fields[1], fields[2], fields[i])
			if x == math.Trunc(x) {
				test.RequireEqual(t,
					fields[i+1],
					str(f.FormatInt(int64(x))),
					"%s %s %s %s", fields[0], fields[1], fields[2], fields[i])
			}
			count++
		}
	}
	test.RequireNoErr(t, s.Err())
	if count < 10000 {
		t.Fatalf("only %d formats", count)
	}
}

func str(s string, _ plural.Operands) string { return s }

// TestFormat ensures that formats follow plural categories, parent locales and aliases.
func TestFormat(t *testing.T) {
	f := func(t *testing.T, format Format, x float64, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, str(format.FormatFloat(x)), "%v", x)
	}
	en, de := locale.MustParse("en"), locale.MustParse("de")

	f(t, Long(en, Kilometer), 1, "1 kilometer")
	f(t, Long(en, Kilometer), 1.5, "1.5 kilometers")
	f(t, Long(en, Kilometer), -1, "-1 kilometer")
	f(t, Short(en, Kilometer), 1234.5678, "1,234.568 km")
	f(t, Narrow(en, Kilometer), 5, "5km")
	f(t, Short(de, KilometerPerHour), 120, "120 km/h")
	f(t, Short(locale.MustParse("en-US"), MilePerHour), 65, "65 mph")
	f(t, Long(de, Day), 2.5, "2,5 Tage")
	// ar writes one and two days without a number.
	ar := locale.MustParse("ar")
	f(t, Long(ar, Day), 1, "يوم")
	f(t, Long(ar, Day), 2, "يومان")
	f(t, Long(ar, Day), 3, "3 أيام")
	// ar-EG has Arabic-Indic digits.
	f(t, Short(locale.MustParse("ar-EG"), Kilometer), 12, "١٢ كم")
	// en-GB and en-IN inherit from en-001.
	f(t, Short(locale.MustParse("en-GB"), LiterPer100Kilometer), 5, "5 l/100 km")
	f(t, Short(locale.MustParse("en-IN"), LiterPer100Kilometer), 5, "5 l/100 km")
	// Extensions are ignored, and qaa has no units of its own.
	f(t, Short(locale.MustParse("de-CH-u-co-phonebk"), Kilometer), 5, "5 km")
	f(t, Long(locale.MustParse("qaa"), Kilometer), 5, "5 km")
	// Root has dot as an alias of pixel and foodcalorie of kilocalorie. bs-Cyrl
	// names dots per centimeter but takes the patterns of pixels per centimeter.
	f(t, Short(locale.Root, Dot), 5, "5 px")
	f(t, Short(en, Dot), 5, "5 dots")
	f(t, Long(locale.Root, Foodcalorie), 5, "5 kcal")
	f(t, Long(en, Foodcalorie), 5, "5 Calories")
	f(t, Long(en, YearPerson), 5, "5 years")
	// In root, long and narrow names alias short ones, so ak and ast, which lack
	// long names of dots and food calories, take their short names, not the long
	// names of pixels and kilocalories.
	ak, ast := locale.MustParse("ak"), locale.MustParse("ast")
	f(t, Long(ak, Pixel), 5, "5 pixels")
	f(t, Long(ak, Dot), 5, "5 px")
	f(t, Long(ast, Kilocalorie), 5, "5 quilocaloríes")
	f(t, Long(ast, Foodcalorie), 5, "5 kcal")
	f(t, Narrow(ast, Kilocalorie), 5, "5kcal")
	f(t, Narrow(ast, Foodcalorie), 5, "5 kcal")
	bsCyrl := locale.MustParse("bs-Cyrl")
	f(t, Long(bsCyrl, DotPerCentimeter), 5, "5 ppcm")
	test.RequireEqual(t, "тачке по центиметру", Long(bsCyrl, DotPerCentimeter).Name())

	// second has a per unit pattern, and megabyte hasn't, so ru and ko use
	// the compound pattern.
	f(t, Long(en, MustParse("gigabyte-per-second")), 1, "1 gigabyte per second")
	f(t, Short(en, MustParse("gigabyte-per-second")), 5, "5 GB/s")
	ru := locale.MustParse("ru")
	f(t, Long(ru, MustParse("liter-per-megabyte")), 21, "21 литр/мегабайт")
	f(t, Long(ru, MustParse("liter-per-megabyte")), 22, "22 литра/мегабайт")
	f(t, Long(locale.MustParse("ko"), MustParse("liter-per-megabyte")), 5, "메가바이트당 5리터")

	f(t, Short(en, Kilogram).WithFractionDigits(2, 2), 1.5, "1.50 kg")
	f(t, Short(en, Unit{}), 1234.5, "1,234.5")
}

// TestName ensures that [Format.Name] returns the name of the unit.
func TestName(t *testing.T) {
	f := func(t *testing.T, format Format, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, format.Name())
	}
	en, ru := locale.MustParse("en"), locale.MustParse("ru")
	f(t, Long(en, Kilometer), "kilometers")
	f(t, Short(en, Kilometer), "km")
	f(t, Long(en, KilometerPerHour), "kilometers per hour")
	f(t, Long(en, MustParse("gigabyte-per-second")), "gigabytes per second")
	f(t, Short(en, MustParse("gigabyte-per-second")), "GByte/s")
	f(t, Long(ru, MustParse("liter-per-megabyte")), "литры/мегабайт")
	f(t, Long(locale.MustParse("sr-ME"), Kilometer), "kilometri")
	f(t, Long(locale.MustParse("sr-RS"), Kilometer), "километри")
	f(t, Long(en, Unit{}), "")
	f(t, Format{}, "")
}

// TestParse ensures that [Parse] accepts the units of CLDR and one per another.
func TestParse(t *testing.T) {
	f := func(t *testing.T, s string, expect Unit) {
		t.Helper()
		u, err := Parse(s)
		test.RequireNoErr(t, err, "%s", s)
		test.RequireEqual(t, expect, u, "%s", s)
		test.RequireEqual(t, s, u.String())
	}
	f(t, "kilometer", Kilometer)
	f(t, "kilometer-per-hour", KilometerPerHour)
	f(t, "liter-per-100-kilometer", LiterPer100Kilometer)
	f(t, "gigabyte-per-second", Unit{Gigabyte.u, Second.u})
	f(t, "kilowatt-hour-per-meter", Unit{KilowattHour.u, Meter.u})

	for _, s := range [...]string{
		"", "foo", "Kilometer", "length-kilometer", "kilometer-per",
		"per-hour", "kilometer-per-foo",
		// Only one per.
		"kilometer-per-hour-per-second", "gigabyte-per-meter-per-second",
	} {
		_, err := Parse(s)
		test.RequireErrIs(t, errUnknown, err, "%s", s)
	}
	_, err := Parse("foo")
	test.RequireEqual(t, `unit: parsing "foo": unknown unit`, err.Error())
}

// TestMaxIDLen ensures that maxIDLen is the length of the longest identifier.
func TestMaxIDLen(t *testing.T) {
	n := 0
	for i := range ids.Len() {
		n = max(n, len(ids.Key(i)))
	}
	test.RequireEqual(t, n, maxIDLen)
}

// TestMustParse ensures that [MustParse] panics if [Parse] fails.
func TestMustParse(t *testing.T) {
	test.RequireEqual(t, Kilometer, MustParse("kilometer"))
	defer func() { test.RequireTrue(t, recover() != nil) }()
	MustParse("foo")
}

// TestUnits ensures that each unit round-trips through [Parse] and has root patterns.
func TestUnits(t *testing.T) {
	test.RequireEqual(t, "", Unit{}.String())
	for i := range ids.Len() {
		u := Unit{u: uint16(i + 1)}
		test.RequireEqual(t, u, MustParse(u.String()))
		for _, f := range [...]Format{
			Long(locale.Root, u), Short(locale.Root, u), Narrow(locale.Root, u),
		} {
			test.RequireTrue(t, f.patterns[otherField-zeroField] != 0, "%s", u)
			test.RequireTrue(t, f.Name() != "", "%s", u)
		}
	}
}

// TestAppend ensures that the Format and Append methods agree, also on operands.
func TestAppend(t *testing.T) {
	tag := locale.MustParse("ar-EG")
	f := Long(tag, Day).WithFractionDigits(1, 2)
	num := number.Decimal(tag).WithFractionDigits(1, 2)
	_, o := num.FormatFloat(-1234.567)
	b, bo := f.AppendFloat(nil, -1234.567)
	s, so := f.FormatFloat(-1234.567)
	test.RequireEqual(t, string(b), s)
	test.RequireEqual(t, o, bo)
	test.RequireEqual(t, o, so)
	b, _ = f.AppendInt(nil, -1234)
	test.RequireEqual(t, string(b), str(f.FormatInt(-1234)))
	b, _ = f.AppendUint(nil, 1234)
	test.RequireEqual(t, string(b), str(f.FormatUint(1234)))
	b, _ = f.Append(nil, int8(-5))
	test.RequireEqual(t, string(b), str(f.Format(int8(-5))))
	test.RequireEqual(t, "\u061c-٥٫٠ أيام", string(b))
	b, _ = f.Append([]byte("x"), uint16(5))
	test.RequireEqual(t, "x٥٫٠ أيام", string(b))
}

// TestZero ensures that the zero [Format] formats as [number.Decimal] of [locale.Root].
func TestZero(t *testing.T) {
	root := number.Decimal(locale.Root)
	test.RequireEqual(t,
		str(root.FormatFloat(-1234.5)),
		str(Format{}.FormatFloat(-1234.5)))
	test.RequireEqual(t, str(root.FormatInt(-1234)), str(Format{}.FormatInt(-1234)))
	test.RequireEqual(t, "1.50", str(Format{}.WithFractionDigits(2, 2).FormatFloat(1.5)))
}

// TestAppendName ensures that [appendName] and [blank] trim space separators.
func TestAppendName(t *testing.T) {
	f := func(t *testing.T, p, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, string(appendName([]byte("x"), p)))
		test.RequireEqual(t, expect == "x", blank(p))
	}
	f(t, "{0} km", "xkm")
	f(t, "{0}\u202fkm\u00a0", "xkm")
	f(t, "km{0}", "xkm")
	f(t, "k {0} m", "xk  m")
	f(t, "{0}", "x")
	f(t, "\u3000{0} ", "x")
}

// TestAllocs ensures that formats and appending don't allocate.
func TestAllocs(t *testing.T) {
	tag := locale.MustParse("ru")
	u := MustParse("liter-per-megabyte")
	var buf [64]byte
	allocs := testing.AllocsPerRun(100, func() {
		f := Long(tag, u)
		_, _ = f.AppendFloat(buf[:0], -1234.5)
		_, _ = Short(tag, Kilometer).Append(buf[:0], 21)
	})
	test.RequireEqual(t, 0.0, allocs)
	// The string allocates.
	var s string
	allocs = testing.AllocsPerRun(100, func() { s, _ = Long(tag, Kilometer).Format(21) })
	test.RequireEqual(t, 1.0, allocs)
	test.RequireEqual(t, "21 километр", s)
}

// BenchmarkShort measures [Short].
func BenchmarkShort(b *testing.B) {
	for _, s := range [...]string{"en", "de-CH", "ru"} {
		tag := locale.MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = Short(tag, Kilometer)
			}
		})
	}
}

// BenchmarkAppend measures [Format.Append] in units and per units.
func BenchmarkAppend(b *testing.B) {
	en := locale.MustParse("en")
	for _, u := range [...]Unit{
		Kilometer, KilometerPerHour, MustParse("gigabyte-per-second"),
	} {
		f := Long(en, u)
		var buf [64]byte
		b.Run(u.String(), func(b *testing.B) {
			for b.Loop() {
				_, _ = f.Append(buf[:0], 1234.5)
			}
		})
	}
}
