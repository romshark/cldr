package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestGenerated ensures that bench/README.md and the charts are those
// of bench/results.txt.
func TestGenerated(t *testing.T) {
	const root = "../../.."
	out := t.TempDir()
	test.RequireNoErr(t, run(root, out))
	files := func(dir string) []string {
		entries, err := os.ReadDir(filepath.Join(dir, chartsDir))
		test.RequireNoErr(t, err)
		names := []string{readmeFile}
		for _, e := range entries {
			names = append(names, filepath.Join(chartsDir, e.Name()))
		}
		return names
	}
	names := files(out)
	test.RequireDeepEqual(t, names, files(root), "go run ./internal/cmd/genbench")
	for _, name := range names {
		actual, err := os.ReadFile(filepath.Join(out, name))
		test.RequireNoErr(t, err)
		expect, err := os.ReadFile(filepath.Join(root, name))
		test.RequireNoErr(t, err)
		if string(expect) != string(actual) {
			t.Fatalf("%s is outdated, go run ./internal/cmd/genbench", name)
		}
	}
}

// TestRunErr ensures that [run] fails on missing or invalid results.
func TestRunErr(t *testing.T) {
	root := t.TempDir()
	test.RequireErrContains(t, run(root, root), "results.txt")
	write(t, root, resultsFile, "go: go1.27.4\ncpu: M4\n")
	test.RequireErrContains(t, run(root, root), "results.txt: no results")
	write(t, root, resultsFile, "go: go1.27.4\ncpu: M4\n"+
		"BenchmarkParse/tag=en/lib=cldr-14 2000 52 ns/op 0 B/op 0 allocs/op\n")
	test.RequireErrContains(t, run(root, root), "README.md: ")
}

// write writes s to the file of path in the folder root.
func write(t *testing.T, root, path, s string) {
	t.Helper()
	path = filepath.Join(root, path)
	test.RequireNoErr(t, os.MkdirAll(filepath.Dir(path), 0o755))
	test.RequireNoErr(t, os.WriteFile(path, []byte(s), 0o644))
}

// TestBenchmark ensures that [benchmark] writes the results of the benchmarks
// after the version of Go.
func TestBenchmark(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	root := t.TempDir()
	write(t, root, "bench/go.mod", "module x\n")
	write(t, root, "bench/x_test.go", "package x\n\nimport \"testing\"\n\n"+
		"func BenchmarkX(b *testing.B) {\n"+
		"\tb.Run(\"lib=cldr\", func(b *testing.B) { for b.Loop() {} })\n}\n")
	test.RequireNoErr(t, benchmark(root, "-bench=.", "-benchtime=1x"))
	b, err := os.ReadFile(filepath.Join(root, resultsFile))
	test.RequireNoErr(t, err)
	r, err := parseResults(string(b))
	test.RequireNoErr(t, err)
	test.RequireTrue(t, strings.HasPrefix(r.config["go"], "go1."), r.config["go"])
	test.RequireDeepEqual(t, []string{"X"}, r.benches())

	write(t, root, "bench/x_test.go", "package x\n")
	test.RequireErrContains(t, benchmark(root, "-bench=.", "-count=x"), "go test")
}

const results1 = `go: go1.27.4
goos: darwin
cpu: Apple M4 Pro
BenchmarkParse/tag=en/lib=x-text-14 9512346 126.0 ns/op 16 B/op 3 allocs/op
BenchmarkParse/tag=en/lib=x-text-14 9512346 130.0 ns/op 16 B/op 3 allocs/op
BenchmarkParse/tag=en/lib=x-text-14 9512346 122.0 ns/op 16 B/op 3 allocs/op
BenchmarkParse/tag=en/lib=cldr-14 9512346  52.0 ns/op  0 B/op 0 allocs/op
BenchmarkParse/tag=en/lib=cldr-14 9512346  54.0 ns/op  0 B/op 0 allocs/op
BenchmarkCardinal/n=1/lib=go-playground	1000	1.7 ns/op	0 B/op	0 allocs/op
BenchmarkCardinal/n=1/lib=cldr	1000	1.8 ns/op	0 B/op	0 allocs/op
BenchmarkNew/lib=cldr-14	1000	19234 ns/op	30464 B/op	1 allocs/op
BenchmarkSize/task=sort/lib=x-text-14	1	4270000 B	0 B/op	0 allocs/op
BenchmarkSize/task=sort/lib=cldr-14	1	4850000 B	0 B/op	0 allocs/op
PASS
ok  	github.com/romshark/cldr/bench	12.5s
`

