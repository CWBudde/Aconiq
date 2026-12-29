package errors

import (
	stderrors "errors"
	"fmt"
)

// Kind classifies an error for CLI handling and reporting.
type Kind string

const (
	KindUserInput  Kind = "user_input"
	KindValidation Kind = "validation"
	KindNotFound   Kind = "not_found"
	KindInternal   Kind = "internal"
)

// AppError is a typed error with an operation name and optional wrapped cause.
type AppError struct {
	Kind Kind
	Op   string
	Msg  string
	Err  error
}

func (e *AppError) Error() string {
	if e == nil {
		return "<nil>"
	}

	if e.Err == nil {
		return fmt.Sprintf("%s: %s", e.Op, e.Msg)
	}

	if e.Msg == "" {
		return fmt.Sprintf("%s: %v", e.Op, e.Err)
	}

	return fmt.Sprintf("%s: %s: %v", e.Op, e.Msg, e.Err)
}

func (e *AppError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Err
}

// New builds an AppError value.
func New(kind Kind, op string, msg string, err error) *AppError {
	return &AppError{
		Kind: kind,
		Op:   op,
		Msg:  msg,
		Err:  err,
	}
}

// MarkedError is an error that also stands for a condition other code asks
// for. Mark makes one.
type MarkedError struct {
	err  error
	mark error
}

// Mark returns err with its text unchanged, for which errors.Is and errors.As
// also find mark. It is how a failure says which recurring condition it is —
// "no model", "no sources" — where its message has words of its own, or prints
// the cause without wrapping it.
//
// err is searched before mark, so an AppError in err still decides the kind.
// Neither may be nil, and mark should carry no AppError: one in it would
// classify an err that has none, which is what WithKind is for.
func Mark(err error, mark error) *MarkedError {
	return &MarkedError{err: err, mark: mark}
}

// WithKind returns err with its text unchanged, classified as kind for an err
// nothing has classified yet. An AppError in err keeps deciding.
func WithKind(kind Kind, op string, err error) *MarkedError {
	return Mark(err, New(kind, op, err.Error(), nil))
}

func (e *MarkedError) Error() string { return e.err.Error() }

func (e *MarkedError) Unwrap() []error { return []error{e.err, e.mark} }

// IsUserError reports whether an error was caused by user input or validation.
func IsUserError(err error) bool {
	var appErr *AppError
	if !stderrors.As(err, &appErr) {
		return false
	}

	switch appErr.Kind {
	case KindUserInput, KindValidation, KindNotFound:
		return true
	default:
		return false
	}
}
