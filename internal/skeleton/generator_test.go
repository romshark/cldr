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
