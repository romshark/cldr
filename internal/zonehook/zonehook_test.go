package zonehook_test

import (
	"os"
	"strings"
	"testing"
	"time"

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

// TestID ensures that [zonehook.ID] returns the names of locations, the IDs
// in the paths of tz files, and the zone of a [time.Local] named Local.
func TestID(t *testing.T) {
	for name, expect := range map[string]string{
		"America/Los_Angeles":               "America/Los_Angeles",
		"US/Pacific":                        "US/Pacific",
		"UTC":                               "UTC",
		"/usr/share/zoneinfo/Europe/Berlin": "Europe/Berlin",
		"/etc/tz":                           "",
		"":                                  "",
	} {
		test.RequireEqual(t, expect, zonehook.ID(time.FixedZone(name, 0)), name)
	}
	file, err := os.Readlink("/etc/localtime")
	if err != nil || time.Local.String() != "Local" ||
		!strings.Contains(file, "zoneinfo/") {
		t.Skip("time.Local doesn't come from a link /etc/localtime")
	}
	test.RequireEqual(t,
		file[strings.LastIndex(file, "zoneinfo/")+len("zoneinfo/"):],
		zonehook.ID(time.Local))
}
