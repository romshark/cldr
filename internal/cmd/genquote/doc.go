// Genquote generates the quotation marks of package quote
// from the [delimiters] of CLDR.
//
// Package quote runs it with go generate:
//
//	go generate ./quote
//
// Genquote writes quote_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Genquote embeds delimiters.json, extracted from [cldr-json], with the quotation
// marks of each locale that differ from those of its truncation parent,
// such as de for de-CH.
//
// # Output
//
// quote_gen.go holds:
//
//   - marks, each distinct set of quotation marks.
//   - localeIDs and marksByID, the index in marks of each locale by tag.
//     They also hold the tags of gen.LikelyTags: likely regions, such as en-US
//     for en, so that common tags take one lookup, and tags such as sr-ME,
//     which takes the data of sr-Latn.
//
// Genquote fails on unknown or missing quotation marks.
//
// # Tests
//
// TestGenerate fails if quote_gen.go is outdated. Package quote tests the marks
// against those of ICU in testdata/marks.txt.
//
// # Updating CLDR
//
// Extract delimiters.json in the folder of a newer release of cldr-json
// that holds cldr-core and cldr-misc-full:
//
//	jq -n --indent 4 --slurpfile core cldr-core/supplemental/parentLocales.json '
//	  reduce (inputs.main | map_values(.delimiters)) as $m ({}; . * $m)
//	  | . as $all
//	  | def parent: (if test("-") then sub("-[^-]*$"; "") else "und" end)
//	      | if $all[.] then . else parent end;
//	    {version: {_cldrVersion: $core[0].supplemental.version._cldrVersion},
//	     locales: with_entries(.key as $l
//	      | .value |= ((if $l == "und" then {} else $all[$l | parent] end) as $p
//	        | with_entries(select(.value != $p[.key]))))}
//	' cldr-misc-full/main/*/delimiters.json > delimiters.json
//
// Then run go generate ./quote, update the CLDR version in README.md and
// quote/doc.go, and regenerate quote/testdata/marks.txt with the ICU4C
// of the same CLDR release, as marks.cpp tells.
//
// [delimiters]: https://www.unicode.org/reports/tr35/tr35-general.html#Delimiter_Elements
// [cldr-json]: https://github.com/unicode-org/cldr-json
package main
