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
// [number.Skeleton] does. [Format.FormatRange] writes ranges, such as 1–3 days.
//
// [Format.WithCase] puts long names in a grammatical case, and [Format.Gender]
// returns the grammatical gender of a unit:
//
//	s, _ = unit.Long(de, unit.Day).WithCase(unit.Dative).Format(5) // 5 Tagen
//	g := unit.Long(de, unit.Day).Gender()                          // unit.Masculine
//
// [Convert] converts amounts between units, and [Skeleton] with a usage, such as
// unit/meter usage/road, formats them in the units that the locale prefers,
// by the [unit preferences] of CLDR:
//
//	x, _ := unit.Convert(100, unit.Celsius, unit.Fahrenheit) // 212
//	f, _ := unit.Skeleton(us, "unit/meter usage/person-height")
//	s, _ = f.Format(1.8)                                     // 5 ft, 11 in
//	f, _ = unit.Skeleton(de, "unit/meter usage/person-height")
//	s, _ = f.Format(1.8)                                     // 180 cm
//
// [SystemOf], [TemperatureSystemOf] and [PaperSizeOf] return the [measurement systems]
// and paper size of a locale, such as USSystem and USLetter for en-US.
//
// Short and narrow percentages use the unit patterns of CLDR, such as 5٪ in ar.
// ICU uses those of [number.Percent] instead, 5%.
//
// The data takes about 2 MB of a binary. [Skeleton] adds 1.6 MB of currency names,
// shared with [currency.Code.PluralName].
// Conversions and unit preferences take about 70 KB.
//
// [units]: https://www.unicode.org/reports/tr35/tr35-general.html#Unit_Elements
// [unit preferences]: https://www.unicode.org/reports/tr35/tr35-info.html#Unit_Preferences
// [measurement systems]: https://www.unicode.org/reports/tr35/tr35-general.html#Measurement_System_Data
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/by_type/units.speed_and_acceleration.html
package unit
