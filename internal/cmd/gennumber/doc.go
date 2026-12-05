// Gennumber generates the number formats of package number from the
// [number data] of CLDR.
//
// Package number runs it with go generate:
//
//	go generate ./number
//
// Gennumber writes number_gen.go in the current directory.
// The flag -out sets another file. The flag -pkgname sets the package name,
// which is number by default.
//
// # Input
//
// The file numberingSystems.json, from the folder cldr-core/supplemental
// of [cldr-json], holds the digits of the numbering systems.
// The file numbers.json holds the data of each locale in its default numbering
// system: the symbols, the minimum grouping digits and the patterns of the standard
// decimal and percent formats. It is extracted from the folder
// cldr-numbers-full/main of cldr-json, where each locale has all of its data,
// inherited or not. Gennumber embeds both files.
//
// # Output
//
// Gennumber compiles each pattern with the symbols of its locale into a format,
// which number_gen.go lists once however many locales share it.
// It registers each locale under its tag in the canonical form of package locale,
// with the indexes of its decimal and percent formats. Package number finds
// the formats of other tags through their parent locales. So that common tags
// take one lookup, gennumber also registers each locale without a region
// with its likely region, such as en-US for en, and the formats it inherits.
//
// Gennumber fails if the data has no root locale, if two locales have the
// same tag, if the digits of a numbering system aren't 10 consecutive code points,
// or if a pattern uses what package number doesn't support:
// significant digits, exponents, rounding increments, padding,
// and the symbols plus, per mille and currency.
//
// # Tests
//
// TestGenerate fails if number_gen.go differs from the output of gennumber.
//
// # Updating CLDR
//
// Replace numberingSystems.json with the file of a newer release of cldr-json,
// formatted with 4 spaces of indentation, like the file it replaces,
// so that its diff shows only the changes:
//
//	jq --indent 4 . numberingSystems.json
//
// Extract numbers.json from the folder cldr-numbers-full of the same release:
//
//	jq -n --indent 4 '[inputs.main | to_entries[] | .value.numbers as $n
//	  | $n.defaultNumberingSystem as $ns | {key, value: {
//	    numberingSystem: $ns,
//	    minimumGroupingDigits: $n.minimumGroupingDigits,
//	    symbols: ($n["symbols-numberSystem-" + $ns]
//	      | {decimal, group, percentSign, minusSign, infinity, nan}),
//	    decimalFormat: $n["decimalFormats-numberSystem-" + $ns].standard,
//	    percentFormat: $n["percentFormats-numberSystem-" + $ns].standard
//	  }}] | from_entries' cldr-numbers-full/main/*/numbers.json > numbers.json
//
// Then run go generate ./number. Update the CLDR version in README.md and number/doc.go.
//
// [number data]: https://www.unicode.org/reports/tr35/tr35-numbers.html
// [cldr-json]: https://github.com/unicode-org/cldr-json
package main
