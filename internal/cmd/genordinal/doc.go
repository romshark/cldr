// Genordinal generates the rules of package ordinal from the ordinal
// [rule-based number formats] of CLDR.
//
// Package ordinal runs it with go generate:
//
//	go generate ./ordinal
//
// Genordinal writes ordinal_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Genordinal embeds rules.json, extracted from [cldr-json]. It holds the rules
// of each locale that has them in the syntax of ICU, such as those of en:
//
//	%digits-ordinal:
//	-x: −>>;
//	0: =#,##0=$(ordinal,one{st}two{nd}few{rd}other{th})$;
//
// # Output
//
// ordinal_gen.go holds:
//
//   - rules, the rules of each distinct rule set, that of negative numbers first.
//   - plurals, the texts of each plural pattern by category.
//   - ruleSets, each distinct rule set, %digits-ordinal of und first.
//   - setNames and locales, the rule sets of each locale by name, %digits-ordinal
//     first. Rule sets that only format with another, such as
//     0: =%digits-ordinal-feminine=;, take its index.
//   - localeIDs and localesByID, the locales by tag. They also hold
//     the tags of gen.LikelyTags: likely regions, such as en-US for en, so that
//     common tags take one lookup, and tags such as sr-ME, which takes the data
//     of sr-Latn.
//
// Genordinal fails on rules that package ordinal can't format, such as those
// with base values over 255 or with patterns other than #,##0 and #,##,##0.
//
// # Tests
//
// TestGenerate fails if ordinal_gen.go is outdated.
//
// # Updating CLDR
//
// Extract rules.json in the folder of a newer release of cldr-json
// that holds cldr-core and cldr-rbnf:
//
//	v=$(jq .supplemental.version._cldrVersion cldr-core/supplemental/parentLocales.json)
//	for f in cldr-rbnf/rbnf/*.json; do
//	  r=$(jq -r '.rbnf.rbnf.OrdinalRules._rbnfRulesFile // empty' $f)
//	  [ -z "$r" ] ||
//	    jq -n --arg l $(basename $f .json) --rawfile r cldr-rbnf/rbnf/$r '{($l): $r}'
//	done | jq -s --indent 4 "{version: {_cldrVersion: $v}, locales: add}" > rules.json
//
// Then run go generate ./ordinal. Update the CLDR version in README.md and
// ordinal/doc.go, and, with the [ICU4J] jar of the same CLDR release, the test data:
//
//	cd ordinal/testdata
//	java -cp icu4j-79.1.jar Ordinals.java > ordinals.txt
//
// The first line of ordinals.txt names the CLDR release of the jar.
// Ordinals.java tells why the test data comes from ICU4J.
//
// [rule-based number formats]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Rule-Based_Number_Formatting
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [ICU4J]: https://repo1.maven.org/maven2/com/ibm/icu/icu4j/
package main
