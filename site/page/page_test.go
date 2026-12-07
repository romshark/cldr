package page

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/datetime"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/site/demo"
)

// TestAppendExample ensures that the calls of appendExample allocate as
// its comments say.
func TestAppendExample(t *testing.T) {
	tag := locale.MustParse("de-CH")
	n := number.Currency(tag, currency.CHF)
	d := datetime.Date(tag, datetime.Full)
	tm := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	buf := make([]byte, 0, 64)
	var s string
	for _, tc := range []struct {
		name   string
		allocs float64
		f      func()
	}{
		{"FormatFloat", 1, func() { s, _ = n.FormatFloat(1234.5) }},
		{"AppendFloat", 0, func() { buf, _ = n.AppendFloat(buf[:0], 1234.5) }},
		{"Format", 1, func() { s = d.Format(tm) }},
		{"Append", 0, func() { buf = d.Append(buf[:0], tm) }},
	} {
		test.RequireEqual(t, tc.allocs, testing.AllocsPerRun(100, tc.f), tc.name)
	}
	_ = s
}

// TestUsageIcons ensures that static/icons has an icon for each usage.
func TestUsageIcons(t *testing.T) {
	for _, u := range demo.Usages {
		icon, ok := usageIcons[u]
		test.RequireTrue(t, ok, u)
		_, err := os.Stat(filepath.Join("..", "static", "icons", icon+".svg"))
		test.RequireNoErr(t, err, u)
	}
}

// TestBenchCharts ensures that bench/charts has both versions of each
// Performance chart.
func TestBenchCharts(t *testing.T) {
	for _, c := range benchCharts {
		for _, f := range []string{c.Name + ".svg", c.Name + "-dark.svg"} {
			_, err := os.Stat(filepath.Join("..", "..", "bench", "charts", f))
			test.RequireNoErr(t, err, f)
		}
	}
}
