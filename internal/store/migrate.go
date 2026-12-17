package store

import (
	"context"
	"embed"
	"fmt"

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

	if _, err := conn.Conn().Exec(ctx, "SELECT 1"); err != nil {
		return fmt.Errorf("database ping: %w", err)
	}
	var exists bool
	err = conn.QueryRow(ctx, "SELECT to_regclass('public.schema_migrations') IS NOT NULL").Scan(&exists)
	if err != nil {
		return fmt.Errorf("check migration table: %w", err)
	}
	if !exists {
		raw, readErr := migrationFiles.ReadFile("migrations/000001_initial_schema.up.sql")
		if readErr != nil {
			return readErr
		}
		if _, execErr := conn.Conn().Exec(ctx, string(raw), pgx.QueryExecModeSimpleProtocol); execErr != nil {
			return fmt.Errorf("apply migration 1: %w", execErr)
		}
	}
	var applied bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=2)").Scan(&applied); err != nil {
		return fmt.Errorf("read migration version: %w", err)
	}
	if !applied {
		raw, readErr := migrationFiles.ReadFile("migrations/000002_auth_sessions.up.sql")
		if readErr != nil {
			return readErr
		}
		if _, execErr := conn.Conn().Exec(ctx, string(raw), pgx.QueryExecModeSimpleProtocol); execErr != nil {
			return fmt.Errorf("apply migration 2: %w", execErr)
		}
		if _, execErr := conn.Exec(ctx, "INSERT INTO schema_migrations(version) VALUES(2) ON CONFLICT DO NOTHING"); execErr != nil {
			return fmt.Errorf("record migration 2: %w", execErr)
		}
	}
	return nil
}