// TestParseResults ensures that [parseResults] keeps the medians of the results
// by case, library and unit, and the configuration.
func TestParseResults(t *testing.T) {
	r, err := parseResults(results1)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "Apple M4 Pro", r.config["cpu"])
	test.RequireEqual(t, "go1.27.4", r.config["go"])
	test.RequireEqual(t, 126.0, r.medians[result{"Parse/tag=en", "x-text", "ns/op"}])
	test.RequireEqual(t, 53.0, r.medians[result{"Parse/tag=en", "cldr", "ns/op"}])
	test.RequireEqual(t, 3.0, r.medians[result{"Parse/tag=en", "x-text", "allocs/op"}])
	test.RequireEqual(t, 1.7, r.medians[result{"Cardinal/n=1", "go-playground", "ns/op"}])
	test.RequireEqual(t, 4.85e6, r.medians[result{"Size/task=sort", "cldr", "B"}])
	test.RequireDeepEqual(t,
		[]string{"Cardinal/n=1", "New", "Parse/tag=en", "Size/task=sort"},
		r.benches())

	f := func(t *testing.T, s, expect string) {
		t.Helper()
		_, err := parseResults(s)
		test.RequireErrContains(t, err, expect)
	}
	f(t, "go: go1\ncpu: M4\n", "no results")
	f(t, "cpu: M4\nBenchmarkX/lib=a 1 1 ns/op\n", `no configuration "go"`)
	f(t, "go: go1\nBenchmarkX/lib=a 1 1 ns/op\n", `no configuration "cpu"`)
	f(t, "go: go1\ncpu: M4\nBenchmarkX/lib=a 1 1\n", `line 3: invalid result`)
	f(t, "go: go1\ncpu: M4\nBenchmarkX 1 1 ns/op\n", `line 3: no /lib= in "X"`)
	f(t, "go: go1\ncpu: M4\nBenchmarkX/lib=a 1 x ns/op\n", `line 3: invalid value "x"`)
}

// TestMedian ensures that [median] takes the middle value, or the mean
// of the middle two.
func TestMedian(t *testing.T) {
	test.RequireEqual(t, 2.0, median([]float64{3, 1, 2}))
	test.RequireEqual(t, 2.5, median([]float64{4, 1, 3, 2}))
	test.RequireEqual(t, 5.0, median([]float64{5}))
}

// TestFormat ensures that [formatTime], [formatAllocs] and [percent] write
// the cells as the README shows them.
func TestFormat(t *testing.T) {
	for ns, expect := range map[float64]string{
		1.62: "1.6 ns", 9.7: "9.7 ns", 9.96: "10 ns", 126.4: "126 ns",
		1500: "1.5 µs", 19234: "19 µs", 2.5e6: "2.5 ms",
	} {
		test.RequireEqual(t, expect, formatTime(ns))
	}
	test.RequireEqual(t, "0 allocs", formatAllocs(0))
	test.RequireEqual(t, "1 alloc", formatAllocs(1))
	test.RequireEqual(t, "3 allocs", formatAllocs(2.5))
	test.RequireEqual(t, "+142%", percent(126, 52))
	test.RequireEqual(t, "-6%", percent(1.7, 1.8))
	test.RequireEqual(t, "±0%", percent(5.10, 5.12))
	test.RequireEqual(t, "4.85 MB", sizeQuantity.format(4.85e6))
}

