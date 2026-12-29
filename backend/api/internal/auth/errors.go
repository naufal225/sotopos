package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var (
	ErrValidation               = errors.New("validation error")
	ErrInvalidCredentials       = errors.New("invalid credentials")
	ErrInvalidRefreshToken      = errors.New("invalid refresh token")
	ErrUnauthorized             = errors.New("unauthorized")
	ErrForbidden                = errors.New("forbidden")
	ErrNotFound                 = errors.New("not found")
	ErrPairingCodeUnavailable   = errors.New("pairing code unavailable")
	ErrPairingTargetUnavailable = errors.New("pairing target unavailable")
	ErrTooManyPairingCodes      = errors.New("too many active pairing codes")
	ErrPINNotConfigured         = errors.New("pin not configured")
	ErrInvalidPIN               = errors.New("invalid pin")
)

func validationError(message string) error {
	return fmt.Errorf("%w: %s", ErrValidation, message)
}

func HTTPStatus(err error) int {
	switch {
	case errors.Is(err, ErrValidation):
		return http.StatusBadRequest
	case errors.Is(err, ErrInvalidCredentials),
		errors.Is(err, ErrInvalidRefreshToken),
		errors.Is(err, ErrUnauthorized),
		errors.Is(err, ErrInvalidPIN):
		return http.StatusUnauthorized
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrPairingTargetUnavailable),
		errors.Is(err, ErrTooManyPairingCodes),
		errors.Is(err, ErrPINNotConfigured):
		return http.StatusConflict
	case errors.Is(err, ErrPairingCodeUnavailable):
		return http.StatusGone
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return http.StatusServiceUnavailable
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
	case errors.Is(err, ErrInvalidCredentials):
		return "Invalid email or password"
	case errors.Is(err, ErrInvalidRefreshToken):
		return "Invalid refresh token"
	case errors.Is(err, ErrUnauthorized):
		return http.StatusText(http.StatusUnauthorized)
	case errors.Is(err, ErrForbidden):
		return http.StatusText(http.StatusForbidden)
	case errors.Is(err, ErrNotFound):
		return "Not Found"
	case errors.Is(err, ErrPairingCodeUnavailable):
		return "Pairing code is invalid, expired, or already used"
	case errors.Is(err, ErrPairingTargetUnavailable):
		return "Pairing target is not eligible"
	case errors.Is(err, ErrTooManyPairingCodes):
		return "Too many active pairing codes for this cashier"
	case errors.Is(err, ErrPINNotConfigured):
		return "PIN is not configured for this account"
	case errors.Is(err, ErrInvalidPIN):
		return "Invalid PIN"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return http.StatusText(http.StatusServiceUnavailable)
	default:
		return http.StatusText(http.StatusInternalServerError)
	}
}
