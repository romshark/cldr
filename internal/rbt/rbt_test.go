package rbt

import (
	"fmt"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// testProps knows the script Greek, the general category L of ASCII letters
// and the target Latin of AnyTransliterator.
type testProps struct{}

func (testProps) Property(prop, value string) (*Set, bool) {
	switch LooseName(prop) + "=" + LooseName(value) {
	case "sc=greek", "sc=grek":
		return NewSet(0x370, 0x3FF), true
	case "gc=l":
		return NewSet('A', 'Z', 'a', 'z'), true
	}
	return nil, false
}

func (testProps) IsAnyTarget(target string) bool { return LooseName(target) == "latin" }

// TestSplitID ensures that [SplitID] and [JoinID] split and join IDs as ICU.
func TestSplitID(t *testing.T) {
	for _, c := range []struct {
		id, source, target, variant string
		sawSource                   bool
		joined                      string
	}{
		{"Greek-Latin", "Greek", "Latin", "", true, "Greek-Latin"},
		{"Greek-Latin/UNGEGN", "Greek", "Latin", "UNGEGN", true, "Greek-Latin/UNGEGN"},
		{"Lower", "Any", "Lower", "", false, "Any-Lower"},
		{"-Latin", "Any", "Latin", "", false, "Any-Latin"},
		{"Hex/C", "Any", "Hex", "C", false, "Any-Hex/C"},
		// The variant may come before the target.
		{"Any/C-Hex", "Any", "Hex", "C", true, "Any-Hex/C"},
		{"Latin-", "Latin", "", "", true, "Latin-"},
	} {
		source, target, variant, sawSource := SplitID(c.id)
		test.RequireEqual(t, c.source, source, "%q", c.id)
		test.RequireEqual(t, c.target, target, "%q", c.id)
		test.RequireEqual(t, c.variant, variant, "%q", c.id)
		test.RequireEqual(t, c.sawSource, sawSource, "%q", c.id)
		test.RequireEqual(t, c.joined, JoinID(source, target, variant), "%q", c.id)
	}
}

// TestParseCompoundID ensures that [ParseCompoundID] parses IDs and their
// filters in both directions, with the quirks of ICU.
func TestParseCompoundID(t *testing.T) {
	type single struct{ canon, basic string }
	f := func(
		t *testing.T, id string, dir Direction, list []single, filter, compound bool,
	) {
		t.Helper()
		c, ok := ParseCompoundID(id, dir, testProps{})
		test.RequireTrue(t, ok, "%q", id)
		var got []single
		for _, s := range c.List {
			got = append(got, single{s.Canon, s.Basic})
		}
		test.RequireDeepEqual(t, list, got, "%q", id)
		test.RequireEqual(t, filter, c.Filter != nil, "%q: filter", id)
		test.RequireEqual(t, compound, c.Compound, "%q: compound", id)
	}
	f(t, "Greek-Latin", Forward, []single{{"Greek-Latin", "Greek-Latin"}}, false, false)
	f(t, "Greek-Latin", Reverse, []single{{"Latin-Greek", "Latin-Greek"}}, false, false)
	// The canonical ID of one without a source omits it, as written.
	f(t, " Any-Latin ; Lower ", Forward,
		[]single{{"Any-Latin", "Any-Latin"}, {"Lower", "Any-Lower"}}, false, true)
	// The reverse applies the inverses in reverse order, and those of
	// Any-Lower and Any-Latin are special.
	f(t, "Any-Latin; Lower", Reverse,
		[]single{{"Upper", "Any-Upper"}, {"Any-Null", "Any-Null"}}, false, true)
	f(t, "[:Greek:] Any-Upper", Forward,
		[]single{{"[:Greek:]Any-Upper", "Any-Upper"}}, true, false)
	// An explicit inverse follows in parentheses.
	f(t, "Lower (Upper)", Reverse, []single{{"Upper(Lower)", "Any-Upper"}}, false, false)
	// Forward, (Upper) is nothing, which ICU skips.
	f(t, "(Upper)", Forward, []single{{"(Upper)", ""}}, false, false)
	// A global filter before a semicolon makes a compound.
	f(t, "[:L:]; Lower", Forward, []single{{"Lower", "Any-Lower"}}, true, true)
	// That of the reverse comes last, in parentheses.
	f(t, "Lower; ([:L:])", Reverse, []single{{"Upper", "Any-Upper"}}, true, true)
	// As in ICU, a leading filter without a semicolon is also the global
	// filter, though the transform keeps it.
	f(t, "[:L:] Lower", Forward, []single{{"[:L:]Lower", "Any-Lower"}}, true, false)

	for _, id := range []string{
		"", ";", "[", "Latin-Greek;;", "Latin-Greek Greek-Latin", "[:X:] Lower",
	} {
		_, ok := ParseCompoundID(id, Forward, testProps{})
		test.RequireFalse(t, ok, "%q", id)
	}
}

// TestParseSet ensures that [ParseSetString] parses the syntax of sets.
func TestParseSet(t *testing.T) {
	f := func(t *testing.T, pattern string, ranges []rune, strs ...string) {
		t.Helper()
		s, err := ParseSetString(pattern, testProps{})
		test.RequireNoErr(t, err, "%q", pattern)
		test.RequireDeepEqual(t, ranges, s.Ranges, "%q", pattern)
		test.RequireDeepEqual(t, strs, s.Strings, "%q", pattern)
	}
	f(t, "[a-c x]", []rune{'a', 'c', 'x', 'x'})
	f(t, "[^\\u0000-a]", []rune{'b', MaxRune})
	f(t, "[[a-z]-[b-y]]", []rune{'a', 'a', 'z', 'z'})
	f(t, "[[:Greek:]&[α-γ q]]", []rune{'α', 'γ'})
	f(t, "[:^L:]", []rune{0, '@', '[', '`', '{', MaxRune})
	f(t, "\\p{sc=Grek}", []rune{0x370, 0x3FF})
	f(t, "[{ab} c {d}]", []rune{'c', 'd'}, "ab")
	f(t, "[\\x{1F600} \\U0001F601]", []rune{0x1F600, 0x1F601})
	f(t, "[:Any:]", []rune{0, MaxRune})

	for _, pattern := range []string{"[", "[a-]]", "[z-a]", "[:Klingon:]", "[[:L:]"} {
		_, err := ParseSetString(pattern, testProps{})
		test.RequireErr(t, err, "%q", pattern)
	}
}

// TestUnescape ensures that [Unescape] reads the escapes of ICU.
func TestUnescape(t *testing.T) {
	for _, c := range []struct {
		s    string
		c    rune
		next int
	}{
		{"u0041x", 'A', 5},
		{"x41x", 'A', 3},
		{"x{1F600}x", 0x1F600, 8},
		{"U0001F600x", 0x1F600, 9},
		{"101x", 'A', 3},
		{"nx", '\n', 1},
		{"tx", '\t', 1},
		{"qx", 'q', 1},
		{"u004", -1, 4},
		{"", -1, 0},
	} {
		got, next := Unescape([]rune(c.s), 0)
		test.RequireEqual(t, c.c, got, "%q", c.s)
		if got >= 0 {
			test.RequireEqual(t, c.next, next, "%q", c.s)
		}
	}
}

// TestParseLimits ensures that [Parse] fails on circular references and on
// rules that take exponential memory or a deep stack.
func TestParseLimits(t *testing.T) {
	f := func(t *testing.T, rules, err string) {
		t.Helper()
		_, actual := Parse(rules, Forward, testProps{})
		if err == "" {
			test.RequireNoErr(t, actual, "%.40q", rules)
			return
		}
		test.RequireErrContains(t, actual, err, "%.40q", rules)
	}
	const circular = "circular or too deeply nested segments at offset 0"
	f(t, "($1) > b;", circular)
	f(t, "(a $1) > b;", circular)
	f(t, "(a $1?) > b;", circular)
	f(t, "(a $2) ($1 b) > c;", circular)
	f(t, "a } (b $1) > c;", circular)
	f(t, "(a) $1 > b;", "")

	// Each segment and variable doubles the one before it.
	segments, variables := "(a)", "$v = ab;"
	name := "$v"
	for i := 1; i < 64; i++ {
		segments += fmt.Sprintf("($%d$%d)", i, i)
		next := name + "v"
		variables += next + "=" + name + name + ";"
		name = next
		if i == 6 {
			f(t, segments+" > b;", "")
			f(t, variables+name+" > b;", "")
		}
	}
	f(t, segments+" > b;", "pattern too long at offset 0")
	f(t, variables, "pattern too long")

	nest := func(open, end string, n int) string {
		return strings.Repeat(open, n) + "a" + strings.Repeat(end, n)
	}
	f(t, nest("(", ")", 100)+" > b;", "")
	f(t, nest("(", ")", 101)+" > b;", "nested too deeply")
	f(t, nest("(", ")", 5_000_000)+" > b;", "nested too deeply")
	f(t, nest("(", ")*", 51)+" > b;", circular)
	f(t, "b > "+nest("&Any-Lower(", ")", 100)+";", "")
	f(t, "b > "+nest("&Any-Lower(", ")", 1_000_000)+";", "nested too deeply")
}

// TestParseErr ensures that [Parse] reports the offset and start of the
// rule with an error.
func TestParseErr(t *testing.T) {
	for _, c := range []struct{ rules, err string }{
		{"a > b; a > c;", `masked by "a > b;" at offset 7 in "a > c;"`},
		{"a > b;\nc {", `missing operator at offset 7 in "c {"`},
		{"$x = [a;", `expected ] at offset 4 in " [a;"`},
		{"a > $y;", `at offset 0 in "a > $y;"`},
		{"a > b; :: Any-Latin Greek;", `invalid ID at offset 10 in "Any-Latin Greek;"`},
	} {
		_, err := Parse(c.rules, Forward, testProps{})
		test.RequireErrContains(t, err, c.err, "%q", c.rules)
	}
}

// TestLooseName ensures that [LooseName] ignores case, spaces, hyphens and
// underscores.
func TestLooseName(t *testing.T) {
	test.RequireEqual(t, "generalcategory", LooseName("General_Category"))
	test.RequireEqual(t, "ccc", LooseName(" C-c c"))
}