// TestReadme ensures that the functions of the template write tables, keeping
// them for the charts, and values, and that [generator.readme] fails on results
// that the README lacks.
func TestReadme(t *testing.T) {
	r, err := parseResults(results1)
	test.RequireNoErr(t, err)
	g := &generator{results: r, used: map[string]bool{}}
	s, err := g.table(&timeQuantity, "a",
		"Parse/tag=en", "Parse `en`",
		"Cardinal/n=1", "Cardinal 1")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, `<picture>
  <source media="(prefers-color-scheme: dark)" srcset="charts/a-dark.svg">
  <img alt="A chart of the table below." src="charts/a.svg">
</picture>

| Operation | x/text | go-playground | romshark/cldr |
|:-|-:|-:|-:|
| Parse `+"`en`"+` | 126 ns (+138%), 3 allocs | | 53 ns, 0 allocs |
| Cardinal 1 | | 1.7 ns (-6%), 0 allocs | 1.8 ns, 0 allocs |`, s)
	test.RequireEqual(t, 1, len(g.tables))
	test.RequireEqual(t, "a", g.tables[0].name)
	test.RequireDeepEqual(t,
		[]string{"x/text", "go-playground", "romshark/cldr"},
		g.tables[0].libraries)
	test.RequireEqual(t, "Parse `en`", g.tables[0].rows[0].label)
	test.RequireTrue(t, math.IsNaN(g.tables[0].rows[1].values[0]))

	s, err = g.table(&sizeQuantity, "b", "Size/task=sort", "Sort")
	test.RequireNoErr(t, err)
	test.RequireTrue(t,
		strings.HasSuffix(s, "| Program | x/text | go-playground | romshark/cldr |\n"+
			"|:-|-:|-:|-:|\n| Sort | 4.27 MB (-12%) | | 4.85 MB |"),
		s)

	f := func(t *testing.T, expect string, q *quantity, name string, rows ...string) {
		t.Helper()
		_, err := g.table(q, name, rows...)
		test.RequireErrContains(t, err, expect)
	}
	f(t, "rows not in pairs", &timeQuantity, "c", "Parse/tag=en")
	f(t, "rows not in pairs", &timeQuantity, "c")
	f(t, "no ns/op of X/lib=cldr", &timeQuantity, "c", "X", "x")
	f(t, "two charts named a", &timeQuantity, "a", "Parse/tag=en", "Parse")

	g = &generator{results: r}
	_, err = g.readme()
	test.RequireErrContains(t, err, `no ns/op of Parse/tag=en-US/lib=cldr`)
	r.medians = map[result]float64{{"X", "cldr", "ns/op"}: 1}
	_, err = g.readme()
	test.RequireErrContains(t, err, "no ns/op of Parse/tag=en/lib=cldr")
}

// TestReadmeUnused ensures that [generator.readme] fails on results that
// the README lacks or of libraries that it doesn't know.
func TestReadmeUnused(t *testing.T) {
	r, err := parseResults(readTestResults(t))
	test.RequireNoErr(t, err)
	r.medians[result{"Extra", "cldr", "ns/op"}] = 1
	_, err = (&generator{results: r}).readme()
	test.RequireErrContains(t, err, "results not in the README: Extra")
	delete(r.medians, result{"Extra", "cldr", "ns/op"})
	r.medians[result{"Parse/tag=en", "other", "ns/op"}] = 1
	_, err = (&generator{results: r}).readme()
	test.RequireErrContains(t, err, "results of the unknown library other")
}

// readTestResults returns the results in bench/results.txt.
func readTestResults(t *testing.T) string {
	b, err := os.ReadFile(filepath.Join("../../..", resultsFile))
	test.RequireNoErr(t, err)
	return string(b)
}

// TestPickSummary ensures that [pickSummary] picks the operations of the summary
// from the tables of times, in its order.
func TestPickSummary(t *testing.T) {
	var rows []row
	for i, op := range slices.Backward(summary) {
		rows = append(rows, row{op, []float64{float64(i)}})
	}
	tables := []table{
		{name: "sizes", quantity: &sizeQuantity, rows: []row{{summary[0], nil}}},
		{name: "a", quantity: &timeQuantity, libraries: []string{"x"}, rows: rows},
	}
	s, err := pickSummary(tables)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "summary", s.name)
	test.RequireDeepEqual(t, []string{"x"}, s.libraries)
	test.RequireEqual(t, len(summary), len(s.rows))
	for i, r := range s.rows {
		test.RequireEqual(t, summary[i], r.label)
		test.RequireEqual(t, float64(i), r.values[0])
	}

	_, err = pickSummary(tables[:1])
	test.RequireErrContains(t, err, fmt.Sprintf("no operation %q", summary[0]))
	_, err = pickSummary(append(tables, table{name: "summary"}))
	test.RequireErrContains(t, err, "two charts named summary")
}

