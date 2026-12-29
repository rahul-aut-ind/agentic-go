package domain

import "errors"

var (
	ErrNotFound    = errors.New("not found")
	ErrInvalid     = errors.New("not allowed")
	ErrUnavailable = errors.New("agent could not answer")
)
