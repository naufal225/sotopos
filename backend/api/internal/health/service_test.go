package health

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

type pingFunc func(ctx context.Context) error

func (f pingFunc) Ping(ctx context.Context) error {
	return f(ctx)
}

func TestServiceStatus(t *testing.T) {
	svc := NewService(nil)

	got, err := svc.Status(context.Background())

	require.NoError(t, err)
	require.Equal(t, Status{Status: "ok", Service: "sotopos-api"}, got)
}

func TestServiceStatusCanceledContext(t *testing.T) {
	svc := NewService(nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := svc.Status(ctx)

	require.ErrorIs(t, err, context.Canceled)
}

func TestServiceReadiness(t *testing.T) {
	called := false
	svc := NewService(pingFunc(func(ctx context.Context) error {
		called = true
		return nil
	}))

	err := svc.Readiness(context.Background())

	require.NoError(t, err)
	require.True(t, called)
}

func TestServiceReadinessWithoutDatabase(t *testing.T) {
	svc := NewService(nil)

	err := svc.Readiness(context.Background())

	require.ErrorIs(t, err, ErrServiceUnavailable)
}

func TestServiceReadinessPingFailure(t *testing.T) {
	pingErr := errors.New("connection refused")
	svc := NewService(pingFunc(func(ctx context.Context) error {
		return pingErr
	}))

	err := svc.Readiness(context.Background())

	require.ErrorIs(t, err, ErrServiceUnavailable)
	require.ErrorIs(t, err, pingErr)
}

func TestServiceReadinessCanceledContext(t *testing.T) {
	svc := NewService(pingFunc(func(ctx context.Context) error {
		return nil
	}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := svc.Readiness(ctx)

	require.ErrorIs(t, err, context.Canceled)
}

func TestHTTPStatus(t *testing.T) {
	require.Equal(t, http.StatusOK, HTTPStatus(nil))
	require.Equal(t, http.StatusServiceUnavailable, HTTPStatus(ErrServiceUnavailable))
	require.Equal(t, http.StatusServiceUnavailable, HTTPStatus(context.Canceled))
	require.Equal(t, http.StatusServiceUnavailable, HTTPStatus(context.DeadlineExceeded))
	require.Equal(t, http.StatusInternalServerError, HTTPStatus(errors.New("boom")))
}