// TestDraw ensures that [draw] writes a marker per value, a legend of the libraries
// with values, the ticks of the scale and the code spans of labels in monospace.
func TestDraw(t *testing.T) {
	tab := table{
		name: "a", quantity: &timeQuantity, libraries: []string{"a", "b"},
		rows: []row{
			{"Parse `en`", []float64{1500, 52}},
			{"Name `de`", []float64{math.NaN(), 9.7}},
		},
	}
	svg := draw(tab, &themes[0])
	test.RequireTrue(t, strings.HasPrefix(svg, "<svg "))
	test.RequireTrue(t, strings.Contains(svg, ">Time per operation of a, b</title>"))
	// A square and a diamond in the legend, then one of each in the first row
	// and a diamond in the second.
	test.RequireEqual(t, 2, strings.Count(svg, "<rect "))
	test.RequireEqual(t, 3, strings.Count(svg, "<path "))
	test.RequireEqual(t, 0, strings.Count(svg, "<circle "))
	for _, s := range [...]string{">1 ns<", ">10 ns<", ">100 ns<", ">1 µs<", ">10 µs<"} {
		test.RequireTrue(t, strings.Contains(svg, s), "%q", s)
	}
	test.RequireTrue(t, strings.Contains(svg, ">Time per operation, log scale: "))
	test.RequireTrue(t, strings.Contains(svg, "monospace'>en</tspan>"))

	tab.rows = tab.rows[1:]
	svg = draw(tab, &themes[0])
	test.RequireTrue(t, strings.Contains(svg, ">Time per operation of b</title>"))
	test.RequireEqual(t, 0, strings.Count(svg, "<rect "))
	test.RequireTrue(t, strings.Contains(svg, ">Time per operation in ns: "))
}

// TestDodge ensures that [dodge] spreads only the markers that overlap.
func TestDodge(t *testing.T) {
	test.RequireDeepEqual(t, []float64{0, 0}, dodge([]float64{10, 100}))
	test.RequireDeepEqual(t,
		[]float64{0, -4.5, 4.5},
		dodge([]float64{10, 100, 105}))
	test.RequireDeepEqual(t,
		[]float64{-9, 0, 9},
		dodge([]float64{100, 104, 108}))
	test.RequireDeepEqual(t, []float64{0, 0}, dodge([]float64{math.NaN(), 100}))
}

// TestScale ensures that [newScale] spans the values linearly from zero in 3 to 6
// round steps, or by decades where they span more than a hundredfold.
func TestScale(t *testing.T) {
	f := func(t *testing.T, lo, hi float64, q *quantity, title string, labels ...string) {
		t.Helper()
		s := newScale(lo, hi, q)
		msg := fmt.Sprintf("%g to %g", lo, hi)
		test.RequireDeepEqual(t, labels, s.labels, msg)
		test.RequireEqual(t, title, s.title, msg)
		test.RequireEqual(t, len(s.labels), len(s.ticks), msg)
		test.RequireTrue(t, math.Abs(s.at(s.ticks[0])) < 1e-12, msg)
		test.RequireTrue(t, math.Abs(s.at(s.ticks[len(s.ticks)-1])-1) < 1e-12, msg)
	}
	const (
		linear = "Time per operation in ns: lower is faster"
		log    = "Time per operation, log scale: lower is faster"
	)
	tq := &timeQuantity
	f(t, 1.6, 9.2, tq, linear, "0", "2", "4", "6", "8", "10")
	f(t, 36, 964, tq, linear, "0", "200", "400", "600", "800", "1000")
	f(t, 9.7, 155, tq, linear, "0", "50", "100", "150", "200")
	f(t, 20, 393, tq, linear, "0", "100", "200", "300", "400")
	f(t, 0.3, 0.55, tq, linear, "0", "0.1", "0.2", "0.3", "0.4", "0.5", "0.6")
	f(t, 1000, 5000, tq, "Time per operation in µs: lower is faster",
		"0", "1", "2", "3", "4", "5")
	f(t, 1.8, 964, tq, log, "1 ns", "10 ns", "100 ns", "1 µs")
	f(t, 50, 2e7, tq, log, "10 ns", "100 ns", "1 µs", "10 µs", "100 µs", "1 ms", "10 ms",
		"100 ms")
	f(t, 2.77e6, 5.12e6, &sizeQuantity, "Binary size in MB: smaller is better",
		"0", "1", "2", "3", "4", "5", "6")
}
