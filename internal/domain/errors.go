package domain

import "errors"

var (
	// ErrNotFound indicates the requested resource does not exist.
	ErrNotFound = errors.New("resource not found")
	// ErrConflict indicates a resource already exists (e.g., duplicate email).
	ErrConflict = errors.New("resource already exists")
	// ErrInvalidCredentials indicates email or password verification failed.
	ErrInvalidCredentials = errors.New("invalid email or password")
	// ErrUnprocessable indicates a business rule violation on a syntactically valid request.
	ErrUnprocessable = errors.New("unprocessable entity")
)
