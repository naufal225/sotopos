package main

import (
	"fmt"
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcgen "sotopos/db/generated"
	"sotopos/internal/audit"
	"sotopos/internal/auth"
	"sotopos/internal/catalog"
	"sotopos/internal/config"
	"sotopos/internal/health"
	"sotopos/internal/middleware"
	"sotopos/internal/platform"
	"sotopos/internal/static"
	"sotopos/internal/sync"
	"sotopos/internal/transactions"
	"sotopos/internal/notifications"
	"sotopos/internal/realtime"
)

func newRouter(cfg config.Config, logger *slog.Logger, pool *pgxpool.Pool) (*gin.Engine, error) {
	gin.SetMode(ginMode(cfg.AppEnv))

	r := gin.New()
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("set trusted proxies: %w", err)
	}
	r.Use(middleware.RequestLogger(logger), middleware.Recovery(logger))

	var readiness health.ReadinessChecker
	if pool != nil {
		readiness = pool
	}

	root := r.Group("/")
	health.RegisterRoutes(root, health.NewHandler(health.NewService(readiness), logger))
	static.RegisterRoutes(root, static.NewHandler(static.NewService(cfg.ProductStorageDir), logger))

	tokens := platform.NewTokenManager(
		cfg.Auth.JWTSecret,
		cfg.Auth.JWTIssuer,
		cfg.Auth.JWTAudience,
		cfg.Auth.AccessTTL,
	)
	limiter := middleware.NewRateLimiter(cfg.RateLimit)

	api := root.Group("/api/v1")

	authService := auth.NewService(pool, tokens, cfg.Auth, logger)
	auth.RegisterRoutes(api, auth.NewHandler(authService, limiter, logger), tokens)

	var notificationStore notifications.Store
	if pool != nil {
		notificationStore = sqlcgen.New(pool)
	}
	notifications.RegisterRoutes(api, notifications.NewHandler(notifications.NewService(notificationStore), logger), tokens)

	broker := realtime.NewBroker()
	realtime.RegisterRoutes(api, realtime.NewHandler(broker, logger), tokens, logger)

	var catalogStore catalog.Store
	if pool != nil {
		catalogStore = sqlcgen.New(pool)
	}
	catalog.RegisterRoutes(api, catalog.NewHandler(catalog.NewService(catalogStore), logger), tokens)

	transactions.RegisterRoutes(api, transactions.NewHandler(transactions.NewService(pool), limiter, logger), tokens)
	sync.RegisterRoutes(api, sync.NewHandler(sync.NewService(pool, logger), limiter, logger), tokens)

	var auditStore audit.Store
	if pool != nil {
		auditStore = sqlcgen.New(pool)
	}
	audit.RegisterRoutes(api, audit.NewHandler(audit.NewService(auditStore), logger), tokens)

	return r, nil
}

func ginMode(appEnv string) string {
	if appEnv == "production" {
		return gin.ReleaseMode
	}
	return gin.DebugMode
}