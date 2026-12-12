package ordinal

import (
	"errors"
	"fmt"

	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

//go:generate go run ../internal/cmd/genordinal

// Format formats integers as ordinals in a locale, such as 1st.
// The zero value is the format of [locale.Root].
type Format struct {
	num     number.Format
	ordinal func(plural.Operands) string
	set     uint16 // Index in [ruleSets]. The default of root is 0, for the zero Format.
}

// Integer is a constraint that permits any integer type.
type Integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}

// ruleSet holds n rules from [rules][first]. If negative, the first is that of
// negative numbers. Each other rule applies from its base value up to the next.
type ruleSet struct {
	first, n uint16
	negative bool
}

// rule writes prefix, the number, infix, the text in [plurals] for the ordinal
// plural category of the number, and suffix.
type rule struct {
	prefix, infix, suffix string
	base                  uint8
	sub                   uint8
	plural                uint8 // Index in [plurals], 0 for none.
}

// How rules write the number, with the substitutions of ICU.
const (
	subNone     = iota
	subSelf     // >>, the absolute value by the same rule set.
	subGroups3  // #,##0
	subGroups32 // #,##,##0
)

type setName struct {
	name string
	set  uint16
}

// localeData holds the n rule sets of a locale from [setNames][first],
// the default first.
type localeData struct{ first, n uint16 }

var errUnknown = errors.New("unknown rule set")

// New returns the format of tag with its default rule set, %digits-ordinal:
//
//	ordinal.New(locale.MustParse("en")).Format(22) // 22nd
func New(tag locale.Tag) Format {
	return newFormat(tag, setNames[locales[lookup(tag)].first].set)
}

// NewRuleSet is like [New] with the named rule set, such as %digits-ordinal-feminine:
//
//	f, _ := ordinal.NewRuleSet(locale.MustParse("fr"), "%digits-ordinal-feminine")
//	f.Format(1) // 1re
//
// It fails if the locale lacks the rule set. ICU messages fall back to the default.
func NewRuleSet(tag locale.Tag, name string) (Format, error) {
	if set, ok := findSet(tag, name); ok {
		return newFormat(tag, set), nil
	}
	return Format{}, fmt.Errorf("ordinal: %w %q in %s", errUnknown, name, tag)
}

// HasRuleSet reports whether [NewRuleSet] accepts name for tag:
//
//	ordinal.HasRuleSet(locale.MustParse("fr"), "%digits-ordinal-feminine") // true
//	ordinal.HasRuleSet(locale.MustParse("en"), "%digits-ordinal-feminine") // false
func HasRuleSet(tag locale.Tag, name string) bool {
	_, ok := findSet(tag, name)
	return ok
}

func findSet(tag locale.Tag, name string) (uint16, bool) {
	l := locales[lookup(tag)]
	for _, s := range setNames[l.first : l.first+l.n] {
		if s.name == name {
			return s.set, true
		}
	}
	return 0, false
}

func newFormat(tag locale.Tag, set uint16) Format {
	_, ordinal := plural.LocaleFuncs(tag)
	return Format{num: number.Decimal(tag), ordinal: ordinal, set: set}
}

// lookup returns the index in [locales] of tag or its nearest parent there.
func lookup(tag locale.Tag) uint16 {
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
			return localesByID[i]
		}
		tag = tag.Parent()
	}
}

// Append is like [Format.Format], but appends to dst and returns the extended buffer.
func (f Format) Append[T Integer](dst []byte, x T) []byte {
	if x < 0 {
		return f.AppendInt(dst, int64(x))
	}
	return f.AppendUint(dst, uint64(x))
}

// AppendInt is like [Format.FormatInt],
// but appends to dst and returns the extended buffer.
func (f Format) AppendInt(dst []byte, x int64) []byte {
	u := uint64(x)
	if x < 0 {
		u = -u
	}
	return f.append(dst, u, x < 0)
}

// AppendUint is like [Format.FormatUint],
// but appends to dst and returns the extended buffer.
func (f Format) AppendUint(dst []byte, x uint64) []byte {
	return f.append(dst, x, false)
}

// Format returns x as an ordinal in format f.
//
// Use [Format.Append] to append to a buffer instead.
func (f Format) Format[T Integer](x T) string {
	var buf [64]byte
	return string(f.Append(buf[:0], x))
}

// FormatInt returns x as an ordinal in format f.
//
// Use [Format.AppendInt] to append to a buffer instead.
func (f Format) FormatInt(x int64) string {
	var buf [64]byte
	return string(f.AppendInt(buf[:0], x))
}

// FormatUint returns x as an ordinal in format f.
//
// Use [Format.AppendUint] to append to a buffer instead.
func (f Format) FormatUint(x uint64) string {
	var buf [64]byte
	return string(f.AppendUint(buf[:0], x))
}

// append appends x, negative if neg, by the rule set of f.
func (f Format) append(dst []byte, x uint64, neg bool) []byte {
	s := &ruleSets[f.set]
	rs := rules[s.first : s.first+s.n]
	if s.negative {
		if neg {
			r := &rs[0]
			dst = append(dst, r.prefix...)
			if r.sub == subSelf {
				dst = f.append(dst, x, false)
			} else {
				dst = f.appendNumber(dst, x, r)
			}
			return append(dst, r.suffix...)
		}
		rs = rs[1:]
	}
	// As in ICU, rule sets without a negative rule write the absolute value.
	i := len(rs) - 1
	for uint64(rs[i].base) > x {
		i--
	}
	r := &rs[i]
	dst = append(dst, r.prefix...)
	if r.sub != subNone {
		dst = f.appendNumber(dst, x, r)
	}
	return append(dst, r.suffix...)
}

// appendNumber appends x, then the infix and plural text of r. As in ICU, the pattern
// of r sets the grouping, with no minimum of grouping digits.
func (f Format) appendNumber(dst []byte, x uint64, r *rule) []byte {
	secondary := 3
	if r.sub == subGroups32 {
		secondary = 2
	}
	dst, o := f.num.WithGrouping(3, secondary, 1).AppendUint(dst, x)
	dst = append(dst, r.infix...)
	if r.plural == 0 {
		return dst
	}
	i := 5
	if f.ordinal != nil {
		switch f.ordinal(o) {
		case plural.Zero:
			i = 0
		case plural.One:
			i = 1
		case plural.Two:
			i = 2
		case plural.Few:
			i = 3
		case plural.Many:
			i = 4
		}
	}
	return append(dst, plurals[r.plural][i]...)
}
