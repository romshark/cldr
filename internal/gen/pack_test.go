package gen

import (
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestPack ensures that [Pack] holds each string once, inside others where it can.
func TestPack(t *testing.T) {
	strs := []string{
		"Swiss High German", "German", "", "Germany", "German", "km", "{0} km",
	}
	all, offsets, err := Pack(strs)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "Swiss High Germany{0} km", all)
	test.RequireEqual(t, 5, len(offsets))
	for _, s := range strs {
		if s != "" {
			test.RequireEqual(t, s, all[offsets[s]:offsets[s]+len(s)])
		}
	}

	_, _, err = Pack([]string{"a\x00b"})
	test.RequireErrContains(t, err, `"a\x00b" holds NUL`)
}

// TestOverlap ensures that [overlap] takes the longest overlaps first, without cycles.
func TestOverlap(t *testing.T) {
	f := func(t *testing.T, strs []string, expect string) {
		t.Helper()
		all, starts := overlap(strs)
		test.RequireEqual(t, expect, all)
		for i, s := range strs {
			test.RequireEqual(t, s, all[starts[i]:starts[i]+len(s)])
		}
	}
	f(t, nil, "")
	f(t, []string{"Swiss High German", "Germany"}, "Swiss High Germany")
	f(t, []string{"cde", "abc", "bcd", "xyz"}, "abcdexyz")
	f(t, []string{"abcd", "cdxy", "bcdz"}, "abcdzcdxy")
	// ab follows ba, so ba can't follow ab.
	f(t, []string{"ab", "ba"}, "bab")
}

// TestLongString ensures that [LongString] splits lines of about 2 KB between runes.
func TestLongString(t *testing.T) {
	test.RequireEqual(t, `""`, LongString(""))
	test.RequireEqual(t, "\"\" +\n\"a\\\"b\"", LongString(`a"b`))

	// ä takes 2 bytes, so the first line ends after it.
	a, c := strings.Repeat("a", 2047), strings.Repeat("c", 2047)
	expect := "\"\" +\n\"" + a + "ä\" +\n\"b" + c + "\" +\n\"c\""
	test.RequireEqual(t, expect, LongString(a+"äb"+c+"c"))
}
