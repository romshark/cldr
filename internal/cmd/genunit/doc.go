// Genunit generates the units of package unit from the [units] of CLDR,
// with the names of currencies for skeletons.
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
// Grammatical cases and genders are left out, and so are the other compound
// patterns, such as that of square units.
//
// cldr-json drops the aliases of root.xml in CLDR, such as dot for pixel,
// so genunit restores them from [aliases].
//
// currencies.json holds, for each locale, the unit patterns of currencies by plural
// category in the numbering system latn, such as {0} {1}, and the names of
// currencies by plural category, with the display name as name. A locale holds only
// what differs from its truncation parent, with null for texts that it drops.
//
// # Output
//
// unit_gen.go holds:
//
//   - ids, the unit identifiers, and a variable per unit, such as KilometerPerHour.
//   - texts, the texts of all records packed by [gen.Pack].
//   - fields, the offset and length of each text of each record.
//   - records, each distinct record, the texts of a unit in a locale and width.
//     It holds the index of its first field and a mask of the fields it has.
//   - entries, keys, bitmaps, ranks and locales, the records by which each locale
//     differs from its [Tag.Parent], such as en-001 for en-IN. A locale with many
//     records marks their keys in a bitmap instead of listing them.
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
//
// Genunit fails on inconsistent data and on texts that package unit can't format,
// such as patterns with quoting, in the names of currencies too.
//
// # Tests
//
// TestGenerate fails if unit_gen.go is outdated.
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
//	          select(.key | test("^(displayName|perUnitPattern|compoundUnitPattern)$")
//	            or test("^unitPattern-count-[a-z]+$"))
//	          | .key |= sub("^unitPattern-count-"; ""))))))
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
// Then update [aliases] from root.xml and run go generate ./unit. A unit that
// CLDR drops removes its variable, which breaks users. Update the CLDR version
// in README.md and unit/doc.go, and, with a Node.js whose ICU has the same
// CLDR release, the test data:
//
//	cd unit/testdata
//	node units.js > units.txt
//
// and, with the ICU4C of the same CLDR release, as testdata/skeletons.cpp tells,
// skeletons.txt.
//
// [units]: https://www.unicode.org/reports/tr35/tr35-general.html#Unit_Elements
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [Tag.Parent]: https://pkg.go.dev/github.com/romshark/cldr/locale#Tag.Parent
package main
