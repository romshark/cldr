package locale

import (
	"bufio"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestRegionContains ensures that [RegionContains] follows the territory containment.
func TestRegionContains(t *testing.T) {
	f := func(t *testing.T, group, region string, expect bool) {
		t.Helper()
		actual := RegionContains(group, region)
		test.RequireEqual(t, expect, actual, "%s %s", group, region)
	}

	f(t, "001", "DE", true)
	f(t, "150", "DE", true)
	f(t, "155", "DE", true)
	f(t, "419", "MX", true)
	f(t, "003", "MX", true)
	f(t, "019", "MX", true)
	f(t, "EU", "DE", true)
	f(t, "EZ", "DE", true)
	f(t, "UN", "DE", true)
	f(t, "009", "AQ", true)
	f(t, "QO", "AQ", true)
	f(t, "039", "XK", true)
	f(t, "EU", "CH", false)
	f(t, "150", "CY", false)
	f(t, "145", "CY", true)
	f(t, "DE", "150", false)
	f(t, "155", "150", false)
	f(t, "005", "MX", false)
	// Groupings in larger regions.
	f(t, "001", "EU", true)
	f(t, "019", "419", true)
	f(t, "019", "003", true)
	f(t, "002", "202", true)
	f(t, "150", "EU", false)
	f(t, "EU", "EZ", false)
	// A region contains itself, if valid.
	f(t, "DE", "DE", true)
	f(t, "001", "001", true)
	f(t, "EU", "EU", true)
	f(t, "ZZ", "ZZ", true)
	f(t, "XA", "XA", true)
	f(t, "YY", "YY", false)
	// Regions outside 001.
	f(t, "001", "ZZ", false)
	f(t, "001", "XA", false)
	f(t, "001", "YY", false)
	f(t, "ZZ", "DE", false)
	// Case and aliases.
	f(t, "eu", "de", true)
	f(t, "Eu", "dE", true)
	f(t, "150", "276", true)
	f(t, "QU", "DE", true)
	f(t, "QU", "EU", true)
	f(t, "151", "SU", true)
	f(t, "SU", "RU", true)
	// Ill-formed codes.
	f(t, "", "", false)
	f(t, "001", "", false)
	f(t, "", "DE", false)
	f(t, "001", "DEU", false)
	f(t, "001", "D1", false)
	f(t, "01", "DE", false)
	f(t, "0001", "DE", false)
}

// TestRegionContainsDeprecated ensures that deprecated codes stay in their groups.
func TestRegionContainsDeprecated(t *testing.T) {
	// The groups of status deprecated in territoryContainment.json.
	for group, regions := range map[string][]string{
		"001": {"QU"},
		"017": {"ZR"},
		"029": {"AN"},
		"035": {"BU", "TP"},
		"039": {"CS", "YU"},
		"145": {"NT", "YD"},
		"151": {"SU"},
		"155": {"DD", "FX"},
	} {
		for _, r := range regions {
			test.RequireTrue(t, RegionContains(group, r), "%s %s", group, r)
		}
	}
}

// TestSubregions ensures that [Subregions] yields direct subregions, sorted.
func TestSubregions(t *testing.T) {
	f := func(t *testing.T, region string, expect ...string) {
		t.Helper()
		actual := slices.Collect(Subregions(region))
		test.RequireDeepEqual(t, expect, actual, "%s", region)
	}

	f(t, "001", "002", "009", "019", "142", "150")
	f(t, "019", "005", "013", "021", "029")
	f(t, "419", "005", "013", "029")
	f(t, "150", "039", "151", "154", "155")
	f(t, "155", "AT", "BE", "CH", "DE", "FR", "LI", "LU", "MC", "NL")
	f(t, "QO", "AC", "AQ", "CP", "DG", "TA")
	f(t, "qo", "AC", "AQ", "CP", "DG", "TA")
	f(t, "QU", slices.Collect(Subregions("EU"))...)
	f(t, "DE")
	f(t, "ZZ")
	f(t, "SU")
	f(t, "YY")
	f(t, "")
	f(t, "0001")
}

// TestSubregionsTree ensures that the [Subregions] of 001 form a tree of depth 3.
func TestSubregionsTree(t *testing.T) {
	seen := make(map[string]bool)
	var visit func(region string, depth int)
	visit = func(region string, depth int) {
		test.RequireFalse(t, seen[region], "%s twice", region)
		seen[region] = true
		leaf := true
		for r := range Subregions(region) {
			leaf = false
			test.RequireTrue(t, RegionContains(region, r), "%s %s", region, r)
			visit(r, depth+1)
		}
		if leaf {
			test.RequireEqual(t, 3, depth, "%s", region)
		}
	}
	visit("001", 0)
	test.RequireTrue(t, len(seen) > 250, "%d regions", len(seen))
}

// TestRegionsICU ensures that [Subregions] and [RegionContains] agree with ICU.
func TestRegionsICU(t *testing.T) {
	file, err := os.Open("testdata/regions.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	subregions := make(map[string][]string)
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		region, sub, _ := strings.Cut(line, "\t")
		subregions[region] = slices.Collect(strings.FieldsSeq(sub))
	}
	test.RequireNoErr(t, s.Err())
	if len(subregions) < 250 {
		t.Fatalf("only %d regions", len(subregions))
	}

	// ICU ignores the groupings in larger regions.
	edges := map[string][]string{
		"001": {"EU", "EZ", "UN"},
		"002": {"202"},
		"019": {"003", "419"},
	}
	for region, sub := range subregions {
		actual := slices.Collect(Subregions(region))
		test.RequireDeepEqual(t, sub, actual, "%s", region)
		edges[region] = append(edges[region], sub...)
	}
	var contains func(group, region string) bool
	contains = func(group, region string) bool {
		return group == region || slices.ContainsFunc(edges[group],
			func(r string) bool { return contains(r, region) })
	}
	for group := range subregions {
		for region := range subregions {
			test.RequireEqual(t,
				contains(group, region),
				RegionContains(group, region),
				"%s %s", group, region)
		}
	}
}

// TestContainmentRegions ensures that [containmentIndex] can skip canonicalizeID.
func TestContainmentRegions(t *testing.T) {
	for i := range containmentRegions.Len() {
		r := containmentRegions.Key(i)
		c, ok := canonicalRegion(r)
		test.RequireTrue(t, ok, "%s", r)
		test.RequireEqual(t, r, c)
		test.RequireTrue(t, regions.contains(r), "%s", r)
	}
}

// TestRegionContainsAllocs ensures that [RegionContains] doesn't allocate.
func TestRegionContainsAllocs(t *testing.T) {
	// Only unknown codes in lowercase, such as yy, allocate.
	for _, p := range [...][2]string{
		{"150", "DE"},
		{"eu", "de"},
		{"151", "SU"},
		{"150", "276"},
		{"001", "ZZ"},
		{"001", "YY"},
		{"ZZ", "ZZ"},
	} {
		allocs := testing.AllocsPerRun(100, func() { _ = RegionContains(p[0], p[1]) })
		test.RequireEqual(t, 0.0, allocs, "%s %s", p[0], p[1])
	}
}

// TestSubregionsAllocs ensures that ranging over [Subregions] doesn't allocate.
func TestSubregionsAllocs(t *testing.T) {
	for _, r := range [...]string{"001", "UN", "qu", "DE", "YY"} {
		allocs := testing.AllocsPerRun(100, func() {
			for range Subregions(r) {
			}
		})
		test.RequireEqual(t, 0.0, allocs, "%s", r)
	}
}

// BenchmarkRegionContains measures [RegionContains].
func BenchmarkRegionContains(b *testing.B) {
	for _, p := range [...][2]string{
		{"150", "DE"}, {"419", "MX"}, {"EU", "CH"}, {"151", "SU"},
	} {
		b.Run(p[0]+"-"+p[1], func(b *testing.B) {
			for b.Loop() {
				_ = RegionContains(p[0], p[1])
			}
		})
	}
}

// BenchmarkSubregions measures ranging over [Subregions].
func BenchmarkSubregions(b *testing.B) {
	for _, r := range [...]string{"419", "UN", "DE"} {
		b.Run(r, func(b *testing.B) {
			for b.Loop() {
				for range Subregions(r) {
				}
			}
		})
	}
}
