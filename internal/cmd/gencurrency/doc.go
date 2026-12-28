// Gencurrency generates the currency codes, fraction digits, symbols, names
// and the currencies of regions of package currency from the data of CLDR.
//
// Package currency runs it with go generate:
//
//	go generate ./currency
//
// Gencurrency writes currency_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Gencurrency embeds these files:
//
//   - currency.xml, from common/validity of [CLDR], lists the currency codes
//     with their status, such as deprecated, as [string ranges].
//     cldr-json lacks it.
//   - region.xml, from the same folder, lists the regions, whose regular ones
//     the keywords rg and sd can select.
//   - currencyData.json, from cldr-core/supplemental of [cldr-json],
//     holds the fraction digits of the currencies, their cash rounding,
//     and the currencies of each region with the dates of their use.
//   - currencies.json holds, for each locale, the symbols and narrow, formal
//     and variant symbols that differ from those of its parent by truncation,
//     such as en for en-IN. An empty symbol other than the first means none.
//     It is extracted from the folder cldr-numbers-full/main of cldr-json,
//     where each locale has all of its symbols, inherited or not.
//   - names.json holds, for each locale, the currency names that differ from
//     those of its parent by truncation: the display name as name, and a name
//     per plural category, such as US dollars for other. null removes an
//     inherited name. It is extracted from the same folder.
//
// # Output
//
// currency_gen.go holds:
//
//   - a variable for each currency in use, such as USD, and XXX.
//   - codes, the codes of every status, XXX first, and digits,
//     their fraction digits.
//   - cashRoundings, the cash rounding of the currencies whose rounding in cash
//     differs.
//   - symbolNames, the text of the symbols, each once.
//   - rootSymbols and rootNarrowSymbols, the symbols of the root locale by code.
//   - symbols and narrowSymbols, the symbols of the other locales that differ
//     from those they inherit through [Tag.Parent], such as en-001 for en-IN.
//     A symbol is the offset and length of its text in symbolNames.
//   - formalSymbols and variantSymbols, the few formal and variant symbols
//     that differ from those inherited, with the index of their locale
//     in locales, or root.
//   - nameKeys and names, the names of each locale, keyed by code*8 + kind,
//     where kinds 0 to 5 are the plural categories zero to other and 6 is the
//     display name. A locale keeps only the names that package currency
//     wouldn't find through [Tag.Parent]. nameStarts holds where those of each
//     locale start, und last, and nameTexts their text, packed by [gen.Pack].
//   - locales, which holds the range of each locale with symbols or names of
//     its own in symbols and narrowSymbols, and the index of its nearest
//     parent there.
//   - localeIDs, a table of the tags of the locales, in the canonical form
//     of package locale, and localesByID, their indexes in locales. localeIDs also holds
//     the tags of gen.LikelyTags: likely regions, such as en-US for en, so that
//     common tags take one lookup, and tags such as sr-ME, which takes the data
//     of sr-Latn.
//   - uses, the currencies of each region in the order of CLDR, which puts
//     the primary legal tender first, with the minutes in UTC when their use
//     starts and ends. A date starts and ends at midnight in UTC,
//     or in the time zone of tz or to-tz, such as Europe/Zagreb.
//   - regularRegions, a bit for each regular region of two letters.
//
// Gencurrency fails on invalid or inconsistent data, such as names.json of
// another CLDR release than currencyData.json, on names with braces or
// apostrophes, which would break the unit patterns of package unit, on rounding
// increments other than for cash, which package currency doesn't support,
// on a locale without the narrow, formal or variant symbol of its parent,
// which package currency can't express, and on attributes of the currencies
// of regions that it doesn't know.
//
// # Tests
//
// TestGenerate fails if currency_gen.go is outdated.
//
// # Updating CLDR
//
// Replace currencyData.json with that of a newer release of cldr-json,
// indented with 4 spaces so that its diff shows only the changes:
//
//	jq --indent 4 . currencyData.json
//
// Extract currencies.json from the folder cldr-numbers-full of the same release:
//
//	cd cldr-numbers-full/main
//	jq -n --indent 4 '[inputs.main | to_entries[]] | from_entries
//	  | map_values(.numbers.currencies) as $all
//	  | def none($c): {symbol: $c, narrow: "", formal: "", variant: ""};
//	    def symbols($l): $all[$l] | with_entries(.key as $c | .value
//	      |= {symbol: (.symbol // $c), narrow: (.["symbol-alt-narrow"] // ""),
//	        formal: (.["symbol-alt-formal"] // ""),
//	        variant: (.["symbol-alt-variant"] // "")});
//	    def parent: (if test("-") then sub("-[^-]*$"; "") else "und" end)
//	      | if $all[.] then . else parent end;
//	  {
//	    symbols: ($all | keys | map(. as $l | symbols($l) as $s
//	      | (if $l == "und" then {} else symbols($l | parent) end) as $p
//	      | {key: $l, value: ([$s, $p] | add | keys | map(. as $c
//	        | {key: $c, value: ($s[$c] // none($c) | with_entries(
//	          select(.value != ($p[$c] // none($c))[.key])))})
//	        | from_entries | with_entries(select(.value != {})))})
//	      | from_entries)
//	  }' */currencies.json > currencies.json
//
// Extract names.json in the folder that holds cldr-core and cldr-numbers-full:
//
//	jq -n --indent 4 --slurpfile core cldr-core/supplemental/parentLocales.json '
//	  reduce (inputs.main | map_values(.numbers.currencies // {}
//	    | map_values(with_entries(select(.key | startswith("displayName"))
//	      | .key |= (ltrimstr("displayName-count-") | sub("^displayName$"; "name"))))
//	    | with_entries(select(.value != {}))))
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
//	' cldr-numbers-full/main/*/currencies.json > names.json
//
// Replace currency.xml and region.xml with those of the same release of CLDR.
// Then run go generate ./currency, update the CLDR version in currency/doc.go,
// and update gennumber and genunit to the same release.
// Regenerate currency/testdata/names.txt as names.cpp there tells.
//
// [CLDR]: https://github.com/unicode-org/cldr
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [string ranges]: https://www.unicode.org/reports/tr35/#String_Range
// [gen.Pack]: https://pkg.go.dev/github.com/romshark/cldr/internal/gen#Pack
// [Tag.Parent]: https://pkg.go.dev/github.com/romshark/cldr/locale#Tag.Parent
package main
