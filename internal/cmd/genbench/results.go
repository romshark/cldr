package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// benchmark runs the benchmarks of the folder bench of root with the flags
// of go test, showing their results as they come, and writes them to resultsFile
// after the line go: and the version of Go.
func benchmark(root string, flags ...string) error {
	dir := filepath.Join(root, "bench")
	cmd := exec.Command("go", "env", "GOVERSION")
	cmd.Dir = dir
	version, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("go env GOVERSION: %w", err)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "go: %s\n", bytes.TrimSpace(version))
	args := append([]string{"test", "-run=^$", "-benchmem"}, flags...)
	cmd = exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Stdout = io.MultiWriter(&b, os.Stderr)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go test: %w", err)
	}
	return os.WriteFile(filepath.Join(root, resultsFile), b.Bytes(), 0o644)
}

// results holds the medians of the results of benchmarks by case,
// such as Parse/tag=en, library, such as cldr, and unit, such as ns/op,
// and the lines of their configuration, such as cpu: Apple M4 Pro, by key.
type results struct {
	medians map[result]float64
	config  map[string]string
}

type result struct{ bench, lib, unit string }

// parseResults returns the results in the output of go test -bench, whose
// benchmarks end their names with the library, such as /lib=cldr.
func parseResults(s string) (*results, error) {
	r := &results{medians: map[result]float64{}, config: map[string]string{}}
	values := map[result][]float64{}
	for i, line := range strings.Split(s, "\n") {
		name, ok := strings.CutPrefix(line, "Benchmark")
		if !ok {
			key, value, ok := strings.Cut(line, ": ")
			if ok && !strings.Contains(key, " ") {
				r.config[key] = value
			}
			continue
		}
		// The name, the count, and each value with its unit.
		fields := strings.Fields(name)
		if len(fields) < 4 || len(fields)%2 != 0 {
			return nil, fmt.Errorf("line %d: invalid result %q", i+1, line)
		}
		bench, lib, ok := strings.Cut(fields[0], "/lib=")
		if !ok {
			return nil, fmt.Errorf("line %d: no /lib= in %q", i+1, fields[0])
		}
		// Without the suffix of GOMAXPROCS.
		if j := strings.LastIndexByte(lib, '-'); j >= 0 {
			if _, err := strconv.Atoi(lib[j+1:]); err == nil {
				lib = lib[:j]
			}
		}
		for j := 2; j < len(fields); j += 2 {
			x, err := strconv.ParseFloat(fields[j], 64)
			if err != nil {
				return nil, fmt.Errorf("line %d: invalid value %q", i+1, fields[j])
			}
			k := result{bench, lib, fields[j+1]}
			values[k] = append(values[k], x)
		}
	}
	if len(values) == 0 {
		return nil, errors.New("no results")
	}
	for _, key := range [...]string{"cpu", "go"} {
		if r.config[key] == "" {
			return nil, fmt.Errorf("no configuration %q", key)
		}
	}
	for k, xs := range values {
		r.medians[k] = median(xs)
	}
	return r, nil
}

// median returns the median of xs, which it sorts.
func median(xs []float64) float64 {
	slices.Sort(xs)
	n := len(xs)
	if n%2 == 1 {
		return xs[n/2]
	}
	return (xs[n/2-1] + xs[n/2]) / 2
}

// benches returns the sorted cases of r.
func (r *results) benches() []string {
	var benches []string
	for k := range r.medians {
		if !slices.Contains(benches, k.bench) {
			benches = append(benches, k.bench)
		}
	}
	slices.Sort(benches)
	return benches
}
