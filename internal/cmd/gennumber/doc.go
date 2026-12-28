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
// Gennumber embeds these files:
//
//   - numberingSystems.json, from the folder cldr-core/supplemental of [cldr-json],
//     holds the digits of the numbering systems.
//   - numbers.json holds, for each locale, what differs from its parent locale:
//     the minimum grouping digits, the numbering systems, and in each numbering
//     system the symbols, the patterns of the decimal, percent, currency,
//     accounting and scientific formats, the range pattern, the currency spacing
//     and the compact patterns.
//     It also holds the pattern and separators of the currencies that have
//     their own, such as EUR in en-150. It is extracted from the folder
//     cldr-numbers-full/main of cldr-json, where each locale has all of its
//     data, inherited or not.
//   - root.json holds the data of the root locale in arab and arabext,
//     which ICU has and cldr-json lacks.
//   - icu.json holds what cldr-json leaves out: the data of locales in numbering
//     systems they don't use, such as sv in arabext. icu.cpp writes it from ICU.
//
// # Output
//
// Gennumber compiles the patterns of the decimal, percent and currency formats
// with the symbols of their locale into formats, which number_gen.go lists once
// however many locales share them. Currency formats keep the currency sign ¤,
// which package number replaces. The accounting formats that differ from the
// currency format go to accountingFormats and accountingByID, which programs
// without number.Accounting don't link.
//
// Gennumber registers each locale under its tag in the canonical form of package
// locale, with the indexes of its formats in formatsByID. Package number finds
// the formats of other tags through their parent locales. Gennumber also registers
// the tags of gen.LikelyTags with the formats they inherit: likely regions, such as
// en-US for en, so that common tags take one lookup, and tags such as sr-ME,
// which takes the formats of sr-Latn.
// It writes root, the format of the zero Format, so that package number has
// nothing to run at init.
//
// As in ICU, a numbering system takes the symbols and patterns it lacks
// from latn, and a currency takes its pattern and separators from the locale
// that sets them: EUR in en-BE has the separators of en-150, not those of en-BE.
// A currency keeps its format unless it equals both the currency and the accounting
// format of the locale, since number.Accounting takes it too.
//
// For the keyword nu, package number looks up the tag with -u-nu- and the
// numbering system, such as ar-u-nu-latn, then the tag itself if that is its
// default numbering system, then its parents in the same way. It ends with the
// data in latn and the digits of the numbering system or, for the keywords native,
// traditio and finance, with the default numbering system. Gennumber registers the
// tags with nu whose data that lookup wouldn't find. A locale whose data in a
// numbering system is that of the root locale, such as most locales in arab, takes
// the patterns and grouping of the root locale there too, not its own.
// Package number sets the digits of a tag with nu and a numbering system, so its
// formats can have the digits of latn and be shared, such as those of ba in 75
// numbering systems.
//
// The tables after skeletonsByID hold the patterns and symbols that only
// skeletons and number.Scientific use, so that programs without them don't link
// them. Likewise, only ranges use rangeData, which holds the range patterns,
// approximately signs and minus signs, and rangesByID, the index in it of each tag.
//
// Gennumber fails if the data has no root locale, if two locales have the same
// tag, if the digits of a numbering system aren't 10 consecutive code points
// or those of hanidec, or if the data uses what package number doesn't support:
// significant digits, exponents outside scientific formats, scientific formats
// with more than one integer digit or with # and fraction digits,
// rounding increments, padding,
// the symbols plus and per mille, currency signs outside currency formats,
// currency formats without one currency sign in each subpattern,
// currency spacing other than the default of the root locale,
// range patterns other than {0}, text and {1}, more than 64 entries of rangeData,
// or affixes whose minus sign doesn't show package number where the approximately
// sign goes.
//
// # Tests
//
// TestGenerate fails if number_gen.go differs from the output of gennumber.
// TestNumberingSystems of package number compares the formats of tags with nu
// to those of ICU, and TestRanges the ranges.
//
// # Updating CLDR
//
// Replace numberingSystems.json with the file of a newer release of cldr-json,
// formatted with 4 spaces of indentation, like the file it replaces,
// so that its diff shows only the changes:
//
//	jq --indent 4 . numberingSystems.json
//
// Extract numbers.json from the folders cldr-numbers-full and cldr-core
// of the same release, with this program in numbers.jq:
//
//	cd cldr-numbers-full/main
//	jq -n --indent 4 -f numbers.jq \
//	  --slurpfile pl ../../cldr-core/supplemental/parentLocales.json \
//	  --slurpfile ls ../../cldr-core/supplemental/likelySubtags.json \
//	  */numbers.json */currencies.json > numbers.json
//
//	reduce inputs.main as $m ({}; . * $m)
//	| map_values(.numbers as $n | {
//	    minimumGroupingDigits: $n.minimumGroupingDigits,
//	    defaultNumberingSystem: $n.defaultNumberingSystem,
//	    otherNumberingSystems: $n.otherNumberingSystems,
//	    systems: ([$n | keys[] | select(startswith("symbols-numberSystem-"))
//	      | ltrimstr("symbols-numberSystem-")]
//	      | map(. as $ns
//	        | def compact: (. // {}) | with_entries(select(.key | test("-alt-") | not));
//	          {key: $ns, value: {
//	          symbols: $n["symbols-numberSystem-" + $ns]
//	            | {decimal, group, percentSign, perMille, plusSign, minusSign,
//	              approximatelySign, exponential, infinity, nan, currencyDecimal,
//	              currencyGroup},
//	          decimalFormat: $n["decimalFormats-numberSystem-" + $ns].standard,
//	          percentFormat: $n["percentFormats-numberSystem-" + $ns].standard,
//	          currencyFormat: $n["currencyFormats-numberSystem-" + $ns].standard,
//	          accountingFormat: $n["currencyFormats-numberSystem-" + $ns].accounting,
//	          scientificFormat: $n["scientificFormats-numberSystem-" + $ns].standard,
//	          rangePattern: $n["miscPatterns-numberSystem-" + $ns].range,
//	          currencySpacing:
//	            $n["currencyFormats-numberSystem-" + $ns].currencySpacing,
//	          compactShort: $n["decimalFormats-numberSystem-" + $ns].short.decimalFormat
//	            | compact,
//	          compactLong: $n["decimalFormats-numberSystem-" + $ns].long.decimalFormat
//	            | compact,
//	          compactCurrency: $n["currencyFormats-numberSystem-" + $ns].short.standard
//	            | compact
//	        }})
//	      | from_entries),
//	    currencies: $n.currencies | (. // {})
//	      | map_values({pattern, decimal, group} | del(..|nulls))
//	      | with_entries(select(.value != {}))
//	  } | del(..|nulls) | del(..|select(. == {})))
//	| . as $all
//	| $pl[0].supplemental.parentLocales.parentLocale as $parents
//	| $ls[0].supplemental.likelySubtags as $likely
//	| def parent: (if $parents[.] then $parents[.] | sub("^root$"; "und")
//	      else split("-") as $s
//	      | if ($s | length) == 1 then "und"
//	        elif ($s | length) == 2 and ($s[1] | test("^[A-Z][a-z]{3}$"))
//	          and (($likely[$s[0]] // "") | split("-")[1]) != $s[1] then "und"
//	        else $s[:-1] | join("-") end
//	      end)
//	    | if $all[.] then . else parent end;
//	  # The long compact patterns of the root locale are copies of the short ones,
//	  # which ICU lacks. A locale has a pattern equal to that of root if a parent
//	  # has another one, or if a larger power of 10 has a pattern of its own.
//	  def magnitude: split("-")[0] | length;
//	  def long($l; $ns): if $l == "und" then {} else
//	      long($l | parent; $ns) as $p
//	      | ($all[$l].systems[$ns].compactLong // {}) as $own
//	      | $all.und.systems.latn.compactLong as $root
//	      | ([$own | to_entries[] | select(.value != $root[.key]) | .key | magnitude]
//	        | max // 0) as $max
//	      | $own | with_entries(select($p[.key] or .value != $root[.key]
//	        or (.key | magnitude) <= $max))
//	    end;
//	  with_entries(.key as $l | .value.systems |= with_entries(.key as $ns
//	    | .value.compactLong = long($l; $ns)))
//	  | . as $all
//	  | def diff($p): if type == "object" then
//	      with_entries(.key as $k | select(.value != $p[$k])
//	        | .value |= diff($p[$k]))
//	    else . end;
//	  with_entries(.key as $l
//	    | .value |= diff(if $l == "und" then null else $all[$l | parent] end))
//	  | del(..|select(. == {}))
//
// With ICU of the same CLDR release, check root.json against its root locale,
// rewrite icu.json with icu.cpp, and rewrite systems.txt and ranges.txt in
// number/testdata with their .cpp files. Then run go generate ./number and update
// the CLDR version in README.md and number/doc.go.
//
// [number data]: https://www.unicode.org/reports/tr35/tr35-numbers.html
// [cldr-json]: https://github.com/unicode-org/cldr-json
package main
