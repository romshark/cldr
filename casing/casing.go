// Package casing selects how other packages capitalize what they write
// by where it goes, following the [capitalization contexts] of CLDR.
//
// Locales write words as in running text, such as français and juin in French.
// The formats of [display], [datetime], [spellout] and [reltime] take a Context
// that capitalizes them for a menu or the start of a sentence:
//
//	fr := locale.MustParse("fr")
//	display.Self(fr)                         // français
//	display.In(fr).For(casing.Menu).Name(fr) // Français
//
// As in ICU, a context capitalizes only the first letter of text that starts
// with a lowercase one, and leaves the rest as it is, such as La Paz.
//
// [capitalization contexts]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
// [display]: https://pkg.go.dev/github.com/romshark/cldr/display
// [datetime]: https://pkg.go.dev/github.com/romshark/cldr/datetime
// [spellout]: https://pkg.go.dev/github.com/romshark/cldr/spellout
// [reltime]: https://pkg.go.dev/github.com/romshark/cldr/reltime
package casing

// Context is where text goes, which decides whether its first letter is capitalized.
type Context uint8

const (
	// MidSentence leaves text as locales write it in running text,
	// such as français in Je parle français.
	MidSentence Context = iota
	// SentenceStart capitalizes text in every locale, as at the start of a sentence.
	SentenceStart
	// Menu capitalizes text where a locale capitalizes it in menus and lists,
	// such as Français in a language picker in fr, but not polski in pl.
	Menu
	// StandAlone capitalizes text where a locale capitalizes it on its own,
	// such as the month Juin as the title of a calendar in fr.
	StandAlone
)
