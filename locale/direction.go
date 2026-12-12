package locale

import "strconv"

// Direction is the direction in which a script is written.
type Direction uint8

const (
	LeftToRight Direction = iota
	RightToLeft
)

// String returns ltr or rtl, the values of the HTML attribute dir.
func (d Direction) String() string {
	switch d {
	case LeftToRight:
		return "ltr"
	case RightToLeft:
		return "rtl"
	}
	return "Direction(" + strconv.Itoa(int(d)) + ")"
}

// Direction returns the direction of the script of t,
// which [Tag.Maximize] supplies if t has none:
//
//	locale.MustParse("ar").Direction()      // RightToLeft
//	locale.MustParse("pa").Direction()      // LeftToRight, as pa-Guru-IN
//	locale.MustParse("pa-PK").Direction()   // RightToLeft, as pa-Arab-PK
//	locale.MustParse("az-Arab").Direction() // RightToLeft
//
// A tag without a likely script, such as qaa (the first language code for private use),
// is LeftToRight, as in ICU.
func (t Tag) Direction() Direction {
	l := t.lsr
	if s := l & scriptMask; s == 0 || s == zzzzScript {
		l, _ = l.maximize()
	}
	if e, ok := scriptEntry(l); ok && e&rightToLeft != 0 {
		return RightToLeft
	}
	return LeftToRight
}
