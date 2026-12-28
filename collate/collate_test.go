package collate

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// icuData holds testdata/keys.txt.
type icuData struct {
	probes []string
	// hashes maps tags to the FNV-1a hash of the sort keys of the probes.
	hashes map[string]uint64
	tags   []string
	// keys maps tags to strings and their sort keys.
	keys     map[string]map[string][]byte
	utf8Tags []string
	utf8     []utf8Case
}

type utf8Case struct {
	a, b    string
	results []int
}

func readICUData(t *testing.T) *icuData {
	t.Helper()
	file, err := os.Open("testdata/keys.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	d := &icuData{
		hashes: make(map[string]uint64),
		keys:   make(map[string]map[string][]byte),
	}
	codePoints := func(s string) string {
		var b strings.Builder
		for f := range strings.FieldsSeq(s) {
			c, err := strconv.ParseUint(f, 16, 32)
			test.RequireNoErr(t, err)
			b.WriteRune(rune(c))
		}
		return b.String()
	}
	bytesOf := func(s string) []byte {
		b, err := hex.DecodeString(s)
		test.RequireNoErr(t, err)
		return b
	}
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		switch {
		case f[0] == "probe" && len(f) == 2:
			d.probes = append(d.probes, codePoints(f[1]))
		case f[0] == "hash" && len(f) == 4:
			h, err := strconv.ParseUint(f[3], 16, 64)
			test.RequireNoErr(t, err)
			d.hashes[f[1]] = h
			d.tags = append(d.tags, f[1])
		case f[0] == "key" && len(f) == 4:
			if d.keys[f[1]] == nil {
				d.keys[f[1]] = make(map[string][]byte)
			}
			d.keys[f[1]][codePoints(f[2])] = bytesOf(f[3])
		case f[0] == "utf8tags":
			d.utf8Tags = f[1:]
		case f[0] == "utf8" && len(f) == 3+len(d.utf8Tags):
			c := utf8Case{a: string(bytesOf(f[1])), b: string(bytesOf(f[2]))}
			for _, r := range f[3:] {
				n, err := strconv.Atoi(r)
				test.RequireNoErr(t, err)
				c.results = append(c.results, n)
			}
			d.utf8 = append(d.utf8, c)
		default:
			t.Fatalf("line %q", line)
		}
	}
	test.RequireNoErr(t, s.Err())
	return d
}

// TestKey ensures that [Collator.Key] returns the sort keys of ICU
// in testdata/keys.txt.
func TestKey(t *testing.T) {
	d := readICUData(t)
	for _, tag := range d.tags {
		c := New(locale.MustParse(tag))
		h := fnv.New64a()
		var key []byte
		for _, s := range d.probes {
			key = append(c.Key(key[:0], s), 0)
			_, _ = h.Write(key)
		}
		if h.Sum64() != d.hashes[tag] {
			t.Errorf("%s: the keys of the probes differ from those of ICU", tag)
		}
	}
	for tag, keys := range d.keys {
		c := New(locale.MustParse(tag))
		for s, key := range keys {
			if actual := c.Key(nil, s); !bytes.Equal(key, actual) {
				t.Errorf("%s: Key(%+q) = %x, ICU %x", tag, s, actual, key)
			}
		}
	}
}

// TestCompare ensures that [Collator.Compare] agrees with the sort keys of
// ICU, which [TestKey] tests, for neighbors in their order and random pairs.
func TestCompare(t *testing.T) {
	d := readICUData(t)
	rnd := rand.New(rand.NewPCG(1, 2))
	for _, tag := range d.tags {
		c := New(locale.MustParse(tag))
		keys := make([][]byte, len(d.probes))
		order := make([]int, len(d.probes))
		for i, s := range d.probes {
			keys[i] = c.Key(nil, s)
			order[i] = i
		}
		slices.SortFunc(order, func(i, j int) int {
			return bytes.Compare(keys[i], keys[j])
		})
		check := func(i, j int) {
			a, b := d.probes[i], d.probes[j]
			test.RequireEqual(t,
				bytes.Compare(keys[i], keys[j]),
				c.Compare(a, b),
				"%s: Compare(%+q, %+q)", tag, a, b)
		}
		for k := 1; k < len(order); k++ {
			check(order[k-1], order[k])
			check(order[k], order[k-1])
		}
		for range 1000 {
			check(rnd.IntN(len(order)), rnd.IntN(len(order)))
		}
	}
}

