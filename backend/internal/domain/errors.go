package domain

import "errors"

var (
	ErrNotFound            = errors.New("resource not found")
	ErrConflict            = errors.New("resource conflict")
	ErrInvalidInput        = errors.New("invalid input")
	ErrInvalidTransition   = errors.New("invalid state transition")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrForbidden           = errors.New("forbidden")
	ErrDuplicateIdempotency = errors.New("duplicate idempotency key")
	ErrCyclicWorkflow      = errors.New("workflow contains a dependency cycle")
	ErrQueuePaused         = errors.New("queue is paused")
)
