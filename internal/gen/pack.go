package gen

import (
	"bytes"
	"cmp"
	"fmt"
	"index/suffixarray"
	"slices"
	"strings"
	"unicode/utf8"
)

// Pack returns a short string that holds each nonempty string of strs, and their
// offsets in it. Strings inside others take no space of their own, and the end
// of one overlaps the start of another where they match. Strings can't hold NUL.
func Pack(strs []string) (string, map[string]int, error) {
	var distinct []string
	seen := make(map[string]bool)
	for _, s := range strs {
		if !seen[s] && s != "" {
			seen[s] = true
			distinct = append(distinct, s)
		}
	}
	inside, err := insideOthers(distinct)
	if err != nil {
		return "", nil, err
	}
	var outer []string
	for _, s := range distinct {
		if !inside[s] {
			outer = append(outer, s)
		}
	}
	all, starts := overlap(outer)
	offsets := make(map[string]int, len(distinct))
	for i, s := range outer {
		offsets[s] = starts[i]
	}
	index := suffixarray.New([]byte(all))
	for s := range inside {
		offsets[s] = slices.Min(index.Lookup([]byte(s), -1))
	}
	return all, offsets, nil
}

// LongString returns s as a Go string literal in lines of about 2 KB joined by +,
// split between runes. gofmt takes time quadratic in the number of lines.
func LongString(s string) string {
	var b strings.Builder
	b.WriteString(`""`)
	for s != "" {
		n := min(2048, len(s))
		for n < len(s) && !utf8.RuneStart(s[n]) {
			n++
		}
		fmt.Fprintf(&b, " +\n%q", s[:n])
		s = s[n:]
	}
	return b.String()
}

// insideOthers returns the set of strs that are inside others. strs holds
// each string once, so a string that occurs twice in all of them is inside another.
func insideOthers(strs []string) (map[string]bool, error) {
	var all bytes.Buffer
	for _, s := range strs {
		if strings.IndexByte(s, 0) >= 0 {
			return nil, fmt.Errorf("string %q holds NUL", s)
		}
		all.WriteString(s)
		all.WriteByte(0) // So that no string spans two.
	}
	index := suffixarray.New(all.Bytes())
	inside := make(map[string]bool)
	for _, s := range strs {
		if len(index.Lookup([]byte(s), 2)) > 1 {
			inside[s] = true
		}
	}
	return inside, nil
}

// overlap joins strs, none of which is inside another, and returns where each
// starts. As the greedy algorithm for the [shortest common superstring] does,
// it overlaps the end of a string with the start of another, the longest first.
//
// [shortest common superstring]: https://en.wikipedia.org/wiki/Shortest_common_supersequence#Shortest_common_superstring
func overlap(strs []string) (string, []int) {
	if len(strs) == 0 {
		return "", nil
	}
	next, prev := make([]int, len(strs)), make([]int, len(strs))
	// shared holds the length of the overlap of each string with the one before it.
	shared := make([]int, len(strs))
	// first leads from each string to the first of the strings that it follows,
	// as in a union-find, so that no strings follow one another in a cycle.
	first := make([]int, len(strs))
	for i := range strs {
		next[i], prev[i], first[i] = -1, -1, i
	}
	find := func(i int) int {
		for first[i] != i {
			first[i] = first[first[i]]
			i = first[i]
		}
		return i
	}
	byLength := make([]int, len(strs))
	for i := range byLength {
		byLength[i] = i
	}
	slices.SortStableFunc(byLength, func(i, j int) int {
		return cmp.Compare(len(strs[j]), len(strs[i]))
	})
	for k := len(strs[byLength[0]]) - 1; k > 0; k-- {
		// The strings longer than k, which none follows yet, by their last k bytes.
		ends := make(map[string][]int)
		for _, i := range byLength {
			if len(strs[i]) <= k {
				break
			}
			if next[i] < 0 {
				end := strs[i][len(strs[i])-k:]
				ends[end] = append(ends[end], i)
			}
		}
		for _, j := range byLength {
			if len(strs[j]) <= k {
				break
			}
			if prev[j] >= 0 {
				continue
			}
			start := strs[j][:k]
			c := ends[start]
			for len(c) > 0 && next[c[0]] >= 0 {
				c = c[1:]
			}
			ends[start] = c
			for _, i := range c {
				if next[i] < 0 && find(i) != find(j) {
					next[i], prev[j], shared[j] = j, i, k
					first[find(j)] = find(i)
					break
				}
			}
		}
	}
	var all strings.Builder
	starts := make([]int, len(strs))
	for i := range strs {
		if prev[i] >= 0 {
			continue
		}
		for j := i; j >= 0; j = next[j] {
			starts[j] = all.Len() - shared[j]
			all.WriteString(strs[j][shared[j]:])
		}
	}
	return all.String(), starts
}