// TestComparePrefix ensures that [Collator.Compare] agrees with the sort keys for
// strings with a common prefix, which it skips, and ignores the order of
// combining marks at the identical level.
func TestComparePrefix(t *testing.T) {
	f := func(t *testing.T, tag, a, b string, expect int) {
		t.Helper()
		c := New(locale.MustParse(tag))
		keys := bytes.Compare(c.Key(nil, a), c.Key(nil, b))
		test.RequireEqual(t, expect, keys, "%s: keys of %+q and %+q", tag, a, b)
		test.RequireEqual(t, expect, c.Compare(a, b), "%s: %+q and %+q", tag, a, b)
	}
	// Shifted punctuation takes the weight of the marks after it.
	f(t, "en-u-ka-shifted", "*", "*\ufe0f\u20e3", 0)
	f(t, "en-u-ka-shifted", "a", "a\u20e3", -1)
	f(t, "en-u-ka-shifted", "a-b", "a-c", -1)

	// Accents compare from the end.
	f(t, "fr-CA", "\u01a1", "\u01a1\u20dd", 1)
	f(t, "fr-CA", "le côté", "le coté", 1)
	f(t, "fr-CA", "le côte", "le coté", -1)
	f(t, "fr", "le côte", "le coté", 1)

	// The marks are out of canonical order.
	f(t, "en-u-ka-shifted-ks-identic", "-\u0302\u0327", "-\u0327", 1)
	f(t, "en-u-ka-shifted-ks-identic", "-\u0302\u0327", "-\u0327\u0302", 0)

	// Letters, punctuation, accents and marks that no letter takes.
	alphabet := []rune("aAé\u01a1-*'\u0301\u0302\u0327\u20dd\u20e3\ufe0f")
	rnd := rand.New(rand.NewPCG(1, 2))
	random := func() string {
		s := make([]rune, rnd.IntN(4))
		for i := range s {
			s[i] = alphabet[rnd.IntN(len(alphabet))]
		}
		return string(s)
	}
	for _, tag := range []string{
		"en", "en-u-ka-shifted", "fr-CA", "en-u-ka-shifted-kb-ks-identic",
	} {
		c := New(locale.MustParse(tag))
		for range 10_000 {
			prefix := random()
			a, b := prefix+random(), prefix+random()
			test.RequireEqual(t,
				bytes.Compare(c.Key(nil, a), c.Key(nil, b)),
				c.Compare(a, b),
				"%s: Compare(%+q, %+q)", tag, a, b)
		}
	}
}

// TestKeyUppercaseFirst ensures that sort keys with a case level put uppercase
// first between lowercase letters of any number, as [Collator.Compare] does.
func TestKeyUppercaseFirst(t *testing.T) {
	f := func(t *testing.T, tag string) {
		t.Helper()
		c := New(locale.MustParse(tag))
		for before := range 30 {
			for after := range 30 {
				a := strings.Repeat("a", before) + "A" + strings.Repeat("a", after)
				b := strings.ToLower(a)
				keys := bytes.Compare(c.Key(nil, a), c.Key(nil, b))
				test.RequireEqual(t, -1, keys, "%s: keys of %s and %s", tag, a, b)
				test.RequireEqual(t, -1, c.Compare(a, b), "%s: %s and %s", tag, a, b)
			}
		}
	}
	f(t, "de-u-kc-kf-upper")
	f(t, "de-u-kc-kf-upper-ks-level1")
	f(t, "mt-u-kc")
}

// TestCompareUTF8 ensures that [Collator.Compare] decodes ill-formed UTF-8 as
// ICU does in testdata/keys.txt.
func TestCompareUTF8(t *testing.T) {
	d := readICUData(t)
	for i, tag := range d.utf8Tags {
		c := New(locale.MustParse(tag))
		for _, u := range d.utf8 {
			test.RequireEqual(t,
				u.results[i],
				c.Compare(u.a, u.b),
				"%s: Compare(%q, %q)", tag, u.a, u.b)
		}
	}
}

// TestLongMarks ensures that long runs of combining marks sort in canonical order
// and in linear time. In quadratic time, it would exceed the timeout of go test.
func TestLongMarks(t *testing.T) {
	const n = 1 << 18
	f := func(t *testing.T, tag, a, b string) {
		t.Helper()
		c := New(locale.MustParse(tag))
		test.RequireEqual(t, 0, c.Compare(a, b), tag)
		test.RequireEqual(t, true, bytes.Equal(c.Key(nil, a), c.Key(nil, b)), tag)
	}
	// Acute and circumflex, of the same combining class, come after dot below.
	mixed := "a" + strings.Repeat("\u0301\u0323\u0302", n)
	sorted := "a" + strings.Repeat("\u0323", n) + strings.Repeat("\u0301\u0302", n)
	f(t, "vi-u-ks-identic", mixed, sorted)

	// Each Tibetan vowel sign AA looks for a sign I after it to contract with.
	// The combining grapheme joiner U+034F has no weight.
	vowels := strings.Repeat("\u0f71", n)
	f(t, "en", vowels, "\u034f"+vowels)
}

