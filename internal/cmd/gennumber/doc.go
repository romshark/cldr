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
// system: the symbols, the minimum grouping digits, the patterns of the standard
// decimal, percent and currency formats, and the pattern and separators
// of the currencies that have their own, such as EUR in en-150.
// It holds the currency spacing of the root locale, and of the locales whose
// spacing differs. It is extracted from the folder cldr-numbers-full/main
// of cldr-json, where each locale has all of its data, inherited or not.
// Gennumber embeds both files.
//
// # Output
//
// Gennumber compiles each pattern with the symbols of its locale into a format,
// which number_gen.go lists once however many locales share it.
// Currency formats keep the currency sign ¤, which package number replaces.
// Gennumber registers each locale under its tag in the canonical form of package
// locale, with the indexes of its decimal, percent and currency formats and
// of the formats of the currencies that have their own. Package number finds
// the formats of other tags through their parent locales. So that common tags
// take one lookup, gennumber also registers each locale without a region
// with its likely region, such as en-US for en, and the formats it inherits.
//
// As in ICU, a currency takes its pattern and separators from the locale that
// sets them, and those that locale doesn't set from its currency format:
// EUR in en-BE has the separators of en-150, not those of en-BE.
//
// Gennumber fails if the data has no root locale, if two locales have the
// same tag, if the digits of a numbering system aren't 10 consecutive code points,
// or if the data uses what package number doesn't support:
// significant digits, exponents, rounding increments, padding,
// the symbols plus and per mille, currency signs outside currency formats,
// currency formats without one currency sign in each subpattern,
// and currency spacing other than the default of the root locale.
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
//	cd cldr-numbers-full/main
//	jq -n --indent 4 'reduce inputs.main as $m ({}; . * $m) | map_values(.numbers as $n
//	  | $n.defaultNumberingSystem as $ns | {
//	    numberingSystem: $ns,
//	    minimumGroupingDigits: $n.minimumGroupingDigits,
//	    symbols: ($n["symbols-numberSystem-" + $ns]
//	      | {decimal, group, percentSign, minusSign, infinity, nan,
//	        currencyDecimal, currencyGroup}
//	      | del(..|nulls)),
//	    decimalFormat: $n["decimalFormats-numberSystem-" + $ns].standard,
//	    percentFormat: $n["percentFormats-numberSystem-" + $ns].standard,
//	    currencyFormat: $n["currencyFormats-numberSystem-" + $ns].standard,
//	    currencySpacing: $n["currencyFormats-numberSystem-" + $ns].currencySpacing,
//	    currencies: ($n.currencies
//	      | map_values({pattern, decimal, group} | del(..|nulls))
//	      | with_entries(select(.value != {})))
//	  } | del(select(.currencies == {}).currencies))
//	  | .und.currencySpacing as $s
//	  | map_values(select(.currencySpacing == $s) |= del(.currencySpacing))
//	  | .und.currencySpacing = $s' */numbers.json */currencies.json > numbers.json
//
// Then run go generate ./number. Update the CLDR version in README.md and number/doc.go.
//
// [number data]: https://www.unicode.org/reports/tr35/tr35-numbers.html
// [cldr-json]: https://github.com/unicode-org/cldr-json
package main
