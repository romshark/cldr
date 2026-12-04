package test

import (
	"errors"
	"fmt"
	"reflect"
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
