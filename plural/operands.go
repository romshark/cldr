package plural

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// Operands are the [plural operands] of a source number N, which plural rules test.
// A source number is a decimal number as written: 1 and 1.0 are different
// source numbers with different operands. The rules also test the absolute value
// n of N, which is I plus F divided by 10 to the power of V.
// A compact decimal exponent C shifts the decimal point of N to the right
// before the other operands are taken, so 1.2c6 has I 1200000 and C 6.
// In scientific notation, C is the exponent, negative for 1.2E-3.
// A non-negative integer x has the operands Operands{I: x}.
// [ParseOperands] returns the operands of a source number with fraction digits.
//
// [plural operands]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Operands
type Operands struct {
	I uint64 // Integer digits of N.
	V int    // Number of visible fraction digits of N, with trailing zeros.
	F uint64 // Visible fraction digits of N, with trailing zeros.
	T uint64 // Visible fraction digits of N, without trailing zeros.
	C int    // Compact decimal exponent of N, such as 6 of 1.2c6.
}

var (
	errSyntax = errors.New("invalid syntax")
	errRange  = errors.New("out of range")
)

// ParseOperands returns the operands of the source number s:
//
//	ParseOperands("1")     // Operands{I: 1}
//	ParseOperands("-1.50") // Operands{I: 1, V: 2, F: 50, T: 5}
//	ParseOperands("1.2c6") // Operands{I: 1200000, C: 6}
//
// As in the samples of the [CLDR plural rules syntax], a suffix c or e followed
// by digits is the compact decimal exponent: 1.2c6 is 1200000 written as 1.2M.
// The integer digits and the visible fraction digits must each fit in a uint64.
//
// To avoid allocating the error, use [OperandsOf].
//
// [CLDR plural rules syntax]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Plural_rules_syntax
func ParseOperands(s string) (Operands, error) {
	o, err := OperandsOf(s)
	if !err.IsZero() {
		return Operands{}, err
	}
	return o, nil
}

// OperandsOf is like [ParseOperands], but doesn't allocate the error.
// It returns the zero [ParseError] if s is a valid source number:
//
//	o, err := plural.OperandsOf(s)
//	if !err.IsZero() {
//		fmt.Println(err) // plural: parsing "1.": invalid syntax
//	}
//
// Don't return it as an error without checking [ParseError.IsZero],
// since its zero value isn't nil:
//
//	func parse(s string) (plural.Operands, error) {
//		return plural.OperandsOf(s) // Wrong: never nil, even if s is valid.
//	}
func OperandsOf(s string) (Operands, ParseError) {
	o, err := parseOperands(s)
	if err != nil {
		return Operands{}, ParseError{input: s, err: err}
	}
	return o, ParseError{}
}

// ParseError tells why [OperandsOf] rejects a string.
// Zero value means that the string is a valid source number.
type ParseError struct {
	input string
	// err is errSyntax or errRange.
	err error
}

// IsZero reports whether e is zero, which means that the string is valid.
func (e ParseError) IsZero() bool { return e.err == nil }

// Error constructs and returns the message of e.
func (e ParseError) Error() string {
	if e.IsZero() {
		return "plural: valid"
	}
	return fmt.Sprintf("plural: parsing %q: %v", e.input, e.err)
}

// Unwrap returns the reason of e: invalid syntax or out of range.
func (e ParseError) Unwrap() error { return e.err }

func parseOperands(s string) (o Operands, err error) {
	number := strings.TrimPrefix(s, "-")
	if i := strings.IndexAny(number, "ce"); i >= 0 {
		exponent := number[i+1:]
		if exponent == "" {
			return o, errSyntax
		}
		e, err := appendDigits(0, exponent)
		if err != nil {
			return o, err
		}
		if e > math.MaxInt {
			return o, errRange
		}
		o.C, number = int(e), number[:i]
	}

	integer, fraction, hasDot := strings.Cut(number, ".")
	if integer == "" || hasDot && fraction == "" {
		return o, errSyntax
	}
	// The exponent moves the decimal point to the right.
	shift := min(o.C, len(fraction))
	if o.I, err = appendDigits(0, integer); err != nil {
		return o, err
	}
	if o.I, err = appendDigits(o.I, fraction[:shift]); err != nil {
		return o, err
	}
	if o.I != 0 {
		for range o.C - shift {
			if o.I > math.MaxUint64/10 {
				return o, errRange
			}
			o.I *= 10
		}
	}

	fraction = fraction[shift:]
	o.V = len(fraction)
	if o.F, err = appendDigits(0, fraction); err != nil {
		return o, err
	}
	// Trimming zeros from valid digits leaves valid digits.
	o.T, _ = appendDigits(0, strings.TrimRight(fraction, "0"))
	return o, nil
}

// appendDigits returns n followed by the decimal digits.
func appendDigits(n uint64, digits string) (uint64, error) {
	for i := range len(digits) {
		d := uint64(digits[i] - '0')
		if d > 9 {
			return 0, errSyntax
		}
		if n > (math.MaxUint64-d)/10 {
			return 0, errRange
		}
		n = n*10 + d
	}
	return n, nil
}
