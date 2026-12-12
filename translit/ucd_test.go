package translit

import (
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/test"
)

// TestFindName ensures that findName finds the values of the loose names of
// property values and binary properties, and fails on other names.
func TestFindName(t *testing.T) {
	for _, c := range [...]struct {
		name   string
		table  *phash.Table
		values []uint8
		want   uint8
	}{
		{"Nd", &gcNames, gcNamesValues[:], gcNd},
		{"Decimal_Number", &gcNames, gcNamesValues[:], gcNd},
		{"decimal number", &gcNames, gcNamesValues[:], gcNd},
		{"A", &cccNames, cccNamesValues[:], 230},
		{"Above", &cccNames, cccNamesValues[:], 230},
		{"Cased", &binaryNames, binaryNamesValues[:], binaryCased},
		{"CI", &binaryNames, binaryNamesValues[:], binaryCI},
		{"Case_Ignorable", &binaryNames, binaryNamesValues[:], binaryCI},
	} {
		v, ok := findName(c.table, c.values, c.name)
		test.RequireTrue(t, ok, "%q", c.name)
		test.RequireEqual(t, c.want, v, "%q", c.name)
	}
	for _, name := range [...]string{"", "Ndx", strings.Repeat("Nd", 20)} {
		_, ok := findName(&gcNames, gcNamesValues[:], name)
		test.RequireFalse(t, ok, "%q", name)
	}
	for _, name := range [...]string{"Greek", "Grek", "GREEK"} {
		v, ok := scriptValue(name)
		test.RequireTrue(t, ok, "%q", name)
		test.RequireEqual(t, "Grek", scriptCodes[v], "%q", name)
	}
	test.RequireEqual(t,
		0.0,
		testing.AllocsPerRun(10, func() {
			_, _ = findName(&gcNames, gcNamesValues[:], "Decimal_Number")
		}),
	)
}
