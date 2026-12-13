package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/test"
)

// TestGenerate ensures that keyboard_gen.go is up to date.
func TestGenerate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keyboard_gen.go")
	test.RequireNoErr(t, generate(path, "keyboard", cldrFS))

	actual, err := os.ReadFile(path)
	test.RequireNoErr(t, err)
	expect, err := os.ReadFile("../../../keyboard/keyboard_gen.go")
	test.RequireNoErr(t, err)
	if !bytes.Equal(expect, actual) {
		t.Fatal("keyboard/keyboard_gen.go is outdated, run go generate ./keyboard")
	}
}

// testFS returns norm.txt and the imports of cldrFS and the files in files.
func testFS(t *testing.T, files map[string]string) fstest.MapFS {
	t.Helper()
	fsys := fstest.MapFS{}
	err := fs.WalkDir(cldrFS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Dir(path) == "keyboards/3.0" {
			return err
		}
		data, err := fs.ReadFile(cldrFS, path)
		fsys[path] = &fstest.MapFile{Data: data}
		return err
	})
	test.RequireNoErr(t, err)
	for name, data := range files {
		if data == "" {
			delete(fsys, name)
		} else {
			fsys[name] = &fstest.MapFile{Data: []byte(data)}
		}
	}
	return fsys
}

// TestGenerateErr ensures that [generate] fails on missing or malformed files
// and on keyboards whose names aren't canonical tags.
func TestGenerateErr(t *testing.T) {
	f := func(t *testing.T, files map[string]string, expect string) {
		t.Helper()
		err := generate(filepath.Join(t.TempDir(), "keyboard_gen.go"), "keyboard",
			testFS(t, files))
		test.RequireErrContains(t, err, expect)
	}
	kb := `<keyboard3 locale="fr" conformsTo="49"><info name="Test"/></keyboard3>`
	forms := func(s string) map[string]string {
		return map[string]string{
			"keyboards/3.0/fr.xml":                   kb,
			"keyboards/import/scanCodes-implied.xml": "<forms>" + s + "</forms>",
		}
	}

	f(t, map[string]string{"norm.txt": ""}, "open norm.txt")
	f(t, map[string]string{"norm.txt": "x"}, `norm.txt: "x"`)
	f(t, nil, "no keyboards")
	f(t, map[string]string{"keyboards/3.0/fr.xml": "<keyboard3>"},
		"fr.xml: XML syntax error")
	f(t, map[string]string{"keyboards/3.0/x.xml": kb}, "keyboard x:")
	f(t, map[string]string{"keyboards/3.0/iw.xml": kb}, "keyboard iw isn't canonical: he")
	f(t, map[string]string{
		"keyboards/3.0/fr.xml":                   kb,
		"keyboards/import/scanCodes-implied.xml": "",
	}, "open import/scanCodes-implied.xml")
	f(t, forms(`<form id="touch"/>`), `unknown form "touch"`)
	f(t, forms(`<form id="us"><scanCodes codes="1 x"/></form>`),
		`form us: bad scan code "x"`)
	f(t, forms(`<form id="us"><scanCodes codes="0"/></form>`),
		`form us: bad scan code "0"`)
	f(t, forms(`<form id="us"><scanCodes codes="1"/></form>`), "no form abnt2")
}

// TestParseNorm ensures that [parseNorm] reads the combining classes,
// decompositions and exclusions and fails on malformed lines.
func TestParseNorm(t *testing.T) {
	n, err := parseNorm([]byte("# comment\n\n00C0;0;0041 0300;\n0300;230;;\n" +
		"0340;230;0300;\n0340..0341\n0374\n"))
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, map[rune]uint8{0x300: 230, 0x340: 230}, n.ccc)
	test.RequireDeepEqual(t,
		map[rune][]rune{0xc0: {'A', 0x300}, 0x340: {0x300}},
		n.decomp)
	test.RequireDeepEqual(t, map[rune]bool{0x340: true, 0x341: true, 0x374: true},
		n.excluded)
	test.RequireDeepEqual(t, []rune{0xc0}, n.composites())

	f := func(t *testing.T, s, expect string) {
		t.Helper()
		_, err := parseNorm([]byte(s))
		test.RequireErrContains(t, err, expect)
	}
	f(t, "0341..0340\n", `norm.txt: "0341..0340"`)
	f(t, "x..0340\n", `norm.txt: "x..0340"`)
	f(t, "0300;230;\n", `norm.txt: "0300;230;"`)
	f(t, "D800;0;;\n", `norm.txt: "D800;0;;"`)
	f(t, "0300 0301;0;;\n", `norm.txt: "0300 0301;0;;"`)
	f(t, "0300;x;;\n", `norm.txt: "0300;x;;"`)
	f(t, "00C0;0;0041 0300 0300;\n", `norm.txt: "00C0;0;0041 0300 0300;"`)
	f(t, "0300;230;;\n", "norm.txt: no decompositions")
}

// TestNFD ensures that [norm.nfd] decomposes, sorts non-starters by combining
// class and keeps markers before the code points after them.
func TestNFD(t *testing.T) {
	data, err := fs.ReadFile(cldrFS, "norm.txt")
	test.RequireNoErr(t, err)
	n, err := parseNorm(data)
	test.RequireNoErr(t, err)
	const m = maxRune + 1
	f := func(t *testing.T, s, expect []rune) {
		t.Helper()
		test.RequireDeepEqual(t, expect, n.nfd(s), "%U", s)
	}
	// ǖ decomposes to u, diaeresis and macron.
	f(t, []rune{0x1d6}, []rune{'u', 0x308, 0x304})
	f(t, []rune{0xd55c}, []rune{0x1112, 0x1161, 0x11ab})
	f(t, []rune{0xac00}, []rune{0x1100, 0x1161})
	// Dot below (220) sorts before diaeresis (230), with its marker.
	f(t, []rune{'a', 0x308, m, 0x323}, []rune{'a', m, 0x323, 0x308})
	f(t, []rune{'a', 0x308, m}, []rune{'a', 0x308, m})
	f(t, []rune{m, 0x323, 0x323, 'a'}, []rune{m, 0x323, 0x323, 'a'})
}
