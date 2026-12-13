// Genkeyboard generates the keyboards of package keyboard from the
// [keyboards] of CLDR.
//
// Package keyboard runs it with go generate:
//
//	go generate ./keyboard
//
// Genkeyboard writes keyboard_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
//
// # Input
//
// Genkeyboard embeds these files:
//
//   - The folders keyboards/3.0 and keyboards/import, from the folder keyboards
//     of CLDR, hold the keyboards and the files that they import.
//   - norm.txt, the same as that of gencollate, holds the canonical combining
//     classes and decompositions of Unicode.
//
// # Output
//
// [ldmlkeyboard.Build] resolves the imports, variables and displays of each
// keyboard, keeps the keys that its layers reach and compiles the patterns of
// its transforms. Literals and sets are in NFD, with markers as the
// [marker algorithm] keeps them.
//
// keyboard_gen.go holds:
//
//   - keyboardIDs, the IDs of the keyboards, and keyboardEnds, where the data
//     of each in keyboardData ends, as [ldmlkeyboard.Encode] writes it.
//   - scanCodes, the rows of scan codes of the hardware forms.
//   - decompositions, composites and cccRuns, the tables of NFD and NFC.
//
// Genkeyboard fails on keyboards with custom forms or features that package
// keyboard doesn't implement, such as UnicodeSets with strings or properties.
//
// # Tests
//
// TestGenerate fails if keyboard_gen.go is outdated. Package keyboard runs
// the tests of CLDR in keyboard/testdata, from the folder keyboards/test.
//
// # Updating CLDR
//
// Replace the folders keyboards/3.0 and keyboards/import and the tests in
// keyboard/testdata with those of a newer release of [CLDR]. Update norm.txt
// as the doc of gencollate tells and CLDRVersion in package ldmlkeyboard,
// then run go generate ./keyboard.
//
// [keyboards]: https://www.unicode.org/reports/tr35/tr35-keyboards.html
// [marker algorithm]: https://www.unicode.org/reports/tr35/tr35-keyboards.html#marker-algorithm-overview
// [CLDR]: https://github.com/unicode-org/cldr/tree/main/keyboards
package main
