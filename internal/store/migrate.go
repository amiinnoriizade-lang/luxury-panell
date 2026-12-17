package store

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire database connection: %w", err)
	}
	defer conn.Release()
	if err = pool.Ping(ctx); err != nil {
		return fmt.Errorf("database ping: %w", err)
	}
	if _, err = conn.Exec(ctx, "SELECT pg_advisory_lock(731942681)"); err != nil {
		return fmt.Errorf("lock migrations: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock(731942681)")
	}()

	var exists bool
	if err = conn.QueryRow(ctx, "SELECT to_regclass('public.schema_migrations') IS NOT NULL").Scan(&exists); err != nil {
		return fmt.Errorf("check migration table: %w", err)
	}
	if !exists {
		initial, readErr := migrationFiles.ReadFile("migrations/000001_initial_schema.up.sql")
		if readErr != nil {
			return fmt.Errorf("read initial migration: %w", readErr)
		}
		if err = applyMigration(ctx, conn, "000001_initial_schema", initial, 0); err != nil {
			return err
		}
	}

	var current int64
	if err = conn.QueryRow(ctx, "SELECT COALESCE(MAX(version),0) FROM schema_migrations").Scan(&current); err != nil {
		return fmt.Errorf("read migration version: %w", err)
	}
	names, err := fs.Glob(migrationFiles, "migrations/*.up.sql")
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	sort.Strings(names)
	for _, name := range names {
		base := path.Base(name)
		parts := strings.SplitN(base, "_", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid migration filename %q", base)
		}
		version, parseErr := strconv.ParseInt(parts[0], 10, 64)
		if parseErr != nil {
			return fmt.Errorf("invalid migration version in %q: %w", base, parseErr)
		}
		if version <= current {
			continue
		}
		raw, readErr := migrationFiles.ReadFile(name)
		if readErr != nil {
			return fmt.Errorf("read migration %s: %w", base, readErr)
		}
		if err = applyMigration(ctx, conn, base, raw, version); err != nil {
			return err
		}
		current = version
	}
	return nil
}

// applyMigration executes the schema change and records its version in the
// same transaction. A failed statement cannot leave an unrecorded partial
// migration behind.
func applyMigration(ctx context.Context, conn *pgxpool.Conn, name string, raw []byte, version int64) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin migration %s: %w", name, err)
	}
	if _, err = tx.Conn().Exec(ctx, string(raw), pgx.QueryExecModeSimpleProtocol); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("execute migration %s: %w", name, err)
	}
	if version > 0 {
		if _, err = tx.Exec(ctx, "INSERT INTO schema_migrations(version) VALUES($1) ON CONFLICT DO NOTHING", version); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("record migration %s: %w", name, err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("commit migration %s: %w", name, err)
	}
	return nil
}
