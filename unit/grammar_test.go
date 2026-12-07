package unit

import (
	"bufio"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestCasesICU ensures that [Format.WithCase] and [Format.Gender] match ICU
// on testdata/cases.txt.
func TestCasesICU(t *testing.T) {
	file, err := os.Open("testdata/cases.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	count := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Locale, case, unit and gender, then pairs of a number and its format.
		fields := strings.Split(line, "\t")
		c := slices.Index(caseNames[:], fields[1])
		if len(fields)%2 != 0 || c < 0 {
			t.Fatalf("line %q", line)
		}
		f := Long(locale.MustParse(fields[0]), MustParse(fields[2])).WithCase(Case(c))
		test.RequireEqual(t,
			strings.Trim(fields[3], "-"),
			f.Gender().String(),
			"%s %s", fields[0], fields[2])
		for i := 4; i < len(fields); i += 2 {
			x, err := strconv.ParseFloat(fields[i], 64)
			test.RequireNoErr(t, err)
			test.RequireEqual(t,
				fields[i+1],
				str(f.FormatFloat(x)),
				"%s %s %s %s", fields[0], fields[1], fields[2], fields[i])
			count++
		}
	}
	test.RequireNoErr(t, s.Err())
	if count < 3000 {
		t.Fatalf("only %d formats", count)
	}
}

// TestGendersICU ensures that [Format.Gender] matches ICU in every width
// on testdata/genders.txt.
func TestGendersICU(t *testing.T) {
	file, err := os.Open("testdata/genders.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var units []Unit
	count := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if units == nil {
			if fields[0] != "units" {
				t.Fatalf("line %q", line)
			}
			for _, id := range fields[1:] {
				units = append(units, MustParse(id))
			}
			continue
		}
		if len(fields) != len(units)+1 {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		for i, u := range units {
			for _, f := range [...]Format{Long(tag, u), Short(tag, u), Narrow(tag, u)} {
				test.RequireEqual(t,
					strings.Trim(fields[i+1], "-"),
					f.Gender().String(),
					"%s %s", tag, u)
			}
			count++
		}
	}
	test.RequireNoErr(t, s.Err())
	if count < 10000 {
		t.Fatalf("only %d genders", count)
	}
}

// TestWithCase ensures that [Format.WithCase] applies to long names only,
// in skeletons too, and that unknown cases leave the nominative.
func TestWithCase(t *testing.T) {
	f := func(t *testing.T, format Format, x float64, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, str(format.FormatFloat(x)), "%v", x)
	}
	de, ru := locale.MustParse("de"), locale.MustParse("ru")

	f(t, Long(de, Day).WithCase(Dative), 5, "5 Tagen")
	f(t, Long(de, Day).WithCase(Dative).WithCase(Nominative), 5, "5 Tage")
	f(t, Long(de, Day).WithCase(Genitive).WithFractionDigits(1, 1), 1, "1,0 Tage")
	f(t, Long(ru, Day).WithCase(Instrumental), 5, "5 днями")
	f(t, Long(ru, Kilometer).WithCase(Dative), 2, "2 километрам")
	f(t, Short(de, Day).WithCase(Dative), 5, "5 Tg.")
	f(t, Long(de, Day).WithCase(Vocative), 5, "5 Tage")
	f(t, Long(de, Day).WithCase(Case(200)), 5, "5 Tage")
	f(t, Long(de, MustParse("kilometer-per-day")).WithCase(Dative), 5,
		"5 Kilometern pro Tag")
	f(t, Format{}.WithCase(Dative), 5, "5")

	sk := func(tag locale.Tag, s string) Format {
		f, err := Skeleton(tag, s)
		test.RequireNoErr(t, err)
		return f.WithCase(Dative)
	}
	f(t, sk(de, "unit/day unit-width-full-name"), 5, "5 Tagen")
	f(t, sk(de, "unit/day"), 5, "5 Tg.")
	f(t, sk(de, "unit/meter usage/person-height unit-width-full-name"), 1.8,
		"180 Zentimetern")
	f(t, sk(de, "currency/EUR unit-width-full-name"), 5, "5,00 Euro")
	// WithCase copies the candidates of a usage.
	height, err := Skeleton(de, "unit/meter usage/person-height unit-width-full-name")
	test.RequireNoErr(t, err)
	_ = height.WithCase(Dative)
	f(t, height, 1.8, "180 Zentimeter")
}

// TestGender ensures that [Format.Gender] covers units per others, usages,
// currencies and the zero [Format].
func TestGender(t *testing.T) {
	f := func(t *testing.T, format Format, expect Gender) {
		t.Helper()
		test.RequireEqual(t, expect, format.Gender())
	}
	de := locale.MustParse("de")
	sk := func(tag locale.Tag, s string) Format {
		f, err := Skeleton(tag, s)
		test.RequireNoErr(t, err)
		return f
	}

	f(t, Long(de, Hour), Feminine)
	f(t, Narrow(de, Hour), Feminine)
	f(t, Long(locale.MustParse("en"), Hour), 0)
	f(t, Long(de, MustParse("second-per-gigabyte")), Feminine)
	f(t, Long(de, MustParse("gigabyte-per-second")), Neuter)
	// Roads take meters and kilometers.
	f(t, sk(de, "unit/meter usage/road"), Masculine)
	// Durations take Tage and Stunden, whose genders differ.
	f(t, sk(de, "unit/hour usage/default"), 0)
	f(t, sk(locale.MustParse("en-US"), "unit/meter usage/person-height"), 0)
	f(t, sk(de, "currency/EUR unit-width-full-name"), 0)
	// ICU writes short percentages without unit names.
	f(t, sk(de, "percent"), 0)
	f(t, sk(de, "percent unit-width-full-name"), Neuter)
	f(t, Format{}, 0)
}

// TestCaseString ensures that [Case.String] returns the names of CLDR.
func TestCaseString(t *testing.T) {
	test.RequireEqual(t, "nominative", Nominative.String())
	test.RequireEqual(t, "locativecopulative", LocativeCopulative.String())
	test.RequireEqual(t, "vocative", Vocative.String())
	test.RequireEqual(t, "Case(28)", Case(28).String())
}

// TestGenderString ensures that [Gender.String] returns the names of CLDR.
func TestGenderString(t *testing.T) {
	test.RequireEqual(t, "", Gender(0).String())
	test.RequireEqual(t, "animate", Animate.String())
	test.RequireEqual(t, "personal", Personal.String())
	test.RequireEqual(t, "Gender(8)", Gender(8).String())
}

// TestCaseAllocs ensures that [Format.WithCase] and [Format.Gender] don't allocate
// without a usage.
func TestCaseAllocs(t *testing.T) {
	tag := locale.MustParse("de")
	u := MustParse("liter-per-pint-metric")
	var buf [64]byte
	allocs := testing.AllocsPerRun(100, func() {
		f := Long(tag, u).WithCase(Dative)
		_, _ = f.AppendFloat(buf[:0], 5)
		_ = f.Gender()
	})
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkWithCase measures [Format.WithCase] of a unit and a unit per another.
func BenchmarkWithCase(b *testing.B) {
	tag := locale.MustParse("ru")
	for _, u := range [...]Unit{Kilometer, MustParse("liter-per-megabyte")} {
		f := Long(tag, u)
		b.Run(u.String(), func(b *testing.B) {
			for b.Loop() {
				_ = f.WithCase(Dative)
			}
		})
	}
}
