// Package keyboard provides the [keyboard layouts] of [CLDR 49] and types
// text with them:
//
//	kb, _ := keyboard.New(locale.MustParse("fr"))
//	in := kb.NewInput("")
//	in.Press("mark-caret") // The dead key ^.
//	in.Press("e")
//	in.String() // ê
//
// A [Keyboard] has layers of keys for touch screens and hardware forms, such as [ISO].
// [Keyboard.KeyAt] maps scan codes to keys. An [Input] takes keys by their IDs
// in CLDR and runs the transforms of the keyboard after each one.
//
// [New] decodes a keyboard on first use. The package takes about 270 KB of a binary,
// 80 KB of which are the hieroglyphs of egy-Egyp-t-k0-qwerty.
//
// [keyboard layouts]: https://www.unicode.org/reports/tr35/tr35-keyboards.html
// [CLDR 49]: https://cldr.unicode.org/downloads/cldr-49
package keyboard
