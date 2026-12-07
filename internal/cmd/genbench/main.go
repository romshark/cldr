package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

const (
	resultsFile = "bench/results.txt"
	readmeFile  = "bench/README.md"
	chartsDir   = "bench/charts" // Of only the charts.
)

// summary holds the operations of the chart of README.md.
var summary = []string{
	"Parse `en-US`",
	"Parse an Accept-Language header of 5 languages",
	"Cardinal plural category of 11 in Arabic",
	"Format 1234567.891 in German with 2 fraction digits",
	"Format 1234567.891 euros in German",
	"Format a date in the full date format of German",
	"Format a time in the full time format of German",
	"Name `fr-BE` in English",
	"Name `de-CH` in itself",
	"Compare `Müller` and `Mueller` in German",
}

func main() {
	fRoot := flag.String("root", ".", "Root folder of the module")
	fBench := flag.Bool("bench", false, "Run the benchmarks first, for half an hour")
	flag.Parse()

	if *fBench {
		if err := benchmark(*fRoot, "-bench=.", "-count=10"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if err := run(*fRoot, *fRoot); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run writes the README and the charts of the results in the folder root
// to the folder out, replacing the charts there.
func run(root, out string) error {
	b, err := os.ReadFile(filepath.Join(root, resultsFile))
	if err != nil {
		return err
	}
	r, err := parseResults(string(b))
	if err != nil {
		return fmt.Errorf("%s: %w", resultsFile, err)
	}
	g := &generator{results: r}
	readme, err := g.readme()
	if err != nil {
		return fmt.Errorf("%s: %w", readmeFile, err)
	}
	s, err := pickSummary(g.tables)
	if err != nil {
		return fmt.Errorf("summary: %w", err)
	}

	if err := os.MkdirAll(filepath.Join(out, chartsDir), 0o755); err != nil {
		return err
	}
	err = os.WriteFile(filepath.Join(out, readmeFile), []byte(readme), 0o644)
	if err != nil {
		return err
	}
	old, _ := filepath.Glob(filepath.Join(out, chartsDir, "*.svg"))
	for _, path := range old {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	for _, t := range append(g.tables, s) {
		for _, th := range themes {
			path := filepath.Join(out, chartsDir, t.name+th.suffix+".svg")
			if err := os.WriteFile(path, []byte(draw(t, &th)), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// table holds the rows of a table of the README and the name of its chart.
type table struct {
	name      string
	quantity  *quantity
	libraries []string
	rows      []row
}

// row holds the value of each library in a row, NaN where it can't do it.
type row struct {
	label  string
	values []float64
}

// pickSummary returns the table named summary of the operations of the summary
// in tables.
func pickSummary(tables []table) (table, error) {
	s := table{name: "summary", quantity: &timeQuantity}
	for _, t := range tables {
		if t.name == s.name {
			return s, fmt.Errorf("two charts named %s", s.name)
		}
	}
	for _, op := range summary {
		found := false
		for _, t := range tables {
			if t.quantity != s.quantity {
				continue
			}
			i := slices.IndexFunc(t.rows, func(r row) bool { return r.label == op })
			if i >= 0 {
				s.libraries = t.libraries
				s.rows = append(s.rows, t.rows[i])
				found = true
				break
			}
		}
		if !found {
			return s, fmt.Errorf("no operation %q", op)
		}
	}
	return s, nil
}
