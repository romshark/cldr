package currency

import (
	"math"
	"time"

	"github.com/romshark/cldr/locale"
)

// use is the use of the currency at index code in a region, from the minute from
// until just before the minute to, in minutes since 1970 in UTC.
type use struct {
	region   uint16 // Its letters, as region[0]<<8 | region[1].
	code     uint16
	from, to int32
	tender   bool
}

// noStart and noEnd stand for a use without a known start or end.
const (
	noStart = math.MinInt32
	noEnd   = math.MaxInt32
)

// A Use is a currency that a region uses or used.
type Use struct {
	Code Code
	// The region uses the currency from From until just before To. From is zero
	// if CLDR doesn't know when the use started, and To if it goes on.
	From, To time.Time
	// Tender reports whether the currency is legal tender. Funds, such as USN
	// in the US, and metals, such as XAU, aren't.
	Tender bool
}

// Uses returns the currencies that region uses or used, as CLDR lists them:
// at any time, the first legal tender is the primary one. For DE, they are EUR
// since 1999 and DEM from 1948 to 2002. Uses ignores the case of region.
func Uses(region string) []Use {
	list := usesOf(regionKey(region))
	if len(list) == 0 {
		return nil
	}
	uses := make([]Use, len(list))
	for i, u := range list {
		uses[i] = Use{Code: Code{u.code}, Tender: u.tender}
		if u.from != noStart {
			uses[i].From = time.Unix(int64(u.from)*60, 0).UTC()
		}
		if u.to != noEnd {
			uses[i].To = time.Unix(int64(u.to)*60, 0).UTC()
		}
	}
	return uses
}

// ForRegion returns the primary legal tender of region at time t, such as EUR
// for DE since 1999, and reports whether it has one:
//
//	currency.ForRegion("CH", time.Now()) // CHF, true
//	currency.ForRegion("AQ", time.Now()) // XXX, false
//
// A currency comes and goes at midnight in UTC, or in the time zone that CLDR
// gives, such as Europe/Zagreb for the euro in HR. ForRegion ignores the case
// of region.
func ForRegion(region string, t time.Time) (Code, bool) {
	return forRegion(regionKey(region), t)
}

// forRegion is [ForRegion] for the region with key r.
func forRegion(r uint16, t time.Time) (Code, bool) {
	s := t.Unix()
	for _, u := range usesOf(r) {
		if u.tender && (u.from == noStart || int64(u.from)*60 <= s) &&
			(u.to == noEnd || s < int64(u.to)*60) {
			return Code{u.code}, true
		}
	}
	return Code{}, false
}

// ForLocale returns the currency of the locale that tag identifies at time t,
// and reports whether it has one. That is the currency of the [keyword cu],
// such as CHF for de-u-cu-chf, or else [ForRegion] of its region:
//
//	currency.ForLocale(locale.MustParse("de-CH"), time.Now()) // CHF, true
//	currency.ForLocale(locale.MustParse("en"), time.Now())    // USD, true
//
// The region is that of the [keyword rg], such as US for en-GB-u-rg-uszzzz,
// of tag, or of the keyword sd, or else the likely region of tag, such as US
// for en.
//
// [keyword cu]: https://www.unicode.org/reports/tr35/#UnicodeCurrencyIdentifier
// [keyword rg]: https://www.unicode.org/reports/tr35/#RegionOverride
func ForLocale(tag locale.Tag, t time.Time) (Code, bool) {
	if cu := tag.Keyword("cu"); cu != "" {
		if c, err := Parse(cu); err == nil {
			return c, true
		}
	}
	r := regionOf(tag)
	return forRegion(uint16(r[0])<<8|uint16(r[1]), t)
}

// regionKey returns the key of uses of region, its letters as region[0]<<8 | region[1]
// in upper case, or 0 if it isn't a region of two letters.
func regionKey(region string) uint16 {
	if len(region) != 2 || !isLetter(region[0]) || !isLetter(region[1]) {
		return 0
	}
	return uint16(region[0]&^0x20)<<8 | uint16(region[1]&^0x20)
}

// usesOf returns the uses of the region with key r.
func usesOf(r uint16) []use {
	lo, hi := 0, len(uses)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if uses[m].region < r {
			lo = m + 1
		} else {
			hi = m
		}
	}
	end := lo
	for end < len(uses) && uses[end].region == r {
		end++
	}
	return uses[lo:end]
}

// regionOf returns the region of the supplemental data of tag, as ICU's
// ulocimp_getRegionForSupplementalData finds it with inferRegion: that of
// the keyword rg, the region of tag, that of the keyword sd, or the likely
// region of tag.
// It is zero for 419 and other regions of digits, which have no currencies.
func regionOf(tag locale.Tag) [2]byte {
	if r, ok := keywordRegion(tag.Keyword("rg")); ok {
		return r
	}
	r := tag.Region()
	if r == "" {
		if r, ok := keywordRegion(tag.Keyword("sd")); ok {
			return r
		}
		r = tag.Maximize().Region()
	}
	if len(r) != 2 {
		return [2]byte{}
	}
	return [2]byte{r[0], r[1]}
}

// keywordRegion returns the region of the value v of the keyword rg or sd,
// such as US for usca, if it is regular, as ICU checks it.
func keywordRegion(v string) ([2]byte, bool) {
	// Keywords without a value are true. ICU reads them as yes, the region YE.
	if v == "true" ||
		len(v) < 3 || len(v) > 6 || !isLetter(v[0]) || !isLetter(v[1]) {
		return [2]byte{}, false
	}
	r := [2]byte{v[0] &^ 0x20, v[1] &^ 0x20}
	i := int(r[0]-'A')*26 + int(r[1]-'A')
	return r, regularRegions[i/64]>>(i%64)&1 != 0
}

func isLetter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }
