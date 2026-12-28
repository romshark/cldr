package unit

import (
	"bufio"
	"fmt"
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

// TestUsageICU ensures that [Skeleton] formats amounts by unit preferences
// as ICU does in testdata/usage.txt, with the plural categories of their operands.
func TestUsageICU(t *testing.T) {
	file, err := os.Open("testdata/usage.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	parse := func(numbers ...string) []float64 {
		var xs []float64
		for _, s := range numbers {
			x, err := strconv.ParseFloat(s, 64)
			test.RequireNoErr(t, err)
			xs = append(xs, x)
		}
		return xs
	}
	numbers := parse(
		"0", "0.01", "0.5", "0.9", "1", "1.5", "1.8", "9.99", "12.3", "100", "999.9",
		"1234.5", "100000", "-1.5", "-1234.5",
	)
	mixedNumbers := parse(
		"0", "1", "1.5", "1.8", "1.8287", "1.8288", "60", "61", "119.6", "3599.5",
		"86399.9", "-1.8", "-70", "70", "63.49",
	)
	count := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// A locale and a skeleton, then the format of each number, or, with mixed
		// numbers, the format and plural category of each.
		fields := strings.Split(line, "\t")
		xs, step := numbers, 1
		if len(fields) == 2+2*len(mixedNumbers) {
			xs, step = mixedNumbers, 2
		} else if len(fields) != 2+len(numbers) {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		f, err := Skeleton(tag, fields[1])
		test.RequireNoErr(t, err, "%s %q", tag, fields[1])
		cardinal, _ := plural.LocaleFuncs(tag)
		for i, x := range xs {
			got, o := f.FormatFloat(x)
			// Above 2⁵³, the plural categories differ from those of ICU,
			// as package number documents.
			if o.I >= 1<<53 {
				continue
			}
			test.RequireEqual(t, fields[2+step*i], got, "%s %q %v", tag, fields[1], x)
			if step == 2 {
				test.RequireEqual(t,
					fields[3+step*i],
					cardinal(o),
					"%s %q %v", tag, fields[1], x)
			}
			if x == math.Trunc(x) {
				test.RequireEqual(t,
					fields[2+step*i],
					str(f.FormatInt(int64(x))),
					"%s %q %v", tag, fields[1], x)
			}
			count++
		}
	}
	test.RequireNoErr(t, s.Err())
	if count < 20000 {
		t.Fatalf("only %d formats", count)
	}
}

// TestUsage ensures that [Skeleton] formats amounts by unit preferences
// with the keywords and special values that testdata/usage.txt lacks.
func TestUsage(t *testing.T) {
	for _, c := range [...]struct {
		tag, skeleton string
		x             float64
		expect        string
	}{
		{"en-US", "unit/meter usage/road", 1000, "0.62 mi"},
		{"en-US", "unit/meter usage/road", 100, "350 ft"},
		// ICU takes ms-uksystem for its legacy value imperial, and ignores it,
		// for 1 km and 70 kg.
		{"de-u-ms-uksystem", "unit/meter usage/road", 1000, "0,62 mi"},
		{"de-u-ms-uksystem", "unit/kilogram usage/person", 70, "11 st, 0,32 lb"},
		{"en-GB-u-ms-uksystem", "unit/meter usage/road", 1000, "0.62 mi"},
		// The region of rg comes first, then that of the tag, then that of sd.
		{"en-US-u-rg-dezzzz", "unit/meter usage/road", 1000, "1 km"},
		{"en-u-sd-dezzzz", "unit/meter usage/road", 1000, "1 km"},
		{"en-US-u-sd-dezzzz", "unit/meter usage/road", 1000, "0.62 mi"},
		{"en-u-rg-001zzz", "unit/meter usage/road", 1000, "0.62 mi"},
		// Keywords without a value name no region.
		{"en-US-u-rg-gb", "unit/meter usage/road", 1000, "0.62 mi"},
		{"en-u-sd", "unit/meter usage/road", 1000, "0.62 mi"},
		{"en-DE", "unit/meter usage/road", 1000, "1 km"},
		{"en-150", "unit/meter usage/road", 1000, "1 km"},
		// Special values take the last preference, or else the first.
		{"en-US", "unit/meter usage/road", math.NaN(), "NaN ft"},
		{"en-US", "unit/meter usage/road", math.Inf(1), "∞ mi"},
		{"en-US", "unit/meter usage/road", math.Inf(-1), "-∞ mi"},
		{"en-US", "unit/meter usage/person-height", math.NaN(), "NaN in"},
		// ICU's are undefined, as it converts infinities to integers.
		{"en-US", "unit/meter usage/person-height", math.Inf(1), "0 ft, ∞ in"},
		{"en-US", "unit/meter usage/person-height", math.Inf(-1), "0 ft, ∞ in"},
		{"en", "unit/liter-per-100-kilometer usage/vehicle-fuel", 0, "∞ mpg"},
		// The quantity of the unit of the skeleton picks the preferences.
		{"en", "unit/kilometer-per-hour usage/default", 100, "62 mph"},
		{"en", "unit/mile-per-gallon usage/default", 25, "9.4 L/100 km"},
		{"en", "unit/mile-per-hour usage/wind", 10, "10 mph"},
		// ICU ignores per-measure-unit with a usage.
		{
			"en", "measure-unit/length-mile per-measure-unit/duration-hour usage/wind",
			10, "10 mi",
		},
		{"en", "unit/fahrenheit usage/default", 212, "212°F"},
		{"en-u-mu-kelvin", "unit/fahrenheit usage/default", 212, "373 K"},
		{"en", "unit/beaufort usage/wind", 5, "21 mph"},
		{"ja", "unit/kilometer-per-hour usage/wind", 36, "10 m/s"},
	} {
		f, err := Skeleton(locale.MustParse(c.tag), c.skeleton)
		test.RequireNoErr(t, err, "%s %q", c.tag, c.skeleton)
		test.RequireEqual(t,
			c.expect,
			str(f.FormatFloat(c.x)),
			"%s %q %v", c.tag, c.skeleton, c.x)
	}
}

// TestUsageName ensures that the name of a format by unit preferences is that
// of the first preferred unit.
func TestUsageName(t *testing.T) {
	for _, c := range [...]struct{ tag, skeleton, expect string }{
		{"en-US", "unit/meter usage/road", "miles"},
		{"en-US", "unit/meter usage/person-height", "feet, inches"},
		{"en-US", "unit/meter usage/person-height unit-width-narrow", "ft in"},
		{"fr", "unit/second usage/media unit-width-full-name", "minutes et secondes"},
	} {
		f, err := Skeleton(locale.MustParse(c.tag), c.skeleton)
		test.RequireNoErr(t, err, "%s %q", c.tag, c.skeleton)
		test.RequireEqual(t, c.expect, f.Name(), "%s %q", c.tag, c.skeleton)
	}
}

// usageErrs are skeletons with a usage that [Skeleton] rejects,
// with the errors that its error wraps.
var usageErrs = []skeletonErr{
	{"usage/road", nil, number.ErrUnsupported},
	{"percent usage/default", nil, number.ErrUnsupported},
	{"unit/meter usage/road scale/2", nil, number.ErrUnsupported},
	{"unit/meter usage/road rounding-mode-unnecessary", nil, number.ErrUnsupported},
	{"unit/generic usage/default", errNoConversion, number.ErrUnsupported},
	{"unit/bit usage/default", errNoPreferences, number.ErrUnsupported},
	// ICU finds no quantity of a unit whose base units cancel out.
	{
		"unit/milligram-ofglucose-per-deciliter usage/blood-glucose",
		errNoQuantity, number.ErrSyntax,
	},
	{"unit/meter-per-meter usage/default", errNoQuantity, number.ErrSyntax},
	{"unit/xyz usage/default", errUnknown, number.ErrUnsupported},
	{"measure-unit/length-xyz usage/default", errUnknown, number.ErrSyntax},
}

// TestUsageErr ensures that [Skeleton] rejects [usageErrs] with the errors
// of [SkeletonValidityError].
func TestUsageErr(t *testing.T) {
	en := locale.MustParse("en")
	for _, c := range usageErrs {
		f, err := Skeleton(en, c.skeleton)
		c.check(t, err)
		test.RequireEqual(t, (*usageFormat)(nil), f.usage, "%q", c.skeleton)
		c.check(t, SkeletonValidityError(c.skeleton).Unwrap())
		test.RequireEqual(t,
			SkeletonValidityError(c.skeleton).Error(),
			err.Error(),
			"%q", c.skeleton)
	}
	_, err := Skeleton(en, "unit/bit usage/default")
	test.RequireEqual(t,
		`unit: skeleton "unit/bit usage/default": unsupported: no unit preferences`,
		err.Error())
}

// TestUsageFloat32 ensures that formats with a usage take the shortest decimal
// of a float32, as those without one do.
func TestUsageFloat32(t *testing.T) {
	f := func(t *testing.T, skeleton string, x float32, expect string) {
		t.Helper()
		f, err := Skeleton(locale.MustParse("de"), skeleton)
		test.RequireNoErr(t, err, "%q", skeleton)
		test.RequireEqual(t, expect, str(f.Format(x)), "%q %v", skeleton, x)
	}

	f(t, "unit/kilometer usage/road", 0.9, "0,9 km")
	f(t, "unit/kilometer usage/road", 1.15, "1,2 km")
	f(t, "unit/meter usage/default .##########", 0.1, "10 cm")
	f(t, "unit/meter usage/default", float32(math.Inf(-1)), "-∞ km")

	road, err := Skeleton(locale.MustParse("de"), "unit/kilometer usage/road")
	test.RequireNoErr(t, err)
	test.RequireEqual(t,
		"0,9–1,2 km",
		str3(road.FormatRange(float32(0.9), float32(1.15))))
}

// TestPrecisions ensures that of the preferences for a unit, those for smaller
// amounts round more finely, as usageFormat.appendRange assumes.
func TestPrecisions(t *testing.T) {
	// "" is precision-integer/@@*, the finest, which keeps 2 digits, as in 0.62.
	increments := map[string]int{
		"": 0, "precision-increment/1": 1, "precision-increment/10": 10,
		"precision-increment/50": 50,
	}
	for _, p := range precisions {
		if _, ok := increments[p]; !ok {
			t.Fatalf("precision %q", p)
		}
	}
	for _, l := range preferenceLists {
		prefs := preferences[l.first : int(l.first)+int(l.n)]
		for i, p := range prefs {
			for _, q := range prefs[i+1:] {
				coarse, fine := precisions[p.precision], precisions[q.precision]
				if p.units == q.units && increments[fine] > increments[coarse] {
					t.Errorf("%v: %q after %q", p.units, fine, coarse)
				}
			}
		}
	}
}

// TestUsageAllocs ensures that appending by formats of unit preferences
// doesn't allocate if dst has room.
func TestUsageAllocs(t *testing.T) {
	tag := locale.MustParse("en-US")
	var formats []Format
	for _, s := range [...]string{
		"unit/meter usage/road", "unit/meter usage/person-height unit-width-full-name",
		"unit/liter-per-100-kilometer usage/vehicle-fuel",
	} {
		f, err := Skeleton(tag, s)
		test.RequireNoErr(t, err, "%q", s)
		formats = append(formats, f)
	}
	var buf [128]byte
	allocs := testing.AllocsPerRun(100, func() {
		for _, f := range formats {
			_, _ = f.AppendFloat(buf[:0], 1.8)
			_, _ = f.AppendInt(buf[:0], -21)
			_, _ = f.Append(buf[:0], float32(1.5))
		}
	})
	test.RequireEqual(t, 0.0, allocs)
}

// TestErrors ensures that the errors have the text and wrap the errors
// that [fmt.Errorf] would give them.
func TestErrors(t *testing.T) {
	for _, c := range [...]struct{ err, expect error }{
		{errInvalidUnit, fmt.Errorf("%w: %w", number.ErrSyntax, errUnknown)},
		{errUnsupportedUnit, fmt.Errorf("%w: %w", number.ErrUnsupported, errUnknown)},
		{errUsage, fmt.Errorf("%w: usage without a unit", number.ErrUnsupported)},
		{errUsageScale, fmt.Errorf("%w: scale with a usage", number.ErrUnsupported)},
		{errUsageNoQuantity, fmt.Errorf("%w: %w", number.ErrSyntax, errNoQuantity)},
		{
			errUsageNoConversion,
			fmt.Errorf("%w: %w", number.ErrUnsupported, errNoConversion),
		},
		{
			errUsageNoPreferences,
			fmt.Errorf("%w: %w", number.ErrUnsupported, errNoPreferences),
		},
	} {
		test.RequireSameErr(t, c.expect, c.err)
	}
}
