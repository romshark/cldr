package main

import (
	"fmt"
	"maps"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestBuildTerritoryContainment ensures that groupings count only for containers.
func TestBuildTerritoryContainment(t *testing.T) {
	groups := maps.Clone(testContainment)
	// Package locale replaces FX with FR.
	groups["150-status-deprecated"] = ModelGroup{Contains: []string{"FX"}}
	actual, err := buildTerritoryContainment(groups)
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, &territoryContainment{
		groups: []string{"001", "009", "019", "150", "419", "EU"},
		containers: map[string]uint64{
			"001": 0,
			"009": 0b000001,
			"019": 0b000001,
			"150": 0b000001,
			"419": 0b000101,
			"EU":  0b000001,
			"AS":  0b000011,
			"GU":  0b000011,
			"US":  0b000101,
			"AR":  0b010101,
			"MX":  0b010101,
			"DE":  0b101001,
			"GB":  0b001001,
		},
		subregions: map[string][]string{
			"001": {"009", "019", "150"}, // Without EU of 001-status-grouping.
			"009": {"AS", "GU"},
			"019": {"419", "US"},
			"150": {"DE", "GB"},
			"419": {"AR", "MX"},
			"EU":  {"DE"},
		},
	}, actual)
}

// TestBuildTerritoryContainmentErr ensures that [buildTerritoryContainment] fails.
func TestBuildTerritoryContainmentErr(t *testing.T) {
	_, err := buildTerritoryContainment(map[string]ModelGroup{
		"001-status-other": {Contains: []string{"US"}},
	})
	test.RequireErrContains(t, err,
		`territory containment "001-status-other" of unknown status`)

	groups := make(map[string]ModelGroup)
	for i := range 65 {
		groups[fmt.Sprintf("%03d", 100+i)] = ModelGroup{Contains: []string{"US"}}
	}
	_, err = buildTerritoryContainment(groups)
	test.RequireErrContains(t, err, "65 groups of regions")
}
