package quote

import (
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

//go:generate go run ../internal/cmd/genquote

// Marks holds the quotation marks of a locale.
type Marks struct {
	// Start and End enclose a quotation, such as „ and “ in de.
	Start, End string
	// AltStart and AltEnd enclose quotations within quotations, such as ‚ and ‘ in de.
	AltStart, AltEnd string
}

// MarksOf returns the quotation marks of tag:
//
//	quote.MarksOf(locale.MustParse("en")) // “ ” ‘ ’
//	quote.MarksOf(locale.MustParse("de")) // „ “ ‚ ‘
//	quote.MarksOf(locale.MustParse("fr")) // « » « »
//
// Tags without marks of their own inherit those of their [locale.Tag.Parent],
// so zh-TW has the marks of zh, “ ”, not those of zh-Hant, 「 」.
func MarksOf(tag locale.Tag) Marks { return marks[lookup(tag)] }

// lookup returns the index of the marks of tag in [marks].
func lookup(tag locale.Tag) uint8 {
	for {
		var buf [64]byte
		key, _ := tag.AppendText(buf[:0])
		// Drop the extensions and private use, which start with a singleton.
		for i := 0; i+2 < len(key); i++ {
			if key[i] == '-' && key[i+2] == '-' {
				key = key[:i]
				break
			}
		}
		if i, ok := phash.Find(&localeIDs, key); ok {
			return marksByID[i]
		}
		tag = tag.Parent()
	}
}

// Quote returns s between m.Start and m.End:
//
//	quote.MarksOf(locale.MustParse("de")).Quote("Hallo") // „Hallo“
//
// It leaves s as is, so quotations within s need [Marks.Alternate].
//
// Use [Marks.Append] to append to a buffer instead.
func (m Marks) Quote(s string) string { return m.Start + s + m.End }

// Append is like [Marks.Quote], but appends to dst and returns the extended buffer.
func (m Marks) Append(dst []byte, s string) []byte {
	dst = append(dst, m.Start...)
	dst = append(dst, s...)
	return append(dst, m.End...)
}

// Alternate returns m with its main and alternate marks swapped,
// for quotations within quotations:
//
//	m := quote.MarksOf(locale.MustParse("en"))
//	m.Quote("She said " + m.Alternate().Quote("hi")) // “She said ‘hi’”
func (m Marks) Alternate() Marks {
	return Marks{Start: m.AltStart, End: m.AltEnd, AltStart: m.Start, AltEnd: m.End}
}
