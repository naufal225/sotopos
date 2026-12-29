package db

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"sotopos/internal/config"
)

func TestBuildDSNEscapesCredentialsAndParses(t *testing.T) {
	cfg := config.PostgresConfig{
		Host:     "localhost",
		Port:     5433,
		Database: "sotopos",
		User:     "user@name",
		Password: "p@ss:/word#1",
		SSLMode:  "disable",
	}

	parsed, err := pgxpool.ParseConfig(buildDSN(cfg))
	require.NoError(t, err)
	require.Equal(t, "localhost", parsed.ConnConfig.Host)
	require.Equal(t, uint16(5433), parsed.ConnConfig.Port)
	require.Equal(t, "sotopos", parsed.ConnConfig.Database)
	require.Equal(t, "user@name", parsed.ConnConfig.User)
	require.Equal(t, "p@ss:/word#1", parsed.ConnConfig.Password)
	require.Nil(t, parsed.ConnConfig.TLSConfig)
}

func TestBuildDSNWithSSLModeRequire(t *testing.T) {
	cfg := config.PostgresConfig{
		Host:     "db.internal",
		Port:     6432,
		Database: "sotopos_prod",
		User:     "sotopos_app",
		Password: "secret",
		SSLMode:  "require",
	}

	parsed, err := pgxpool.ParseConfig(buildDSN(cfg))
	require.NoError(t, err)
	require.Equal(t, "db.internal", parsed.ConnConfig.Host)
	require.Equal(t, uint16(6432), parsed.ConnConfig.Port)
	require.NotNil(t, parsed.ConnConfig.TLSConfig)
}
