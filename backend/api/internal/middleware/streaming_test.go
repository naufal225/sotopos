package middleware

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStreamingClearsWriteTimeout(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	r := gin.New()
	r.GET("/stream", Streaming(logger), func(c *gin.Context) {
		c.Status(http.StatusOK)
		c.Writer.Flush()
		time.Sleep(250 * time.Millisecond)
		_, err := c.Writer.WriteString("data: ok\n\n")
		if err != nil {
			_ = c.Error(err)
			return
		}
		c.Writer.Flush()
	})

	ts := httptest.NewUnstartedServer(r)
	ts.Config.WriteTimeout = 100 * time.Millisecond
	ts.Start()
	defer ts.Close()

	resp, err := ts.Client().Get(ts.URL + "/stream")
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "data: ok\n\n", string(body))
}
