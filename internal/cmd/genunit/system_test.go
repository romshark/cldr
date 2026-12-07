package main

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestBuildMeasures ensures that [buildMeasures] keeps the regions that differ
// from 001, whose temperatures default to their measurement systems.
func TestBuildMeasures(t *testing.T) {
	measures, err := buildMeasures(map[string]map[string]string{
		"measurementSystem": {
			"001": "metric", "US": "US", "LR": "US", "DE": "metric",
		},
		"measurementSystem-category-temperature": {"LR": "metric", "PR": "US"},
		"paperSize": {
			"001": "A4", "US": "US-Letter", "CA": "US-Letter",
		},
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []measure{
		{"001", 0, 0, 0},
		{"CA", 0, 0, 1},
		{"LR", 1, 0, 0},
		{"PR", 0, 1, 0},
		{"US", 1, 1, 1},
	}, measures)
}

// TestBuildMeasuresErr ensures that [buildMeasures] fails on data that package
// unit can't express.
func TestBuildMeasuresErr(t *testing.T) {
	f := func(t *testing.T, data map[string]map[string]string, expect string) {
		t.Helper()
		_, err := buildMeasures(data)
		test.RequireErrContains(t, err, expect)
	}
	systems := map[string]string{"001": "metric"}
	papers := map[string]string{"001": "A4"}

	f(t, map[string]map[string]string{"paperSize": papers},
		"no measurementSystem of 001")
	f(t, map[string]map[string]string{"measurementSystem": systems},
		"no paperSize of 001")
	f(t, map[string]map[string]string{"measurementSystem-category-volume": {}},
		`unsupported: measurement data "measurementSystem-category-volume"`)
	f(t, map[string]map[string]string{"paperSize": {"419": "A4"}},
		`unsupported: region "419" in paperSize`)
	f(t, map[string]map[string]string{"measurementSystem": {"us": "US"}},
		`unsupported: region "us" in measurementSystem`)
	f(t, map[string]map[string]string{"measurementSystem": {"001": "SI"}},
		`unsupported: measurementSystem "SI" of 001`)
	f(t, map[string]map[string]string{
		"measurementSystem":                      systems,
		"measurementSystem-category-temperature": {"US": "imperial"},
	}, `unsupported: measurementSystem-category-temperature "imperial" of US`)
	f(t, map[string]map[string]string{
		"measurementSystem": systems, "paperSize": {"001": "A3"},
	}, `unsupported: paperSize "A3" of 001`)
}

// TestWriteMeasures ensures that [writeMeasures] keys the measures by the letters
// of their regions.
func TestWriteMeasures(t *testing.T) {
	var b bytes.Buffer
	writef := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	writeMeasures(writef, []measure{{"001", 0, 0, 0}, {"LR", 1, 0, 0}, {"US", 1, 1, 1}})
	test.RequireEqual(t, "var measures = [...]measure{\n"+
		"{0x0, MetricSystem, MetricSystem, A4}, // 001\n"+
		"{0x4c52, USSystem, MetricSystem, A4}, // LR\n"+
		"{0x5553, USSystem, USSystem, USLetter}, // US\n"+
		"}\n\n", b.String())
}
