package test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func RequireEqual[T comparable](tb testing.TB, expect, actual T, msg ...any) {
	tb.Helper()
	if expect != actual {
		tb.Fatalf("\nexpected: %#v;\nreceived: %#v\n%s", expect, actual, msgStr(msg...))
	}
}

func RequireDeepEqual[T any](tb testing.TB, expect, actual T, msg ...any) {
	tb.Helper()
	if !reflect.DeepEqual(expect, actual) {
		tb.Fatalf("\nexpected: %#v;\nreceived: %#v\n%s", expect, actual, msgStr(msg...))
	}
}

// RequireTrue fails tb if condition is false.
func RequireTrue(tb testing.TB, condition bool, msg ...any) {
	tb.Helper()
	if !condition {
		tb.Fatalf("\nexpected: true;\nreceived: false\n%s", msgStr(msg...))
	}
}

// RequireFalse fails tb if condition is true.
func RequireFalse(tb testing.TB, condition bool, msg ...any) {
	tb.Helper()
	if condition {
		tb.Fatalf("\nexpected: false;\nreceived: true\n%s", msgStr(msg...))
	}
}

func RequireErrIs(tb testing.TB, expect, actual error, msg ...any) {
	tb.Helper()
	if !errors.Is(actual, expect) {
		tb.Fatalf("\nexpected: %#v;\nreceived: %#v\n%s", expect, actual, msgStr(msg...))
	}
}

// RequireSameErr fails tb unless actual has the text of expect and wraps
// the same errors in the same way, with one Unwrap method or the other.
func RequireSameErr(tb testing.TB, expect, actual error, msg ...any) {
	tb.Helper()
	e, eMulti := unwrapped(expect)
	a, aMulti := unwrapped(actual)
	if expect.Error() != actual.Error() || eMulti != aMulti || !slices.Equal(e, a) {
		tb.Fatalf("\nexpected: %q wrapping %v;\nreceived: %q wrapping %v\n%s",
			expect, e, actual, a, msgStr(msg...))
	}
}

// unwrapped returns the errors that err wraps, and reports whether
// it has the method Unwrap() []error.
func unwrapped(err error) ([]error, bool) {
	// The methods of err itself matter, not those of the errors it wraps.
	switch err := any(err).(type) {
	case interface{ Unwrap() error }:
		return []error{err.Unwrap()}, false
	case interface{ Unwrap() []error }:
		return err.Unwrap(), true
	}
	return nil, false
}

// RequireErr fails tb if err is nil.
func RequireErr(tb testing.TB, err error, msg ...any) {
	tb.Helper()
	if err == nil {
		tb.Fatalf("\nexpected: error;\nreceived: nil\n%s", msgStr(msg...))
	}
}

// RequireErrContains fails tb if err is nil or its message doesn't contain substr.
func RequireErrContains(tb testing.TB, err error, substr string, msg ...any) {
	tb.Helper()
	if err == nil || !strings.Contains(err.Error(), substr) {
		tb.Fatalf("\nexpected: error containing %q;\nreceived: %v\n%s",
			substr, err, msgStr(msg...))
	}
}

func RequireNoErr(tb testing.TB, err error, msg ...any) {
	tb.Helper()
	if err != nil {
		tb.Fatalf("\nexpected: nil;\nreceived: %#v\n%s", err, msgStr(msg...))
	}
}

func msgStr(msg ...any) string {
	if msg == nil {
		return ""
	}
	return fmt.Sprintf(msg[0].(string), msg[1:]...)
}
