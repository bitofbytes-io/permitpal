// Package testdb provides isolated Postgres schemas for tests.
package testdb

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewEmpty returns a pool whose search_path is a new empty schema in the
// disposable database named by PERMITPAL_TEST_DATABASE_URL. The test is
// skipped when the variable is unset, and the schema is dropped on cleanup.
func NewEmpty(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, _, _ := newEmpty(t)
	return pool
}

// NewEmptyWithURL is NewEmpty that also returns a database URL selecting the
// same schema, for code (or a child process) that opens its own connections.
// That needs PERMITPAL_TEST_DATABASE_URL to be a postgres:// or postgresql://
// URL, as in CI and the README.
func NewEmptyWithURL(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	pool, databaseURL, schema := newEmpty(t)
	schemaURL, err := WithQueryParam(databaseURL, "search_path", schema)
	if err != nil {
		t.Fatal(err)
	}
	return pool, schemaURL
}

// newEmpty creates the schema and returns a pool on it, the database URL from
// the environment, and the schema name.
func newEmpty(t *testing.T) (*pgxpool.Pool, string, string) {
	t.Helper()
	databaseURL := os.Getenv("PERMITPAL_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("PERMITPAL_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schemaName := fmt.Sprintf("permitpal_test_%x", random)
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schemaName
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, databaseURL, schemaName
}

// WithQueryParam returns the postgres:// or postgresql:// URL rawURL with the
// query parameter key set to value, replacing any existing value so pgx sees
// it once.
func WithQueryParam(rawURL, key, value string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse database URL: %w", err)
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return "", fmt.Errorf("database URL must use the postgres:// or postgresql:// scheme")
	}
	query := u.Query()
	query.Set(key, value)
	u.RawQuery = query.Encode()
	return u.String(), nil
}
