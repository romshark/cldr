// Genbench writes bench/README.md from the results of the benchmarks of bench
// in bench/results.txt, by the template README.md.tmpl, whose functions table
// and sizes write the tables of times and binary sizes of the benchmarks
// they name, and time and allocs single values.
//
// It draws each table in a chart, in bench/charts, on a linear scale from zero,
// or a log one where the values span more than a hundredfold, in the light
// and dark colors of GitHub, which the READMEs show by the theme of the reader.
// summary.svg and summary-dark.svg chart the few operations in main.go
// for README.md.
//
// To run the benchmarks, for about half an hour, and write the README, run
// in the root of the module:
//
//	go run ./internal/cmd/genbench -bench
//
// To write the README of bench/results.txt again, as after changing the template:
//
//	go run ./internal/cmd/genbench
//
// The flag -root sets another root.
//
// # Tests
//
// TestGenerated fails if bench/README.md or the charts are outdated.
package main
