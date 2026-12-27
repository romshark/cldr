// Gendisplay generates the locale names of package display
// from the [locale display names] of CLDR.
//
// Package display runs it with go generate:
//
//	go generate ./display
//
// Gendisplay writes display_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Gendisplay embeds names.json, which holds the CLDR version and, for each locale,
// its locale pattern and separator, its names of languages, scripts, regions
// and variants, with those of scripts on their own, such as Hans-alt-stand-alone
// for Simplified Han, and the [context transforms] of those names. A locale holds
// only what differs from its parent by truncation, such as de for de-CH,
// with null for names it lacks. It is extracted from
// [cldr-json], whose locales hold all of their data, inherited or not, without
// other alternative names, such as UK for GB.
//
// # Output
//
// display_gen.go holds:
//
//   - names, the names of the locales, each once, though locales share many,
//     such as those of countries, without those inside others, such as
//     German in Swiss High German, and overlapping where one ends as another
//     starts.
//   - entries, the offset in names and the length of each name of each locale
//     that differs from those it inherits through [Tag.Parent], such as en-001
//     for en-IN, with empty names for those it lacks.
//   - keys, the key of each name of a locale with few names.
//   - bitmaps and ranks, which mark the codes of the names of each locale
//     with many names, and count the codes before each word of the bitmap.
//     A bitmap is smaller than keys for those locales, and faster to search.
//   - patterns, the locale patterns and separators.
//   - locales, the range of each locale in entries and keys or bitmaps,
//     the indexes of its parent and pattern, the contexts in which it capitalizes
//     names, and its casing rules, such as those of Turkish. As in ICU,
//     a locale capitalizes names where a parent does, so pt-PT, which doesn't
//     in menus, inherits the capitals of pt.
//   - codes, a table of the canonical codes of languages, such as de-CH, scripts,
//     regions and variants, whose indexes are their keys, and of the names
//     of scripts on their own, such as Hans-stand-alone. It lacks codes
//     that package locale replaces, such as sh with sr-Latn.
//   - localeIDs, a table of the tags of the locales, in the canonical form
//     of package locale, and localesByID, their indexes in locales. localeIDs also holds
//     the tags of gen.LikelyTags: likely regions, such as en-US for en, so that
//     common tags take one lookup, and tags such as sr-ME, which takes the data
//     of sr-Latn.
//
// Gendisplay fails on invalid or inconsistent data, and on what package display
// doesn't support: names in the root locale, language names with variants,
// patterns that don't start with the language name, and context transforms
// of other names, such as those of keys.
//
// # Tests
//
// TestGenerate fails if display_gen.go is outdated.
//
// # Updating CLDR
//
// Extract names.json in the folder of a newer release of cldr-json
// that holds cldr-core, cldr-localenames-full and cldr-misc-full:
//
//	jq -n --indent 4 --slurpfile core cldr-core/supplemental/parentLocales.json '
//	  reduce (inputs.main | map_values((.localeDisplayNames // {}
//	    | with_entries(select(.key | IN("localeDisplayPattern",
//	      "languages", "scripts", "territories", "variants")))
//	    | (.localeDisplayPattern | values) |= {localePattern, localeSeparator}
//	    | with_entries(.key as $kind | .value |= with_entries(select(.key
//	      | (test("-alt-|-menu-") | not)
//	        or ($kind == "scripts" and endswith("-alt-stand-alone"))))))
//	    + {contextTransforms: (.contextTransforms // {} | with_entries(select(.key
//	      | IN("languages", "script", "territory", "variant"))))}))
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
//	' cldr-localenames-full/main/*/localeDisplayNames.json \
//	  cldr-localenames-full/main/*/languages.json \
//	  cldr-localenames-full/main/*/scripts.json \
//	  cldr-localenames-full/main/*/territories.json \
//	  cldr-localenames-full/main/*/variants.json \
//	  cldr-misc-full/main/*/contextTransforms.json > names.json
//
// Then run go generate ./display. Update the CLDR version in README.md
// and display/doc.go. With a Node.js whose ICU has the same CLDR release,
// regenerate the test data:
//
//	cd display/testdata
//	node names.js > names.txt
//
// With that ICU4C, regenerate casing.txt as casing.cpp tells.
//
// [locale display names]: https://www.unicode.org/reports/tr35/tr35-general.html#Display_Name_Elements
// [context transforms]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [Tag.Parent]: https://pkg.go.dev/github.com/romshark/cldr/locale#Tag.Parent
package main
