// Genplural generates the data of package plural from the [CLDR plural rules]
// and [plural ranges].
//
// Package plural runs it with go generate:
//
//	go generate ./plural
//
// Genplural writes plural_gen.go in the current directory.
// The flag -out sets another file. The flag -pkgname sets the package name,
// which is plural by default.
//
// # Input
//
// The file plurals.json holds the cardinal rules of each locale,
// and ordinals.json holds the ordinal rules. Both come from the folder
// cldr-core/supplemental of [cldr-json], and genplural embeds them.
// A rule is a condition, followed by samples:
//
//	n = 1 @integer 1 @decimal 1.0, 1.00, 1.000, 1.0000
//
// Genplural uses the condition and ignores the samples.
// The ranges in pluralRanges.json, from the same folder, give the category
// of a range by those of its start and end:
//
//	"pluralRange-start-one-end-other": "other"
//
// # Output
//
// plural_gen.go holds ruleIDs, a table of the locales with rules, and in its order
// ruleEntries, the categories of the cardinal and ordinal rules of each locale,
// the indexes in selects of the functions that select one of them,
// and the index in selectRanges of its range function.
// A locale without ordinal rules gets only the category other.
// Package plural finds the rules of other locales by removing trailing subtags.
// A locale with rules but no ranges gets those of its parent, found the same way.
//
// Genplural registers each locale under its tag in the canonical form
// of package locale, which package plural looks up.
// CLDR also lists rules under deprecated and legacy language codes, such as
// mo, sh and tl, which package locale parses as other tags: ro, sr-Latn
// and fil. Genplural doesn't register these aliases, so package plural
// doesn't report their tags as locales with rules of their own.
// The tags use the rules and plural ranges of ro, sr and fil.
// An alias must have the same rules, and the same ranges if it has any.
//
// Locales with equal rules share a function. Genplural names the functions
// select0, select1 and so on, in the order in which the locales of ruleIDs use them.
// New rules can change the numbers of the following functions,
// so a small change of the rules can change much of plural_gen.go.
//
// A function tests the conditions of few, many, one, two and zero in alphabetical
// order, as ICU does, and returns the first category that holds, or other.
// Only a number with a negative exponent, such as 1.2E-3 in fr, can match two:
// many and one.
// The doc comment of the function shows the conditions.
// A condition that doesn't fit in 90 columns breaks before each or.
// A part that still doesn't fit breaks before each and.
//
// TR35 makes the category of the end the default category of a range,
// so a function of selectRanges tests only the ranges with another category,
// such as other–one, which is other in English.
// Locales with equal ranges share a function, numbered like those of rules:
// selectRange0, selectRange1 and so on. Its doc comment lists the ranges it tests.
//
// # Conditions
//
// Genplural compiles each condition to a Go expression,
// which tests the variable o of type Operands.
// The operands i, v, f, t and c become the fields I, V, F, T and C.
// The operand e, a deprecated synonym of c that the rules still use, also becomes C.
// An operand that Operands lacks, such as w, makes genplural fail.
// So do the old keywords mod, is, in and within,
// which TR35 keeps for backward compatibility.
//
// Operands has no field for n, the absolute value of the source number.
// The values in a rule are integers, and n is an integer when F is 0.
// So a relation on n tests I and F:
//
//	n = 1    o.F == 0 && o.I == 1
//	n != 1   (o.F != 0 || o.I != 1)
//
// The operators and and or become && and ||.
// In Go, && binds tighter than ||, as and binds tighter than or in the rules.
// A list of values and ranges, such as 2..4,9, becomes a test of each item.
//
// Genplural fails if the root locale und has no rules,
// if a locale has ordinal rules or plural ranges but no cardinal rules,
// if a range has a category that the cardinal rules lack,
// if the tag of a locale is ill-formed,
// or if an alias has rules or ranges other than those its tag uses.
// It writes a temporary file first, so a failure keeps the old plural_gen.go.
//
// # Tests
//
// TestGenerate fails if plural_gen.go differs from the output of genplural.
// TestSamples checks that the functions select the category of each sample,
// and TestRanges that they select that of each range.
//
// # Updating CLDR
//
// Replace plurals.json, ordinals.json and pluralRanges.json with the files
// of a newer release of [cldr-json]. Format them with 4 spaces of indentation,
// like the files they replace, so that their diff shows only the changes:
//
//	jq --indent 4 . plurals.json
//
// Then run go generate ./plural. Update the CLDR version in README.md and plural/doc.go.
//
// [CLDR plural rules]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Language_Plural_Rules
// [plural ranges]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Plural_Ranges
// [cldr-json]: https://github.com/unicode-org/cldr-json
package main
