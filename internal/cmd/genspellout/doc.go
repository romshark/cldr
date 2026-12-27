// Genspellout generates the rules of package spellout from the spellout
// [rule-based number formats] of CLDR and the duration rules of ICU.
//
// Package spellout runs it with go generate:
//
//	go generate ./spellout
//
// Genspellout writes spellout_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Genspellout embeds three files. rules.json, extracted from [cldr-json], holds the
// rules of each locale that has them in the syntax of ICU, such as those of en:
//
//	%%2d-year:
//	0: hundred;
//	1: oh-=%spellout-numbering=;
//	10: =%spellout-numbering=;
//	%spellout-numbering-year:
//	-x: minus >>;
//	x.x: =0.#=;
//	0: =%spellout-numbering=;
//	1010/100: << >%%2d-year>;
//	...
//
// icu.json, extracted from the [ICU] sources, holds what ICU adds to those rules:
// locale aliases, such as yue for zh-Hant-HK, and duration rules, which CLDR lacks.
//
// transforms.json, extracted from cldr-json, holds the context transforms
// of number-spellout of the locales whose transforms differ from those of their
// parents, such as en, which capitalizes numbers in menus and on their own.
//
// # Output
//
// spellout_gen.go holds:
//
//   - texts, the texts of the rules, plural patterns and rule set names, packed.
//   - rules, the rules of each distinct rule set: the normal rules by base value,
//     then the special rules, such as -x, then those for the decimal separator ,.
//   - ruleSets, each distinct rule set, the default of und first. Rule sets that
//     format alike, as partition refinement finds them, are one.
//   - commaRules, the rules that replace special rules where the decimal
//     separator is a comma, such as x,x.
//   - bases, divisors, subs, patterns and plurals, which the rules refer to.
//   - setNames, locales and durations, the public rule sets of each locale by
//     name, the default first, and those of the locales with duration rules.
//     locales also holds the capitalization contexts of each locale.
//   - localeIDs and localesByID, the locales by tag, with the aliases of ICU.
//     They also hold the tags of gen.LikelyTags: likely regions, such as en-US
//     for en, so that common tags take one lookup, and tags such as sr-ME,
//     which takes the data of sr-Latn.
//
// Genspellout fails on rules that package spellout can't format, such as those
// with lenient-parse rules or decimal patterns other than digits and separators,
// and on context transforms that differ from those of the locale whose rules a tag takes.
//
// # Tests
//
// TestGenerate fails if spellout_gen.go is outdated.
//
// # Updating CLDR
//
// Extract rules.json in the folder of a newer release of cldr-json
// that holds cldr-core and cldr-rbnf:
//
//	v=$(jq .supplemental.version._cldrVersion cldr-core/supplemental/parentLocales.json)
//	for f in cldr-rbnf/rbnf/*.json; do
//	  r=$(jq -r '.rbnf.rbnf.SpelloutRules._rbnfRulesFile // empty' $f)
//	  [ -z "$r" ] ||
//	    jq -n --arg l $(basename $f .json) --rawfile r cldr-rbnf/rbnf/$r '{($l): $r}'
//	done | jq -s --indent 4 "{version: {_cldrVersion: $v}, locales: add}" > rules.json
//
// Extract icu.json in icu4c/source/data/rbnf of the ICU release with the same
// CLDR, setting its version:
//
//	a=$(grep -v // LOCALE_DEPS.json |
//	  jq '.aliases | with_entries(.key |= gsub("_"; "-") | .value |= gsub("_"; "-"))')
//	for f in $(grep -l DurationRules *.txt); do
//	  l=$(basename $f .txt); [ $l = root ] && l=und
//	  awk '/DurationRules\{/ {p=1; next} p && /^ *\}/ {exit} p' $f |
//	    jq -s --arg l $l '{($l): add}'
//	done | jq -s --indent 4 --argjson a "$a" \
//	  '{version: {icu: "79.1"}, aliases: $a, durations: add}' > icu.json
//
// Extract transforms.json in the folder of cldr-json, with cldr-misc-full:
//
//	jq -n --indent 4 \
//	  --slurpfile pl cldr-core/supplemental/parentLocales.json \
//	  --slurpfile ls cldr-core/supplemental/likelySubtags.json '
//	  [inputs.main | to_entries[] |
//	    {key, value: .value.contextTransforms["number-spellout"]}] | from_entries
//	  | . as $all | $pl[0].supplemental.parentLocales.parentLocale as $parents
//	  | $ls[0].supplemental.likelySubtags as $likely
//	  | def parent: (if $parents[.] then $parents[.] | sub("^root$"; "und")
//	      else split("-") as $s
//	      | if ($s | length) == 1 then "und"
//	        elif ($s | length) == 2 and ($s[1] | test("^[A-Z][a-z]{3}$")) and
//	          (($likely[$s[0]] // "") | split("-")[1]) != $s[1] then "und"
//	        else $s[:-1] | join("-") end end)
//	      | . as $l | if $l == "und" or ($all | has($l)) then . else parent end;
//	    with_entries(select(.value != $all[.key | parent]) |
//	      .value |= {"number-spellout": .})
//	' cldr-misc-full/main/*/contextTransforms.json > transforms.json
//
// Then run go generate ./spellout. Update the CLDR version in README.md and
// spellout/doc.go, and, with the [ICU4J] jar of the same release, the test data:
//
//	cd spellout/testdata
//	java -cp icu4j-79.1.jar Spellout.java > spellout.txt
//
// The first line of spellout.txt names the CLDR release of the jar.
//
// [rule-based number formats]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Rule-Based_Number_Formatting
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [ICU]: https://github.com/unicode-org/icu
// [ICU4J]: https://repo1.maven.org/maven2/com/ibm/icu/icu4j/
package main
