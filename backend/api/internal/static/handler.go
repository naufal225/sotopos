package static

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	svc    Service
	logger *slog.Logger
}

func NewHandler(svc Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{svc: svc, logger: logger}
}

func (h *Handler) GetProductImage(c *gin.Context) {
	filename := c.Param("filename")
	path, err := h.svc.Open(c.Request.Context(), filename)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			h.logger.Error("serve product image failed",
				"error", err,
				"filename", filename,
			)
		}
		code := HTTPStatus(err)
		c.JSON(code, ErrorResponse{Error: http.StatusText(code)})
		return
	}

	c.File(path)
}
