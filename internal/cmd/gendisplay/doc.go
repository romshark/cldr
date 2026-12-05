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
// its locale pattern and separator and its names of languages, scripts, regions
// and variants. A locale holds only what differs from its parent by truncation,
// such as de for de-CH, with null for names it lacks. It is extracted from
// [cldr-json], whose locales hold all of their data, inherited or not, without
// alternative names such as UK for GB.
//
// # Output
//
// display_gen.go holds:
//
//   - names, the names of each locale that differ from those it inherits through
//     [Tag.Parent], such as en-001 for en-IN, with empty names for those it lacks.
//   - keys and ends, the index in codes of each name and its end in names,
//     relative to the first name of its locale.
//   - patterns, the locale patterns and separators.
//   - locales, the range of each locale in names, keys and ends, and the indexes
//     of its parent and pattern.
//   - codes, which maps the canonical codes of languages, such as de-CH, scripts,
//     regions and variants to their indexes. It lacks codes that package locale
//     replaces, such as sh with sr-Latn.
//   - localesByID, which maps the tags of the locales, in the canonical form
//     of package locale, to their indexes in locales. So that common tags take
//     one lookup, it also maps the likely region of each locale without one,
//     such as en-US for en.
//
// Gendisplay fails on invalid or inconsistent data, and on what package display
// doesn't support: names in the root locale, language names with variants,
// and patterns that don't start with the language name.
//
// # Tests
//
// TestGenerate fails if display_gen.go is outdated.
//
// # Updating CLDR
//
// Extract names.json in the folder of a newer release of cldr-json
// that holds cldr-core and cldr-localenames-full:
//
//	jq -n --indent 4 --slurpfile core cldr-core/supplemental/parentLocales.json '
//	  reduce (inputs.main | map_values(.localeDisplayNames
//	    | with_entries(select(.key | IN("localeDisplayPattern",
//	      "languages", "scripts", "territories", "variants")))
//	    | (.localeDisplayPattern | values) |= {localePattern, localeSeparator}
//	    | map_values(with_entries(select(.key | test("-alt-|-menu-") | not)))))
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
//	  cldr-localenames-full/main/*/variants.json > names.json
//
// Then run go generate ./display. Update the CLDR version in README.md
// and display/doc.go. With a Node.js whose ICU has the same CLDR release,
// regenerate the test data:
//
//	cd display/testdata
//	node names.js > names.txt
//
// [locale display names]: https://www.unicode.org/reports/tr35/tr35-general.html#Display_Name_Elements
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [Tag.Parent]: https://pkg.go.dev/github.com/romshark/cldr/locale#Tag.Parent
package main
