package main

import (
	"fmt"
	"log/slog"

	"github.com/gin-gonic/gin"

	"sotopos/internal/config"
	"sotopos/internal/health"
	"sotopos/internal/middleware"
	"sotopos/internal/static"
)

func newRouter(cfg config.Config, logger *slog.Logger, readiness health.ReadinessChecker) (*gin.Engine, error) {
	gin.SetMode(ginMode(cfg.AppEnv))

	r := gin.New()
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("set trusted proxies: %w", err)
	}
	r.Use(middleware.RequestLogger(logger), middleware.Recovery(logger))

	root := r.Group("/")
	health.RegisterRoutes(root, health.NewHandler(health.NewService(readiness), logger))
	static.RegisterRoutes(root, static.NewHandler(static.NewService(cfg.ProductStorageDir), logger))

	return r, nil
}

func ginMode(appEnv string) string {
	if appEnv == "production" {
		return gin.ReleaseMode
	}
	return gin.DebugMode
}
