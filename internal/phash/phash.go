// Package phash finds strings in static tables by [minimal perfect hashing].
// The generators under internal/cmd write such tables instead of map literals,
// which take the 16 bytes of a string header per key in a binary,
// and are built on the heap at init.
//
// A table hashes its keys into buckets and keeps a seed per bucket that places
// the keys of the bucket at free indexes, as [PTHash] does after [CHD].
// The seeds take 2 bytes each, uncompressed.
//
// [minimal perfect hashing]: https://arxiv.org/abs/2506.06536
// [PTHash]: https://arxiv.org/abs/2104.10402
// [CHD]: https://cmph.sourceforge.net/papers/esa09.pdf
package phash

import (
	"cmp"
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strings"
)

// Table is a set of keys, each at an index from 0 to the number of keys.
// Its fields are strings, so that the linker stores the identical tables
// of several packages once.
type Table struct {
	// Keys holds the keys, concatenated in the order of their indexes.
	Keys string
	// Ends holds where each key starts in Keys, and then where the last ends,
	// in 2 bytes each, little-endian.
	Ends string
	// Seeds holds a seed for each bucket of keys, in 2 bytes, little-endian,
	// which places the keys of the bucket at their indexes.
	Seeds string
}

// Find returns the index of key in t, and reports whether t has it.
// It makes no calls for keys of up to 16 bytes, as those of all tables are,
// so it repeats [shortWords] and [Table.index], which don't inline.
func Find[K string | []byte](t *Table, key K) (int, bool) {
	n := len(key)
	var a, b uint64
	switch {
	case n > 16:
		return findLong(t, key)
	case n >= 8:
		a, b = load64(key, 0), load64(key, n-8)
	case n >= 4:
		a, b = uint64(load32(key, 0)), uint64(load32(key, n-4))
	case n > 0:
		a = uint64(key[0])<<16 | uint64(key[n>>1])<<8 | uint64(key[n-1])
	}
	if len(t.Seeds) == 0 {
		return 0, false // No keys.
	}
	h := hash(a, b, n)
	s := t.Seeds[2*reduce(uint32(h>>32), len(t.Seeds)/2):]
	i := reduce(place(h, uint16(s[0])|uint16(s[1])<<8), len(t.Ends)/2-1)
	start, end := t.bounds(i)
	if end-start != n {
		return i, false
	}
	// The words of keys of up to 16 bytes hold all of their bytes.
	k := t.Keys[start:end]
	switch {
	case n >= 8:
		return i, a == load64(k, 0) && b == load64(k, n-8)
	case n >= 4:
		return i, a == uint64(load32(k, 0)) && b == uint64(load32(k, n-4))
	}
	return i, n == 0 || a == uint64(k[0])<<16|uint64(k[n>>1])<<8|uint64(k[n-1])
}

// FindUint64 returns the index in t of the key that holds the 8 bytes of k,
// little-endian, and reports whether t has it. The keys of t must have 8 bytes.
func FindUint64(t *Table, k uint64) (int, bool) {
	if len(t.Seeds) == 0 {
		return 0, false
	}
	h := hash(k, k, 8)
	s := t.Seeds[2*reduce(uint32(h>>32), len(t.Seeds)/2):]
	i := reduce(place(h, uint16(s[0])|uint16(s[1])<<8), len(t.Keys)/8)
	return i, load64(t.Keys, 8*i) == k
}

func findLong[K string | []byte](t *Table, key K) (int, bool) {
	if len(t.Seeds) == 0 {
		return 0, false
	}
	a, b := longWords(key)
	i := t.index(hash(a, b, len(key)))
	start, end := t.bounds(i)
	return i, string(key) == t.Keys[start:end]
}

// Len returns the number of keys of t.
func (t *Table) Len() int { return len(t.Ends)/2 - 1 }

// Key returns key i of t.
func (t *Table) Key(i int) string {
	start, end := t.bounds(i)
	return t.Keys[start:end]
}

// bounds returns where key i starts and ends in t.Keys.
func (t *Table) bounds(i int) (start, end int) {
	s := t.Ends[2*i : 2*i+4]
	return int(s[0]) | int(s[1])<<8, int(s[2]) | int(s[3])<<8
}

// index returns the index of the key with hash h, if t has it.
func (t *Table) index(h uint64) int {
	b := reduce(uint32(h>>32), len(t.Seeds)/2)
	s := t.Seeds[2*b : 2*b+2]
	return reduce(place(h, uint16(s[0])|uint16(s[1])<<8), t.Len())
}

// reduce maps x to [0, n) without a division.
func reduce(x uint32, n int) int { return int(uint64(x) * uint64(n) >> 32) }

// place mixes h with the seed of its bucket.
func place(h uint64, seed uint16) uint32 {
	h ^= (uint64(seed) + 1) * 0x9e3779b97f4a7c15
	h = (h ^ h>>32) * 0xd6e8feb86659fd93
	return uint32(h ^ h>>32)
}

// hash returns the hash of a key of n bytes with the words a and b.
func hash(a, b uint64, n int) uint64 {
	return mix(a^0xa0761d6478bd642f, b^0xe7037ed1a0b428db^uint64(n))
}

// words returns two words of the bytes of k for its hash.
func words[K string | []byte](k K) (a, b uint64) {
	if len(k) > 16 {
		return longWords(k)
	}
	return shortWords(k)
}

