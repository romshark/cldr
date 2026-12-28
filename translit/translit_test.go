package translit

import (
	"bufio"
	"bytes"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode"

	"github.com/romshark/cldr/internal/test"
)

// icuCase is a transform of translit.txt with the outputs of ICU.
type icuCase struct {
	rules   bool   // Whether arg is rules for Compile, or else an ID for New.
	arg     string // The ID or rules.
	err     bool   // Whether ICU fails to make the transform.
	outputs map[int]string
}

func (c *icuCase) String() string {
	if c.rules {
		return "Compile(" + strconv.Quote(c.arg) + ")"
	}
	return "New(" + strconv.Quote(c.arg) + ")"
}

// readICU returns the samples, rule inputs and cases of translit.txt.
func readICU(t *testing.T) (samples, inputs []string, cases []*icuCase) {
	t.Helper()
	data, err := os.ReadFile("testdata/translit.txt")
	if err != nil {
		t.Fatal(err)
	}
	unescape := strings.NewReplacer(`\\`, `\`, `\t`, "\t", `\n`, "\n").Replace
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 1<<20)
	var c *icuCase
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		f := strings.Split(line, "\t")
		switch f[0] {
		case "S":
			samples = append(samples, unescape(f[1]))
		case "N":
			inputs = append(inputs, unescape(f[1]))
		case "I", "R":
			c = &icuCase{
				rules:   f[0] == "R",
				arg:     unescape(f[1]),
				err:     len(f) > 2 && f[2] == "ERR",
				outputs: make(map[int]string),
			}
			cases = append(cases, c)
		default:
			i, err := strconv.Atoi(f[0])
			if err != nil || c == nil || len(f) != 2 {
				t.Fatalf("bad line %q", line)
			}
			c.outputs[i] = unescape(f[1])
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return samples, inputs, cases
}

// unsupported lists the IDs of ICU that translit lacks.
var unsupported = map[string]bool{
	"Any-Name": true, "Name-Any": true, "Any-FCD": true, "Any-FCC": true,
}

// TestICU ensures that New and Compile make the transforms of ICU, but for
// the IDs that translit lacks and the word breaks of Thai.
func TestICU(t *testing.T) {
	samples, inputs, cases := readICU(t)
	for _, c := range cases {
		var tr Transform
		var err error
		in := samples
		if c.rules {
			tr, err = Compile(c.arg)
			in = inputs
		} else {
			tr, err = New(c.arg)
		}
		switch {
		case unsupported[c.arg] || c.err:
			if err == nil {
				t.Errorf("%v succeeds, want error", c)
			}
			continue
		case err != nil:
			t.Errorf("%v: %v", c, err)
			continue
		}
		for i, s := range in {
			want, ok := c.outputs[i]
			if !ok {
				want = s
			}
			got := tr.Apply(s)
			// ICU breaks Thai into words with spaces.
			if strings.ContainsFunc(s, isThai) {
				got = strings.ReplaceAll(got, " ", "")
				want = strings.ReplaceAll(want, " ", "")
			}
			if got != want {
				t.Errorf("%v.Apply(%q)\ngot  %q\nwant %q", c, s, got, want)
			}
		}
	}
}

func isThai(c rune) bool { return unicode.Is(unicode.Thai, c) }

// TestNewErr ensures that New fails on malformed, unknown and unsupported IDs.
func TestNewErr(t *testing.T) {
	for _, c := range []struct{ id, err string }{
		{"", `translit: invalid ID ""`},
		{"Latin-Greek;;", `translit: invalid ID "Latin-Greek;;"`},
		{"[:Greek: Any-Upper", `translit: invalid ID "[:Greek: Any-Upper"`},
		{"Greek-Klingon", `translit: unknown ID "Greek-Klingon"`},
		{"Any-Name", `translit: unsupported ID "Any-Name"`},
		{"Any-Latin; Name-Any", `translit: unsupported ID "Name-Any"`},
	} {
		_, err := New(c.id)
		test.RequireErrContains(t, err, c.err, "%q", c.id)
	}
}

// TestCompileErr ensures that Compile fails on malformed rules and on
// unknown and unsupported IDs.
func TestCompileErr(t *testing.T) {
	for _, c := range []struct{ rules, err string }{
		{"a > b; a > c;", `translit: masked by "a > b;" at offset 7 in "a > c;"`},
		{"$ { a > x;", `translit: malformed variable reference at offset 0`},
		{"a {", `translit: missing operator at offset 0 in "a {"`},
		{"[", `translit: unquoted special '[' at offset 0`},
		{":: Greek-Klingon;", `translit: unknown ID "Greek-Klingon"`},
		{"a > &Any-Name(b);", `translit: unsupported ID "Any-Name"`},
		{"(a $1) > b;", `translit: circular or too deeply nested segments at offset 0`},
	} {
		_, err := Compile(c.rules)
		test.RequireErrContains(t, err, c.err, "%q", c.rules)
	}
}

// TestLongRuns ensures that rules match more than longRun repetitions as ICU,
// also from inside a run, after edits and with segments, strings and filters.
func TestLongRuns(t *testing.T) {
	n := strings.Repeat
	for _, c := range []struct{ rules, in, want string }{
		{"a+ b > c;", n("a", 40) + "d" + n("a", 40) + "b", n("a", 40) + "dc"},
		{
			"a } a* b > c;", n(n("a", 30)+"d", 2) + n("a", 30) + "b",
			n(n("a", 30)+"d", 2) + n("c", 30) + "b",
		},
		{"a } a* $ > b;", n("a", 40), n("b", 40)},
		{
			"b a* { c > a;", "b" + n("ac", 30) + "d" + n("ac", 30),
			"b" + n("a", 60) + "d" + n("ac", 30),
		},
		// The cursor moves back into a run, whose text then changes.
		{
			"x a* { [bc] > | " + n("@", 20) + " c c; a } " + n("a", 19) + " c > d;",
			"x" + n("a", 40) + "b", "x" + n("a", 20) + "d" + n("a", 19) + "cc",
		},
		{
			"x } [axy]* b > x y; x y a* { a } aaaaa b > | " + n("@", 26) + " c;",
			"x" + n("a", 19) + "x" + n("a", 30) + "b",
			"xy" + n("a", 19) + "xy" + n("a", 24) + "c" + n("a", 5) + "b",
		},
		{"b } ((a)? b)+ > $2;", n("b", 20) + "a" + n("b", 20), n("a", 21) + "b"},
		{"b } (a)* c > $1;", "b" + n("a", 40) + "c", n("a", 41) + "c"},
		{"x ([ac])* { b > $1;", "x" + n("a", 40) + "cb", "x" + n("a", 40) + "cc"},
		{"[xc] } [a{bc}]* d > y;", "x" + n("abc", 20) + "d", n("yab", 20) + "yd"},
		{"x [a{bc}]* { d > y;", "x" + n("bca", 20) + "d", "x" + n("bca", 20) + "y"},
		{
			"[xb] } (a* b)* c > y;", n(n("a", 20)+"b", 20) + "c",
			n(n("a", 20)+"y", 20) + "c",
		},
		{
			":: [abd]; :: Null; a+ b > c;",
			n("a", 40) + "x" + n("a", 20) + "d" + n("a", 19) + "b",
			n("a", 40) + "x" + n("a", 20) + "dc",
		},
		{
			":: [ab]; :: Null; a* { b > c;", "x" + n("a", 40) + "bxab",
			"x" + n("a", 40) + "cxac",
		},
	} {
		tr, err := Compile(c.rules)
		test.RequireNoErr(t, err, "%q", c.rules)
		test.RequireEqual(t, c.want, tr.Apply(c.in), "%q", c.rules)
	}
}

// TestLongRunTime ensures that Apply transforms long runs of a character in
// linear time. In quadratic time, it would exceed the timeout of go test.
func TestLongRunTime(t *testing.T) {
	const n = 200_000
	for _, c := range []struct{ id, in, want string }{
		{"Latin-Greek/UNGEGN", "\u0307", "\u0307"},
		{"tr-Title", "\u0307", "\u0307"},
		{"NumericPinyin-Latin", "u\u0308", "ü"},
	} {
		tr, err := New(c.id)
		test.RequireNoErr(t, err, "%q", c.id)
		got := tr.Apply(strings.Repeat(c.in, n))
		test.RequireTrue(t, got == strings.Repeat(c.want, n), "%q", c.id)
	}
}

// TestZero ensures that the zero Transform leaves text alone.
func TestZero(t *testing.T) {
	var tr Transform
	test.RequireEqual(t, "Αθήνα", tr.Apply("Αθήνα"))
	test.RequireEqual(t, "x Αθήνα", string(tr.Append([]byte("x "), "Αθήνα")))
}

// TestIllFormed ensures that Apply reads each byte of ill-formed UTF-8
// as U+FFFD.
func TestIllFormed(t *testing.T) {
	tr, err := New("Any-Null")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "a\uFFFDb\uFFFD\uFFFD", tr.Apply("a\xffb\xe2\x82"))
}

// TestAllocs ensures that Apply allocates only its result, if it differs,
// and Append nothing if dst has room.
func TestAllocs(t *testing.T) {
	if race {
		t.Skip("sync.Pool drops items with the race detector")
	}
	tr, err := New("Any-Latin; Latin-ASCII; Lower")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "athena", tr.Apply("Αθήνα"))
	allocs := testing.AllocsPerRun(100, func() { _ = tr.Apply("athena") })
	test.RequireEqual(t, 0.0, allocs)
	allocs = testing.AllocsPerRun(100, func() { _ = tr.Apply("Αθήνα") })
	test.RequireEqual(t, 1.0, allocs)
	buf := make([]byte, 0, 64)
	allocs = testing.AllocsPerRun(100, func() { buf = tr.Append(buf[:0], "Αθήνα") })
	test.RequireEqual(t, 0.0, allocs)
}

// TestConcurrent ensures that concurrent calls load transforms once and
// transform alike.
func TestConcurrent(t *testing.T) {
	tr, err := New("Any-Latin; Latin-ASCII")
	test.RequireNoErr(t, err)
	inputs := []string{"Αθήνα", "Москва", "東京", "서울", "القاهرة", "दिल्ली", "ภาษาไทย"}
	want := make([]string, len(inputs))
	for i, s := range inputs {
		want[i] = tr.Apply(s)
	}
	tr, err = New("Any-Latin; Latin-ASCII")
	test.RequireNoErr(t, err)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range inputs {
				i := (i + g) % len(inputs)
				if got := tr.Apply(inputs[i]); got != want[i] {
					t.Errorf("Apply(%q) = %q, want %q", inputs[i], got, want[i])
				}
			}
		})
	}
	wg.Wait()
}

// TestIDs ensures that New makes the transforms of all IDs that IDs lists.
func TestIDs(t *testing.T) {
	ids := IDs()
	test.RequireTrue(t, slices.IsSorted(ids))
	test.RequireTrue(t, slices.Contains(ids, "Greek-Latin"))
	for _, id := range ids {
		_, err := New(id)
		test.RequireNoErr(t, err, "%q", id)
	}
}

// BenchmarkNew measures New with IDs whose transforms are loaded.
func BenchmarkNew(b *testing.B) {
	for _, id := range [...]string{
		"Greek-Latin", "Any-Latin; Latin-ASCII; Lower", "[:Greek:] Any-Upper",
	} {
		_, err := New(id)
		test.RequireNoErr(b, err)
		b.Run(id, func(b *testing.B) {
			for b.Loop() {
				_, _ = New(id)
			}
		})
	}
}

// BenchmarkApply measures Apply with common transforms.
func BenchmarkApply(b *testing.B) {
	for _, c := range [...]struct{ id, s string }{
		{"Latin-ASCII", "Crème brûlée à Zürich"},
		{"Latin-ASCII", "Zurich"},
		{"Any-Latin; Latin-ASCII; Lower", "Москва"},
		{"Any-Latin", "Αθήνα, Москва, 東京, القاهرة, दिल्ली, 서울"},
		{"Cyrillic-Latin", "Съешь же ещё этих мягких французских булок"},
		{"Han-Latin", "我能吞下玻璃而不伤身体"},
		{"Any-Lower", "THE QUICK BROWN FOX"},
		{"NFD", "Crème brûlée à Zürich"},
	} {
		tr, err := New(c.id)
		test.RequireNoErr(b, err)
		b.Run(c.id+"/"+c.s, func(b *testing.B) {
			b.SetBytes(int64(len(c.s)))
			for b.Loop() {
				_ = tr.Apply(c.s)
			}
		})
	}
}
