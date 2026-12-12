// Package translit transforms text by the [transforms] of [CLDR 49], such as
// those from Greek to Latin and from Latin to ASCII, as ICU's Transliterator
// does:
//
//	t, err := translit.New("Any-Latin; Latin-ASCII; Lower")
//	if err != nil {
//		// ...
//	}
//	t.Apply("Αθήνα, Москва, 東京") // athena, moskva, dong jing
//
// [New] takes the IDs of ICU, such as Greek-Latin, el-Latin, Any-Latin/BGN
// and [:Greek:] Any-Upper, and [Compile] takes rules, which may use those
// IDs. [IDs] lists the IDs.
//
// translit lacks the IDs Any-Name, Name-Any, Any-FCD and Any-FCC of ICU,
// and doesn't break text into words, as ICU does with dictionaries for
// Thai-Latin and the other transforms of scripts without spaces. Its Unicode
// properties are those of Unicode 18.
//
// The package takes about 1.2 MB of a binary, a third of it the compiled
// rules of CLDR, which it inflates for a transform when first used.
//
// [transforms]: https://www.unicode.org/reports/tr35/tr35-general.html#Transforms
// [CLDR 49]: https://cldr.unicode.org/downloads/cldr-49
package translit
