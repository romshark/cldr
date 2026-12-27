package number

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/internal/numskel"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

// TestSkeletons ensures that [Skeleton] formats numbers as ICU does
// in testdata/skeletons.txt, with operands of the same plural categories.
func TestSkeletons(t *testing.T) {
	file, err := os.Open("testdata/skeletons.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var numbers []float64
	for _, s := range [...]string{
		"0", "-0", "1", "-1", "2.5", "0.012345", "-1234.5678", "999.95", "12345678.9",
		"1e21", "NaN", "-inf",
	} {
		x, err := strconv.ParseFloat(s, 64)
		test.RequireNoErr(t, err)
		numbers = append(numbers, x)
	}
	lines, units, deviations := 0, 0, 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
		// A locale and a skeleton, then the format and plural category of each number.
		// cldr-json lacks the data of en-US-u-va-posix.
		fields := strings.Split(line, "\t")
		if len(fields) != 2+2*len(numbers) {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		if tag.String() == "en-US-u-va-posix" || rootSystem(tag, fields[1]) {
			deviations++
			continue
		}
		f, err := Skeleton(tag, fields[1])
		if errors.Is(err, ErrUnit) {
			// The skeleton names a unit, such as percent with compact notation,
			// which package unit formats.
			units++
			continue
		}
		test.RequireNoErr(t, err, "%s %q", tag, fields[1])
		cardinal, _ := plural.LocaleFuncs(tag)
		for i, x := range numbers {
			s, o := f.FormatFloat(x)
			test.RequireEqual(t, fields[2+2*i], s, "%s %q %v", tag, fields[1], x)
			// The operands of NaN and infinity are those of 0. Above 2⁵³, ICU takes
			// the operand n from a float64 of the number, whose last digits differ.
			if !math.IsNaN(x) && !math.IsInf(x, 0) && o.I < 1<<53 {
				test.RequireEqual(t,
					fields[3+2*i],
					cardinal(o),
					"%s %q %v: %+v", tag, fields[1], x, o)
			}
			if x == math.Trunc(x) && math.Abs(x) < 1<<53 && !(x == 0 && math.Signbit(x)) {
				s, o2 := f.FormatInt(int64(x))
				test.RequireEqual(t,
					fields[2+2*i],
					s,
					"%s %q %d", tag, fields[1], int64(x))
				test.RequireEqual(t, o, o2, "%s %q %d", tag, fields[1], int64(x))
			}
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 3000 || units == 0 || deviations > 100 {
		t.Fatalf("%d test lines, %d of units, %d of deviations", lines, units, deviations)
	}
}

// TestSkeleton ensures that formats by [Skeleton] take their numbering systems
// as ICU does, and work with the methods of [Format] as its documentation says.
func TestSkeleton(t *testing.T) {
	f := func(t *testing.T, tag, skeleton string, x float64, expect string) {
		t.Helper()
		f, err := Skeleton(locale.MustParse(tag), skeleton)
		test.RequireNoErr(t, err, "%s %q", tag, skeleton)
		test.RequireEqual(t, expect, str(f.FormatFloat(x)), "%s %q %v", tag, skeleton, x)
	}
	// Algorithmic numbering systems write latn digits with the symbols of latn,
	// and the keywords that name numbering systems stand for those of the locale.
	f(t, "ar-EG", "numbering-system/roman", -1234.5, "\u200e-1,234.5")
	f(t, "en", "numbering-system/hebr", -1234.5, "-1,234.5")
	f(t, "en-u-nu-arab", "", 1234.5, "١٬٢٣٤٫٥")
	f(t, "en-u-nu-arab", "latin", 1234.5, "1,234.5")
	f(t, "ar-EG-u-nu-latn", "", 1234.5, "1,234.5")
	f(t, "hi", "compact-long", 1234567, "12 लाख")

	en := locale.MustParse("en")
	cad, err := Skeleton(en, "currency/CAD")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "CA$5.00", str(cad.FormatFloat(5)))
	test.RequireEqual(t,
		"$5.00",
		str(cad.WithSymbol(currency.CAD.NarrowSymbol(en)).Format(5)))
	fraction, err := Skeleton(en, ".00")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "1.50", str(fraction.WithFractionDigits(0, 0).Format(1.5)))
	test.RequireEqual(t, "1,234.00", str(fraction.WithGrouping(0, 0, 0).Format(1234)))

	// A value of each type, through the method of Format that takes it.
	unlimited, err := Skeleton(en, "precision-unlimited")
	test.RequireNoErr(t, err)
	requireValue(t, unlimited, float32(0.1), "0.1")
	requireValue(t, unlimited, int8(math.MinInt8), "-128")
	requireValue(t, unlimited, uint64(math.MaxUint32), "4,294,967,295")
	b, o := unlimited.AppendInt([]byte("x"), math.MinInt64)
	test.RequireEqual(t, "x-9,223,372,036,854,775,808", string(b))
	test.RequireEqual(t, plural.Operands{I: 1e18 + 223372036854775808}, o)
	b, o = unlimited.AppendUint(nil, math.MaxUint64)
	test.RequireEqual(t, "18,446,744,073,709,551,615", string(b))
	test.RequireEqual(t, plural.Operands{I: 1e18 + 446744073709551615}, o)
}

// TestSkeletonArithmetic ensures that formats by [Skeleton] round, scale and
// truncate numbers as ICU does, with the decimal arithmetic of 34 digits that
// ICU uses for increments and scales.
func TestSkeletonArithmetic(t *testing.T) {
	en := locale.MustParse("en")
	for _, c := range [...]struct {
		skeleton string
		x        float64
		expect   string
	}{
		// Quotients of more than 34 digits round half to even.
		{"precision-increment/7", 1234.5678, "1,232"},
		{"precision-increment/0.3", 1234.5678, "1,234.5"},
		{"precision-increment/0.03", 0.1, "0.09"},
		{"precision-increment/0.000007", 1, "0.999999"},
		{"precision-increment/0.01", 1234.5678, "1,234.57"},
		{"precision-increment/0.01 rounding-mode-up", 0.001, "0.01"},
		{"scale/5E-1", 1234.5, "617.25"},
		{"scale/-2.5E-2", 1234.5, "-30.8625"},
		{"scale/0", 5, "0"},
		{"scale/0", -5, "-0"},
		{"scale/0E9999999", 5, "0"},
		// The largest and the smallest power of 10.
		{"scale/1E999 group-off", 2, "2" + strings.Repeat("0", 999)},
		{"scale/9.5E999 group-off", 2, "19" + strings.Repeat("0", 999)},
		{
			"scale/1E-999 precision-unlimited", 2,
			"0." + strings.Repeat("0", 998) + "2",
		},
		// A product of more than 34 digits leaves the number as it is.
		{"scale/1.23456789012345678901234567891", 12345678.9, "12,345,678.9"},
		{"scale/1.23456789012345678901234567891", 0.1, "0.123457"},
		{"scale/2.000000000000000000000000000000002 precision-unlimited", 5, "5"},
		{
			"scale/1.000000000000000000000000000000001 precision-unlimited", 30,
			"30.00000000000000000000000000000003",
		},
		{"integer-width/##", 1203.5, "3.5"},
		{"integer-width/##", 100, "0"},
		// Rounding up to a larger magnitude keeps the fraction digits
		// unless the significant digits are strict.
		{".0/@###", 999.95, "1,000.0"},
		{".0/@###s", 999.95, "1,000"},
		{".00/@@#r", 9.995, "10.00"},
		{".0/@#", 9.96, "10.0"},
	} {
		f, err := Skeleton(en, c.skeleton)
		test.RequireNoErr(t, err, "%q", c.skeleton)
		test.RequireEqual(t, c.expect, str(f.FormatFloat(c.x)), "%q %v", c.skeleton, c.x)
	}
}

// TestUnescape ensures that unescape replaces the special characters of affixes
// with their symbols and keeps those in quotes, as ICU does.
func TestUnescape(t *testing.T) {
	s := &symbols{percent: "P", perMille: "M", plus: "p", minus: "m", approx: "a"}
	for _, c := range [...]struct {
		a, minus, expect string
		perMille         bool
	}{
		{"", "-", "", false},
		{"-", "-", "m", false},
		{"-", "+", "p", false},
		{"-+~%‰¤x", "-", "mpaPM¤x", false},
		{"-%", "+", "pM", true},
		{"-x", "~-", "amx", false},
		{"-x", "~+", "apx", false},
		{"'-+~%‰¤'", "-", "-+~%‰¤", false},
		{"'-%'", "+", "+‰", true},
		{"'-'", "~-", "~-", false},
		{"'it''s'''", "-", "it's'", false},
		{"¤¤¤ ", "-", "¤ ", false},
	} {
		test.RequireEqual(t,
			c.expect,
			unescape(c.a, s, c.minus, c.perMille),
			"%q %q %v", c.a, c.minus, c.perMille)
	}
}

// TestSkeletonUnit ensures that [Skeleton] returns the format of the numbers
// alone with [ErrUnit] for a skeleton that names a unit, which ICU writes
// as in the comments.
func TestSkeletonUnit(t *testing.T) {
	for _, c := range [...]struct {
		tag, skeleton string
		x             float64
		expect        string
	}{
		// 1,234.5 m
		{"en", "measure-unit/length-meter", 1234.5, "1,234.5"},
		// 1.234,6 m/s
		{"de", "unit/meter-per-second .0", 1234.56, "1.234,6"},
		// -1,234.50 euros
		{"en", "currency/EUR unit-width-full-name", -1234.5, "-1,234.50"},
		// 1.2K%
		{"en", "percent compact-short", 1234, "1.2K"},
		// 1,234.5 percent
		{"en", "percent unit-width-full-name", 1234.5, "1,234.5"},
		// -1,2 million ‰
		{"fr", "permille compact-long", -1234567, "-1,2 million"},
	} {
		f, err := Skeleton(locale.MustParse(c.tag), c.skeleton)
		test.RequireErrIs(t, ErrUnit, err, "%s %q", c.tag, c.skeleton)
		test.RequireEqual(t,
			`number: skeleton "`+c.skeleton+`": names a unit`,
			err.Error())
		test.RequireEqual(t,
			c.expect,
			str(f.FormatFloat(c.x)),
			"%s %q", c.tag, c.skeleton)
	}
	// A usage converts the unit, as package unit does.
	_, err := Skeleton(locale.MustParse("en"), "measure-unit/length-meter usage/road")
	test.RequireErrIs(t, ErrUnit, err)
}

// skeletonErrs are skeletons that [Skeleton] rejects,
// with the error that its error wraps.
var skeletonErrs = [...]struct {
	skeleton string
	err      error
}{
	{"compact-short compact-long", ErrSyntax},
	{"currency/EU", ErrSyntax},
	// ICU fails to format by these.
	{"precision-increment/0", numskel.ErrRange},
	{"precision-increment/1E1000", numskel.ErrRange},
	{"precision-increment/" + strings.Repeat("9", 20), numskel.ErrRange},
	{".0/@" + strings.Repeat("#", 999), numskel.ErrRange},
	// The keywords of tags aren't numbering systems.
	{"numbering-system/native", ErrSyntax},
	{"numbering-system/xyz", ErrSyntax},
	{"usage/road", ErrUnsupported},
	{"percent usage/default", ErrUnsupported},
	{"rounding-mode-unnecessary", ErrUnsupported},
	{"currency/XYZ", ErrUnsupported},
	// The products of ICU keep 34 digits.
	{"scale/1." + strings.Repeat("1", 34), ErrUnsupported},
	// ICU formats by these, except by exponents of about a million and more.
	{"scale/1E1000", ErrUnsupported},
	{"scale/-2.5E1000", ErrUnsupported},
	{"scale/10E999", ErrUnsupported},
	{"scale/9E-1000", ErrUnsupported},
	{"scale/0." + strings.Repeat("0", 999) + "1", ErrUnsupported},
	{"scale/1E9999999", ErrUnsupported},
	{"scale/1E-99999999999999999999", ErrUnsupported},
}

// TestSkeletonErr ensures that [Skeleton] rejects invalid skeletons, and those
// with options that it doesn't support, with the zero [Format] and a [SkeletonError]
// that wraps either [ErrSyntax] or [ErrUnsupported], as [SkeletonValidityError] does.
func TestSkeletonErr(t *testing.T) {
	en := locale.MustParse("en")
	for _, c := range skeletonErrs {
		f, err := Skeleton(en, c.skeleton)
		test.RequireErrIs(t, c.err, err, "%.40q", c.skeleton)
		test.RequireTrue(t,
			errors.Is(err, ErrSyntax) != errors.Is(err, ErrUnsupported),
			"%.40q", c.skeleton)
		test.RequireTrue(t, errors.As(err, new(SkeletonError)), "%.40q", c.skeleton)
		test.RequireErrContains(t, err, fmt.Sprintf("number: skeleton %q: ", c.skeleton))
		test.RequireEqual(t, Format{}, f, "%.40q", c.skeleton)
		test.RequireErrIs(t,
			c.err,
			SkeletonValidityError(c.skeleton).Unwrap(),
			"%.40q", c.skeleton)
	}
}

// testSkeletons returns the distinct skeletons of testdata/skeletons.txt
// and [skeletonErrs].
func testSkeletons(tb testing.TB) []string {
	tb.Helper()
	data, err := os.ReadFile("testdata/skeletons.txt")
	test.RequireNoErr(tb, err)
	var skeletons []string
	for line := range strings.Lines(string(data)) {
		if fields := strings.Split(line, "\t"); len(fields) > 1 && line[0] != '#' {
			skeletons = append(skeletons, fields[1])
		}
	}
	for _, c := range skeletonErrs {
		skeletons = append(skeletons, c.skeleton)
	}
	slices.Sort(skeletons)
	return slices.Compact(skeletons)
}

// TestValidateSkeleton ensures that [ValidateSkeleton] returns the error of
// [Skeleton] in every locale, unless it wraps [ErrUnit], for the skeletons of
// testdata/skeletons.txt and [skeletonErrs].
func TestValidateSkeleton(t *testing.T) {
	skeletons := testSkeletons(t)
	for i := range localeIDs.Len() {
		tag := locale.MustParse(localeIDs.Key(i))
		for _, s := range skeletons {
			_, err := Skeleton(tag, s)
			if errors.Is(err, ErrUnit) {
				err = nil
			}
			test.RequireEqual(t, fmt.Sprint(err), fmt.Sprint(ValidateSkeleton(s)),
				"%s %.40q", tag, s)
		}
	}
}

// TestSkeletonValidityError ensures that [SkeletonValidityError] returns
// the zero [SkeletonError] for a valid skeleton.
func TestSkeletonValidityError(t *testing.T) {
	err := SkeletonValidityError("percent")
	test.RequireTrue(t, err.IsZero())
	test.RequireEqual(t, SkeletonError{}, err)
	test.RequireEqual(t, "number: valid skeleton", err.Error())
	test.RequireNoErr(t, err.Unwrap())
}

// TestSkeletonValidityErrorAllocs ensures that [SkeletonValidityError]
// doesn't allocate, whether the skeleton is valid or not.
func TestSkeletonValidityErrorAllocs(t *testing.T) {
	skeletons := append(testSkeletons(t),
		"compact-short currency/eur", "unit/meter usage/road",
		"measure-unit/length-meter unit-width-full-name",
		"numbering-system/arab percent scale/0.5 .00",
		"precision-increment/5e-1", "scale/1e3")
	for _, s := range skeletons {
		allocs := testing.AllocsPerRun(10, func() { _ = SkeletonValidityError(s) })
		test.RequireEqual(t, 0.0, allocs, "%.40q", s)
	}
}

// FuzzSkeletonValidityError ensures that [SkeletonValidityError] doesn't
// allocate, and that it and [ValidateSkeleton] return the error of [Skeleton],
// unless it wraps [ErrUnit].
func FuzzSkeletonValidityError(f *testing.F) {
	for _, s := range testSkeletons(f) {
		f.Add(s)
	}
	en := locale.MustParse("en")
	f.Fuzz(func(t *testing.T, s string) {
		_, err := Skeleton(en, s)
		if errors.Is(err, ErrUnit) {
			err = nil
		}
		checkErr := SkeletonValidityError(s)
		validateErr := ValidateSkeleton(s)
		test.RequireEqual(t, err == nil, checkErr.IsZero(), "%.40q", s)
		test.RequireEqual(t, err == nil, validateErr == nil, "%.40q", s)
		if err != nil {
			test.RequireEqual(t, err.Error(), checkErr.Error(), "%.40q", s)
			test.RequireEqual(t, err.Error(), validateErr.Error(), "%.40q", s)
		}
		allocs := testing.AllocsPerRun(10, func() { _ = SkeletonValidityError(s) })
		test.RequireEqual(t, 0.0, allocs, "%.40q", s)
	})
}

// TestSkeletonAllocs ensures that the Append methods of formats by [Skeleton]
// don't allocate if dst has room.
func TestSkeletonAllocs(t *testing.T) {
	tag := locale.MustParse("ar-EG")
	var formats []Format
	for _, s := range [...]string{
		"", "compact-long", "currency/EUR sign-accounting", "scientific/+ee .00",
		"precision-increment/0.05 scale/0.5", "percent integer-width/*000",
	} {
		f, err := Skeleton(tag, s)
		test.RequireNoErr(t, err, "%q", s)
		formats = append(formats, f)
	}
	var buf [128]byte
	allocs := testing.AllocsPerRun(100, func() {
		for _, f := range formats {
			_, _ = f.AppendFloat(buf[:0], -1234567.891)
			_, _ = f.AppendFloat(buf[:0], math.NaN())
			_, _ = f.AppendInt(buf[:0], math.MinInt64)
			_, _ = f.Append(buf[:0], float32(0.1))
		}
	})
	test.RequireEqual(t, 0.0, allocs)
}

// TestSkeletonNewAllocs ensures that [Skeleton] allocates its format, the compact
// affixes, the error, and the affixes that differ from their pattern, but no more.
func TestSkeletonNewAllocs(t *testing.T) {
	for _, c := range [...]struct {
		tag, skeleton string
		allocs        float64
	}{
		{"en", "", 1},
		{"en", "percent", 1},
		{"en", "measure-unit/length-meter unit-width-full-name", 2},
		{"en", "compact-short", 2},
		{"en", "scientific/+ee .00", 1},
		// -¤, +¤, ~¤, ~-¤ and ~+¤.
		{"en", "currency/EUR", 6},
		{"sv", "currency/EUR", 1},
		// Mio., Mrd. and Bio., 3 times each.
		{"de-CH", "compact-short", 11},
	} {
		tag := locale.MustParse(c.tag)
		allocs := testing.AllocsPerRun(100, func() { _, _ = Skeleton(tag, c.skeleton) })
		test.RequireEqual(t, c.allocs, allocs, "%s %q", c.tag, c.skeleton)
	}
}

// BenchmarkSkeleton measures [Skeleton].
func BenchmarkSkeleton(b *testing.B) {
	tag := locale.MustParse("de-CH")
	for _, s := range [...]string{"compact-short", "currency/EUR sign-accounting .00"} {
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_, _ = Skeleton(tag, s)
			}
		})
	}
}

