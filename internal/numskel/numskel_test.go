package numskel

import (
	"fmt"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestParse ensures that Parse reads every kind of stem and option
// as ICU 79 does, as its normalized skeletons show.
func TestParse(t *testing.T) {
	for _, c := range [...]struct {
		s   string
		set func(*Skeleton)
	}{
		{"", func(*Skeleton) {}},
		{"notation-simple", func(sk *Skeleton) { sk.MinExponentDigits = 1 }},
		{"compact-short", func(sk *Skeleton) {
			sk.Notation, sk.MinExponentDigits = CompactShort, 1
		}},
		{"K", func(sk *Skeleton) { sk.Notation, sk.MinExponentDigits = CompactShort, 1 }},
		{"KK", func(sk *Skeleton) { sk.Notation, sk.MinExponentDigits = CompactLong, 1 }},
		{"scientific/+ee/sign-always", func(sk *Skeleton) {
			sk.Notation, sk.MinExponentDigits, sk.ExponentSign = Scientific, 2, SignAlways
		}},
		{"engineering/*e", func(sk *Skeleton) {
			sk.Notation, sk.MinExponentDigits = Engineering, 1
		}},
		{"E+?0", func(sk *Skeleton) {
			sk.Notation, sk.MinExponentDigits = Scientific, 1
			sk.ExponentSign = SignExceptZero
		}},
		{"EE+!000", func(sk *Skeleton) {
			sk.Notation, sk.MinExponentDigits = Engineering, 3
			sk.ExponentSign = SignAlways
		}},

		{"base-unit", func(sk *Skeleton) { sk.Unit = BaseUnit }},
		{"percent", func(sk *Skeleton) { sk.Unit = Percent }},
		{"%", func(sk *Skeleton) { sk.Unit = Percent }},
		{"%x100", func(sk *Skeleton) { sk.Unit, sk.Scale = Percent, "100" }},
		{"permille", func(sk *Skeleton) { sk.Unit = Permille }},
		{"unit/percent", func(sk *Skeleton) {
			sk.Unit, sk.MeasureUnit, sk.Identifier = Percent, "percent", true
		}},
		{"measure-unit/concentr-permille", func(sk *Skeleton) {
			sk.Unit, sk.MeasureUnit = Permille, "concentr-permille"
		}},
		{
			"measure-unit/length-meter per-measure-unit/duration-second",
			func(sk *Skeleton) {
				sk.Unit, sk.MeasureUnit = MeasureUnit, "length-meter"
				sk.PerUnit = "duration-second"
			},
		},
		{"measure-unit/concentr-percent", func(sk *Skeleton) {
			sk.Unit, sk.MeasureUnit = Percent, "concentr-percent"
		}},
		{"unit/permille", func(sk *Skeleton) {
			sk.Unit, sk.MeasureUnit, sk.Identifier = Permille, "permille", true
		}},
		{"unit/meter-per-second", func(sk *Skeleton) {
			sk.Unit, sk.MeasureUnit, sk.Identifier = MeasureUnit, "meter-per-second", true
		}},
		// ICU takes any code of 3 letters or digits.
		{"currency/eur", func(sk *Skeleton) { sk.Unit, sk.Currency = Currency, "eur" }},
		{"currency/E1R", func(sk *Skeleton) { sk.Unit, sk.Currency = Currency, "E1R" }},

		{"precision-integer", func(sk *Skeleton) { sk.Precision.Type = Fraction }},
		{"precision-unlimited", func(sk *Skeleton) { sk.Precision.Type = Unlimited }},
		{"precision-currency-cash/w", func(sk *Skeleton) {
			sk.Precision = Precision{Type: CurrencyCash, HideIfWhole: true}
		}},
		{".", func(sk *Skeleton) { sk.Precision.Type = Fraction }},
		{".00##", func(sk *Skeleton) {
			sk.Precision = Precision{Type: Fraction, MinFrac: 2, MaxFrac: 4}
		}},
		{".0*", func(sk *Skeleton) {
			sk.Precision = Precision{Type: Fraction, MinFrac: 1, MaxFrac: -1}
		}},
		{".*", func(sk *Skeleton) { sk.Precision.Type = Unlimited }},
		{"@@#", func(sk *Skeleton) {
			sk.Precision = Precision{Type: Significant, MinSig: 2, MaxSig: 3}
		}},
		{"@+", func(sk *Skeleton) {
			sk.Precision = Precision{Type: Significant, MinSig: 1, MaxSig: -1}
		}},
		{"@@/w", func(sk *Skeleton) {
			sk.Precision = Precision{
				Type: Significant, MinSig: 2, MaxSig: 2, HideIfWhole: true,
			}
		}},
		{".00/@@@*", func(sk *Skeleton) {
			sk.Precision = Precision{
				Type: FractionSignificant, MinFrac: 2, MaxFrac: 2, MinSig: 1, MaxSig: 3,
				Relaxed: true, Retain: true,
			}
		}},
		{".00/@#/w", func(sk *Skeleton) {
			sk.Precision = Precision{
				Type: FractionSignificant, MinFrac: 2, MaxFrac: 2, MinSig: 1, MaxSig: 2,
				Retain: true, HideIfWhole: true,
			}
		}},
		{".00/@@#r", func(sk *Skeleton) {
			sk.Precision = Precision{
				Type: FractionSignificant, MinFrac: 2, MaxFrac: 2, MinSig: 2, MaxSig: 3,
				Relaxed: true,
			}
		}},
		{".00/@@r/w", func(sk *Skeleton) {
			sk.Precision = Precision{
				Type: FractionSignificant, MinFrac: 2, MaxFrac: 2, MinSig: 2, MaxSig: 2,
				Relaxed: true, HideIfWhole: true,
			}
		}},
		{".00/@##s", func(sk *Skeleton) {
			sk.Precision = Precision{
				Type: FractionSignificant, MinFrac: 2, MaxFrac: 2, MinSig: 1, MaxSig: 3,
			}
		}},
		{"precision-integer/@##", func(sk *Skeleton) {
			sk.Precision = Precision{
				Type: FractionSignificant, MinSig: 1, MaxSig: 3, Retain: true,
			}
		}},
		{"precision-increment/0.5/w", func(sk *Skeleton) {
			sk.Precision = Precision{
				Type: Increment, IncrementMantissa: 5, IncrementMagnitude: -1,
				HideIfWhole: true,
			}
		}},

		{"rounding-mode-floor", func(sk *Skeleton) { sk.RoundingMode = Floor }},
		{"rounding-mode-half-odd", func(sk *Skeleton) { sk.RoundingMode = HalfOdd }},
		{"integer-width/##0", func(sk *Skeleton) { sk.MinInt, sk.MaxInt = 1, 3 }},
		{"integer-width/*00", func(sk *Skeleton) { sk.MinInt, sk.MaxInt = 2, -1 }},
		{"integer-width/+", func(sk *Skeleton) { sk.MinInt, sk.MaxInt = 0, -1 }},
		{"integer-width/##", func(sk *Skeleton) { sk.MinInt, sk.MaxInt = 0, 2 }},
		{"integer-width-trunc", func(sk *Skeleton) { sk.MinInt, sk.MaxInt = 0, 0 }},
		{"000", func(sk *Skeleton) { sk.MinInt = 3 }},
		{"scale/0.5", func(sk *Skeleton) { sk.Scale = "0.5" }},
		{"scale/-1E-3", func(sk *Skeleton) { sk.Scale = "-1E-3" }},
		{"group-thousands", func(sk *Skeleton) { sk.Grouping = GroupThousands }},
		{",?", func(sk *Skeleton) { sk.Grouping = GroupMin2 }},
		{"latin", func(sk *Skeleton) { sk.NumberingSystem = "latn" }},
		{"numbering-system/arab", func(sk *Skeleton) { sk.NumberingSystem = "arab" }},
		{"unit-width-iso-code", func(sk *Skeleton) { sk.UnitWidth = WidthISOCode }},
		{"sign-accounting-negative", func(sk *Skeleton) {
			sk.SignDisplay = SignAccountingNegative
		}},
		{"()!", func(sk *Skeleton) { sk.SignDisplay = SignAccountingAlways }},
		{"+-", func(sk *Skeleton) { sk.SignDisplay = SignNegative }},
		{"decimal-always", func(sk *Skeleton) { sk.DecimalAlways = true }},
		{"usage/road", func(sk *Skeleton) { sk.Usage = "road" }},

		// Pattern_White_Space separates tokens.
		{"  compact-short\t\u200epercent  ", func(sk *Skeleton) {
			sk.Notation, sk.MinExponentDigits, sk.Unit = CompactShort, 1, Percent
		}},
		{"currency/USD .00 rounding-mode-up", func(sk *Skeleton) {
			sk.Unit, sk.Currency = Currency, "USD"
			sk.Precision = Precision{Type: Fraction, MinFrac: 2, MaxFrac: 2}
			sk.RoundingMode = Up
		}},
	} {
		expect := Skeleton{
			MinInt: 1, MaxInt: -1, Grouping: GroupDefault, RoundingMode: HalfEven,
		}
		c.set(&expect)
		actual, err := Parse(c.s)
		test.RequireNoErr(t, err, "%q", c.s)
		test.RequireEqual(t, expect, actual, "%q", c.s)
	}
}

// TestParseIncrement ensures that Parse reads the increments of
// precision-increment as ICU 79 does: the characters after the point set
// the magnitude, and the sign doesn't matter.
func TestParseIncrement(t *testing.T) {
	for _, c := range [...]struct {
		s         string
		mantissa  uint64
		magnitude int
	}{
		{"1", 1, 0},
		{"50", 5, 1},
		{"0.50", 50, -2},
		{"0.0050", 50, -4},
		{".5", 5, -1},
		{"5.", 5, 0},
		{"-0.5", 5, -1},
		{"+5", 5, 0},
		{"5E1", 5, 1},
		{"500E-2", 5, 0},
		{"5.0E1", 50000, -3},
		{"1.25E-1", 12500, -5},
		{"2.50E3", 25000000, -4},
		// The digits below the magnitude drop.
		{"155.5E-5", 15, -4},
		{"1234567890123456789", 1234567890123456789, 0},
	} {
		sk, err := Parse("precision-increment/" + c.s)
		test.RequireNoErr(t, err, "%q", c.s)
		expect := Precision{
			Type:              Increment,
			IncrementMantissa: c.mantissa, IncrementMagnitude: c.magnitude,
		}
		test.RequireEqual(t, expect, sk.Precision, "%q", c.s)
	}
}

// TestParseErr ensures that Parse rejects the skeletons that ICU 79 rejects,
// with ErrRange for the numbers that ICU then fails to format.
func TestParseErr(t *testing.T) {
	for _, s := range [...]string{
		"compact-short compact-long", "compact-short/x", "compact-short/",
		"/compact-short", "compact-short //", "KKK", "notation", "Compact-short",
		"scientific/", "scientific//+ee", "scientific/x", "scientific/*ex", "E", "EE",
		"E+", "E+!", "E+-0", "E0x",
		// Options that a stem sets twice.
		".00 @@", "@@ .00", "@@ precision-integer", "compact-short E0",
		"integer-width-trunc 000", "000 integer-width-trunc", "scale/2 %x100",
		"percent %x100", "rounding-mode-up rounding-mode-down", "percent unit/meter",
		".0#0", ".00/@@#", ".00/@@*r", ".00/@@@x", ".00/@@#/w", ".00/w/w",
		"@#@", "@@/@@", "@/x", "precision-unlimited/@@",
		"precision-increment", "precision-increment/", "precision-increment/x",
		"precision-increment/1.2.3", "precision-increment/0.5/@@",
		"integer-width", "integer-width/", "integer-width/0#", "integer-width/*#0",
		"integer-width-trunc/0", "0#",
		"scale", "scale/", "scale/E3", "scale/1E", "scale/x", "scale/1.2.3",
		"%x100 percent", "%x100 scale/2", "percent percent", "percent permille",
		"currency/EUR percent", "currency/EU", "currency/EURO", "currency/€UR",
		"measure-unit/meter", "unit/meter currency/EUR", "unit/m€", "usage/r€",
		"currency/EUR per-measure-unit/duration-second", "usage/road usage/default",
		"numbering-system/", "numbering-system/arab latin", "numbering-system/ar€b",
		"latin latin", "group-off group-min2", "sign-always sign-never",
		"decimal-always decimal-auto", "unit-width-narrow unit-width-short",
		",=", "+=", "()=",
	} {
		_, err := Parse(s)
		test.RequireErrIs(t, ErrSyntax, err, "%q", s)
	}

	zeros := strings.Repeat("0", maxDigits+1)
	for _, s := range [...]string{
		"precision-increment/0", "precision-increment/0.0", "scientific/+",
		"." + zeros, "." + zeros[1:] + "#", strings.Repeat("@", maxDigits+1),
		".0/" + strings.Repeat("@", maxDigits+1) + "*",
		".0/@" + strings.Repeat("#", maxDigits) + "r",
		".0/@" + strings.Repeat("#", maxDigits),
		"E" + zeros, zeros, "precision-increment/5.5E-5",
		"integer-width/*" + zeros, "scientific/*" + strings.Repeat("e", maxDigits+1),
		// ICU formats 0 by these increments.
		"precision-increment/12345678901234567890123", "precision-increment/1E1000",
	} {
		_, err := Parse(s)
		test.RequireErrIs(t, ErrRange, err, "%.40q", s)
	}
}

// TestParseAllocs ensures that Parse doesn't allocate.
func TestParseAllocs(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		_, _ = Parse("measure-unit/length-meter unit-width-full-name .00")
	})
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkParse measures [Parse] for long and concise skeletons and an invalid one.
func BenchmarkParse(b *testing.B) {
	for _, s := range [...]string{
		".00",
		"currency/EUR unit-width-full-name",
		"measure-unit/length-meter unit-width-full-name .00",
		"unit/kilometer-per-hour usage/road",
		"precision-increment/0.05 rounding-mode-half-even group-min2 sign-accounting",
		"scientific/+ee/sign-always precision-integer/@@*",
		"KK %x100 ,_ +!",
		"precision-increment/1E1000",
	} {
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_, _ = Parse(s)
			}
		})
	}
}

// TestCompactPrecision ensures that [CompactPrecision] is precision-integer/@@*.
func TestCompactPrecision(t *testing.T) {
	sk, err := Parse("precision-integer/@@*")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, sk.Precision, CompactPrecision)
}

// TestAccounting ensures that SignDisplay.Accounting tells the accounting
// sign displays from the others.
func TestAccounting(t *testing.T) {
	for s := SignAuto; s <= SignAccountingNegative; s++ {
		expect := s == SignAccounting || s == SignAccountingAlways ||
			s == SignAccountingExceptZero || s == SignAccountingNegative
		test.RequireEqual(t, expect, s.Accounting(), "%d", s)
	}
}

// TestErrors ensures that the errors have the text and wrap the errors
// that [fmt.Errorf] would give them.
func TestErrors(t *testing.T) {
	test.RequireEqual(t, "invalid skeleton", ErrSyntax.Error())
	test.RequireEqual(t, "unsupported", Unsupported.Error())
	test.RequireSameErr(t,
		fmt.Errorf("%w: number of digits out of range", ErrSyntax),
		ErrRange)
}
