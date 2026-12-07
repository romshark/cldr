package zonehook_test

import (
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/internal/zonehook"
)

// TestRegion ensures that [zonehook.Region] numbers regions of two letters
// and of three digits apart, and returns 0 for anything else.
func TestRegion(t *testing.T) {
	for r, expect := range map[string]uint16{
		"AA": 1, "AB": 2, "DE": 83, "ZZ": 676,
		"000": 1000, "001": 1001, "419": 1419, "999": 1999,
		"": 0, "D": 0, "de": 0, "DEU": 0, "41": 0, "41A": 0, "A1": 0, "4190": 0,
	} {
		test.RequireEqual(t, expect, zonehook.Region(r), r)
	}
}
