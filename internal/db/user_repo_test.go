package db

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUserRepoUpsertLogin(t *testing.T) {
	// This test requires a running Postgres. If not configured, skip.
	if os.Getenv("DB_HOST") == "" && os.Getenv("CI") == "" {
		t.Skip("DB not configured; set DB_HOST/DB_USER/DB_PASSWORD/DB_NAME to run")
	}

	cfg := LoadConfigFromEnv()
	d, err := Open(cfg)
	require.NoError(t, err)

	require.NoError(t, d.Gorm.AutoMigrate(&User{}))
	repo := NewUserRepository(d.Gorm)

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	addr := "0x0000000000000000000000000000000000000001"

	u1, err := repo.UpsertLogin(ctx, addr, now)
	require.NoError(t, err)
	require.Equal(t, UserIDFromAddress(addr), u1.ID)
	require.Equal(t, uint64(1), u1.LoginCount)
	require.Equal(t, now, u1.LastLoginAt)

	u2, err := repo.UpsertLogin(ctx, addr, now.Add(1*time.Minute))
	require.NoError(t, err)
	require.Equal(t, uint64(2), u2.LoginCount)
}
