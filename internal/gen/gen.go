// Package gen holds the code that the generators under internal/cmd share.
package gen

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"strings"
)

// ReadJSON returns the file name of fsys, decoded as a T.
func ReadJSON[T any](fsys fs.FS, name string) (T, error) {
	var v, zero T
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return zero, err
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return zero, fmt.Errorf("%s: %w", name, err)
	}
	return v, nil
}

// ReadXML returns the file name of fsys, decoded as a T.
func ReadXML[T any](fsys fs.FS, name string) (T, error) {
	var v, zero T
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return zero, err
	}
	if err := xml.Unmarshal(data, &v); err != nil {
		return zero, fmt.Errorf("%s: %w", name, err)
	}
	return v, nil
}

// ModelValidity holds a file of the folder common/validity of CLDR.
type ModelValidity struct {
	IDs []ModelID `xml:"idValidity>id"`
}

// ModelID holds the codes of a type, such as language, with an idStatus,
// such as regular, as string ranges separated by white space.
type ModelID struct {
	Type     string `xml:"type,attr"`
	IDStatus string `xml:"idStatus,attr"`
	Codes    string `xml:",chardata"`
}

// ExpandRange returns the codes of r, a code or a [string range],
// such as ab~cd for ab, ac, ad, bb, bc, bd, cb, cc and cd.
// It counts bytes, as the codes of the validity data are ASCII.
//
// [string range]: https://www.unicode.org/reports/tr35/#String_Range
func ExpandRange(r string) ([]string, error) {
	x, y, ok := strings.Cut(r, "~")
	if !ok {
		return []string{r}, nil
	}
	if len(y) == 0 || len(x) < len(y) {
		return nil, fmt.Errorf("string range %q", r)
	}
	prefix, s := x[:len(x)-len(y)], x[len(x)-len(y):]
	codes := []string{prefix}
	for i := range len(y) {
		if s[i] > y[i] {
			return nil, fmt.Errorf("string range %q", r)
		}
		next := make([]string, 0, len(codes)*int(y[i]-s[i]+1))
		for _, c := range codes {
			for b := int(s[i]); b <= int(y[i]); b++ {
				next = append(next, c+string(rune(b)))
			}
		}
		codes = next
	}
	return codes, nil
}

// RegularRegions returns a bit for each regular region of two letters in v,
// from AA to ZZ. ICU takes only those from the keywords rg and sd.
func RegularRegions(v ModelValidity) ([(26*26 + 63) / 64]uint64, error) {
	var regions [(26*26 + 63) / 64]uint64
	for _, id := range v.IDs {
		if id.Type != "region" || id.IDStatus != "regular" {
			continue
		}
		for r := range strings.FieldsSeq(id.Codes) {
			codes, err := ExpandRange(r)
			if err != nil {
				return regions, err
			}
			for _, c := range codes {
				if len(c) == 2 && strings.Trim(c, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == "" {
					i := int(c[0]-'A')*26 + int(c[1]-'A')
					regions[i/64] |= 1 << (i % 64)
				}
			}
		}
	}
	if regions == ([len(regions)]uint64{}) {
		return regions, errors.New("no regular regions")
	}
	return regions, nil
}

// WriteSource formats the Go source src and writes it to the file path.
// It writes a temporary file first and renames it,
// so that path stays intact if WriteSource fails.
func WriteSource(path string, src []byte) error {
	formatted, err := format.Source(src)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, formatted, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
