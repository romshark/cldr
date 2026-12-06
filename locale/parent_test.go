package locale

import (
	"encoding/binary"
	"strings"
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

// unpackID returns the languageID that packID packs into k.
func unpackID(k uint64) languageID {
	unpack := func(shift, n int, letter byte) string {
		var b []byte
		for i := range n {
			if c := byte(k >> (shift + 5*(n-1-i)) & 31); c != 0 {
				b = append(b, letter-1+c)
			}
		}
		return string(b)
	}
	id := languageID{
		language: unpack(35, 3, 'a'),
		script:   unpack(15, 4, 'a'),
		region:   unpack(0, 3, 'A'),
	}
	if id.script != "" {
		id.script = strings.ToUpper(id.script[:1]) + id.script[1:]
	}
	if len(id.region) == 3 {
		// The last 5 bits of the digits 0 to 9 are 16 to 25.
		id.region = unpack(0, 3, '0'-15)
	}
	return id
}

// TestParentLocales ensures that the parent locales are canonical, lead to Root,
// and that the keys of children unpack into locales of which parents
// holds the parents.
func TestParentLocales(t *testing.T) {
	test.RequireEqual(t, children.Len(), len(parents))
	for i := range children.Len() {
		k := binary.LittleEndian.Uint64([]byte(children.Key(i)))
		id, parent := unpackID(k), parentIDs[parents[i]]
		pk, ok := packID(id)
		test.RequireTrue(t, ok && pk == k, "%#x: %s", k, Tag{id: id})
		test.RequireEqual(t, Tag{id: parent}, Tag{id: id}.Parent())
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
