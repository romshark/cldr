package collation

import (
	"slices"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestDecodeRune ensures that [decodeRune] and [decodeLastRune] split
// ill-formed UTF-8 into maximal subparts, as ICU does.
func TestDecodeRune(t *testing.T) {
	f := func(t *testing.T, s string, expect ...int) {
		t.Helper()
		var lens []int
		for i := 0; i < len(s); {
			c, n := decodeRune(s[i:])
			if c != 0xfffd {
				n = -n
			}
			lens = append(lens, n)
			i += max(n, -n)
		}
		test.RequireDeepEqual(t, expect, lens, "%q forward", s)
		lens = lens[:0]
		for i := len(s); i > 0; {
			c, n := decodeLastRune(s[:i])
			if c != 0xfffd {
				n = -n
			}
			lens = append(lens, n)
			i -= max(n, -n)
		}
		slices.Reverse(lens)
		test.RequireDeepEqual(t, expect, lens, "%q backward", s)
	}
	// The lengths of the code points, negative for those that aren't U+FFFD.
	f(t, "a", -1)
	f(t, "é€", -2, -3)
	f(t, "\xe2\x82", 2)
	f(t, "\xf0\x82", 1, 1)
	f(t, "\xed\xa0\x80", 1, 1, 1)
	f(t, "\xc0\x80", 1, 1)
	f(t, "\xf4\x90\x80\x80", 1, 1, 1, 1)
	f(t, "\xf0\x90\x80", 3)
	f(t, "\xe0\x9f\x80", 1, 1, 1)
	f(t, "\xff", 1)
	f(t, "\xc3\xa9\x82", -2, 1)
	f(t, "\x82\xe2\x82\xac", 1, -3)
	f(t, "\xef\xbf\xbd", 3)
}
