package biz

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound indicates the requested resource does not exist.
	ErrNotFound = errors.New("not found")
	// ErrConflict indicates a unique constraint or state conflict.
	ErrConflict = errors.New("already exists")
	// ErrInvalidArgument indicates request input violates domain rules.
	ErrInvalidArgument = errors.New("invalid argument")
)

type invalidError struct {
	message string
}

func (e *invalidError) Error() string {
	return e.message
}

func (e *invalidError) Unwrap() error {
	return ErrInvalidArgument
}

func invalidf(format string, args ...any) error {
	return &invalidError{message: fmt.Sprintf(format, args...)}
}
