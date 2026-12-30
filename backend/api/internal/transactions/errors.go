package transactions

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var (
	ErrValidation          = errors.New("validation error")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrForbidden           = errors.New("forbidden")
	ErrDeviceInactive      = errors.New("device inactive")
	ErrNotFound            = errors.New("not found")
	ErrIdempotencyConflict = errors.New("transaction conflict")
	ErrInvalidTransition   = errors.New("invalid state transition")
)

func validationError(message string) error {
	return fmt.Errorf("%w: %s", ErrValidation, message)
}

func HTTPStatus(err error) int {
	switch {
	case errors.Is(err, ErrValidation):
		return http.StatusBadRequest
	case errors.Is(err, ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrDeviceInactive):
		return http.StatusForbidden
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrIdempotencyConflict):
		return http.StatusConflict
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return http.StatusServiceUnavailable
	case errors.Is(err, ErrIdempotencyConflict), errors.Is(err, ErrInvalidTransition):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func publicMessage(err error) string {
	switch {
	case errors.Is(err, ErrValidation):
		if message := strings.TrimSpace(strings.TrimPrefix(err.Error(), ErrValidation.Error()+":")); message != "" && message != ErrValidation.Error() {
			return message
		}
		return "Invalid request"
	case errors.Is(err, ErrUnauthorized):
		return http.StatusText(http.StatusUnauthorized)
	case errors.Is(err, ErrForbidden):
		return http.StatusText(http.StatusForbidden)
	case errors.Is(err, ErrDeviceInactive):
		return "Device is not active"
	case errors.Is(err, ErrNotFound):
		return "Not Found"
	case errors.Is(err, ErrIdempotencyConflict):
		return "Transaction ID already exists with different data"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return http.StatusText(http.StatusServiceUnavailable)
	case errors.Is(err, ErrInvalidTransition):
		return "Current status does not allow this action"
	default:
		return http.StatusText(http.StatusInternalServerError)
	}
}
