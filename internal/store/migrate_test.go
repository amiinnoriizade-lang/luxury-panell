package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestApplyMigrationRollsBackDDLAndVersionOnFailure(t *testing.T) {
	dsn := os.Getenv("LUXURY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("LUXURY_TEST_DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConnConfig.Database != "luxury_test" {
		t.Fatalf("refusing to use database %q; integration tests require luxury_test", cfg.ConnConfig.Database)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "CREATE TEMP TABLE schema_migrations(version BIGINT PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`CREATE TEMP TABLE migration_atomic_probe(id INTEGER);
INSERT INTO migration_atomic_probe(id) VALUES (1);
SELECT * FROM luxury_intentionally_missing_table;`)
	if err := applyMigration(ctx, conn, "test_atomic_failure", raw, 987654321); err == nil {
		t.Fatal("expected migration failure")
	}

	var probeExists bool
	if err := conn.QueryRow(ctx, "SELECT to_regclass('pg_temp.migration_atomic_probe') IS NOT NULL").Scan(&probeExists); err != nil {
		t.Fatal(err)
	}
	if probeExists {
		t.Fatal("DDL from failed migration was not rolled back")
	}

	var recorded int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM pg_temp.schema_migrations WHERE version=987654321").Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded != 0 {
		t.Fatal("failed migration version was recorded")
	}
}
