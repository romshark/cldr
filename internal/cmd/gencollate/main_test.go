package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/romshark/cldr/internal/collation"
	"github.com/romshark/cldr/internal/test"
)

// TestGenerate fails if collate_gen.go differs from the output of gencollate.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "collate_gen.go")
	test.RequireNoErr(t, generate(path, "collate"))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../collate/collate_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("collate/collate_gen.go is outdated, run go generate ./collate")
	}
}

// noImports fails to import rules.
func noImports(locale, typ string) (string, error) {
	return "", os.ErrNotExist
}

// TestBuild ensures that tailorings sort strings in the order of their rules.
func TestBuild(t *testing.T) {
	root, err := buildRoot()
	test.RequireNoErr(t, err)
	f := func(t *testing.T, rules string, sorted ...string) {
		t.Helper()
		tr := newTailor(root)
		d, err := tr.build(rules, noImports)
		test.RequireNoErr(t, err, "%q", rules)
		if d == nil {
			d = root.data
		}
		for i := 1; i < len(sorted); i++ {
			a, b := sorted[i-1], sorted[i]
			test.RequireEqual(t, -1, collation.Compare(d, &tr.settings, a, b),
				"%q: %q before %q", rules, a, b)
			test.RequireEqual(t, 1, collation.Compare(d, &tr.settings, b, a),
				"%q: %q after %q", rules, b, a)
		}
	}
	f(t, "", "a", "A", "b", "c")
	f(t, "&c < a", "b", "c", "a", "d")
	f(t, "&[before 1]a < z", "z", "a", "b")
	f(t, "&a << b <<< B", "a", "b", "B", "c")
	f(t, "&c < ch <<< Ch", "cz", "ch", "Ch", "d")
	f(t, "&a <* xyz", "a", "x", "y", "z", "b")
	f(t, "&a <* x-z", "a", "x", "y", "z", "b")
	f(t, "&[last regular] < a", "z", "a", "中")
	f(t, "&o < 'x'", "o", "x", "p")
	f(t, "[caseFirst upper]", "A", "a", "B", "b")
	f(t, "[strength 1][alternate shifted]", "a", "b-")
	f(t, "[reorder Grek Latn]", "α", "a")
	f(t, "[numericOrdering on]", "a2", "a10")
	f(t, "[backwards 2]", "cote", "côte", "coté", "côté")
}

// TestBuildErr ensures that invalid rules fail to build.
func TestBuildErr(t *testing.T) {
	root, err := buildRoot()
	test.RequireNoErr(t, err)
	f := func(t *testing.T, rules, expect string) {
		t.Helper()
		_, err := newTailor(root).build(rules, noImports)
		test.RequireErrContains(t, err, expect, "%q", rules)
	}
	f(t, "a", "expected a reset or setting or comment")
	f(t, "&a", "reset not followed by a relation")
	f(t, "&[before 2]a < b", "reset-before strength differs from its first relation")
	f(t, "&[before 2]a << b < c", "reset-before strength followed by a stronger relation")
	f(t, "&", "reset without position")
	f(t, "&a <", "missing relation string")
	f(t, "&a <*", "missing starred-relation string")
	f(t, "&a <* z-a", "range start greater than end in starred-relation string")
	f(t, "&a < 'b", "quoted literal text missing terminating apostrophe")
	f(t, "&a < b\\", "backslash escape at the end of the rule string")
	f(t, "&a < \uFFFE", "string contains U+FFFD, U+FFFE or U+FFFF")
	f(t, "&[first foo] < b", "not a valid special reset position")
	f(t, "[strength 9]", "not a valid setting/option")
	f(t, "[hiraganaQ on]", "[hiraganaQ on] is not supported")
	f(t, "[reorder Latin]", "unknown script or reorder code")
	f(t, "[import de]", "file does not exist")
	f(t, "&[last implicit] < a", "reset to [last implicit] not supported")
	f(t, "&\u0378 < a", "tailoring relative to an unassigned code point not supported")
	f(t, "&\u1100 < \u1100a",
		"contractions starting with conjoining Jamo L or V not supported")

	importBad := func(locale, typ string) (string, error) {
		test.RequireEqual(t, "de/phonebook", locale+"/"+typ)
		return "&", nil
	}
	_, err = newTailor(root).build("[import de-u-co-phonebk]", importBad)
	test.RequireErrContains(t, err, "importing de-u-co-phonebk: reset without position")
}

// TestUnescapeRules ensures that [unescapeRules] replaces the escapes of CLDR.
func TestUnescapeRules(t *testing.T) {
	f := func(t *testing.T, s, expect string) {
		t.Helper()
		actual, err := unescapeRules(s)
		test.RequireNoErr(t, err, "%q", s)
		test.RequireEqual(t, expect, actual, "%q", s)
	}
	f(t, `&a < b`, "&a < b")
	f(t, `&\u00E4 < \U0001F600`, "&ä < 😀")
	f(t, `\\u0041 \'`, `\u0041 \'`)

	_, err := unescapeRules(`\u00`)
	test.RequireErrContains(t, err, `invalid escape "\\u00"`)
	_, err = unescapeRules(`\u00XY`)
	test.RequireErrContains(t, err, `invalid escape "\\u00XY"`)
}

// TestCollationParent ensures that [collationParent] truncates locales
// except where ICU takes the explicit parents of CLDR.
func TestCollationParent(t *testing.T) {
	for _, c := range [][2]string{
		{"de_AT", "de"},
		{"sr_Latn_RS", "sr_Latn"},
		{"de", "root"},
		{"root", ""},
		{"nb", "no"},
		{"nn", "no"},
		{"yue", "zh_Hant"},
		{"yue_Hans", "zh_Hans"},
	} {
		test.RequireEqual(t, c[1], collationParent(c[0]), c[0])
	}
}
