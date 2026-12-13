package ldmlkeyboard

import (
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestText ensures that [variables.text] resolves escapes, markers and string
// variables and keeps other backslashes.
func TestText(t *testing.T) {
	v := testBuilder().vars
	f := func(t *testing.T, s string, expect []rune) {
		t.Helper()
		r, err := v.text(s)
		test.RequireNoErr(t, err, "%q", s)
		test.RequireDeepEqual(t, expect, r, "%q", s)
	}
	f(t, `\u{41 1F600}`, []rune{'A', 0x1f600})
	f(t, `\m{a}\m{b}\m{a}`, []rune{markerBase, markerBase + 1, markerBase})
	f(t, "${s}!", []rune("st!"))
	f(t, `̀`, []rune(`̀`))

	fErr := func(t *testing.T, s, expect string) {
		t.Helper()
		_, err := v.text(s)
		test.RequireErrContains(t, err, expect, "%q", s)
	}
	fErr(t, `\u{}`, `bad escape \u{}`)
	fErr(t, `\u{110000}`, `bad escape \u{110000}`)
	fErr(t, `\u{D800}`, `bad escape \u{D800}`)
	fErr(t, `\u{0000041}`, `bad escape \u{0000041}`)
	fErr(t, `\m{}`, `bad marker \m{}`)
	fErr(t, `\m{a/b}`, `bad marker \m{a/b}`)
	fErr(t, "${x}", "unknown string ${x}")
	fErr(t, "a\xff", `invalid UTF-8 in "\xff"`)
}

// TestSet ensures that [variables.set] splits items on white space and splices
// referenced sets.
func TestSet(t *testing.T) {
	v := testBuilder().vars
	items, err := v.set(" a\t${s} $[v]\n")
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, [][]rune{{'a'}, []rune("st"), {'a'}, []rune("bc")}, items)
}

// TestUset ensures that [variables.uset] parses ranges, nested sets,
// set operators and escapes, and returns the rest of its input.
func TestUset(t *testing.T) {
	v := testBuilder().vars
	f := func(t *testing.T, s string, expect ranges) {
		t.Helper()
		r, rest, err := v.uset(s + " rest")
		test.RequireNoErr(t, err, "%q", s)
		test.RequireDeepEqual(t, expect, r, "%q", s)
		test.RequireEqual(t, " rest", rest, "%q", s)
	}
	f(t, "[c-e a x]", ranges{'a', 'a', 'c', 'e', 'x', 'x'})
	f(t, "[a - c]", ranges{'a', 'c'})
	f(t, "[b-c a]", ranges{'a', 'c'})
	f(t, "[^b]", ranges{0, 'a', 'c', maxRune})
	f(t, `[^\u{0}-\u{10FFFF}]`, nil)
	f(t, "[[a-z]-[b-y]]", ranges{'a', 'a', 'z', 'z'})
	f(t, "[[a-z]&[c-e]]", ranges{'c', 'e'})
	f(t, "[$[u] z]", ranges{'0', '9', 'z', 'z'})
	f(t, `[\u{61 63}]`, ranges{'a', 'a', 'c', 'c'})
	f(t, `[\u{61}-\u{63}]`, ranges{'a', 'c'})
	f(t, `[\- \]]`, ranges{'-', '-', ']', ']'})

	fErr := func(t *testing.T, s, expect string) {
		t.Helper()
		_, _, err := v.uset(s)
		test.RequireErrContains(t, err, expect, "%q", s)
	}
	fErr(t, "a", `UnicodeSet "a" doesn't start with [`)
	fErr(t, "[a", `UnicodeSet "[a" lacks ]`)
	fErr(t, "[[a]", `UnicodeSet "[[a]" lacks ]`)
	fErr(t, "[[a]-]", `UnicodeSet "[[a]-]" ends with -`)
	fErr(t, "[-a]", `UnicodeSet "[-a]" has a stray -`)
	fErr(t, "[[a]--[b]]", "has a stray -")
	fErr(t, "[[a]-b]", `UnicodeSet "[[a]-b]" has - before a character`)
	fErr(t, "[c-a]", `UnicodeSet "[c-a]" has a reverse range`)
	fErr(t, "[{ab}]", `UnicodeSet "[{ab}]" has strings or properties`)
	fErr(t, `[\p{L}]`, "has strings or properties")
	fErr(t, "[[:L:]]", "has strings or properties")
	fErr(t, `[\u{zz}]`, `bad escape \u{zz}`)
	fErr(t, `[a-\u{61 62}]`, `bad escape \u{61 62}`)
	fErr(t, "[\xff]", `bad character at "\xff]"`)
	fErr(t, "[a-", `bad character at ""`)
	fErr(t, "[$[x]]", "unknown uset $[x]")
}

// TestRanges ensures that [ranges] merge, complement, intersect and subtract.
func TestRanges(t *testing.T) {
	r := ranges{'x', 'z', 'a', 'c', 'd', 'e', 'b', 'b'}.normalize()
	test.RequireDeepEqual(t, ranges{'a', 'e', 'x', 'z'}, r)
	test.RequireDeepEqual(t, ranges{0, maxRune}, ranges(nil).complement())
	test.RequireDeepEqual(t, ranges{'f', 'w'},
		r.complement().intersect(ranges{'a', 'z'}))
	test.RequireDeepEqual(t,
		ranges{'a', 'a', 'd', 'e'},
		r.minus(ranges{'b', 'c', 'x', 'z'}))
}

// TestIsNMToken ensures that [isNMToken] accepts the characters of NMTOKEN
// that keyboards use.
func TestIsNMToken(t *testing.T) {
	test.RequireTrue(t, isNMToken("a-Z_0.9:é"))
	test.RequireFalse(t, isNMToken(""))
	test.RequireFalse(t, isNMToken("a b"))
	test.RequireTrue(t, isVarID("a_Z9"))
	test.RequireFalse(t, isVarID(""))
	test.RequireFalse(t, isVarID("a-b"))
	test.RequireFalse(t, isVarID("a123456789012345678901234567890123"))
}