// BenchmarkSkeletonValidityError measures [SkeletonValidityError].
func BenchmarkSkeletonValidityError(b *testing.B) {
	for _, s := range [...]string{
		"compact-short", "currency/EUR sign-accounting .00",
		"measure-unit/length-meter unit-width-full-name",
		"numbering-system/arab scale/0.5 .00",
		// Invalid and unsupported:
		"currency/EU", "currency/XYZ",
	} {
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = SkeletonValidityError(s)
			}
		})
	}
}

// BenchmarkAppendSkeleton measures [Format.AppendFloat] for formats by [Skeleton].
func BenchmarkAppendSkeleton(b *testing.B) {
	tag := locale.MustParse("en")
	for _, s := range [...]string{
		"", "compact-short", "currency/EUR sign-accounting", "scientific .00",
	} {
		f, err := Skeleton(tag, s)
		test.RequireNoErr(b, err)
		b.Run(cmp.Or(s, "default"), func(b *testing.B) {
			var buf [64]byte
			for b.Loop() {
				_, _ = f.AppendFloat(buf[:0], 1234567.891)
			}
		})
	}
}

// rootSystem reports whether the skeleton s names a numbering system in which
// the locale of tag takes the data of the root locale.
func rootSystem(tag locale.Tag, s string) bool {
	_, name, ok := strings.Cut(s, "numbering-system/")
	if !ok {
		return false
	}
	name, _, _ = strings.Cut(name, " ")
	return rootData(tag, name)
}

// TestErrors ensures that the errors have the text and wrap the errors
// that [fmt.Errorf] would give them.
func TestErrors(t *testing.T) {
	test.RequireEqual(t, numskel.ErrSyntax, ErrSyntax)
	test.RequireEqual(t, "unsupported", ErrUnsupported.Error())
	for _, c := range [...]struct{ err, expect error }{
		{errUsage, fmt.Errorf("%w: usage without a unit", ErrUnsupported)},
		{errRounding, fmt.Errorf("%w: rounding-mode-unnecessary", ErrUnsupported)},
		{errCurrency, fmt.Errorf("%w: unknown currency", ErrUnsupported)},
		{errScale, fmt.Errorf("%w: scale of more than %d digits",
			ErrUnsupported, precisionDigits)},
		{errScalePower, fmt.Errorf("%w: scale with a power of 10 over %d or under -%d",
			ErrUnsupported, maxDigits, maxDigits)},
	} {
		test.RequireSameErr(t, c.expect, c.err)
	}
}
