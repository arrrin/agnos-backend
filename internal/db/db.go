// Package db owns the Postgres connection pool and the embedded schema
// migrations. Keeping migrations in the binary means `docker compose up` gets a
// ready database with no extra tooling in the image.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Open dials Postgres, waits for it to accept connections and returns the pool.
// docker compose starts the API and the database together, so a bounded retry
// is the difference between a clean boot and a crash loop.
func Open(ctx context.Context, dsn string, retries int, retryDelay time.Duration) (*sql.DB, error) {
	pool, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	pool.SetMaxOpenConns(25)
	pool.SetMaxIdleConns(5)
	pool.SetConnMaxLifetime(time.Hour)

	for attempt := 1; ; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = pool.PingContext(pingCtx)
		cancel()
		if err == nil {
			return pool, nil
		}
		if attempt >= retries {
			pool.Close()
			return nil, fmt.Errorf("ping postgres after %d attempts: %w", attempt, err)
		}

		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(retryDelay):
		}
	}
}

// Migrate applies every embedded migration that has not run yet, each in its
// own transaction, in filename order.
func Migrate(ctx context.Context, pool *sql.DB) error {
	const createTable = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`
	if _, err := pool.ExecContext(ctx, createTable); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		applied, err := isApplied(ctx, pool, name)
		if err != nil {
			return err
		}
		if applied {
			continue
		}
		if err := applyMigration(ctx, pool, name); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
	}
	return nil
}

func isApplied(ctx context.Context, pool *sql.DB, version string) (bool, error) {
	var exists bool
	err := pool.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check migration %s: %w", version, err)
	}
	return exists, nil
}

func applyMigration(ctx context.Context, pool *sql.DB, name string) error {
	contents, err := migrationFS.ReadFile("migrations/" + name)
	if err != nil {
		return err
	}

	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Statements are executed one at a time rather than as a single batch:
	// whether a driver accepts several commands in one Exec depends on which
	// wire protocol it picks, and this way it never matters.
	for _, statement := range splitStatements(string(contents)) {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("%s: %w", firstLine(statement), err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
		return err
	}
	return tx.Commit()
}

// splitStatements breaks a migration file into individual SQL statements.
//
// It splits on semicolons outside of string literals and line comments, which
// is enough for this project's DDL. It deliberately does not understand
// dollar-quoted bodies ($$ ... $$), so migrations must not define functions;
// adding one would mean reaching for a real migration tool instead.
func splitStatements(sqlText string) []string {
	var (
		statements    []string
		current       strings.Builder
		inString      bool
		inLineComment bool
	)

	runes := []rune(sqlText)
	for i := 0; i < len(runes); i++ {
		ch := runes[i]

		switch {
		case inLineComment:
			if ch == '\n' {
				inLineComment = false
			}
		case inString:
			// '' inside a literal is an escaped quote, not the end of it.
			if ch == '\'' {
				if i+1 < len(runes) && runes[i+1] == '\'' {
					current.WriteRune(ch)
					i++
				} else {
					inString = false
				}
			}
		case ch == '\'':
			inString = true
		case ch == '-' && i+1 < len(runes) && runes[i+1] == '-':
			inLineComment = true
			i++
			continue
		case ch == ';':
			if trimmed := strings.TrimSpace(current.String()); trimmed != "" {
				statements = append(statements, trimmed)
			}
			current.Reset()
			continue
		}

		if !inLineComment {
			current.WriteRune(ch)
		}
	}

	if trimmed := strings.TrimSpace(current.String()); trimmed != "" {
		statements = append(statements, trimmed)
	}
	return statements
}

// firstLine is used to point at the offending statement in migration errors.
func firstLine(statement string) string {
	if idx := strings.IndexByte(statement, '\n'); idx >= 0 {
		return statement[:idx]
	}
	return statement
}
