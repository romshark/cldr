module github.com/romshark/cldr/bench

go 1.26.0

require (
	github.com/go-playground/locales v0.14.2
	github.com/romshark/cldr v0.0.0
	golang.org/x/text v0.44.0
)

// Benchmark the code in this repository.
replace github.com/romshark/cldr => ../
