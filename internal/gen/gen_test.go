package gen

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/test"
)

// TestReadJSON ensures that ReadJSON decodes a file and names it in errors.
func TestReadJSON(t *testing.T) {
	fsys := fstest.MapFS{
		"ok.json":  {Data: []byte(`{"a": 1}`)},
		"bad.json": {Data: []byte("{")},
	}
	v, err := ReadJSON[map[string]int](fsys, "ok.json")
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, map[string]int{"a": 1}, v)

	_, err = ReadJSON[map[string]int](fsys, "missing.json")
	test.RequireErrIs(t, fs.ErrNotExist, err)
	_, err = ReadJSON[map[string]int](fsys, "bad.json")
	test.RequireErrContains(t, err, "bad.json: ")
}

// TestReadXML ensures that ReadXML decodes a file and names it in errors.
func TestReadXML(t *testing.T) {
	fsys := fstest.MapFS{
		"ok.xml": {Data: []byte(`<supplementalData><idValidity>
			<id type='currency' idStatus='regular'>EUR USD</id>
		</idValidity></supplementalData>`)},
		"bad.xml": {Data: []byte("<a>")},
	}
	v, err := ReadXML[ModelValidity](fsys, "ok.xml")
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t,
		ModelValidity{IDs: []ModelID{{"currency", "regular", "EUR USD"}}},
		v)

	_, err = ReadXML[ModelValidity](fsys, "missing.xml")
	test.RequireErrIs(t, fs.ErrNotExist, err)
	_, err = ReadXML[ModelValidity](fsys, "bad.xml")
	test.RequireErrContains(t, err, "bad.xml: ")
}

// TestExpandRange ensures that ExpandRange expands the examples of TR35.
func TestExpandRange(t *testing.T) {
	f := func(t *testing.T, r string, expect ...string) {
		t.Helper()
		codes, err := ExpandRange(r)
		test.RequireNoErr(t, err, "%s", r)
		test.RequireDeepEqual(t, expect, codes, "%s", r)
	}
	f(t, "ab~ad", "ab", "ac", "ad")
	f(t, "ab~d", "ab", "ac", "ad")
	f(t, "ab~cd", "ab", "ac", "ad", "bb", "bc", "bd", "cb", "cc", "cd")
	f(t, "aaa~c", "aaa", "aab", "aac")
	f(t, "Qaaa~f", "Qaaa", "Qaab", "Qaac", "Qaad", "Qaae", "Qaaf")
	f(t, "en", "en")

	for _, r := range []string{"ab~", "a~bc", "~a", "ad~b"} {
		_, err := ExpandRange(r)
		test.RequireErr(t, err, "%q", r)
	}
}

// TestRegularRegions ensures that [RegularRegions] marks
// the regular regions of two letters.
func TestRegularRegions(t *testing.T) {
	regions, err := RegularRegions(ModelValidity{IDs: []ModelID{
		{Type: "region", IDStatus: "regular", Codes: "AD~F 001 US"},
		{Type: "region", IDStatus: "private_use", Codes: "AA"},
		{Type: "language", IDStatus: "regular", Codes: "aa"},
	}})
	test.RequireNoErr(t, err)
	bit := func(r string) bool {
		i := int(r[0]-'A')*26 + int(r[1]-'A')
		return regions[i/64]>>(i%64)&1 != 0
	}
	for _, r := range [...]string{"AD", "AE", "AF", "US"} {
		test.RequireTrue(t, bit(r), r)
	}
	for _, r := range [...]string{"AA", "AG", "UT"} {
		test.RequireFalse(t, bit(r), r)
	}
	_, err = RegularRegions(ModelValidity{})
	test.RequireErrContains(t, err, "no regular regions")
	_, err = RegularRegions(ModelValidity{IDs: []ModelID{
		{Type: "region", IDStatus: "regular", Codes: "AD~"},
	}})
	test.RequireErrContains(t, err, "AD~")
}

// TestWriteSource ensures that WriteSource writes the formatted source.
func TestWriteSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.go")
	test.RequireNoErr(t, WriteSource(path, []byte("package x\n\nvar  a=1\n")))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "package x\n\nvar a = 1\n", string(actual))
}

// TestWriteSourceErrKeepsFile ensures that a failed WriteSource keeps the existing file.
func TestWriteSourceErrKeepsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.go")
	const existing = "package x\n"
	test.RequireNoErr(t, os.WriteFile(path, []byte(existing), 0o644))

	// An invalid package name makes formatting fail.
	test.RequireErr(t, WriteSource(path, []byte("package invalid-name\n")))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, existing, string(actual))

	entries, err := os.ReadDir(dir)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 1, len(entries), "temporary file left behind")
}

// TestWriteSourceErrRename ensures that a failed rename leaves no temporary file.
func TestWriteSourceErrRename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.go")
	// A directory blocks the final rename.
	test.RequireNoErr(t, os.Mkdir(path, 0o755))
	test.RequireNoErr(t, os.WriteFile(filepath.Join(path, "file"), nil, 0o644))

	test.RequireErr(t, WriteSource(path, []byte("package x\n")))

	entries, err := os.ReadDir(path)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 1, len(entries), "directory in the way changed")

	entries, err = os.ReadDir(dir)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 1, len(entries), "temporary file left behind")
}

// TestWriteSourceErrWrite ensures that a failed write creates no file.
func TestWriteSourceErrWrite(t *testing.T) {
	dir := t.TempDir()
	// A missing directory prevents the temporary write.
	path := filepath.Join(dir, "missing", "x.go")

	test.RequireErr(t, WriteSource(path, []byte("package x\n")))

	entries, err := os.ReadDir(dir)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 0, len(entries), "file created")
}
