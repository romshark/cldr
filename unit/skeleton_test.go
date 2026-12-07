package unit

import (
	"bufio"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/numskel"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestSkeletons ensures that [Skeleton] formats numbers with their units as ICU
// does in testdata/skeletons.txt, with the plural categories of their operands.
func TestSkeletons(t *testing.T) {
	file, err := os.Open("testdata/skeletons.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var numbers []float64
	for _, s := range [...]string{
		"0", "1", "2", "3", "5", "11", "1.5", "-1234.5678", "1200000", "1e21",
		"NaN", "-inf",
	} {
		x, err := strconv.ParseFloat(s, 64)
		test.RequireNoErr(t, err)
		numbers = append(numbers, x)
	}
	lines := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// A locale and a skeleton, then the format and plural category of each number.
		fields := strings.Split(line, "\t")
		if len(fields) != 2+2*len(numbers) {
			t.Fatalf("line %q", line)
		}
		switch fields[0] {
		case "sr-Cyrl-ME":
			// ICU writes it in Latin, as in testdata/units.txt.
			continue
		case "en-US-u-va-posix":
			// cldr-json lacks its data.
			continue
		}
		if fields[0] == "my" && strings.HasPrefix(fields[1], "currency/") {
			// ICU lacks the pattern of currency names of my, {1} {0},
			// and takes {0} {1} from root.
			continue
		}
		tag := locale.MustParse(fields[0])
		f, err := Skeleton(tag, fields[1])
		test.RequireNoErr(t, err, "%s %q", tag, fields[1])
		for i, x := range numbers {
			// Above 2⁵³, the plural categories differ from those of ICU,
			// as package number documents.
			if math.Abs(x) >= 1<<53 {
				continue
			}
			test.RequireEqual(t,
				fields[2+2*i],
				str(f.FormatFloat(x)),
				"%s %q %v", tag, fields[1], x)
		}
		lines++
	}
	test.RequireNoErr(t, s.Err())
	if lines < 1000 {
		t.Fatalf("only %d test lines", lines)
	}
}

// TestSkeleton ensures that [Skeleton] formats numbers with their units
// as ICU does.
func TestSkeleton(t *testing.T) {
	for _, c := range [...]struct {
		tag, skeleton string
		x             float64
		expect        string
	}{
		{"en", "measure-unit/length-meter", 5, "5 m"},
		{"en", "measure-unit/length-meter unit-width-full-name", 1, "1 meter"},
		{"en", "measure-unit/length-meter unit-width-full-name", 5, "5 meters"},
		{"en", "measure-unit/length-meter unit-width-narrow", 5, "5m"},
		{"en", "measure-unit/length-meter unit-width-iso-code", 5, "5 meters"},
		{"en", "measure-unit/length-meter unit-width-hidden", 5, "5 meters"},
		{"en", "measure-unit/length-meter per-measure-unit/duration-second", 5, "5 m/s"},
		{
			"en",
			"measure-unit/digital-gigabyte per-measure-unit/duration-second " +
				"unit-width-full-name",
			5, "5 gigabytes per second",
		},
		{"en", "unit/liter-per-megabyte", 5, "5 L/MB"},
		{"ko", "unit/liter-per-megabyte unit-width-full-name", 5, "메가바이트당 5리터"},
		{"en", "unit/square-meter", 5, "5 m²"},
		{"en", "unit/kilometer-per-hour compact-short", 12345, "12K km/h"},
		{
			"en", "unit/kilometer-per-hour compact-long unit-width-full-name", 12345,
			"12 thousand kilometers per hour",
		},
		{"en", "measure-unit/duration-day unit-width-full-name", -1, "-1 day"},
		{"en", "measure-unit/duration-day unit-width-full-name sign-always", 1, "+1 day"},
		{"en", "measure-unit/duration-day unit-width-full-name .0", 1, "1.0 days"},
		{"en", "measure-unit/duration-year-person unit-width-full-name", 2, "2 years"},
		{"en", "measure-unit/length-meter scientific", 12345, "1.2345E4 m"},
		{
			"en",
			"measure-unit/length-meter unit-width-full-name numbering-system/arab",
			5, "٥ meters",
		},
		{"en", "percent compact-short", 1234, "1.2K%"},
		{"en", "percent unit-width-full-name", 1, "1 percent"},
		{"en", "permille unit-width-narrow compact-short", 1234, "1.2K‰"},
		{"ar", "percent compact-short", 1234, "1.2\u00a0ألف٪"},
		{"ar", "measure-unit/duration-day unit-width-full-name", 2, "يومان"},
		{"ar", "measure-unit/duration-day unit-width-full-name", 3, "3 أيام"},
		// The exponent of compact notation selects the plural category many.
		{
			"fr", "measure-unit/duration-day unit-width-full-name compact-long", 1200000,
			"1,2 million\u00a0jours",
		},
		{
			"ru", "measure-unit/duration-day unit-width-full-name compact-short", 1234,
			"1,2\u00a0тыс. дня",
		},
		{
			"ru", "measure-unit/duration-day unit-width-full-name compact-short", 1200,
			"1,2\u00a0тыс. дней",
		},
		{"fr", "permille compact-long", -1234567, "-1,2 million\u202f‰"},
		{"fr", "measure-unit/duration-day unit-width-full-name", 1.5, "1,5\u00a0jour"},
		// NaN and the infinities take the plural category other.
		{
			"fr", "measure-unit/duration-day unit-width-full-name", math.NaN(),
			"NaN\u00a0jours",
		},
		{
			"fr", "measure-unit/duration-day unit-width-full-name", math.Inf(-1),
			"-∞\u00a0jours",
		},
		// Numbers longer than the buffers of Format.
		{
			"en", "measure-unit/duration-day compact-long", 1e300,
			"1" + strings.Repeat(",000", 96) + " trillion days",
		},
		// Currencies take their names by plural form, from parent locales too,
		// with the fraction digits of the currency.
		{"en", "currency/EUR unit-width-full-name", 5, "5.00 euros"},
		{"en", "currency/JPY unit-width-full-name", 1, "1 Japanese yen"},
		{"en-AU", "currency/USD unit-width-full-name", 1.5, "1.50 US dollars"},
		{"ru", "currency/RUB unit-width-full-name .", 2, "2 российских рубля"},
		{"ru", "currency/RUB unit-width-full-name .", 5, "5 российских рублей"},
		{"ru", "currency/RUB unit-width-full-name", 2, "2,00 российского рубля"},
		{
			"de-CH", "currency/CHF unit-width-full-name", -1234.5,
			"-1'234.50 Schweizer Franken",
		},
		// The number before compaction selects the name.
		{"en", "currency/EUR unit-width-full-name compact-long", 1, "1 euro"},
		// The root locale has no names, so it takes the codes.
		{"und", "currency/EUR unit-width-full-name", 5, "5.00 EUR"},
		// Skeletons without units take the formats of number.Skeleton.
		{"en", "compact-short", 1234, "1.2K"},
		{"en", "base-unit", 5, "5"},
		{"en", "unit/percent", 5, "5%"},
		{"en", "currency/EUR sign-accounting", -5, "(€5.00)"},
	} {
		f, err := Skeleton(locale.MustParse(c.tag), c.skeleton)
		test.RequireNoErr(t, err, "%s %q", c.tag, c.skeleton)
		test.RequireEqual(t,
			c.expect,
			str(f.FormatFloat(c.x)),
			"%s %q %v", c.tag, c.skeleton, c.x)
	}
}

// TestSkeletonErr ensures that [Skeleton] rejects invalid skeletons, and those
// with units that it doesn't support, with the zero [Format].
func TestSkeletonErr(t *testing.T) {
	en := locale.MustParse("en")
	for _, c := range [...]struct {
		skeleton string
		err      error
	}{
		{"measure-unit/meter", numskel.ErrSyntax},
		{"measure-unit/length-meter usage/road scale/2", nil},
		// Mixed units, and more than one denominator.
		{"unit/foot-and-inch", errUnknown},
		{"unit/kilometer-per-second-per-second", errUnknown},
		{"measure-unit/length-xyz", errUnknown},
		// A currency that package currency doesn't know.
		{"currency/QQQ unit-width-full-name", nil},
	} {
		f, err := Skeleton(en, c.skeleton)
		if c.err != nil {
			test.RequireErrIs(t, c.err, err, "%q", c.skeleton)
		} else {
			test.RequireErr(t, err, "%q", c.skeleton)
		}
		test.RequireEqual(t, Format{}.num, f.num, "%q", c.skeleton)
		test.RequireEqual(t, text(0), f.patterns[otherField-zeroField], "%q", c.skeleton)
	}
	_, err := Skeleton(en, "unit/foot-and-inch")
	test.RequireEqual(t, `unit: skeleton "unit/foot-and-inch": unknown unit`, err.Error())
}

// TestSkeletonAllocs ensures that appending by formats of [Skeleton],
// in compact notation too, doesn't allocate if dst has room.
func TestSkeletonAllocs(t *testing.T) {
	tag := locale.MustParse("ru")
	var formats []Format
	for _, s := range [...]string{
		"measure-unit/duration-day unit-width-full-name",
		"measure-unit/duration-day unit-width-full-name compact-long",
		"unit/liter-per-megabyte sign-always .00", "compact-short",
		"currency/RUB unit-width-full-name compact-long",
	} {
		f, err := Skeleton(tag, s)
		test.RequireNoErr(t, err, "%q", s)
		formats = append(formats, f)
	}
	var buf [128]byte
	allocs := testing.AllocsPerRun(100, func() {
		for _, f := range formats {
			_, _ = f.AppendFloat(buf[:0], -1234.5)
			_, _ = f.AppendInt(buf[:0], 21)
			_, _ = f.AppendUint(buf[:0], 5)
			_, _ = f.Append(buf[:0], float32(1.5))
		}
	})
	test.RequireEqual(t, 0.0, allocs)
}

// TestSpecial ensures that NaN and the infinities take the pattern
// of the plural category other, as in ICU.
func TestSpecial(t *testing.T) {
	fr := Long(locale.MustParse("fr"), Day)
	test.RequireEqual(t, "0\u00a0jour", str(fr.Format(0)))
	test.RequireEqual(t, "NaN\u00a0jours", str(fr.Format(math.NaN())))
	test.RequireEqual(t, "∞\u00a0jours", str(fr.Format(float32(math.Inf(1)))))
	test.RequireEqual(t, "-∞\u00a0jours", str(fr.FormatFloat(math.Inf(-1))))
}
