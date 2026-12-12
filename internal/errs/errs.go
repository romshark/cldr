// Package errs has error types like those of [errors.New] and [fmt.Errorf],
// for package-level errors that the compiler lays out statically,
// with no code at init:
//
//	var errSyntax = errs.Text{"invalid skeleton"}
//	var ErrSyntax error = &errSyntax
//	var errNoFields = &errs.Wrap{"invalid skeleton: no fields", &errSyntax}
//
// errNoFields wraps &errSyntax because copying ErrSyntax would take code at init.
package errs

// Text is like an error of [errors.New].
type Text struct{ Msg string }

func (e *Text) Error() string { return e.Msg }

// Wrap is like an error of [fmt.Errorf] with one %w.
type Wrap struct {
	Msg string
	Err error
}

func (e *Wrap) Error() string { return e.Msg }
func (e *Wrap) Unwrap() error { return e.Err }

// Wraps is like an error of [fmt.Errorf] with more than one %w.
type Wraps struct {
	Msg  string
	Errs []error
}

func (e *Wraps) Error() string   { return e.Msg }
func (e *Wraps) Unwrap() []error { return e.Errs }
