package main

import (
	"bytes"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/ldmlkeyboard"
	"github.com/romshark/cldr/locale"
)

// cldrFS holds the keyboards and imports of CLDR and norm.txt,
// which the package doc tells how to update.
//
//go:embed keyboards/3.0/*.xml keyboards/import/*.xml norm.txt
var cldrFS embed.FS

func main() {
	fOut := flag.String("out", "keyboard_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "keyboard", "Output Go package name")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the keyboards in fsys as Go source to path.
func generate(path, pkgName string, fsys fs.FS) error {
	data, err := fs.ReadFile(fsys, "norm.txt")
	if err != nil {
		return err
	}
	n, err := parseNorm(data)
	if err != nil {
		return err
	}
	cldr, err := fs.Sub(fsys, "keyboards")
	if err != nil {
		return err
	}
	kbs, err := buildAll(cldr, n)
	if err != nil {
		return err
	}
	codes, err := scanCodes(cldr)
	if err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := write(&buffer, pkgName, kbs, n, codes); err != nil {
		return err
	}
	return gen.WriteSource(path, buffer.Bytes())
}

// buildAll returns the keyboards of the folder 3.0 of cldr, sorted by ID.
func buildAll(cldr fs.FS, n *norm) ([]*ldmlkeyboard.Keyboard, error) {
	names, err := fs.Glob(cldr, "3.0/*.xml")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, errors.New("no keyboards")
	}
	var kbs []*ldmlkeyboard.Keyboard
	for _, name := range names {
		kb, err := ldmlkeyboard.Build(cldr, name, n.nfd)
		if err != nil {
			return nil, err
		}
		tag, err := locale.Parse(kb.ID)
		if err != nil {
			return nil, fmt.Errorf("keyboard %s: %w", kb.ID, err)
		}
		if tag.String() != kb.ID {
			return nil, fmt.Errorf("keyboard %s isn't canonical: %s", kb.ID, tag)
		}
		kbs = append(kbs, kb)
	}
	slices.SortFunc(kbs, func(a, b *ldmlkeyboard.Keyboard) int {
		return strings.Compare(a.ID, b.ID)
	})
	return kbs, nil
}

// scanCodes returns the scan codes of the implied forms by row, in the order
// of keyboard.Form without touch.
func scanCodes(cldr fs.FS) ([][][]byte, error) {
	m, err := gen.ReadXML[ldmlkeyboard.ModelForms](cldr, "import/scanCodes-implied.xml")
	if err != nil {
		return nil, err
	}
	forms := ldmlkeyboard.Forms
	codes := make([][][]byte, len(forms)-1)
	for _, f := range m.Forms {
		i := slices.Index(forms, f.ID)
		if i < 1 {
			return nil, fmt.Errorf("unknown form %q", f.ID)
		}
		for _, row := range f.ScanCodes {
			var r []byte
			for c := range strings.FieldsSeq(row.Codes) {
				v, err := strconv.ParseUint(c, 16, 8)
				if err != nil || v == 0 {
					return nil, fmt.Errorf("form %s: bad scan code %q", f.ID, c)
				}
				r = append(r, byte(v))
			}
			codes[i-1] = append(codes[i-1], r)
		}
	}
	for i, c := range codes {
		if len(c) == 0 {
			return nil, fmt.Errorf("no form %s", forms[i+1])
		}
	}
	return codes, nil
}
