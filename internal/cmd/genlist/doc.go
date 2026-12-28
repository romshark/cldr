// Genlist generates the list patterns of package list
// from the [list patterns] of CLDR.
//
// Package list runs it with go generate:
//
//	go generate ./list
//
// Genlist writes list_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Genlist embeds listpatterns.json, extracted from [cldr-json], with the list
// patterns of each locale that differ from those of its truncation parent,
// such as de for de-CH.
//
// # Output
//
// list_gen.go holds:
//
//   - patternText and patterns, each distinct pattern {0}sep{1}suffix
//     as the offset of sep+suffix in patternText<<16 | len(sep)<<8 | len(suffix).
//   - sets, the patterns 2, start, middle and end of each distinct style.
//   - locales, the sets of each distinct locale by type (and, or, unit)
//     and width (wide, short, narrow).
//   - localeIDs and localesByID, the index in locales of each locale by tag.
//     They also hold the tags of gen.LikelyTags: likely regions, such as en-US
//     for en, so that common tags take one lookup, and tags such as sr-ME,
//     which takes the data of sr-Latn.
//
// The root locale und comes first in each table, for the zero list.Format.
// Genlist fails on unknown styles and on patterns other than {0}…{1}….
//
// # Tests
//
// TestGenerate fails if list_gen.go is outdated. Package list tests the lists
// against those of ICU in testdata/lists.txt and testdata/contexts.txt.
//
// # Updating CLDR
//
// Extract listpatterns.json in the folder of a newer release of cldr-json
// that holds cldr-core and cldr-misc-full:
//
//	jq -n --indent 4 --slurpfile core cldr-core/supplemental/parentLocales.json '
//	  reduce (inputs.main | map_values(.listPatterns
//	    | with_entries(.key |= ltrimstr("listPattern-type-")))) as $m ({}; . * $m)
//	  | . as $all
//	  | def parent: (if test("-") then sub("-[^-]*$"; "") else "und" end)
//	      | if $all[.] then . else parent end;
//	    {version: {_cldrVersion: $core[0].supplemental.version._cldrVersion},
//	     locales: with_entries(.key as $l
//	      | .value |= ((if $l == "und" then {} else $all[$l | parent] end) as $p
//	        | with_entries(.key as $s
//	          | .value |= with_entries(select(.value != $p[$s][.key])))
//	        | with_entries(select(.value != {}))))}
//	' cldr-misc-full/main/*/listPatterns.json > listpatterns.json
//
// Then run go generate ./list, update the CLDR version in README.md and
// list/doc.go, and regenerate list/testdata/lists.txt and contexts.txt
// with the ICU4C of the same CLDR release, as lists.cpp tells.
//
// [list patterns]: https://www.unicode.org/reports/tr35/tr35-general.html#ListPatterns
// [cldr-json]: https://github.com/unicode-org/cldr-json
package main
