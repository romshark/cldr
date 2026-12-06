package main

import (
	"embed"
	"flag"
	"fmt"
	"os"

	"github.com/romshark/cldr/internal/collation"
)

// inputFS holds FractionalUCA_SHORT.txt and the folder collation of CLDR,
// and norm.txt, which the package doc tells how to extract.
//
//go:embed FractionalUCA_SHORT.txt norm.txt collation
var inputFS embed.FS

func main() {
	out := flag.String("out", "collate_gen.go", "output file")
	pkgName := flag.String("pkgname", "collate", "package name")
	flag.Parse()
	if err := generate(*out, *pkgName); err != nil {
		fmt.Fprintln(os.Stderr, "gencollate:", err)
		os.Exit(1)
	}
}

// rootCollation holds the root collation and the data that tailoring needs.
type rootCollation struct {
	norm      *norm
	data      *collation.Data
	jamoIndex int
	elements  rootElements
}

// buildRoot returns the root collation.
func buildRoot() (*rootCollation, error) {
	data, err := inputFS.ReadFile("norm.txt")
	if err != nil {
		return nil, err
	}
	n, err := parseNorm(data)
	if err != nil {
		return nil, err
	}
	b := newRootBuilder(n)
	if data, err = inputFS.ReadFile("FractionalUCA_SHORT.txt"); err != nil {
		return nil, err
	}
	if err := parseFractionalUCA(b, data); err != nil {
		return nil, err
	}
	d := b.build()
	return &rootCollation{
		norm:      n,
		data:      d,
		jamoIndex: b.jamoIndex,
		elements:  b.root.buildRootElements(),
	}, nil
}
