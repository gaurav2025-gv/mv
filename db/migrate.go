package db

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
)

func Migrate(database *sql.DB, dir string) error {
	ctx := context.Background()
	_, err := database.ExecContext(ctx, `
	CREATE TABLE IF NOT EXISTS schema_migrations (
			filename   TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, path := range files {
		name := filepath.Base(path)

		var exists bool
		err := database.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE filename = $1)",
			name,
		).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		if err := applyMigration(ctx, database, path, name); err != nil {
			return err
		}
		slog.Info("migration applied", "file", name)
	}

	return nil
}

func applyMigration(ctx context.Context, database *sql.DB, path, name string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, string(content)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO schema_migrations (filename) VALUES ($1)", name,
	); err != nil {
		return err
	}

	return tx.Commit()
}
