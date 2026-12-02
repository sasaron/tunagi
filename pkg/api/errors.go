package api

import "errors"

// ErrNotFound is returned when a container, network or volume does not exist.
var ErrNotFound = errors.New("not found")
