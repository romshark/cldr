package title

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/test"
)

// TestICU ensures that [String] and [Bytes] titlecase text as ICU does
// in testdata/title.txt, but for the letters and case pairs of Unicode 18.
func TestICU(t *testing.T) {
	file, err := os.Open("testdata/title.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	count := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		// The locale, the text and its titlecase.
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			t.Fatalf("line %q", line)
		}
		text, expect := fields[1], fields[2]
		if newInUnicode18(text, expect) {
			continue
		}
		r := RulesOf(fields[0])
		test.RequireEqual(t, expect, String(text, r), "%q in %s", text, fields[0])
		b := Bytes([]byte("x"+text), 1, r)
		test.RequireEqual(t, "x"+expect, string(b), "%q in %s", text, fields[0])
		count++
	}
	test.RequireNoErr(t, s.Err())
	if count < 2000 {
		t.Fatalf("only %d lines", count)
	}
}

// newInUnicode18 reports whether text is a letter that Unicode 18 made
// lowercase, or one that it gave a titlecase, such as ɷ that of U+A7DD,
// which package unicode lacks. The letters alone in testdata/title.txt
// are lowercase.
func newInUnicode18(text, title string) bool {
	c, n := utf8.DecodeRuneInString(text)
	t, m := utf8.DecodeRuneInString(title)
	return n == len(text) && !unicode.IsLower(c) ||
		m == len(title) && t != c && unicode.ToTitle(c) == c
}

// TestRulesOf ensures that [RulesOf] takes the rules of the language of a tag.
func TestRulesOf(t *testing.T) {
	test.RequireEqual(t, Turkic, RulesOf("tr"))
	test.RequireEqual(t, Turkic, RulesOf([]byte("az-Cyrl")))
	test.RequireEqual(t, Dutch, RulesOf("nl-BE"))
	test.RequireEqual(t, Armenian, RulesOf("hy"))
	test.RequireEqual(t, Default, RulesOf("hyw"))
	test.RequireEqual(t, Default, RulesOf("en-TR"))
	test.RequireEqual(t, Default, RulesOf(""))
}

// TestBytes ensures that [Bytes] titlecases in place, grows and shrinks b
// where the titlecase is longer or shorter, and leaves the bytes before start.
func TestBytes(t *testing.T) {
	test.RequireEqual(t, "a Juin", string(Bytes([]byte("a juin"), 2, Default)))
	test.RequireEqual(t, "\u02BCNs", string(Bytes([]byte("\u0149s"), 0, Default)))
	test.RequireEqual(t, "Fix", string(Bytes([]byte("\uFB01x"), 0, Default)))
	test.RequireEqual(t, "x", string(Bytes([]byte("x"), 1, Default)))
	buf := make([]byte, 0, 16)
	test.RequireEqual(t, 0.0, testing.AllocsPerRun(100, func() {
		_ = Bytes(append(buf[:0], "\u0149s"...), 0, Default)
	}))
}

// TestString ensures that [String] returns text without a lowercase first letter
// as it is, without allocating.
func TestString(t *testing.T) {
	for _, s := range [...]string{"", "Juin", "1 day", "日本語"} {
		test.RequireEqual(t, s, String(s, Default))
		allocs := testing.AllocsPerRun(100, func() { _ = String(s, Default) })
		test.RequireEqual(t, 0.0, allocs)
	}
	allocs := testing.AllocsPerRun(100, func() { _ = String("juin", Default) })
	test.RequireEqual(t, 1.0, allocs)
}
