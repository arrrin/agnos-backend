package config_test

import (
	"testing"
	"time"

	"github.com/agnos-assignment/hospital-middleware/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/hospital")
	t.Setenv("JWT_SECRET", "a-sufficiently-long-secret")
	// Clear the optional variables so an ambient environment cannot mask the
	// defaults this test is about.
	for _, key := range []string{"APP_ENV", "HTTP_PORT", "JWT_TTL", "HIS_HOSPITAL_A_BASE_URL", "HIS_TIMEOUT"} {
		t.Setenv(key, "")
	}

	cfg, err := config.Load()
	require.NoError(t, err)

	assert.Equal(t, "development", cfg.AppEnv)
	assert.Equal(t, "8080", cfg.HTTPPort)
	assert.Equal(t, time.Hour, cfg.JWTTTL)
	assert.Equal(t, "https://hospital-a.api.co.th", cfg.HISHospitalABase)
	assert.Equal(t, 10*time.Second, cfg.HISTimeout)
}

func TestLoad_Overrides(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("JWT_SECRET", "a-sufficiently-long-secret")
	t.Setenv("APP_ENV", "production")
	t.Setenv("HTTP_PORT", "9000")
	t.Setenv("JWT_TTL", "15m")
	t.Setenv("HIS_TIMEOUT", "3") // bare numbers are read as seconds

	cfg, err := config.Load()
	require.NoError(t, err)

	assert.Equal(t, "production", cfg.AppEnv)
	assert.Equal(t, "9000", cfg.HTTPPort)
	assert.Equal(t, 15*time.Minute, cfg.JWTTTL)
	assert.Equal(t, 3*time.Second, cfg.HISTimeout)
}

func TestLoad_RejectsMissingOrWeakSecrets(t *testing.T) {
	tests := map[string]struct {
		databaseURL string
		jwtSecret   string
		wantErr     string
	}{
		"no database url": {"", "a-sufficiently-long-secret", "DATABASE_URL"},
		"no jwt secret":   {"postgres://localhost/db", "", "JWT_SECRET"},
		"short secret":    {"postgres://localhost/db", "tooshort", "at least 16"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", tc.databaseURL)
			t.Setenv("JWT_SECRET", tc.jwtSecret)

			_, err := config.Load()

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}
