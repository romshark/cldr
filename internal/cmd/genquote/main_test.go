package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/test"
)

// TestGenerate ensures that quote_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quote_gen.go")
	test.RequireNoErr(t, generate(path, "quote", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../quote/quote_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("quote/quote_gen.go is outdated, run go generate ./quote")
	}
}

// TestGenerateErrData ensures that [generate] fails on a missing or malformed file.
func TestGenerateErrData(t *testing.T) {
	f := func(t *testing.T, fsys fstest.MapFS, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "quote_gen.go"), "quote", fsys)
		test.RequireErrContains(t, err, expect)
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

	f(t, fstest.MapFS{}, "open delimiters.json")
	f(t, fstest.MapFS{"delimiters.json": file("{")}, "delimiters.json: unexpected end")
	f(t, fstest.MapFS{"delimiters.json": file("{}")},
		"no quotation marks of the root locale und")
	f(t, fstest.MapFS{"delimiters.json": file(`{"locales": {"und": {
		"quotationStart": "<", "quotationEnd": ">", "alternateQuotationStart": "["
	}}}`)}, "und: no alternateQuotationEnd")
}

// root returns the marks of a root locale.
func root() ModelMarks {
	return ModelMarks{
		"quotationStart": "<", "quotationEnd": ">",
		"alternateQuotationStart": "[", "alternateQuotationEnd": "]",
	}
}

// TestBuild ensures that [build] inherits marks by truncation, shares them,
// and adds likely regions.
func TestBuild(t *testing.T) {
	tables, err := build(map[string]ModelMarks{
		"und":   root(),
		"de":    {"quotationStart": "{", "quotationEnd": "}"},
		"de-CH": {},
		"en":    {},
		"fr":    {"alternateQuotationStart": "<", "alternateQuotationEnd": ">"},
		"fr-CH": {"quotationStart": "[", "quotationEnd": "]"},
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []marks{
		{"<", ">", "[", "]"},
		{"{", "}", "[", "]"},
		{"<", ">", "<", ">"},
		{"[", "]", "<", ">"},
	}, tables.marks)
	test.RequireDeepEqual(t, map[string]int{
		"und": 0, "de": 1, "de-CH": 1, "en": 0, "fr": 2, "fr-CH": 3,
		// The likely regions.
		"de-DE": 1, "en-US": 0, "fr-FR": 2,
	}, tables.ids)
}

// TestBuildErr ensures that [build] fails on locales that package quote can't use.
func TestBuildErr(t *testing.T) {
	f := func(t *testing.T, own map[string]ModelMarks, expect string) {
		t.Helper()
		_, err := build(own)
		test.RequireErrContains(t, err, expect)
	}

	f(t, map[string]ModelMarks{"en": root()}, "no quotation marks of the root locale und")
	f(t, map[string]ModelMarks{"und": root(), "en": {"quotationMiddle": "|"}},
		"en: unknown quotation mark quotationMiddle")
	f(t, map[string]ModelMarks{"und": root(), "en": {"quotationEnd": ""}},
		"en: no quotationEnd")
	// A language subtag has at least 2 letters.
	f(t, map[string]ModelMarks{"und": root(), "e": {}}, `"e"`)
	// iw parses as he.
	f(t, map[string]ModelMarks{"und": root(), "he": {}, "iw": {}},
		`locales "he" and "iw" have the same tag`)
}

// TestWrite ensures that [write] lays out the marks and the locales.
func TestWrite(t *testing.T) {
	tables, err := build(map[string]ModelMarks{
		"und": root(),
		"ja":  {"quotationStart": "「", "quotationEnd": "」"},
	})
	test.RequireNoErr(t, err)
	var b bytes.Buffer
	test.RequireNoErr(t, write(&b, "quote", "49", tables))
	out := b.String()
	for _, s := range [...]string{
		"// CLDR Version: 49\n",
		"package quote\n",
		"import \"github.com/romshark/cldr/internal/phash\"\n",
		"var marks = [...]Marks{\n" +
			"{\"<\", \">\", \"[\", \"]\"},\n" +
			"{\"「\", \"」\", \"[\", \"]\"},\n" +
			"}\n",
		"var localeIDs = phash.Table{",
		"var marksByID = [...]uint8{\n",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q", s)
	}
}

// TestTruncate ensures that [truncate] returns the nearest locale by truncation.
func TestTruncate(t *testing.T) {
	own := map[string]ModelMarks{"und": {}, "sr": {}, "sr-Latn": {}}
	test.RequireEqual(t, "sr-Latn", truncate("sr-Latn-BA", own))
	test.RequireEqual(t, "sr", truncate("sr-Cyrl-BA", own))
	test.RequireEqual(t, "und", truncate("de-CH", own))
	test.RequireEqual(t, "und", truncate("de", own))
}
