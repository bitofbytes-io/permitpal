package migrate

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"io"
	"io/fs"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/drywaters/permitpal/internal/testdb"
	"github.com/drywaters/permitpal/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3/lock"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// testLockID keeps tests on separate schemas from contending on the same
// database-wide advisory lock.
func testLockID(t *testing.T) int64 {
	t.Helper()
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	id := int64(binary.BigEndian.Uint64(random[:]) >> 1)
	if id == 0 || id == lock.DefaultLockID {
		id = 1
	}
	return id
}

// applyIsolated applies fsys under the production budgets and a private lock ID.
func applyIsolated(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	t.Helper()
	return apply(ctx, pool, fsys, discard, testLockID(t), startupLockRetries)
}

// migrationFS copies the embedded files through the given Goose version.
func migrationFS(t *testing.T, through int64) fstest.MapFS {
	t.Helper()
	fsys := fstest.MapFS{}
	for _, file := range testdb.Migrations(t) {
		if file.Version <= through {
			fsys[file.Name] = &fstest.MapFile{Data: file.SQL}
		}
	}
	return fsys
}

func TestApplyFreshDatabaseThenNoop(t *testing.T) {
	pool := testdb.NewEmpty(t)
	ctx := context.Background()

	if err := Apply(ctx, pool, discard); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	testdb.RequireAllApplied(t, pool)
	if _, err := pool.Exec(ctx, `SELECT driver_id, road_test_date FROM app_profile LIMIT 1`); err != nil {
		t.Fatalf("app_profile schema: %v", err)
	}

	if err := Apply(ctx, pool, discard); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	testdb.RequireAllApplied(t, pool)
}

func TestApplyOnlyRunsPendingMigrations(t *testing.T) {
	pool := testdb.NewEmpty(t)
	ctx := context.Background()

	// Simulate a database migrated by the goose CLI before the latest file.
	files := testdb.Migrations(t)
	latest := files[len(files)-1]
	old := migrationFS(t, latest.Version-1)
	if err := applyIsolated(t, ctx, pool, old); err != nil {
		t.Fatalf("apply all but %s: %v", latest.Name, err)
	}
	if got := testdb.AppliedVersions(t, pool); len(got) != len(old) {
		t.Fatalf("applied versions = %v, want %d", got, len(old))
	}

	// Re-running earlier files would fail (for example CREATE TABLE drivers).
	if err := applyIsolated(t, ctx, pool, migrations.Files); err != nil {
		t.Fatalf("apply latest: %v", err)
	}
	testdb.RequireAllApplied(t, pool)
}

func TestApplyNewMigrationAndToleratesNewerDatabase(t *testing.T) {
	pool := testdb.NewEmpty(t)
	ctx := context.Background()

	next := migrationFS(t, testdb.ThroughLatest)
	next["999_noop.sql"] = &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT 1;\n\n-- +goose Down\nSELECT 1;\n")}
	if err := applyIsolated(t, ctx, pool, next); err != nil {
		t.Fatalf("apply with extra migration: %v", err)
	}
	got := testdb.AppliedVersions(t, pool)
	if got[len(got)-1] != 999 {
		t.Fatalf("applied versions = %v, want 999 last", got)
	}

	// Rolling back to an image without 999 must still start.
	if err := applyIsolated(t, ctx, pool, migrations.Files); err != nil {
		t.Fatalf("apply older file set: %v", err)
	}
}

func TestApplyFailsOnBrokenMigration(t *testing.T) {
	pool := testdb.NewEmpty(t)
	ctx := context.Background()

	broken := migrationFS(t, testdb.ThroughLatest)
	broken["999_broken.sql"] = &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT * FROM table_that_does_not_exist;\n")}
	err := applyIsolated(t, ctx, pool, broken)
	if err == nil || !strings.Contains(err.Error(), "999_broken.sql") {
		t.Fatalf("apply error = %v, want failure naming 999_broken.sql", err)
	}
	testdb.RequireAllApplied(t, pool)
}

func TestApplyConcurrentStartups(t *testing.T) {
	pool := testdb.NewEmpty(t)
	ctx := context.Background()

	const replicas = 3
	lockID := testLockID(t)
	errs := make([]error, replicas)
	var wg sync.WaitGroup
	for i := range replicas {
		replica, err := pgxpool.NewWithConfig(ctx, pool.Config())
		if err != nil {
			t.Fatal(err)
		}
		defer replica.Close()
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = apply(ctx, replica, migrations.Files, discard, lockID, startupLockRetries)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("replica %d: %v", i, err)
		}
	}
	testdb.RequireAllApplied(t, pool)
}
