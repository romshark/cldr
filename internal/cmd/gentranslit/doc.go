// Gentranslit generates the transforms of package translit from the
// [transforms] of CLDR, as ICU registers and compiles them.
//
// Package translit runs it with go generate:
//
//	go generate ./translit
//
// Gentranslit writes translit_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Gentranslit embeds these files:
//
//   - transforms, from cldr-transforms of [cldr-json], holds the rules of each
//     transform in the syntax of ICU and its metadata: its ID, direction,
//     aliases and visibility.
//   - icuids.txt lists the IDs of [ICU], which adds the transforms it implements
//     in code, such as Any-Lower, and Any-X for each script X.
//   - ucd.txt holds the Unicode properties that the rules use, such as gc and
//     Cased, and those that package translit needs to normalize and map case.
//     It has the format of ppucd.txt of ICU, with the fields that ucdFields lists.
//   - likely.txt holds the likely subtags of CLDR and the locales whose parent
//     is root, which ICU uses to find the script of a locale, such as el in
//     el-Latin.
//
// # Output
//
// translit_gen.go holds tables that the compiler lays out statically, so
// that package translit builds nothing at init or when first used:
//
//   - the Unicode properties, with the full decompositions and case forms
//   - registryIDs, the IDs, each with its rules, alias or the transform
//     of package translit that it names
//   - likelyKeys, the likely scripts of languages and regions, packed
//
// programData holds the compiled rules of each rules file in both
// directions, deflated in groups from programStarts[i] to programStarts[i+1],
// so that package translit inflates only those it uses.
//
// Gentranslit fails on rules that ICU rejects.
//
// # Tests
//
// TestGenerate fails if translit_gen.go is outdated.
//
// # Updating CLDR
//
// Replace transforms with the folder transforms of the npm package
// cldr-transforms of a newer release:
//
//	curl -sS https://registry.npmjs.org/cldr-transforms/-/cldr-transforms-49.0.0.tgz |
//	  tar xz package/transforms
//	rm -r transforms && mv package/transforms . && rmdir package
//
// With uconv of the ICU release with the same CLDR, list its IDs:
//
//	{ echo '# The IDs of ICU4C 79.1, which uconv -L lists.'
//	  uconv -L | tr ' ' '\n' | grep . | LC_ALL=C sort; } > icuids.txt
//
// Extract ucd.txt from icu4c/source/data/unidata/ppucd.txt of the same release,
// with the fields of ucdFields in K:
//
//	awk -F';' -v keep="$K" '
//	  BEGIN {
//	    n = split(keep, k, " "); for (i = 1; i <= n; i++) want[k[i]] = 1
//	    print "# The properties of ICU'"'"'s ppucd.txt that gentranslit reads."
//	  }
//	  { sub(/\r$/, "") }
//	  /^#/ || NF == 0 { next }
//	  $1 == "ucd" { print; next }
//	  $1 == "property" { if (want[$3]) print; next }
//	  $1 == "value" { if (want[$2]) print; next }
//	  $1 == "defaults" || $1 == "block" || $1 == "cp" || $1 == "unassigned" {
//	    out = $1 ";" $2; kept = 0
//	    for (i = 3; i <= NF; i++) {
//	      f = $i; sub(/=.*/, "", f); sub(/^-/, "", f)
//	      if (want[f]) { out = out ";" $i; kept = 1 }
//	    }
//	    if (kept || $1 != "cp") print out
//	  }' ppucd.txt > ucd.txt
//
// Extract likely.txt from the files of genlocale:
//
//	{ echo '# The likely subtags of cldr-json, as key value, and the locales whose'
//	  echo '# parent is root, as root locale.'
//	  jq -r '.supplemental.likelySubtags | to_entries[] | "\(.key) \(.value)"' \
//	    ../genlocale/likelySubtags.json | LC_ALL=C sort
//	  jq -r '.supplemental.parentLocales.parentLocale | to_entries[] |
//	    select(.value == "und") | "root \(.key)"' \
//	    ../genlocale/parentLocales.json | LC_ALL=C sort; } > likely.txt
//
// Then run go generate ./translit. Update the CLDR version in README.md and
// translit/doc.go, and, with ICU4C of the same release, the test data
// as translit/testdata/translit.cpp tells.
//
// [transforms]: https://www.unicode.org/reports/tr35/tr35-general.html#Transforms
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [ICU]: https://github.com/unicode-org/icu
package main
