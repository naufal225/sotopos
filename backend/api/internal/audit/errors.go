package audit

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var (
	ErrValidation   = errors.New("validation error")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrNotFound     = errors.New("not found")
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
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

func publicMessage(err error) string {
	switch {
	case errors.Is(err, ErrValidation):
		if msg := strings.TrimSpace(strings.TrimPrefix(err.Error(), ErrValidation.Error()+":")); msg != "" && msg != ErrValidation.Error() {
			return msg
		}
		return "Invalid request"
	case errors.Is(err, ErrUnauthorized):
		return http.StatusText(http.StatusUnauthorized)
	case errors.Is(err, ErrForbidden):
		return http.StatusText(http.StatusForbidden)
	case errors.Is(err, ErrNotFound):
		return "Not Found"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return http.StatusText(http.StatusServiceUnavailable)
	default:
		return http.StatusText(http.StatusInternalServerError)
	}
}