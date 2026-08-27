package platform

import (
	"errors"
	"fmt"
)

var (
	ErrInvalid       = errors.New("invalid input")
	ErrNotFound      = errors.New("not found")
	ErrConflict      = errors.New("conflict")
	ErrForbidden     = errors.New("forbidden")
	ErrUnauthorized  = errors.New("unauthorized")
	ErrExpired       = errors.New("expired")
	ErrUnavailable   = errors.New("unavailable")
	ErrInvalidState  = errors.New("invalid state transition")
	ErrVersion       = errors.New("version conflict")
	ErrCapacity      = errors.New("capacity exhausted")
	ErrDuplicate     = errors.New("duplicate request")
)

type Error struct {
	Kind error
	Op string
	Entity string
	ID string
	Message string
	Cause error
}

func (e *Error) Error() string {
	message := e.Message
	if message == "" { message = e.Kind.Error() }
	if e.Entity != "" && e.ID != "" { message = fmt.Sprintf("%s %s: %s", e.Entity, e.ID, message) }
	if e.Op != "" { return e.Op + ": " + message }
	return message
}

func (e *Error) Unwrap() []error {
	values := []error{e.Kind}
	if e.Cause != nil { values = append(values, e.Cause) }
	return values
}

func Wrap(kind error, op, entity, id, message string, cause error) error {
	return &Error{Kind: kind, Op: op, Entity: entity, ID: id, Message: message, Cause: cause}
}

func Code(err error) string {
	switch {
	case errors.Is(err, ErrUnauthorized): return "unauthorized"
	case errors.Is(err, ErrForbidden): return "forbidden"
	case errors.Is(err, ErrNotFound): return "not_found"
	case errors.Is(err, ErrVersion): return "version_conflict"
	case errors.Is(err, ErrConflict): return "conflict"
	case errors.Is(err, ErrCapacity): return "capacity_exhausted"
	case errors.Is(err, ErrExpired): return "expired"
	case errors.Is(err, ErrUnavailable): return "unavailable"
	case errors.Is(err, ErrInvalidState): return "invalid_state"
	case errors.Is(err, ErrInvalid): return "invalid_input"
	default: return "internal"
	}
}
