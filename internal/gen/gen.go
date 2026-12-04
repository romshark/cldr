// Package gen holds the code that the generators under internal/cmd share.
package gen

import (
	"encoding/json"
	"fmt"
	"go/format"
	"io/fs"
	"os"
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
