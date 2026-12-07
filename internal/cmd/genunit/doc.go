// Genunit generates the units of package unit from the [units] of CLDR,
// with the names of currencies for skeletons, the conversions and
// preferences of units, and the measurement systems and paper sizes of regions.
//
// Package unit runs it with go generate:
//
//	go generate ./unit
//
// Genunit writes unit_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Genunit embeds units.json and currencies.json, extracted from [cldr-json].
// For each locale and width, long, short or narrow, units.json holds the display
// name, the per unit pattern and the plural patterns of each unit, and the
// compound pattern per, such as {0}/{1}. A locale holds only what differs from its
// truncation parent, such as de for de-CH, with null for texts that it drops.
// Long names also hold the gender of each unit and its plural patterns in
// grammatical cases, such as dative-one. The other compound patterns, such as
// that of square units, are left out.
//
// cldr-json drops the aliases of root.xml in CLDR, such as dot for pixel,
// so genunit restores them from [aliases]. Since root.xml also aliases long and
// narrow names to short ones, an alias takes the long and narrow texts that
// a locale lacks from its short ones. ICU reads a unit -person, such as
// year-person, as its target in the same width instead, gender and cases included.
//
// currencies.json holds, for each locale, the unit patterns of currencies by plural
// category in the numbering system latn, such as {0} {1}, and the names of
// currencies by plural category, with the display name as name. A locale holds only
// what differs from its truncation parent, with null for texts that it drops.
//
// lists.json holds, for each locale and width, the list pattern of two units,
// such as {0}, {1}, which joins the parts of mixed units, as in 5 ft, 11 in.
// A locale holds only what differs from its truncation parent.
//
// cldr-json drops the precisions of unit preferences, so genunit embeds units.xml
// from common/supplemental of [CLDR], with the prefixes, constants, quantities,
// conversions and preferences of units. It also embeds region.xml from
// common/validity, whose regular regions the keywords rg and sd can select.
//
// grammaticalFeatures.xml, from common/supplemental of [CLDR], holds the
// grammatical cases and genders of languages and their [derivations]. As ICU does,
// genunit gives a unit without a gender the one that the derivations give it,
// such as that of yard for square-yard, in locales where meter has one.
//
// measurementData.json, from cldr-core/supplemental of [cldr-json], holds the
// measurement systems and paper sizes of regions, with the systems of temperatures
// where they differ.
//
// # Output
//
// unit_gen.go holds:
//
//   - ids, the unit identifiers, and a variable per unit, such as KilometerPerHour.
//   - texts, the texts of all records packed by [gen.Pack].
//   - fields, the offset and length of each text of each record.
//   - records, each distinct record, the texts of a unit in a locale and width.
//     It holds the index of its first field, the gender of the unit in long names
//     and a mask of the fields it has.
//   - entries, keys, bitmaps, ranks and locales, the records by which each locale
//     differs from its [Tag.Parent], such as en-001 for en-IN. A locale with many
//     records marks their keys in a bitmap instead of listing them. A locale also
//     holds the case of the denominator of a unit per another, such as accusative
//     in de.
//   - caseKeys, caseRecords and caseStarts, the records of the plural patterns of
//     units in cases by which each locale differs from its [Tag.Parent], sorted by
//     key. Their fields follow those of records. A record leaves out the patterns
//     equal to those in the nominative, and the empty record drops an inherited one.
//   - localeIDs and localesByID, the locales by tag. So that common tags take
//     one lookup, they also hold likely regions, such as en-US for en.
//   - currencyCodes, the codes of the currencies with names, and
//     currencyPatterns and currencyPatternsOf, the distinct unit patterns
//     of currencies and those of each locale.
//   - currencyTexts, currencyStarts, currencyKeys and currencyNames, the names
//     of currencies that each locale keeps, keyed by code and plural category.
//     As ICU's ucurr_getPluralName does, a locale names a currency in a category
//     by its name there, or else in other, or else by its display name, or else
//     by its code. Package unit looks the name up in the category and then in
//     other, each through [Tag.Parent], so a locale keeps the names by which
//     that lookup would differ.
//   - listPatterns, the distinct list patterns of two units by width,
//     and listsOf, the index of those of each locale.
//   - conversions, by unit, the factor to its base unit as a numerator and
//     a denominator, exact where they fit, the index of its offset in offsets,
//     such as 273.15 of celsius, and the indexes in dimensions of the powers
//     of the base units in its numerator and denominator. As in ICU, they don't
//     cancel, so the base unit of liter-per-100-kilometer is cubic-meter-per-meter.
//     Package unit converts beaufort by a table, and generic doesn't convert.
//   - quantities, such as length, by name, with the indexes of their base units
//     in dimensions.
//   - preferences, the unit preferences with their least amounts and their
//     precisions in precisions, and preferenceLists, those of each quantity,
//     usage in usages and region, with the measurement systems of all their units.
//     A mixed unit, such as foot-and-inch, has two units.
//   - regularRegions, a bit for each regular region of two letters.
//   - measures, the measurement system, that of temperatures and the paper size
//     of 001 and of each region that differs from it, sorted by region.
//
// Genunit fails on inconsistent data and on texts that package unit can't format,
// such as patterns with quoting, in the names of currencies too. It also fails
// on conversions and preferences that package unit can't handle, such as special
// conversions other than beaufort, mixed units of more than two units, and
// precisions other than precision-increment. It fails on unknown measurement
// data too, such as categories other than temperature, and on cases, genders and
// derivations that package unit lacks, such as a unit per another with the gender
// of the second.
//
// # Tests
//
// TestGenerate fails if unit_gen.go is outdated. Package unit tests the formats
// of unit preferences against those of ICU in testdata/usage.txt, the
// measurement systems and paper sizes in testdata/systems.txt, the cases
// and genders of units in testdata/cases.txt and testdata/genders.txt,
// and ranges in testdata/ranges.txt.
//
// # Updating CLDR
//
// Extract units.json in the folder of a newer release of cldr-json
// that holds cldr-core and cldr-units-full:
//
//	jq -n --indent 4 --slurpfile core cldr-core/supplemental/parentLocales.json '
//	  reduce (inputs.main | map_values(.units
//	    | {long, short, narrow}
//	    | map_values(with_entries(select(.key | test("^[a-z]+-|^per$")))
//	      | map_values(with_entries(
//	          select(.key
//	            | test("^(displayName|perUnitPattern|compoundUnitPattern|gender)$")
//	              or test("^(unitPattern|[a-z]+)-count-[a-z]+$"))
//	          | .key |= (sub("^unitPattern-count-"; "") | sub("-count-"; "-")))))))
//	    as $m ({}; . * $m)
//	  | . as $all
//	  | def parent: (if test("-") then sub("-[^-]*$"; "") else "und" end)
//	      | if $all[.] then . else parent end;
//	    def diff($p): . as $o | reduce ((keys + ($p | keys)) | unique[]) as $k ({};
//	        if ($o[$k] | type) == "object" or ($p[$k] | type) == "object" then
//	          .[$k] = ($o[$k] // {} | diff($p[$k] // {}))
//	          | if .[$k] == {} then del(.[$k]) end
//	        elif $o[$k] != $p[$k] then .[$k] = $o[$k] end);
//	    {version: {_cldrVersion: $core[0].supplemental.version._cldrVersion},
//	     locales: with_entries(.key as $l
//	      | .value |= diff(if $l == "und" then {} else $all[$l | parent] end))}
//	' cldr-units-full/main/*/units.json > units.json
//
// Extract currencies.json in the same folder, which also holds cldr-numbers-full:
//
//	jq -n --indent 4 --slurpfile core cldr-core/supplemental/parentLocales.json '
//	  reduce (inputs.main | map_values(.numbers
//	    | {patterns: (.["currencyFormats-numberSystem-latn"] // {}
//	        | with_entries(select(.key | startswith("unitPattern-count-"))
//	          | .key |= ltrimstr("unitPattern-count-"))),
//	       names: (.currencies // {} | map_values(with_entries(
//	          select(.key | startswith("displayName"))
//	          | .key |= (ltrimstr("displayName-count-")
//	            | sub("^displayName$"; "name"))))
//	        | with_entries(select(.value != {})))}))
//	    as $m ({}; . * $m)
//	  | . as $all
//	  | def parent: (if test("-") then sub("-[^-]*$"; "") else "und" end)
//	      | if $all[.] then . else parent end;
//	    def diff($p): . as $o | reduce ((keys + ($p | keys)) | unique[]) as $k ({};
//	        if ($o[$k] | type) == "object" or ($p[$k] | type) == "object" then
//	          .[$k] = ($o[$k] // {} | diff($p[$k] // {}))
//	          | if .[$k] == {} then del(.[$k]) end
//	        elif $o[$k] != $p[$k] then .[$k] = $o[$k] end);
//	    {version: {_cldrVersion: $core[0].supplemental.version._cldrVersion},
//	     locales: with_entries(.key as $l
//	      | .value |= diff(if $l == "und" then {} else $all[$l | parent] end))}
//	' cldr-numbers-full/main/*/currencies.json cldr-numbers-full/main/*/numbers.json \
//	  > currencies.json
//
// Extract lists.json in the same folder, which also holds cldr-misc-full:
//
//	jq -n --indent 4 --slurpfile core cldr-core/supplemental/parentLocales.json '
//	  reduce (inputs.main | map_values(.listPatterns
//	    | {long: .["listPattern-type-unit"]["2"],
//	       short: .["listPattern-type-unit-short"]["2"],
//	       narrow: .["listPattern-type-unit-narrow"]["2"]}))
//	    as $m ({}; . * $m)
//	  | . as $all
//	  | def parent: (if test("-") then sub("-[^-]*$"; "") else "und" end)
//	      | if $all[.] then . else parent end;
//	    {version: {_cldrVersion: $core[0].supplemental.version._cldrVersion},
//	     locales: with_entries(.key as $l
//	      | .value |= ((if $l == "und" then {} else $all[$l | parent] end) as $p
//	        | with_entries(select(.value != $p[.key]))))}
//	' cldr-misc-full/main/*/listPatterns.json > lists.json
//
// Replace measurementData.json with that of cldr-core/supplemental, indented
// with 4 spaces so that its diff shows only the changes:
//
//	jq --indent 4 . measurementData.json
//
// From the same release of [CLDR], replace units.xml and grammaticalFeatures.xml
// with those of common/supplemental and region.xml with that of common/validity,
// whose CLDR versions genunit can't check.
//
// Then update [aliases] from root.xml and run go generate ./unit. A unit that
// CLDR drops removes its variable, which breaks users. Update the CLDR version
// in README.md and unit/doc.go, and, with a Node.js whose ICU has the same
// CLDR release, the test data:
//
//	cd unit/testdata
//	node units.js > units.txt
//
// and, with the ICU4C of the same CLDR release, as the .cpp files of
// unit/testdata tell, skeletons.txt, usage.txt, systems.txt, cases.txt,
// genders.txt and ranges.txt.
//
// [units]: https://www.unicode.org/reports/tr35/tr35-general.html#Unit_Elements
// [derivations]: https://www.unicode.org/reports/tr35/tr35-general.html#Grammatical_Derivations
// [CLDR]: https://github.com/unicode-org/cldr
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [Tag.Parent]: https://pkg.go.dev/github.com/romshark/cldr/locale#Tag.Parent
package main
