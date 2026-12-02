package repository

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresRepository(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	mustNoErr(t, err)
	cfg.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	mustNoErr(t, err)
	t.Cleanup(pool.Close)

	mustNoErr(t, Migrate(ctx, pool))
	mustNoErr(t, Migrate(ctx, pool))

	runContractTests(t, func(t *testing.T) WalletRepository {
		_, err := pool.Exec(ctx, `TRUNCATE operations, wallets`)
		mustNoErr(t, err)
		return NewPostgresWalletRepository(pool)
	})
}
