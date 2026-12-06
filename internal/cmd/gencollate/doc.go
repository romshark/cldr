// Gencollate generates the collation data of package collate from the
// [root collation] and the [tailorings] of CLDR, as ICU builds its own.
//
// Package collate runs it with go generate:
//
//	go generate ./collate
//
// Gencollate writes collate_gen.go in the current directory.
// The flag -out sets another file. The flag -pkgname sets the package name,
// which is collate by default.
//
// # Input
//
// Gencollate embeds these files:
//
//   - FractionalUCA_SHORT.txt, from the folder common/uca of CLDR, holds the
//     [collation elements] of the root collation.
//   - The folder collation, which is common/collation of CLDR, holds the rules
//     of the collations of the locales.
//   - norm.txt holds the canonical combining classes, decompositions and
//     decimal digits of Unicode, and the code points excluded from composition.
//
// # Output
//
// Gencollate builds the root collation as ICU's genuca does and the tailorings
// as ICU's CollationBuilder does. A tailoring holds only the mappings that
// differ from the root, with those of the strings canonically equivalent to
// them, and falls back to the root for the others.
// Like ICU, gencollate skips collations with alt="proposed", draft="provisional"
// or draft="unconfirmed", and takes those with alt="short" instead of the others.
//
// The collations share the blocks of their tries, which map code points to
// their collation elements, and collate_gen.go lists equal data once.
// Each locale with collations, or with a defaultCollation, lists its default
// collation and the types it has or inherits, sorted. The parent of a locale
// is the locale without its last subtag, except that nb and nn inherit from no,
// yue from zh_Hant and yue_Hans from zh_Hans, as in ICU. Types named private-
// only serve the import of other types.
//
// Gencollate fails if rules don't build, with the error of ICU.
//
// # Tests
//
// TestGenerate fails if collate_gen.go differs from the output of gencollate.
// The tests of package collate compare its sort keys and comparisons with those
// of ICU, which collate/testdata/keys.cpp writes.
//
// # Updating CLDR
//
// Replace FractionalUCA_SHORT.txt and the folder collation with those of a
// newer release of CLDR, without the file README.md. Then write norm.txt from
// UnicodeData.txt and DerivedNormalizationProps.txt of the version of Unicode
// in the header of FractionalUCA_SHORT.txt:
//
//	{
//	  echo '# Unicode 18.0.0: the code points of UnicodeData.txt with a'
//	  echo '# canonical combining class, decomposition or decimal digit value,'
//	  echo '# then the ranges of Full_Composition_Exclusion of'
//	  echo '# DerivedNormalizationProps.txt.'
//	  awk -F';' '$4 != 0 || $6 ~ /^[0-9A-F]/ || $7 != "" {
//	    d = $6 ~ /^</ ? "" : $6; print $1 ";" $4 ";" d ";" $7 }' UnicodeData.txt
//	  awk '$3 == "Full_Composition_Exclusion" { print $1 }' \
//	    DerivedNormalizationProps.txt
//	} > norm.txt
//
// Update the version of CLDR in output.go, run go generate ./collate,
// and write collate/testdata/keys.txt with the version of ICU that has
// the new data.
//
// [root collation]: https://www.unicode.org/reports/tr35/tr35-collation.html#Root_Collation
// [tailorings]: https://www.unicode.org/reports/tr35/tr35-collation.html#Collation_Tailorings
// [collation elements]: https://www.unicode.org/reports/tr35/tr35-collation.html#File_Format_FractionalUCA_txt
package main
