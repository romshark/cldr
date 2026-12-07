package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type ModelMeasurementData struct {
	Supplemental struct {
		Version ModelVersion `json:"version"`
		// Data maps measurementSystem, measurementSystem-category-temperature
		// and paperSize to the values of regions, with 001 for the rest.
		Data map[string]map[string]string `json:"measurementData"`
	} `json:"supplemental"`
}

// CLDR's names of the measurement systems and paper sizes, and their constants
// in package unit, in the order of the constants. The bits of measurementSystems
// follow it too.
var (
	cldrSystems = [...]string{"metric", "US", "UK"}
	systemNames = [...]string{"MetricSystem", "USSystem", "UKSystem"}
	paperSizes  = [...]string{"A4", "US-Letter"}
	paperNames  = [...]string{"A4", "USLetter"}
)

// measure holds the measurement systems and paper size of a region
// as indexes in cldrSystems and paperSizes.
type measure struct {
	region              string
	system, temperature int
	paper               int
}

// buildMeasures returns the measure of 001 and those of the regions that differ
// from it, sorted by region.
func buildMeasures(data map[string]map[string]string) ([]measure, error) {
	const (
		system      = "measurementSystem"
		temperature = "measurementSystem-category-temperature"
		paper       = "paperSize"
	)
	for k := range data {
		if k != system && k != temperature && k != paper {
			return nil, fmt.Errorf("%w: measurement data %q", errUnsupported, k)
		}
	}
	// parse returns the values of k by region, as indexes in names.
	parse := func(k string, names []string) (map[string]int, error) {
		values := make(map[string]int, len(data[k]))
		for r, v := range data[k] {
			if r != "001" &&
				(len(r) != 2 || strings.Trim(r, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "") {
				return nil, fmt.Errorf("%w: region %q in %s", errUnsupported, r, k)
			}
			if values[r] = slices.Index(names, v); values[r] < 0 {
				return nil, fmt.Errorf("%w: %s %q of %s", errUnsupported, k, v, r)
			}
		}
		return values, nil
	}
	systems, err := parse(system, cldrSystems[:])
	if err != nil {
		return nil, err
	}
	temperatures, err := parse(temperature, cldrSystems[:])
	if err != nil {
		return nil, err
	}
	papers, err := parse(paper, paperSizes[:])
	if err != nil {
		return nil, err
	}
	if _, ok := systems["001"]; !ok {
		return nil, errors.New("no measurementSystem of 001")
	}
	if _, ok := papers["001"]; !ok {
		return nil, errors.New("no paperSize of 001")
	}
	// of returns the measure of r without its region. A region without
	// a temperature takes its measurement system.
	of := func(r string) measure {
		m := measure{system: systems["001"], paper: papers["001"]}
		if s, ok := systems[r]; ok {
			m.system = s
		}
		m.temperature = m.system
		if t, ok := temperatures[r]; ok {
			m.temperature = t
		}
		if p, ok := papers[r]; ok {
			m.paper = p
		}
		return m
	}
	root := of("001")
	measures := []measure{root}
	measures[0].region = "001"
	regions := slices.Concat(slices.Collect(maps.Keys(systems)),
		slices.Collect(maps.Keys(temperatures)), slices.Collect(maps.Keys(papers)))
	slices.Sort(regions)
	for _, r := range slices.Compact(regions) {
		if m := of(r); m != root {
			m.region = r
			measures = append(measures, m)
		}
	}
	return measures, nil
}

// writeMeasures writes the measures, keyed by the letters of their regions,
// with 001 first as 0.
func writeMeasures(writef func(string, ...any), measures []measure) {
	writef("var measures = [...]measure{\n")
	for _, m := range measures {
		key := 0
		if m.region != "001" {
			key = int(m.region[0])<<8 | int(m.region[1])
		}
		writef("{%#x, %s, %s, %s}, // %s\n", key, systemNames[m.system],
			systemNames[m.temperature], paperNames[m.paper], m.region)
	}
	writef("}\n\n")
}
