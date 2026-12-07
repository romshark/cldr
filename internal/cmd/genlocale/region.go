package main

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/phash"
)

// territoryContainment holds the data of RegionContains and Subregions
// in package locale.
type territoryContainment struct {
	// groups holds the regions that contain others, sorted.
	// The index of each is its bit in containers.
	groups []string
	// containers maps each region to the bits of the groups
	// that contain it, directly or not.
	containers map[string]uint64
	// subregions maps each group to the sorted regions it contains directly,
	// without those of a status, such as EU in 001-status-grouping.
	subregions map[string][]string
}

// buildTerritoryContainment returns the containment of groups, which must pass
// [buildContainment]. It drops deprecated regions, as package locale replaces
// them, and fails on an unknown status and on more than 64 groups.
func buildTerritoryContainment(
	groups map[string]ModelGroup,
) (*territoryContainment, error) {
	g := &territoryContainment{
		containers: make(map[string]uint64),
		subregions: make(map[string][]string),
	}
	// parents maps each region to the groups that contain it directly.
	parents := make(map[string][]string)
	for _, k := range slices.Sorted(maps.Keys(groups)) {
		region, status, _ := strings.Cut(k, "-")
		switch status {
		case "":
			g.subregions[region] = slices.Sorted(slices.Values(groups[k].Contains))
		case "status-grouping":
		case "status-deprecated":
			continue
		default:
			return nil, fmt.Errorf("territory containment %q of unknown status", k)
		}
		for _, r := range groups[k].Contains {
			parents[r] = append(parents[r], region)
			if !slices.Contains(g.groups, region) {
				g.groups = append(g.groups, region)
			}
		}
	}
	if len(g.groups) > 64 {
		return nil, fmt.Errorf("%d groups of regions", len(g.groups))
	}
	slices.Sort(g.groups)
	var containersOf func(region string) uint64
	containersOf = func(region string) uint64 {
		if c, ok := g.containers[region]; ok {
			return c
		}
		var c uint64
		for _, p := range parents[region] {
			c |= 1<<slices.Index(g.groups, p) | containersOf(p)
		}
		g.containers[region] = c
		return c
	}
	for _, r := range append(slices.Collect(maps.Keys(parents)), g.groups...) {
		containersOf(r)
	}
	return g, nil
}

// writeTerritoryContainment writes the tables of RegionContains and Subregions.
func writeTerritoryContainment(b *bytes.Buffer, g *territoryContainment) {
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	table, err := phash.New(slices.Collect(maps.Keys(g.containers)))
	if err != nil {
		panic(err)
	}
	names := func(bits uint64) string {
		var s []string
		for i, group := range g.groups {
			if bits>>i&1 != 0 {
				s = append(s, group)
			}
		}
		return strings.Join(s, " ")
	}
	writef("\n// containmentRegions holds the regions of the territory containment.\n")
	writef("var containmentRegions = %#v\n", table)
	writef("\n// regionContainers holds the bits of the groups that contain " +
		"each region\n// of [containmentRegions] at its index, directly or not.\n")
	writef("var regionContainers = [...]uint64{\n")
	for i := range table.Len() {
		r := table.Key(i)
		writef("%#x, // %s: %s\n", g.containers[r], r, names(g.containers[r]))
	}
	writef("}\n")
	writef("\n// regionGroups holds 1 + the bit in [regionContainers] of each group\n" +
		"// of [containmentRegions] at its index, and 0 for the other regions.\n")
	writef("var regionGroups = [len(regionContainers)]uint8{\n")
	for i := range table.Len() {
		if j := slices.Index(g.groups, table.Key(i)); j >= 0 {
			writef("%d: %d, // %s\n", i, j+1, table.Key(i))
		}
	}
	writef("}\n")

	writef("\n// subregionCodes holds the regions that each group contains directly,\n" +
		"// by bit, sorted and separated by spaces.\n")
	writef("const subregionCodes = \"\"")
	ends := make([]int, len(g.groups))
	n := 0
	for i, group := range g.groups {
		if s := strings.Join(g.subregions[group], " "); s != "" {
			writef(" +\n// %s\n%q", group, s)
			n += len(s)
		}
		ends[i] = n
	}
	if n >= 1<<16 {
		panic("too many subregions")
	}
	writef("\n\n// subregionEnds holds where the subregions of each group end " +
		"in [subregionCodes].\n")
	writef("var subregionEnds = [...]uint16{")
	for i, end := range ends {
		if i%16 == 0 {
			writef("\n")
		}
		writef("%d, ", end)
	}
	writef("\n}\n")
}
