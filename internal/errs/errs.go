// Package errs has errors like those of errors.New and fmt.Errorf with %w,
// whose composite literals the compiler lays out before the program starts,
// so that package-level errors take no code at init:
//
//	var errSyntax = errs.Text{"invalid skeleton"}
//	var ErrSyntax error = &errSyntax
//	var errNoFields = &errs.Wrap{"invalid skeleton: no fields", &errSyntax}
//
// An error that wraps errSyntax holds its address, which ErrSyntax holds too,
// since copying ErrSyntax would take code at init.
package errs

// Text is an error with the text Msg, like those of errors.New.
type Text struct{ Msg string }

func (e *Text) Error() string { return e.Msg }

// Wrap is an error with the text Msg that wraps Err,
// like those of fmt.Errorf with one %w.
type Wrap struct {
	Msg string
	Err error
}

func (e *Wrap) Error() string { return e.Msg }
func (e *Wrap) Unwrap() error { return e.Err }

// Wraps is an error with the text Msg that wraps Errs,
// like those of fmt.Errorf with more than one %w.
type Wraps struct {
	Msg  string
	Errs []error
}

func (e *Wraps) Error() string   { return e.Msg }
func (e *Wraps) Unwrap() []error { return e.Errs }
