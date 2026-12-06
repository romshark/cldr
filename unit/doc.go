// Package unit formats amounts in the [units] of [CLDR 49], such as 5 km/h:
//
//	us, de := locale.MustParse("en-US"), locale.MustParse("de")
//	s, _ := unit.Short(us, unit.MilePerHour).Format(65)      // 65 mph
//	s, _ = unit.Short(de, unit.KilometerPerHour).Format(120) // 120 km/h
//	s, _ = unit.Long(us, unit.Day).Format(1)                 // 1 day
//	s, _ = unit.Long(us, unit.Day).Format(2.5)               // 2.5 days
//	s, _ = unit.Long(de, unit.Day).Format(1)                 // 1 Tag
//	s, _ = unit.Long(de, unit.Day).Format(2.5)               // 2,5 Tage
//
// Numbers are written as by [number.Decimal]. [Skeleton] takes ICU number skeletons
// instead, such as unit/meter unit-width-full-name, and writes numbers as
// [number.Skeleton] does. Names are always in the nominative case, as the package
// has no grammatical cases or genders.
//
// Short and narrow percentages use the unit patterns of CLDR, such as 5٪ in ar.
// ICU uses those of [number.Percent] instead, 5%.
//
// The data takes about 1.6 MB of a binary, and the names of currencies,
// which only [Skeleton] uses, 1.4 MB more.
//
// [units]: https://www.unicode.org/reports/tr35/tr35-general.html#Unit_Elements
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/by_type/units.speed_and_acceleration.html
package unit
