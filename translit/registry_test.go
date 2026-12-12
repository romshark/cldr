package translit

import (
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestLookup ensures that lookup finds each ID in any case, and no other.
func TestLookup(t *testing.T) {
	for e := range entry(len(registryEnds)) {
		id := e.id()
		for _, s := range [...]string{id, strings.ToLower(id), strings.ToUpper(id)} {
			got, ok := lookup(s)
			test.RequireTrue(t, ok, "%q", s)
			test.RequireEqual(t, e, got, "%q", s)
		}
	}
	for _, s := range [...]string{"", "Latin-Nope", "Latın-Greek", "\xff"} {
		_, ok := lookup(s)
		test.RequireFalse(t, ok, "%q", s)
	}
	test.RequireEqual(t,
		0.0,
		testing.AllocsPerRun(10, func() { _, _ = lookup("LATIN-GREEK") }),
	)
}
