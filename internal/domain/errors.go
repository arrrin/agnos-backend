package domain

import "errors"

// Sentinel errors shared across layers. Repositories and clients return these so
// that the transport layer can map them to HTTP status codes without knowing
// anything about SQL drivers or upstream HIS payloads.
var (
	ErrNotFound           = errors.New("resource not found")
	ErrAlreadyExists      = errors.New("resource already exists")
	ErrInvalidCredentials = errors.New("invalid username, password or hospital")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrEmptyCriteria      = errors.New("at least one search criterion is required")
	ErrUpstreamHIS        = errors.New("hospital information system is unavailable")
)
