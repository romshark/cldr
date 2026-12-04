package test

import (
	"errors"
	"fmt"
	"testing"
)

// recorder is a testing.TB that records the message of Fatalf.
type recorder struct {
	testing.TB
	failure string
}

func (r *recorder) Helper() {}

func (r *recorder) Fatalf(format string, args ...any) {
	r.failure = fmt.Sprintf(format, args...)
}

// TestRequire ensures that the helpers fail, with the message, only if the check fails.
func TestRequire(t *testing.T) {
	f := func(t *testing.T, expect string, require func(testing.TB)) {
		t.Helper()
		var r recorder
		require(&r)
		if r.failure != expect {
			t.Fatalf("expected failure %q, received %q", expect, r.failure)
		}
	}
	err := errors.New("e")

	f(t, "", func(tb testing.TB) { RequireEqual(tb, 1, 1) })
	f(t, "\nexpected: 1;\nreceived: 2\nx 3",
		func(tb testing.TB) { RequireEqual(tb, 1, 2, "x %d", 3) })
	f(t, "", func(tb testing.TB) { RequireDeepEqual(tb, []int{1}, []int{1}) })
	f(t, "\nexpected: []int{1};\nreceived: []int(nil)\n",
		func(tb testing.TB) { RequireDeepEqual(tb, []int{1}, nil) })
	f(t, "", func(tb testing.TB) { RequireTrue(tb, true) })
	f(t, "\nexpected: true;\nreceived: false\n",
		func(tb testing.TB) { RequireTrue(tb, false) })
	f(t, "", func(tb testing.TB) { RequireFalse(tb, false) })
	f(t, "\nexpected: false;\nreceived: true\n",
		func(tb testing.TB) { RequireFalse(tb, true) })
	f(t, "", func(tb testing.TB) { RequireErrIs(tb, err, fmt.Errorf("w: %w", err)) })
	f(t, "\nexpected: &errors.errorString{s:\"e\"};\nreceived: <nil>\n",
		func(tb testing.TB) { RequireErrIs(tb, err, nil) })
	f(t, "", func(tb testing.TB) { RequireErr(tb, err) })
	f(t, "\nexpected: error;\nreceived: nil\n",
		func(tb testing.TB) { RequireErr(tb, nil) })
	f(t, "", func(tb testing.TB) { RequireErrContains(tb, err, "e") })
	f(t, "\nexpected: error containing \"x\";\nreceived: e\n",
		func(tb testing.TB) { RequireErrContains(tb, err, "x") })
	f(t, "\nexpected: error containing \"x\";\nreceived: <nil>\n",
		func(tb testing.TB) { RequireErrContains(tb, nil, "x") })
	f(t, "", func(tb testing.TB) { RequireNoErr(tb, nil) })
	f(t, "\nexpected: nil;\nreceived: &errors.errorString{s:\"e\"}\n",
		func(tb testing.TB) { RequireNoErr(tb, err) })
}
