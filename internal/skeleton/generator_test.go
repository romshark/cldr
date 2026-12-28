package skeleton

import (
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestFormat ensures that [format] puts its arguments in a pattern
// as SimpleFormatter does.
func TestFormat(t *testing.T) {
	f := func(t *testing.T, pattern, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, format(pattern, "a", "b", "'c'"), "%q", pattern)
	}

	f(t, "", "")
	f(t, "{1} {0}", "b a")
	f(t, "{0} ├{2}: {1}┤", "a ├'c': b┤")
	f(t, "{1} 'at' {0}", "b 'at' a")
	f(t, "{1} 'à' {0}", "b 'à' a")
	// Two apostrophes stand for one, and one before a brace quotes.
	f(t, "it''s {0}", "it's a")
	f(t, "'{0}' {0}", "{0} a")
	f(t, "'{0}''s' {0}", "{0}'s a")
	f(t, "'}' {0}", "} a")
	f(t, "{3} {0", "{3} {0")
	f(t, "{", "{")
	f(t, "'", "'")
}

// TestBestPatternReuse ensures that a [Generator] doesn't carry the J
// of one skeleton over to the next.
func TestBestPatternReuse(t *testing.T) {
	g := Generator[testLocale]{Locale: testLocale{
		{"Hm", "HH:mm"},
		{"hm", "h:mm a"},
	}}
	test.RequireEqual(t, "hh:mm", g.BestPattern("Jm", 'h'))
	test.RequireEqual(t, "HH:mm", g.BestPattern("Hm", 'h'))
}

// testLocale is a pattern map of skeletons and their patterns.
type testLocale [][2]string

func (l testLocale) Skeleton(i int) *Skeleton {
	if i >= len(l) {
		return nil
	}
	s := Parse(l[i][0])
	return &s
}

func (l testLocale) Pattern(i int) (string, bool) { return l[i][1], true }
func (testLocale) DateTime(int) string            { return "{1} {0}" }
func (testLocale) AppendItem(int) string          { return "{0} ├{2}: {1}┤" }
func (testLocale) FieldName(int) string           { return "" }
func (testLocale) Decimal() string                { return "." }
