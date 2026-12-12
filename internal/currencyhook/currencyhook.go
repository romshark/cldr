// Package currencyhook lets package number look up currency codes.
package currencyhook

// Parse, which package currency sets, is a func(string) (currency.Code, bool) that
// returns the code of s and reports whether s is one. Its type is any,
// since package currency imports this one.
var Parse any
