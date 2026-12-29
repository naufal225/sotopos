package static

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServiceOpen(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "product.png")
	require.NoError(t, os.WriteFile(filePath, []byte("image"), 0o600))

	svc := NewService(dir)
	got, err := svc.Open(context.Background(), "product.png")

	require.NoError(t, err)
	require.Equal(t, filePath, got)
}

func TestServiceOpenRejectsUnsafeAndMissingFiles(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "subdir"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".hidden"), []byte("secret"), 0o600))

	svc := NewService(dir)
	cases := []string{
		"",
		".",
		"..",
		"../product.png",
		"subdir/product.png",
		`subdir\product.png`,
		".hidden",
		"missing.png",
		"subdir",
	}

	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := svc.Open(context.Background(), name)
			require.ErrorIs(t, err, ErrNotFound)
		})
	}
}

func TestServiceOpenCanceledContext(t *testing.T) {
	svc := NewService(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := svc.Open(ctx, "product.png")

	require.ErrorIs(t, err, context.Canceled)
}

func TestHTTPStatus(t *testing.T) {
	require.Equal(t, 200, HTTPStatus(nil))
	require.Equal(t, 404, HTTPStatus(ErrNotFound))
	require.Equal(t, 503, HTTPStatus(context.Canceled))
	require.Equal(t, 503, HTTPStatus(context.DeadlineExceeded))
	require.Equal(t, 500, HTTPStatus(errors.New("boom")))
}
