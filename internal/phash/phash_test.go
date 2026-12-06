package phash

import (
	"encoding/binary"
	"fmt"
	"go/ast"
	"go/parser"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// randomKeys returns n distinct keys of 0 to 40 bytes.
func randomKeys(n int) []string {
	r := rand.New(rand.NewPCG(1, 2))
	seen := make(map[string]bool)
	var keys []string
	for len(keys) < n {
		b := make([]byte, r.IntN(41))
		for i := range b {
			b[i] = byte(r.IntN(256))
		}
		if !seen[string(b)] {
			seen[string(b)] = true
			keys = append(keys, string(b))
		}
	}
	return keys
}

// TestFind ensures that Find finds each key of a table at its index,
// and no other strings.
func TestFind(t *testing.T) {
	for _, n := range [...]int{1, 2, 3, 10, 945, 3000} {
		keys := randomKeys(n)
		table, err := New(keys)
		test.RequireNoErr(t, err)
		test.RequireEqual(t, n, table.Len())
		has := make(map[string]bool)
		for _, k := range keys {
			has[k] = true
		}
		indexes := make(map[int]bool)
		for _, k := range keys {
			i, ok := Find(&table, k)
			test.RequireTrue(t, ok, "%q", k)
			test.RequireEqual(t, k, table.Key(i))
			j, ok := Find(&table, []byte(k))
			test.RequireTrue(t, ok, "%q", k)
			test.RequireEqual(t, i, j)
			indexes[i] = true
			// Longer, and of the same length with one byte changed.
			others := []string{k + "x"}
			for p := range len(k) {
				others = append(others, k[:p]+string(k[p]^1)+k[p+1:])
			}
			for _, o := range others {
				_, ok = Find(&table, o)
				test.RequireEqual(t, has[o], ok, "%q", o)
			}
		}
		test.RequireEqual(t, n, len(indexes))
	}
}

// TestFindUint64 ensures that FindUint64 finds each key of 8 bytes at its index,
// and no other numbers.
func TestFindUint64(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var keys []string
	for range 300 {
		keys = append(keys, string(binary.LittleEndian.AppendUint64(nil, r.Uint64())))
	}
	table, err := New(keys)
	test.RequireNoErr(t, err)
	for _, k := range keys {
		n := binary.LittleEndian.Uint64([]byte(k))
		i, ok := FindUint64(&table, n)
		test.RequireTrue(t, ok, "%#x", n)
		test.RequireEqual(t, k, table.Key(i))
		_, ok = FindUint64(&table, n^1)
		test.RequireFalse(t, ok, "%#x", n^1)
	}
	empty, err := New(nil)
	test.RequireNoErr(t, err)
	_, ok := FindUint64(&empty, 0)
	test.RequireFalse(t, ok)
}

// TestNew ensures that New finds the same table for keys in any order,
// and rejects duplicate keys.
func TestNew(t *testing.T) {
	keys := randomKeys(100)
	a, err := New(keys)
	test.RequireNoErr(t, err)
	slices.Reverse(keys)
	b, err := New(keys)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, a, b)

	_, err = New([]string{"en", "de", "en"})
	test.RequireErrContains(t, err, "duplicate keys")
	empty, err := New(nil)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 0, empty.Len())
	_, ok := Find(&empty, "")
	test.RequireFalse(t, ok)
	_, ok = Find(&empty, strings.Repeat("x", 20))
	test.RequireFalse(t, ok)
	_, err = New([]string{strings.Repeat("x", 1<<16)})
	test.RequireErrContains(t, err, "1 keys of 65536 bytes")
}

// TestGoString ensures that GoString writes the fields of a table
// as string literals.
func TestGoString(t *testing.T) {
	table, err := New(randomKeys(100))
	test.RequireNoErr(t, err)
	expr, err := parser.ParseExpr(table.GoString())
	test.RequireNoErr(t, err)
	fields := make(map[string]string)
	for _, e := range expr.(*ast.CompositeLit).Elts {
		kv := e.(*ast.KeyValueExpr)
		fields[kv.Key.(*ast.Ident).Name] = concat(t, kv.Value)
	}
	test.RequireEqual(t, table.Keys, fields["Keys"])
	test.RequireEqual(t, table.Ends, fields["Ends"])
	test.RequireEqual(t, table.Seeds, fields["Seeds"])
}

// concat returns the value of string literals joined by +.
func concat(t *testing.T, e ast.Expr) string {
	t.Helper()
	switch e := e.(type) {
	case *ast.BinaryExpr:
		return concat(t, e.X) + concat(t, e.Y)
	case *ast.BasicLit:
		s, err := strconv.Unquote(e.Value)
		test.RequireNoErr(t, err)
		return s
	}
	t.Fatalf("unexpected %T", e)
	return ""
}

// TestFindAllocs ensures that Find doesn't allocate.
func TestFindAllocs(t *testing.T) {
	table, err := New([]string{"en", "en-US", "de-CH"})
	test.RequireNoErr(t, err)
	key := []byte("de-CH")
	allocs := testing.AllocsPerRun(100, func() {
		_, _ = Find(&table, key)
		_, _ = Find(&table, "en")
	})
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkFind measures Find on about as many tags of locales as the packages
// look up, and a map lookup for comparison.
func BenchmarkFind(b *testing.B) {
	var keys []string
	for i := range 135 {
		l := string(rune('a'+i/26)) + string(rune('a'+i%26))
		keys = append(keys, l)
		for _, r := range [...]string{"US", "DE", "CH", "419", "Latn", "Hant-TW"} {
			keys = append(keys, l+"-"+r)
		}
	}
	table, err := New(keys)
	test.RequireNoErr(b, err)
	m := make(map[string]int, len(keys))
	for i, k := range keys {
		m[k] = i
	}
	for _, key := range [...]string{"ab", "cd-CH", "ef-Latn", "gh-Hant-TW", "zz-ZZ"} {
		var buf [64]byte
		k := append(buf[:0], key...)
		b.Run(fmt.Sprintf("key=%s/phash", key), func(b *testing.B) {
			for b.Loop() {
				_, _ = Find(&table, k)
			}
		})
		b.Run(fmt.Sprintf("key=%s/map", key), func(b *testing.B) {
			for b.Loop() {
				_ = m[string(k)]
			}
		})
	}
}
