package unit

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/romshark/cldr/locale"
)

// A System is a [measurement system].
//
// [measurement system]: https://www.unicode.org/reports/tr35/tr35-general.html#Measurement_System_Data
type System uint8

const (
	MetricSystem System = iota
	USSystem
	// UKSystem mixes metric units with imperial ones, such as miles and pints.
	UKSystem
)

// String returns metric, ussystem or uksystem, the values of the [keyword ms].
//
// [keyword ms]: https://www.unicode.org/reports/tr35/#UnicodeMeasurementSystemIdentifier
func (s System) String() string {
	switch s {
	case MetricSystem:
		return "metric"
	case USSystem:
		return "ussystem"
	case UKSystem:
		return "uksystem"
	}
	return "System(" + strconv.Itoa(int(s)) + ")"
}

// A PaperSize is the size of paper for business letters.
type PaperSize uint8

const (
	A4 PaperSize = iota
	USLetter
)

// String returns A4 or US-Letter, as CLDR names them.
func (p PaperSize) String() string {
	switch p {
	case A4:
		return "A4"
	case USLetter:
		return "US-Letter"
	}
	return "PaperSize(" + strconv.Itoa(int(p)) + ")"
}

// Millimeters returns the width and height of p, or zeros if p is invalid.
func (p PaperSize) Millimeters() (width, height float64) {
	switch p {
	case A4:
		return 210, 297
	case USLetter:
		return 215.9, 279.4
	}
	return 0, 0
}

// measure holds the measurement systems and paper size of a region.
type measure struct {
	region              uint16 // Its letters, as region[0]<<8 | region[1], or 0 for 001.
	system, temperature System
	paper               PaperSize
}

// SystemOf returns the measurement system that the [keyword ms] of tag names,
// such as USSystem for de-u-ms-ussystem, or else that of its region:
//
//	unit.SystemOf(locale.MustParse("en-US")) // USSystem
//	unit.SystemOf(locale.MustParse("en-GB")) // UKSystem
//	unit.SystemOf(locale.MustParse("en-AU")) // MetricSystem
//
// For the region, SystemOf tries the [keyword rg], such as US in
// en-GB-u-rg-uszzzz, the region of tag, the keyword sd and the likely region,
// such as US for en, in that order. ICU's ulocdata_getMeasurementSystem ignores ms.
//
// [keyword ms]: https://www.unicode.org/reports/tr35/#UnicodeMeasurementSystemIdentifier
// [keyword rg]: https://www.unicode.org/reports/tr35/#RegionOverride
func SystemOf(tag locale.Tag) System {
	if s, ok := keywordSystem(tag); ok {
		return s
	}
	return measureOf(tag).system
}

// TemperatureSystemOf is [SystemOf] for temperatures, which a few regions
// measure in another system, such as PR in °F and LR in °C. It ignores
// the keyword mu, which [Skeleton] honors with a usage.
func TemperatureSystemOf(tag locale.Tag) System {
	if s, ok := keywordSystem(tag); ok {
		return s
	}
	return measureOf(tag).temperature
}

// PaperSizeOf returns the paper size of the region that [SystemOf] finds
// for tag, such as USLetter for en and es-MX, and A4 for en-GB.
func PaperSizeOf(tag locale.Tag) PaperSize { return measureOf(tag).paper }

// keywordSystem returns the system that the keyword ms of tag names,
// and false if it names none.
func keywordSystem(tag locale.Tag) (System, bool) {
	switch tag.Keyword("ms") {
	case "metric":
		return MetricSystem, true
	case "ussystem":
		return USSystem, true
	case "uksystem":
		return UKSystem, true
	}
	return 0, false
}

// measureOf returns the measure of tag's region, or else that of 001.
func measureOf(tag locale.Tag) measure {
	r := regionOf(tag)
	i, ok := slices.BinarySearchFunc(measures[:], uint16(r[0])<<8|uint16(r[1]),
		func(m measure, key uint16) int { return cmp.Compare(m.region, key) })
	if !ok {
		return measures[0]
	}
	return measures[i]
}
