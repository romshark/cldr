// Genlocale generates the tables that package locale uses to canonicalize
// Unicode locale identifiers according to [Annex C] of TR35, to validate them,
// to add their likely subtags, to match them, to tell their text direction
// and to find which regions contain which.
//
// Package locale runs it with go generate:
//
//	go generate ./locale
//
// Genlocale writes locale_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Genlocale embeds these files of [cldr-json]:
//
//   - aliases.json, from cldr-core/supplemental, holds the aliases
//     of languages, scripts, territories, variants and subdivisions.
//   - likelySubtags.json, from the same folder, holds the likely subtags.
//   - parentLocales.json, from the same folder, holds the parent locales.
//   - languageMatching.json, from the same folder, holds the language matching.
//   - territoryContainment.json, from the same folder, holds the regions
//     that macroregions, such as 419, contain.
//   - scriptMetadata.json, from cldr-core, holds the direction of scripts.
//     It has no CLDR version to check.
//   - bcp47/*.json, from cldr-bcp47/bcp47, hold the keys of the u and t extensions
//     and their values, with the aliases of the values.
//
// cldr-json lacks the validity data, so genlocale also embeds language.xml, script.xml,
// region.xml, variant.xml and subdivision.xml from common/validity of [CLDR].
// They list codes with their status, such as deprecated, as [string ranges].
//
// # Output
//
// locale_gen.go holds the tables that the section Preprocessing of Annex C specifies:
//
//   - legacyAliases maps the language aliases that aren't Unicode language
//     identifiers, such as i-klingon, to their replacements.
//     Package locale replaces only a whole tag, and looks it up only if
//     legacyShapes has its number of subtags and length of the second.
//   - aliasRules holds the other language aliases, and the script,
//     territory and variant aliases, as rules in the order of Annex C,
//     with their subtags in aliasSubtags. rulesBySubtag indexes them
//     by the subtag of their first nonempty field.
//     Like Annex C, genlocale discards aliases of ill-formed subtags, such as AAA.
//   - uValueAliases and tValueAliases map the aliases and deprecated values
//     of the keys of the u and t extensions to the canonical values, such as
//     ms-imperial to uksystem and ca-islamicc to islamic-civil. Genlocale ignores
//     aliases that can't occur in a tag, such as gregorian, which has 9 letters.
//   - subdivisionAliases maps the subdivision aliases to the canonical values
//     of the keys rg and sd, such as fi01 to axzzzz. A subdivision with more than
//     one replacement, such as lud, gets the first, as in ICU,
//     because TR35 doesn't specify one.
//
// These four tables of aliases hold their replacements in aliasSubtags too.
//
// It also holds the tables of [Tag.Validate]:
//
//   - languages, scripts, regions and variants hold the codes of the validity data
//     of every status, which TR35 counts as valid.
//   - subdivisions, unknownSubdivisions and otherSubdivisions hold the regular,
//     the unknown, such as uszzzz, and the other subdivisions, such as deprecated:
//     rg accepts the regular and unknown ones, and sd all but the unknown ones.
//   - keyIDs holds the keys of the u and t extensions, and keys their value types,
//     such as incremental for ca, and their type names: values, such as buddhist,
//     in keyValueNames and keyValueEnds, and indirect type names, which stand
//     for sets of values, such as REORDER_CODE.
//
// The tables of [Tag.Parent]:
//
//   - children holds the locales with a parent, packed into integers,
//     and parents their parents in parentIDs, such as en-001 for en-IN.
//     Genlocale fails on a locale that doesn't pack, and ignores the parents
//     of components, such as collations.
//
// The tables of [Tag.Maximize], which canonicalization and [Tag.Parent] also use:
//
//   - likelyLanguages holds the likely subtags of languages, with the languages
//     packed into integers, and the scripts and regions in likelyScripts and
//     likelyRegions. likelySubtags holds the others, as sorted records
//     of fixed width. Genlocale drops those of deprecated languages, such as iw,
//     which Parse replaces. likelyLanguages marks the languages that likelySubtags
//     has with a script or region, such as zh for zh-TW, so that [Tag.Maximize]
//     looks up the others once.
//
// And the tables of [Matcher]:
//
//   - defaultLanguageDistance, defaultScriptDistance and defaultRegionDistance
//     are the distances of the default rules.
//   - languageRules and scriptRules hold the other rules for languages and scripts,
//     one for each direction. The first rule for a pair wins.
//   - regionRules holds the rules for regions in order.
//   - regionPartitions maps regions to partitions. Like ICU, genlocale puts
//     the leaf regions that the same variables and rules hold, such as US, PR
//     and VI, in one partition. A macroregion, such as 419, spans several.
//   - paradigmLocales holds the paradigm locales, which win ties.
//
// And the table of [Tag.Direction]:
//
//   - rightToLeftScripts holds the scripts that scriptMetadata.json marks
//     as right-to-left. A regular script that the file lacks, such as Aran
//     (Arabic in Nastaliq style), takes the direction of the script it varies,
//     Arab, so Aran and the Syriac variants Syre, Syrj and Syrn are right-to-left.
//     ICU 79 counts them as left-to-right.
//
// And the tables of [RegionContains] and [Subregions]:
//
//   - containmentRegions holds the regions of the territory containment,
//     regionContainers the groups that contain each as bits, and regionGroups
//     the bit of each group. Groupings count, such as EU in 001, but deprecated
//     regions, such as SU, don't, as package locale replaces them.
//   - subregionCodes holds the direct subregions of each group, without groupings
//     such as EU in 001, and subregionEnds where they end.
//
// Package locale packs the language, script and region of a tag into an integer.
// So that it has nothing to build at init, locale_gen.go also holds packed tables:
//
//   - languageCodes, regionCodes and scriptCodes find the codes, and lowerPairs,
//     upperPairs and digitTriples hold those of 2 letters or 3 digits.
//   - packedRules holds aliasRules, which rulesByLanguage, rulesByScript
//     and rulesByRegion index.
//   - likelyTable and parentLSRs hold likelySubtags and parentIDs.
//   - packedScriptRules, packedRegionRules, partitionRegions and packedPartitions
//     hold the rules and partitions of the matching.
//
// Genlocale fails on data that package locale can't handle: data that Annex C
// doesn't specify, such as a language alias with more than one replacement;
// a key with a preferred key or an alias that is a well-formed key, because
// package locale replaces only values; a value type, indirect type name
// or idStatus that TR35 doesn't define; a parent locale rule other than
// nonlikelyScript; parents in a cycle; likely subtags without a script or region;
// regions in a cycle or outside 001; a territory containment of a status other
// than grouping and deprecated, or with more than 64 groups; matching rules out
// of the order that TR35 expects, misplaced wildcards and macroregions in rules;
// a regular script without a direction; a language of more than 3 letters,
// which doesn't pack, in an alias rule, a matching rule or a parent locale;
// and an ill-formed code, type name or variable.
// A failure keeps the old locale_gen.go.
//
// # Tests
//
// TestGenerate fails if locale_gen.go is outdated. Package locale tests its
// canonicalization against the test data of CLDR in
// locale/testdata/localeCanonicalization.txt, and that the replacements
// of the aliases are valid, except two broken subdivision aliases of CLDR 49,
// and that the parent locales are canonical. It tests [Tag.Maximize] against
// locale/testdata/likelySubtags.txt of CLDR, [Matcher] against
// locale/testdata/localeMatcherTest.txt of [ICU], and [RegionContains]
// and [Subregions] against the regions of ICU in locale/testdata/regions.txt.
// It checks the packed tables against the tables they pack.
//
// # Updating CLDR
//
// Replace the JSON files with those of a newer release of [cldr-json],
// indented with 4 spaces so that their diff shows only the changes:
//
//	jq --indent 4 . aliases.json
//
// From the same release of [CLDR], replace the XML files with those of
// common/validity, whose CLDR version genlocale can't check,
// and locale/testdata/localeCanonicalization.txt and likelySubtags.txt
// with those of common/testData/localeIdentifiers.
// Take locale/testdata/localeMatcherTest.txt from icu4c/source/test/testdata
// of the [ICU] release that uses that CLDR, and write locale/testdata/regions.txt
// with regions.cpp, built against that release.
// Then run go generate ./locale, and update the CLDR version
// in README.md and locale/doc.go.
//
// [Annex C]: https://www.unicode.org/reports/tr35/#LocaleId_Canonicalization
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [CLDR]: https://github.com/unicode-org/cldr
// [string ranges]: https://www.unicode.org/reports/tr35/#String_Range
// [Tag.Validate]: https://pkg.go.dev/github.com/romshark/cldr/locale#Tag.Validate
// [Tag.Parent]: https://pkg.go.dev/github.com/romshark/cldr/locale#Tag.Parent
// [Tag.Maximize]: https://pkg.go.dev/github.com/romshark/cldr/locale#Tag.Maximize
// [Matcher]: https://pkg.go.dev/github.com/romshark/cldr/locale#Matcher
// [Tag.Direction]: https://pkg.go.dev/github.com/romshark/cldr/locale#Tag.Direction
// [RegionContains]: https://pkg.go.dev/github.com/romshark/cldr/locale#RegionContains
// [Subregions]: https://pkg.go.dev/github.com/romshark/cldr/locale#Subregions
// [ICU]: https://github.com/unicode-org/icu
package main
