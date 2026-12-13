package ldmlkeyboard

import (
	"slices"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// testBuilder returns a builder with the string s, the sets v and w and
// the uset u.
func testBuilder() *builder {
	b := newBuilder(nil, "test", slices.Clone)
	b.vars.strings["s"] = []rune("st")
	b.vars.sets["v"] = [][]rune{[]rune("a"), []rune("bc")}
	b.vars.sets["w"] = [][]rune{[]rune("x"), []rune("y")}
	b.vars.sets["one"] = [][]rune{[]rune("z")}
	b.vars.usets["u"] = ranges{'0', '9'}
	return b
}

func inst(op, arg int) uint32 { return uint32(op | arg<<opBits) }

// TestCompilePattern ensures that [builder.compilePattern] compiles patterns
// and their lengths.
func TestCompilePattern(t *testing.T) {
	f := func(t *testing.T, s string, lo, hi, groups int) {
		t.Helper()
		p, err := testBuilder().compilePattern(s)
		test.RequireNoErr(t, err, "%q", s)
		test.RequireEqual(t, lo, p.min, "%q", s)
		test.RequireEqual(t, hi, p.max, "%q", s)
		test.RequireEqual(t, groups, p.groups, "%q", s)
	}
	f(t, "abc", 3, 3, 0)
	f(t, `a\*\+`, 3, 3, 0)
	f(t, "a(b|cd){1,2}", 2, 5, 1)
	f(t, "^x", 1, 1, 0)
	f(t, `\m{.}x?`, 1, 2, 0)
	f(t, `[a-c\m{m}\m{.}\u{300}-\u{301}\-\t]`, 1, 1, 0)
	f(t, "[^a-]", 1, 1, 0)
	f(t, "(?:ab)|c", 1, 2, 0)
	f(t, "${s}$[v]$[u]", 4, 5, 0)
	f(t, `\s\S\d\D\w\W\t\r\n\f\v\.\$`, 13, 13, 0)
	f(t, `\u{61 62}\m{m}.`, 4, 4, 0)
	f(t, "(a)(b)(c)(d)(e)(f)(g)(h)(i)", 9, 9, 9)

	p, err := testBuilder().compilePattern("a|b")
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []uint32{
		inst(opSplit, 3), inst(opChar, 'a'), inst(opJmp, 4), inst(opChar, 'b'),
		inst(opMatch, 0),
	}, p.prog)

	p, err = testBuilder().compilePattern("^(.){1,2}")
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []uint32{
		inst(opStart, 0),
		inst(opSave, 2), inst(opAny, 0), inst(opSave, 3),
		inst(opSplit, 8), inst(opSave, 2), inst(opAny, 0), inst(opSave, 3),
		inst(opMatch, 0),
	}, p.prog)

	p, err = testBuilder().compilePattern(`($[v])\m{.}`)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "v", p.groupSets[1])
}

// TestCompilePatternErr ensures that [builder.compilePattern] fails on patterns
// outside the syntax.
func TestCompilePatternErr(t *testing.T) {
	f := func(t *testing.T, s, expect string) {
		t.Helper()
		_, err := testBuilder().compilePattern(s)
		test.RequireErrContains(t, err, expect, "%q", s)
	}
	f(t, "a*", `pattern "a*" has an unbounded quantifier`)
	f(t, "a+", "unbounded quantifier")
	f(t, "a)", `pattern "a)": unexpected ")"`)
	f(t, "a?", `pattern "a?" may match nothing`)
	f(t, "^", "may match nothing")
	f(t, "a|", "empty alternative")
	f(t, "a{1,}", `bad quantifier at "{1,}"`)
	f(t, "a{1}", `bad quantifier at "{1}"`)
	f(t, "a{2,1}", "bad quantifier {2,1}")
	f(t, "a{0,0}", "bad quantifier {0,0}")
	f(t, "^?", "quantified ^")
	f(t, "?", `unexpected "?"`)
	f(t, "a]", `unexpected "]"`)
	f(t, "a\xff", "invalid UTF-8")
	f(t, "((a))", "nested capture groups")
	f(t, strings.Repeat("(a)", 10), "more than 9 capture groups")
	f(t, "(a", "missing )")
	f(t, "${x}", "unknown string ${x}")
	f(t, "$[x]", "unknown set $[x]")
	f(t, "$x", `bad variable at "$x"`)
	f(t, `\u{zz}`, `bad escape \u{zz}`)
	f(t, `\u{}`, `bad escape \u{}`)
	f(t, `\m{a b}`, `bad marker \m{a b}`)
	f(t, `a\`, "trailing backslash")
	f(t, `\q`, `bad escape \q`)
	f(t, "[a", "missing ]")
	f(t, "[]", "empty class")
	f(t, `[\m{a b}]`, `bad marker \m{a b}`)
	f(t, "[b-a]", `reverse range at "b-a]"`)
	f(t, `[\u{61 62}]`, `bad escape \u{61 62}`)
	f(t, `[\q]`, `bad escape \q in a class`)
	f(t, `[\`, "trailing backslash")
	f(t, "[\xff]", "invalid UTF-8")
	f(t, `[a-\u{zz}]`, `bad escape \u{zz}`)
}

// TestCompileReplacement ensures that [builder.compileReplacement] compiles
// escapes, groups and mapped sets.
func TestCompileReplacement(t *testing.T) {
	b := testBuilder()
	p, err := b.compilePattern("($[v])(q)")
	test.RequireNoErr(t, err)
	f := func(t *testing.T, s string, expect []rune) {
		t.Helper()
		r, err := b.compileReplacement(s, p)
		test.RequireNoErr(t, err, "%q", s)
		test.RequireDeepEqual(t, expect, r, "%q", s)
	}
	f(t, `$$\$\\x`, []rune(`$$\x`))
	f(t, "$0$2", []rune{toGroup, toGroup + 2})
	f(t, "$[1:w]$[1:w]", []rune{toMap, toMap})
	f(t, `\m{m}${s}\u{300}`, []rune{markerBase, 's', 't', 0x300})
	test.RequireDeepEqual(t, []mapping{{1, 0, 1}}, b.kb.maps)

	fErr := func(t *testing.T, s, expect string) {
		t.Helper()
		_, err := b.compileReplacement(s, p)
		test.RequireErrContains(t, err, expect, "%q", s)
	}
	fErr(t, "$3", `replacement "$3": no group $3`)
	fErr(t, "$[1w]", `bad mapped set at "$[1w]"`)
	fErr(t, "$[x:w]", `bad mapped set at "$[x:w]"`)
	fErr(t, "$[1:w", `bad mapped set at "$[1:w"`)
	fErr(t, "$x", `bad $ at "$x"`)
	fErr(t, "${x}", "unknown string ${x}")
	fErr(t, "$[2:w]", "group 2 holds no set to map to w")
	fErr(t, "$[1:x]", "unknown set $[x]")
	fErr(t, "$[1:one]", "sets v and one differ in length")
}
