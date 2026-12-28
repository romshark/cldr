// Genreltime generates the relative times of package reltime from the [calendar
// fields] of CLDR.
//
// Package reltime runs it with go generate:
//
//	go generate ./reltime
//
// Genreltime writes reltime_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Genreltime embeds relativetimes.json, extracted from [cldr-json], with
// the phrases, such as yesterday for -1 day, and the patterns of the future
// and the past by plural category, such as in {0} days, of each field
// of each locale that differ from those of its truncation parent,
// such as de for de-CH. A null drops a key of the parent.
//
// # Output
//
// reltime_gen.go holds:
//
//   - textData and texts, each distinct phrase and pattern as its offset
//     in textData<<8 | its length. The empty text comes first.
//   - sets, the indexes in texts of each distinct field: the phrases of -2 to 2,
//     then the patterns of the future and of the past from zero to other.
//   - locales, the sets of each distinct locale by unit (year to second)
//     and width (long, short, narrow).
//   - localeIDs and localesByID, the index in locales of each locale by tag.
//     They also hold the tags of gen.LikelyTags: likely regions, such as en-US
//     for en, so that common tags take one lookup, and tags such as sr-ME,
//     which takes the data of sr-Latn.
//
// The root locale und comes first in each table, and its long years
// first in sets, for the zero reltime.Format. As in ICU, seconds keep
// only the phrase of 0, now, and phrases of other offsets, such as 3 in gd,
// drop out.
//
// Genreltime fails on unknown fields and keys, on fields without patterns
// of other, and on patterns with apostrophes, which quote in them, or with
// other arguments than {0}.
//
// # Tests
//
// TestGenerate fails if reltime_gen.go is outdated. Package reltime tests
// the relative times against those of ICU in testdata/reltime.txt.
//
// # Updating CLDR
//
// Extract relativetimes.json in the folder of a newer release of cldr-json
// that holds cldr-core and cldr-dates-full:
//
//	jq -n --indent 4 --slurpfile core cldr-core/supplemental/parentLocales.json '
//	  def fields: with_entries(
//	      select(.key | test("^(year|quarter|month|week|day|hour|minute|second)"
//	        + "(-short|-narrow)?$"))
//	      | .value |= ([to_entries[]
//	        | if (.key | startswith("relative-type-")) then {key: .key[14:], value}
//	          elif (.key | startswith("relativeTime-type-")) then .key[18:] as $t
//	            | .value | to_entries[] | {key: "\($t)-\(.key[26:])", value}
//	          else empty end] | from_entries));
//	  reduce (inputs.main | map_values(.dates.fields | fields)) as $m ({}; . * $m)
//	  | . as $all
//	  | def parent: (if test("-") then sub("-[^-]*$"; "") else "und" end)
//	      | if $all[.] then . else parent end;
//	    {version: {_cldrVersion: $core[0].supplemental.version._cldrVersion},
//	     locales: with_entries(.key as $l
//	      | .value |= ((if $l == "und" then {} else $all[$l | parent] end) as $p
//	        | with_entries(.key as $f | .value as $v
//	          | .value |= (with_entries(select(.value != $p[$f][.key]))
//	            + (($p[$f] // {})
//	              | with_entries(select(.key as $k | $v | has($k) | not))
//	              | map_values(null))))
//	        | with_entries(select(.value != {}))))}
//	' cldr-dates-full/main/*/dateFields.json > relativetimes.json
//
// Then run go generate ./reltime, update the CLDR version in README.md and
// reltime/doc.go, and regenerate reltime/testdata/reltime.txt with the ICU4C
// of the same CLDR release, as reltime.cpp tells.
//
// [calendar fields]: https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Fields
// [cldr-json]: https://github.com/unicode-org/cldr-json
package main
