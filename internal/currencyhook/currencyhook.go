// Package currencyhook lets package number look up currency codes and regions.
package currencyhook

// Parse, which package currency sets, is a func(string) (currency.Code, bool) that
// returns the code of s and reports whether s is one. Its type is any,
// since package currency imports this one.
var Parse any

// KeywordRegion, which package currency sets, returns the region of the value v
// of the keyword rg or sd, such as US for usca, and reports whether it is regular.
var KeywordRegion func(v string) ([2]byte, bool)
