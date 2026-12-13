package keyboard

import (
	"bufio"
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// readNorm returns the combining classes, the decomposition mappings and
// the composition exclusions of norm.txt of genkeyboard.
func readNorm(t *testing.T) (ccc map[rune]uint8, decomp map[rune][]rune,
	excluded map[rune]bool,
) {
	t.Helper()
	data, err := os.ReadFile("../internal/cmd/genkeyboard/norm.txt")
	test.RequireNoErr(t, err)
	ccc, decomp, excluded = map[rune]uint8{}, map[rune][]rune{}, map[rune]bool{}
	hex := func(s string) rune {
		v, err := strconv.ParseUint(s, 16, 32)
		test.RequireNoErr(t, err)
		return rune(v)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		fields := strings.Split(line, ";")
		if len(fields) == 1 {
			lo, hi, ok := strings.Cut(fields[0], "..")
			if !ok {
				hi = lo
			}
			for c := hex(lo); c <= hex(hi); c++ {
				excluded[c] = true
			}
			continue
		}
		c := hex(fields[0])
		v, err := strconv.ParseUint(fields[1], 10, 8)
		test.RequireNoErr(t, err)
		ccc[c] = uint8(v)
		for d := range strings.FieldsSeq(fields[2]) {
			decomp[c] = append(decomp[c], hex(d))
		}
	}
	test.RequireNoErr(t, sc.Err())
	return ccc, decomp, excluded
}

// TestNormTables ensures that the tables of normalization hold the combining
// classes, decompositions and compositions of the Unicode data.
func TestNormTables(t *testing.T) {
	cccs, decomp, excluded := readNorm(t)
	var full func(c rune) []rune
	full = func(c rune) []rune {
		d, ok := decomp[c]
		if !ok {
			return []rune{c}
		}
		var r []rune
		for _, c := range d {
			r = append(r, full(c)...)
		}
		return r
	}
	for c := rune(0); c <= maxRune; c++ {
		test.RequireEqual(t, cccs[c], ccc(c), "ccc of %U", c)
		if c >= hangulBase && c < hangulBase+hangulCount {
			continue
		}
		test.RequireEqual(t, string(full(c)), string(decompose(nil, c)),
			"decomposition of %U", c)
	}
	test.RequireEqual(t, uint8(0), ccc(maxRune+1))
	for c, d := range decomp {
		got, ok := compose(d[0], d[len(d)-1])
		want := len(d) == 2 && !excluded[c] && cccs[d[0]] == 0
		test.RequireEqual(t, want, ok, "composition of %U", c)
		if want {
			test.RequireEqual(t, c, got, "composition of %U", c)
		}
	}
}

// TestHangul ensures that Hangul syllables decompose and compose
// algorithmically.
func TestHangul(t *testing.T) {
	for c := rune(hangulBase); c < hangulBase+hangulCount; c++ {
		d := decompose(nil, c)
		test.RequireEqual(t, string(c), string(appendNFC(nil, d)), "%U", c)
	}
	_, ok := compose(jamoLBase, 'a')
	test.RequireFalse(t, ok)
	_, ok = compose(hangulBase, jamoTBase)
	test.RequireFalse(t, ok)
	_, ok = compose(hangulBase+1, jamoTBase+1)
	test.RequireFalse(t, ok)
}

// TestNormalize ensures that normalization keeps markers before the code
// point after them, as the examples of the spec show.
func TestNormalize(t *testing.T) {
	const m0, m1, m2 = markerBase, markerBase + 1, markerBase + 2
	for _, tc := range []struct {
		in, want []rune
	}{
		{[]rune{'e', 0x300, 0x320}, []rune{'e', 0x320, 0x300}},
		{[]rune{'e', 0x300, m0, 0x320}, []rune{'e', m0, 0x320, 0x300}},
		{
			[]rune{'e', m0, 0x300, m1, 0x320, m2},
			[]rune{'e', m1, 0x320, m0, 0x300, m2},
		},
		{
			[]rune{'e', 0x300, m1, 0x320, 'a', 0x300, m2, 0x320},
			[]rune{'e', m1, 0x320, 0x300, 'a', m2, 0x320, 0x300},
		},
		{[]rune{0xe8, 0x320}, []rune{'e', 0x320, 0x300}},
		{[]rune{0x320, 0x300, 0x316}, []rune{0x320, 0x316, 0x300}},
		{[]rune{0xac00}, []rune{jamoLBase, jamoVBase}},
	} {
		var n normalizer
		got := n.normalize(append([]rune(nil), tc.in...), 0)
		test.RequireDeepEqual(t, tc.want, got, "%U", tc.in)
	}
}

// TestNFC ensures that text composes canonically, without markers,
// where no code point blocks a composition.
func TestNFC(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"è", "è"},
		{"ệ", "ệ"},
		{"ệ", "ế"[:0] + "ệ"},
		{"ą́", "ą́"},
		{"각", "각"},
		{"ক়", "ক়"},
		{"è̀", "è̀"},
		{"eé", "eé"},
		{"́e", "́e"},
	} {
		got := string(appendNFC(nil, []rune(tc.in)))
		test.RequireEqual(t, tc.want, got, "%+q", tc.in)
	}
	got := string(appendNFC(nil, []rune{'e', markerBase, 0x301}))
	test.RequireEqual(t, "é", got)
}
