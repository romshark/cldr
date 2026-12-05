package locale

import (
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestParent ensures that Parent follows the parent locales of CLDR down to Root.
func TestParent(t *testing.T) {
	// f checks the parents of tag, which end at Root.
	f := func(t *testing.T, tag string, parents ...string) {
		t.Helper()
		p := MustParse(tag)
		for _, expect := range parents {
			p = p.Parent()
			test.RequireEqual(t, expect, p.String(), "parent of %s", tag)
		}
		test.RequireEqual(t, Root, p, "%s", tag)
	}

	// The parents that CLDR lists.
	f(t, "en-IN", "en-001", "en", "und")
	f(t, "en-DE", "en-150", "en-001", "en", "und")
	f(t, "es-MX", "es-419", "es", "und")
	f(t, "pt-AO", "pt-PT", "pt", "und")
	f(t, "zh-Hant-MO", "zh-Hant-HK", "zh-Hant", "und")
	f(t, "hi-Latn", "en-IN", "en-001", "en", "und")
	f(t, "nb", "no", "und")

	// The rule nonlikelyScript, for scripts that CLDR doesn't list.
	f(t, "ru-Latn", "und")
	f(t, "en-Cyrl", "und")
	f(t, "sr-Latn-RS", "sr-Latn", "und")
	// afa, the Afro-Asiatic languages, has no likely subtags.
	f(t, "afa-Latn", "und")
	f(t, "und-Latn", "und")

	// Truncation.
	f(t, "sr-Cyrl-RS", "sr-Cyrl", "sr", "und")
	f(t, "en-Latn-US", "en-Latn", "en", "und")
	f(t, "zh-TW", "zh", "und")
	f(t, "zh-Hans-CN", "zh-Hans", "zh", "und")
	f(t, "ca-ES-valencia", "ca-ES", "ca", "und")
	f(t, "sl-1994-biske-rozaj", "sl-1994-biske", "sl-1994", "sl", "und")
	f(t, "und-US", "und")
	f(t, "afa", "und")

	// The extensions and private use subtags remain, except in Root.
	f(t, "de-CH-u-co-phonebk", "de-u-co-phonebk", "und-u-co-phonebk", "und")
	f(t, "en_US_POSIX", "en-u-va-posix", "und-u-va-posix", "und")
	f(t, "en-IN-x-foo", "en-001-x-foo", "en-x-foo", "und-x-foo", "und")
	f(t, "i-enochian", "und")

	// Root is its own parent.
	test.RequireEqual(t, Root, Root.Parent())
}

// TestParentLocales ensures that the parent locales are canonical, lead to Root,
// and pack into distinct keys of parents.
func TestParentLocales(t *testing.T) {
	test.RequireEqual(t, len(parentLocales), len(parents))
	for id, parent := range parentLocales {
		for _, tag := range [...]Tag{{id: id}, {id: parent}} {
			test.RequireEqual(t, tag, MustParse(tag.String()), "%s", tag)
		}
		// Genlocale fails on parent locales in a cycle.
		p, n := Tag{id: id}.Parent(), 1
		for ; p != Root && n < 10; n++ {
			p = p.Parent()
		}
		test.RequireEqual(t, Root, p, "%d parents of %s", n, Tag{id: id})
	}
}

// TestParentAllocs ensures that Parent doesn't allocate.
func TestParentAllocs(t *testing.T) {
	for _, s := range [...]string{
		"en-IN", "sr-Latn", "sr-Cyrl", "sl-1994-biske-rozaj", "de-CH-u-co-phonebk", "und",
	} {
		tag := MustParse(s)
		allocs := testing.AllocsPerRun(100, func() { _ = tag.Parent() })
		test.RequireEqual(t, 0.0, allocs, "%s", s)
	}
}

// BenchmarkParent measures Tag.Parent.
func BenchmarkParent(b *testing.B) {
	for _, s := range [...]string{"en-IN", "sr-Latn", "sr-Cyrl", "de-CH-u-co-phonebk"} {
		tag := MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = tag.Parent()
			}
		})
	}
}
