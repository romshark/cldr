package main

import (
	_ "embed"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"text/template"
)

//go:embed README.md.tmpl
var readmeTemplate string

// libraries holds the libraries of the columns by their names in the results,
// the last one the base of the percentages.
var libraries = [...]library{
	{"x-text", "x/text"},
	{"go-playground", "go-playground"},
	{"cldr", "romshark/cldr"},
}

type library struct{ id, name string }

// quantity holds what a table and its chart show.
type quantity struct {
	unit   string // Of the results.
	column string // Of the rows.
	what   string // Of the chart.
	better string // Which way.
	units  []unit // Of the axis, largest first.
	format func(float64) string
	allocs bool // Whether the cells show the allocations.
}

type unit struct {
	name   string
	length float64 // In the unit of the results.
}

var (
	timeUnits    = []unit{{"s", 1e9}, {"ms", 1e6}, {"µs", 1e3}, {"ns", 1}}
	timeQuantity = quantity{
		unit: "ns/op", column: "Operation",
		what: "Time per operation", better: "lower is faster",
		units: timeUnits, format: formatTime, allocs: true,
	}
	sizeQuantity = quantity{
		unit: "B", column: "Program",
		what: "Binary size", better: "smaller is better",
		units:  []unit{{"MB", 1e6}, {"kB", 1e3}, {"B", 1}},
		format: func(b float64) string { return fmt.Sprintf("%.2f MB", b/1e6) },
	}
)

// unitOf returns the largest of units no longer than x, or the last one.
func unitOf(units []unit, x float64) unit {
	for _, u := range units {
		if x >= u.length {
			return u
		}
	}
	return units[len(units)-1]
}

// formatTime returns the time ns in its largest unit, with a fraction digit
// below 10, such as 9.7 ns, 126 ns or 1.5 µs.
func formatTime(ns float64) string {
	u := unitOf(timeUnits, ns)
	x := ns / u.length
	if x < 9.95 {
		return fmt.Sprintf("%.1f %s", x, u.name)
	}
	return fmt.Sprintf("%.0f %s", x, u.name)
}

// formatAllocs returns the allocations n, such as 1 alloc or 3 allocs.
func formatAllocs(n float64) string {
	if n = math.Round(n); n == 1 {
		return "1 alloc"
	}
	return fmt.Sprintf("%.0f allocs", n)
}

// percent returns x compared with base, such as +142%, -6% or ±0%.
func percent(x, base float64) string {
	p := math.Round(100 * (x/base - 1))
	if p == 0 {
		return "±0%"
	}
	return fmt.Sprintf("%+.0f%%", p)
}

// generator writes the README of the results with the template,
// keeping its tables for the charts.
type generator struct {
	results *results
	tables  []table
	used    map[string]bool // The cases that the README shows.
}

// readme returns the README of g.results and keeps its tables.
func (g *generator) readme() (string, error) {
	g.used = map[string]bool{}
	tmpl, err := template.New("README.md.tmpl").Funcs(template.FuncMap{
		"table": func(name string, rows ...string) (string, error) {
			return g.table(&timeQuantity, name, rows...)
		},
		"sizes": func(name string, rows ...string) (string, error) {
			return g.table(&sizeQuantity, name, rows...)
		},
		"time": func(bench, lib string) (string, error) {
			ns, err := g.value(bench, lib, "ns/op")
			return formatTime(ns), err
		},
		"allocs": func(bench, lib string) (string, error) {
			n, err := g.value(bench, lib, "allocs/op")
			return formatAllocs(n), err
		},
	}).Parse(readmeTemplate)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	data := struct{ CPU, Go string }{
		g.results.config["cpu"], strings.TrimPrefix(g.results.config["go"], "go"),
	}
	if err := tmpl.Execute(&b, data); err != nil {
		return "", err
	}
	var unused []string
	for _, bench := range g.results.benches() {
		if !g.used[bench] {
			unused = append(unused, bench)
		}
	}
	for k := range g.results.medians {
		known := func(l library) bool { return l.id == k.lib }
		if !slices.ContainsFunc(libraries[:], known) {
			return "", fmt.Errorf("results of the unknown library %s", k.lib)
		}
	}
	if unused != nil {
		return "", fmt.Errorf("results not in the README: %s", strings.Join(unused, ", "))
	}
	return b.String(), nil
}

// value returns the median in unit of the case bench of the library lib.
func (g *generator) value(bench, lib, unit string) (float64, error) {
	g.used[bench] = true
	x, ok := g.results.medians[result{bench, lib, unit}]
	if !ok {
		return 0, fmt.Errorf("no %s of %s/lib=%s", unit, bench, lib)
	}
	return x, nil
}

// table returns the chart name of q and the table under it, of rows,
// pairs of a case and its label, and keeps the table for the chart.
func (g *generator) table(q *quantity, name string, rows ...string) (string, error) {
	if len(rows) == 0 || len(rows)%2 != 0 {
		return "", errors.New("rows not in pairs of a case and its label")
	}
	t := table{name: name, quantity: q}
	var b strings.Builder
	fmt.Fprintf(&b, "<picture>\n")
	fmt.Fprintf(&b, "  <source media=\"(prefers-color-scheme: dark)\" "+
		"srcset=\"charts/%s-dark.svg\">\n", name)
	fmt.Fprintf(&b, "  <img alt=\"A chart of the table below.\" src=\"charts/%s.svg\">\n",
		name)
	fmt.Fprintf(&b, "</picture>\n\n| %s |", q.column)
	for _, lib := range libraries {
		t.libraries = append(t.libraries, lib.name)
		fmt.Fprintf(&b, " %s |", lib.name)
	}
	b.WriteString("\n|:-|" + strings.Repeat("-:|", len(libraries)))
	base := libraries[len(libraries)-1].id
	for i := 0; i < len(rows); i += 2 {
		bench, label := rows[i], rows[i+1]
		baseX, err := g.value(bench, base, q.unit)
		if err != nil {
			return "", err
		}
		r := row{label: label}
		fmt.Fprintf(&b, "\n| %s |", label)
		for _, lib := range libraries {
			x, ok := g.results.medians[result{bench, lib.id, q.unit}]
			if !ok {
				r.values = append(r.values, math.NaN())
				b.WriteString(" |")
				continue
			}
			r.values = append(r.values, x)
			cell := q.format(x)
			if lib.id != base {
				cell += " (" + percent(x, baseX) + ")"
			}
			if q.allocs {
				n, err := g.value(bench, lib.id, "allocs/op")
				if err != nil {
					return "", err
				}
				cell += ", " + formatAllocs(n)
			}
			fmt.Fprintf(&b, " %s |", cell)
		}
		t.rows = append(t.rows, r)
	}
	if slices.ContainsFunc(g.tables, func(u table) bool { return u.name == name }) {
		return "", fmt.Errorf("two charts named %s", name)
	}
	g.tables = append(g.tables, t)
	return b.String(), nil
}
