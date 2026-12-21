package models

import "errors"

var (
	ErrNotFound         = errors.New("entity not found")
	ErrInvalidInput     = errors.New("invalid input")
	ErrConflict         = errors.New("entity conflict")
	ErrJevNotConfigured = errors.New("jev api key is not configured")
	ErrJevUpstream      = errors.New("jev upstream request failed")
	ErrUnsupportedMode  = errors.New("visibility mode is not supported by harness")
	ErrReadOnlySource   = errors.New("source root is read-only")
)