// TestSkippedMarks ensures that contractions skip up to 30 combining marks.
func TestSkippedMarks(t *testing.T) {
	c := New(locale.Root)
	f := func(t *testing.T, a, b string) {
		t.Helper()
		test.RequireEqual(t, 0, c.Compare(a, b), "%+q and %+q", a, b)
	}
	// U+0F71 and U+0F72 contract.
	// The combining grapheme joiner U+034F has no weight and separates marks.
	marks := strings.Repeat("\u0f71", 30)
	f(t, "\u0f71"+marks+"\u0f72", "\u0f71\u0f72\u034f"+marks)
	f(t, "\u0f71\u0f71"+marks+"\u0f72", "\u0f71\u034f\u0f71\u0f72\u034f"+marks)
}

// TestNew ensures that [New] takes the collation of the parent locale, the
// likely script, and the keywords co and va, and ignores invalid keywords
// and private use subtags.
func TestNew(t *testing.T) {
	f := func(t *testing.T, tag, same string) {
		t.Helper()
		test.RequireEqual(t,
			fmt.Sprint(New(locale.MustParse(same))),
			fmt.Sprint(New(locale.MustParse(tag))),
			"%s and %s", tag, same)
	}
	f(t, "de-CH", "de")
	f(t, "de-CH-u-co-phonebk", "de-u-co-phonebk")
	f(t, "zh-TW", "zh-Hant")
	f(t, "zh-Hant-u-co-pinyin", "zh-u-co-pinyin")
	f(t, "yue-CN", "zh")
	f(t, "nn", "nb")
	f(t, "sr-ME", "sr-Latn")
	f(t, "en-u-va-posix", "en")
	f(t, "es-u-co-searchjl", "es-u-co-search")
	f(t, "de-u-co-unknown", "de")
	f(t, "en-u-ks-level9-ka-other-kf-no-kr-latn-latn", "en")
	f(t, "en-u-kn", "en-u-kn-true")
	f(t, "de-x-u-co-phonebk", "de")
	f(t, "en-x-u-kn", "en")
	f(t, "en-u-kn-x-u-ks-level1", "en-u-kn")
	f(t, "und", "en")
}

// TestReorder ensures that the keyword kr of [New] orders the scripts as ICU does,
// skips scripts without characters in the root collation, and leaves the order
// of the locale if ICU rejects a script.
func TestReorder(t *testing.T) {
	f := func(t *testing.T, tag, expect string) {
		t.Helper()
		letters := []string{"z", "я", "λ"}
		slices.SortFunc(letters, New(locale.MustParse(tag)).Compare)
		test.RequireEqual(t, expect, strings.Join(letters, " "), tag)
	}
	f(t, "ru", "я z λ")
	f(t, "ru-u-kr-latn", "z λ я")
	f(t, "ru-u-kr-grek", "λ z я")
	f(t, "ru-u-kr-grek-jpan", "λ z я")
	f(t, "ru-u-kr-latf", "z λ я")

	f(t, "ru-u-kr", "я z λ")
	f(t, "ru-u-kr-xxxx", "я z λ")
	f(t, "ru-u-kr-1234", "я z λ")
	f(t, "ru-u-kr-grek-xxxx", "я z λ")
	f(t, "ru-u-kr-grek-grek", "я z λ")
}

// TestZero ensures that the zero [Collator] is that of [locale.Root].
func TestZero(t *testing.T) {
	var zero Collator
	root := New(locale.Root)
	for _, s := range []string{"a", "B", "Straße", "ǅ", "中文"} {
		test.RequireEqual(t, string(root.Key(nil, s)), string(zero.Key(nil, s)), "%q", s)
		test.RequireEqual(t, root.Compare("b", s), zero.Compare("b", s), "%q", s)
	}
}

// TestAllocs ensures that [Collator.Compare] and [Collator.Key], given room for
// the key, don't allocate.
func TestAllocs(t *testing.T) {
	c := New(locale.MustParse("de-u-ks-identic"))
	buf := make([]byte, 0, 256)
	test.RequireEqual(t, 0.0, testing.AllocsPerRun(100, func() {
		_ = c.Compare("Müller", "Mueller")
		_ = c.Key(buf[:0], "Müller")
	}))
}
