package unit

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestSystemsICU ensures that [SystemOf], [TemperatureSystemOf] and [PaperSizeOf]
// match ICU in testdata/systems.txt.
func TestSystemsICU(t *testing.T) {
	file, err := os.Open("testdata/systems.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	count := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 3 && len(fields) != 4 {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		test.RequireEqual(t, fields[1], SystemOf(tag).String(), "%s", tag)
		test.RequireEqual(t, fields[2], PaperSizeOf(tag).String(), "%s", tag)
		if len(fields) == 4 {
			test.RequireEqual(t, fields[3], TemperatureSystemOf(tag).String(), "%s", tag)
		}
		count++
	}
	test.RequireNoErr(t, s.Err())
	if count < 250 {
		t.Fatalf("only %d locales", count)
	}
}

// TestSystemOf ensures that [SystemOf] and [TemperatureSystemOf] prefer
// the keyword ms, which testdata/systems.txt lacks.
func TestSystemOf(t *testing.T) {
	f := func(t *testing.T, tag string, expect, expectTemperature System) {
		t.Helper()
		test.RequireEqual(t, expect, SystemOf(locale.MustParse(tag)), "%s", tag)
		test.RequireEqual(t,
			expectTemperature,
			TemperatureSystemOf(locale.MustParse(tag)),
			"%s", tag)
	}

	f(t, "en-US", USSystem, USSystem)
	f(t, "en-PR", MetricSystem, USSystem)
	f(t, "en-LR", USSystem, MetricSystem)
	f(t, "en-US-u-ms-metric", MetricSystem, MetricSystem)
	f(t, "de-u-ms-ussystem", USSystem, USSystem)
	f(t, "en-LR-u-ms-ussystem", USSystem, USSystem)
	f(t, "en-u-ms-uksystem", UKSystem, UKSystem)
	// [locale.Parse] replaces the old imperial with uksystem.
	f(t, "de-u-ms-imperial", UKSystem, UKSystem)
	f(t, "en-GB-u-ms-xyz", UKSystem, UKSystem)
	f(t, "de-u-ms-ussystem-rg-gbzzzz", USSystem, USSystem)
	// mu doesn't change the measurement system.
	f(t, "en-u-mu-celsius", USSystem, USSystem)
	// [locale.Parse] replaces the deprecated BU with MM.
	f(t, "my-BU", UKSystem, MetricSystem)
	f(t, "en-419", MetricSystem, MetricSystem)
	f(t, "en-ZZ", MetricSystem, MetricSystem)
}

// TestPaperSizeOf ensures that [PaperSizeOf] ignores the keyword ms.
func TestPaperSizeOf(t *testing.T) {
	f := func(t *testing.T, tag string, expect PaperSize) {
		t.Helper()
		test.RequireEqual(t, expect, PaperSizeOf(locale.MustParse(tag)), "%s", tag)
	}

	f(t, "en-US", USLetter)
	f(t, "en-US-u-ms-metric", USLetter)
	f(t, "de-u-ms-ussystem", A4)
	f(t, "en-GB-u-rg-cazzzz", USLetter)
	f(t, "en-US-u-rg-gb", USLetter)
}

// TestSystemString ensures that [System.String] returns the values of the keyword ms.
func TestSystemString(t *testing.T) {
	test.RequireEqual(t, "metric", MetricSystem.String())
	test.RequireEqual(t, "ussystem", USSystem.String())
	test.RequireEqual(t, "uksystem", UKSystem.String())
	test.RequireEqual(t, "System(3)", System(3).String())
}

// TestPaperSize ensures that [PaperSize.String] and [PaperSize.Millimeters] cover
// every paper size.
func TestPaperSize(t *testing.T) {
	f := func(t *testing.T, p PaperSize, expect string, expectW, expectH float64) {
		t.Helper()
		test.RequireEqual(t, expect, p.String())
		w, h := p.Millimeters()
		test.RequireEqual(t, expectW, w, "%s", expect)
		test.RequireEqual(t, expectH, h, "%s", expect)
	}

	f(t, A4, "A4", 210, 297)
	f(t, USLetter, "US-Letter", 215.9, 279.4)
	f(t, PaperSize(2), "PaperSize(2)", 0, 0)
}

// TestSystemAllocs ensures that [SystemOf], [TemperatureSystemOf] and
// [PaperSizeOf] don't allocate.
func TestSystemAllocs(t *testing.T) {
	tags := []locale.Tag{
		locale.MustParse("en"), locale.MustParse("en-GB"),
		locale.MustParse("de-u-ms-ussystem"), locale.MustParse("en-u-rg-gbzzzz"),
	}
	allocs := testing.AllocsPerRun(100, func() {
		for _, tag := range tags {
			_ = SystemOf(tag)
			_ = TemperatureSystemOf(tag)
			_ = PaperSizeOf(tag)
		}
	})
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkSystemOf measures [SystemOf] of tags with and without a region.
func BenchmarkSystemOf(b *testing.B) {
	for _, tag := range [...]string{"en-GB", "en"} {
		b.Run(tag, func(b *testing.B) {
			l := locale.MustParse(tag)
			for b.Loop() {
				_ = SystemOf(l)
			}
		})
	}
}
