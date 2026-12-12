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

// TestGenerate ensures that translit_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "translit_gen.go")
	test.RequireNoErr(t, generate(path, "translit", inputFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../translit/translit_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("translit/translit_gen.go is outdated, run go generate ./translit")
	}
}

// TestGenerateErrData ensures that [generate] fails on missing or malformed files.
func TestGenerateErrData(t *testing.T) {
	ucd, err := inputFS.ReadFile("ucd.txt")
	test.RequireNoErr(t, err)
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	const pinyin = "NumericPinyin-Pinyin\nPinyin-NumericPinyin\n"
	ids := strings.Join(builtins, "\n") + "\nDigit-Tone\nTone-Digit\n" + pinyin +
		"Greek-Latin\nLatin-Greek\n"
	meta := func(visibility, direction string) *fstest.MapFile {
		return file(`{"_source": "Greek", "_target": "Latin",
			"_rulesFile": "Greek-Latin.txt",
			"_visibility": "` + visibility + `", "_direction": "` + direction + `"}`)
	}
	// fsys returns valid files, with those of files replaced or removed if nil.
	fsys := func(files map[string]*fstest.MapFile) fstest.MapFS {
		m := fstest.MapFS{
			"ucd.txt":                     &fstest.MapFile{Data: ucd},
			"icuids.txt":                  file(ids),
			"likely.txt":                  file("el el-Grek-GR\nroot az-Arab\n"),
			"transforms/Greek-Latin.json": meta("external", "both"),
			"transforms/Greek-Latin.txt":  file("α <> a ;"),
			"transforms/Pinyin-NumericPinyin.json": file(`{"_source": "Pinyin",
				"_target": "NumericPinyin", "_rulesFile": "Pinyin-NumericPinyin.txt",
				"_visibility": "external", "_direction": "both"}`),
			"transforms/Pinyin-NumericPinyin.txt": file("á <> a2 ;"),
		}
		for name, f := range files {
			if f == nil {
				delete(m, name)
			} else {
				m[name] = f
			}
		}
		return m
	}
	gen := func(t *testing.T, files map[string]*fstest.MapFile) error {
		path := filepath.Join(t.TempDir(), "translit_gen.go")
		return generate(path, "translit", fsys(files))
	}
	f := func(t *testing.T, files map[string]*fstest.MapFile, expect string) {
		t.Helper()
		test.RequireErrContains(t, gen(t, files), expect)
	}
	type m = map[string]*fstest.MapFile
	const json, rules = "transforms/Greek-Latin.json", "transforms/Greek-Latin.txt"

	test.RequireNoErr(t, gen(t, nil))
	f(t, m{"ucd.txt": nil}, "open ucd.txt")
	f(t, m{"icuids.txt": nil}, "open icuids.txt")
	f(t, m{"likely.txt": nil}, "open likely.txt")
	f(t, m{rules: nil}, "open transforms/Greek-Latin.txt")
	f(t, m{json: file("{")}, "transforms/Greek-Latin.json")
	f(t, m{json: meta("public", "both")}, `bad visibility "public"`)
	f(t, m{json: meta("external", "up")}, `bad direction "up"`)
	f(t, m{json: meta("external", "forward")}, "ICU's Latin-Greek isn't in CLDR")
	f(t, m{"icuids.txt": file(strings.TrimSuffix(ids, "Latin-Greek\n"))},
		"ICU doesn't list Latin-Greek")
	f(t, m{rules: file("α > [ ;")}, "Greek-Latin: ")
	f(t, m{
		"transforms/Pinyin-NumericPinyin.json": nil,
		"icuids.txt":                           file(strings.Replace(ids, pinyin, "", 1)),
	}, "alias Digit-Tone of the unknown ID NumericPinyin-Pinyin")
	f(t, m{"likely.txt": file("x")}, `likely.txt: bad line "x"`)
	f(t, m{"likely.txt": file("e e-Grek-GR\nroot az-Arab\n")},
		`likely.txt: bad language "e"`)
	f(t, m{"likely.txt": file("el el-Grek-GR\n")},
		"likely.txt: no locales of the parent root")
}