// shortWords returns two words that hold all of the bytes of k,
// which has at most 16, in two loads.
func shortWords[K string | []byte](k K) (a, b uint64) {
	switch n := len(k); {
	case n >= 8:
		return load64(k, 0), load64(k, n-8)
	case n >= 4:
		return uint64(load32(k, 0)), uint64(load32(k, n-4))
	case n > 0:
		return uint64(k[0])<<16 | uint64(k[n>>1])<<8 | uint64(k[n-1]), 0
	}
	return 0, 0
}

// longWords returns two words of the bytes of k, which has more than 16.
func longWords[K string | []byte](k K) (a, b uint64) {
	a = load64(k, 0)
	for i := 8; i < len(k)-8; i += 8 {
		a = mix(a^0xa0761d6478bd642f, load64(k, i)^0xe7037ed1a0b428db)
	}
	return a, load64(k, len(k)-8)
}

func mix(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	return hi ^ lo
}

func load64[K string | []byte](k K, i int) uint64 {
	_ = k[i+7]
	return uint64(k[i]) | uint64(k[i+1])<<8 | uint64(k[i+2])<<16 | uint64(k[i+3])<<24 |
		uint64(k[i+4])<<32 | uint64(k[i+5])<<40 | uint64(k[i+6])<<48 | uint64(k[i+7])<<56
}

func load32[K string | []byte](k K, i int) uint32 {
	_ = k[i+3]
	return uint32(k[i]) | uint32(k[i+1])<<8 | uint32(k[i+2])<<16 | uint32(k[i+3])<<24
}

// New returns the table of keys, which must be distinct. It finds the same
// table for the same keys in any order.
func New(keys []string) (Table, error) {
	keys = slices.Sorted(slices.Values(keys))
	if len(slices.Compact(slices.Clone(keys))) < len(keys) {
		return Table{}, errors.New("phash: duplicate keys")
	}
	size := 0
	for _, k := range keys {
		size += len(k)
	}
	if size >= 1<<16 {
		return Table{}, fmt.Errorf("phash: %d keys of %d bytes", len(keys), size)
	}
	if len(keys) == 0 {
		return Table{Ends: "\x00\x00"}, nil
	}
	// Fewer keys per bucket take more seeds, but are easier to place.
	for perBucket := 4; perBucket > 0; perBucket-- {
		if t, ok := build(keys, (len(keys)+perBucket-1)/perBucket); ok {
			return t, nil
		}
	}
	return Table{}, errors.New("phash: no seeds place the keys")
}

// build places the keys in buckets, the largest first, each with the first seed
// that places its keys at free indexes.
func build(keys []string, buckets int) (Table, bool) {
	hashes := make([]uint64, len(keys))
	members := make([][]int, buckets)
	for i, k := range keys {
		a, b := words(k)
		hashes[i] = hash(a, b, len(k))
		bucket := reduce(uint32(hashes[i]>>32), buckets)
		members[bucket] = append(members[bucket], i)
	}
	order := make([]int, buckets)
	for b := range order {
		order[b] = b
	}
	slices.SortStableFunc(order, func(x, y int) int {
		return cmp.Compare(len(members[y]), len(members[x]))
	})
	seeds := make([]uint16, buckets)
	placed := make([]int, len(keys)) // The key at each index, plus 1.
	indexes := make([]int, 0, 4)
	for _, b := range order {
		ok := false
		for seed := range 1 << 16 {
			indexes = indexes[:0]
			for _, k := range members[b] {
				i := reduce(place(hashes[k], uint16(seed)), len(keys))
				if placed[i] != 0 || slices.Contains(indexes, i) {
					break
				}
				indexes = append(indexes, i)
			}
			if len(indexes) == len(members[b]) {
				for j, k := range members[b] {
					placed[indexes[j]] = k + 1
				}
				seeds[b], ok = uint16(seed), true
				break
			}
		}
		if !ok {
			return Table{}, false
		}
	}
	var t Table
	var all, ends, seedBytes strings.Builder
	appendUint16 := func(b *strings.Builder, v int) {
		b.WriteByte(byte(v))
		b.WriteByte(byte(v >> 8))
	}
	appendUint16(&ends, 0)
	for _, k := range placed {
		all.WriteString(keys[k-1])
		appendUint16(&ends, all.Len())
	}
	for _, s := range seeds {
		appendUint16(&seedBytes, int(s))
	}
	t.Keys, t.Ends, t.Seeds = all.String(), ends.String(), seedBytes.String()
	return t, true
}

// GoString returns t as a Go composite literal of package phash.
func (t Table) GoString() string {
	var b strings.Builder
	field := func(name string, chunks []string) {
		fmt.Fprintf(&b, "%s: \"\"", name)
		for _, c := range chunks {
			fmt.Fprintf(&b, " +\n%q", c)
		}
		b.WriteString(",\n")
	}
	var keys []string
	for i := 0; i < t.Len(); i += 16 {
		start, _ := t.bounds(i)
		_, end := t.bounds(min(i+16, t.Len()) - 1)
		keys = append(keys, t.Keys[start:end])
	}
	b.WriteString("phash.Table{\n")
	field("Keys", keys)
	field("Ends", slices.Collect(chunks(t.Ends, 32)))
	field("Seeds", slices.Collect(chunks(t.Seeds, 32)))
	b.WriteString("}")
	return b.String()
}

// chunks yields s in chunks of n bytes.
func chunks(s string, n int) func(func(string) bool) {
	return func(yield func(string) bool) {
		for i := 0; i < len(s); i += n {
			if !yield(s[i:min(i+n, len(s))]) {
				return
			}
		}
	}
}
