package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/config"
	"github.com/drywaters/permitpal/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

func forEachStore(t *testing.T, run func(*testing.T, Store)) {
	t.Helper()
	t.Run("memory", func(t *testing.T) {
		run(t, NewMemoryStore(time.Now()))
	})
	t.Run("postgres", func(t *testing.T) {
		run(t, NewPostgresStore(testdb.NewWithLegacyData(t)))
	})
}

func TestNewStoreMigratesEmptyDatabaseToLatestVersion(t *testing.T) {
	pool, databaseURL := testdb.NewEmptyWithURL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	store, closeStore, err := NewStore(ctx, &config.Config{DataStore: config.DataStorePostgres, DatabaseURL: databaseURL})
	if err != nil {
		t.Fatalf("NewStore on an empty database: %v", err)
	}
	defer closeStore()
	testdb.RequireAllApplied(t, pool)
	if err := store.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	// With real Goose history, migration 006 removes the seed on a fresh install.
	var rows int
	if err := pool.QueryRow(ctx, `select (select count(*) from drivers) + (select count(*) from app_profile) + (select count(*) from requirement_items)`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("%d seeded rows left after a fresh install (%v)", rows, err)
	}
	driver, err := store.EnsureDriver(ctx, "caleb", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tracker, err := store.GetTracker(ctx, driver.ID)
	if err != nil || len(tracker.Requirements) != 17 {
		t.Fatalf("caleb's first login got %d skills (%v), want a fresh 17", len(tracker.Requirements), err)
	}
}

func TestInitTimeoutFitsHealthcheckStartPeriod(t *testing.T) {
	// The Dockerfile and Swarm stack allow 30s before health failures count.
	if initTimeout != 30*time.Second {
		t.Fatalf("initTimeout = %v, want the 30s healthcheck start period", initTimeout)
	}
}

// The init deadline must bound the migration step even when the caller's
// context has no deadline of its own.
func TestNewPostgresStoreInitDeadlineBoundsMigration(t *testing.T) {
	_, databaseURL := testdb.NewEmptyWithURL(t)
	steps := postgresInit{
		// The real Postgres connection and ping share this budget with migration.
		timeout: 2 * time.Second,
		migrate: func(ctx context.Context, _ *pgxpool.Pool) error {
			<-ctx.Done()
			return ctx.Err()
		},
	}
	done := make(chan error, 1)
	go func() {
		_, closeStore, err := newPostgresStore(context.Background(), databaseURL, steps)
		if err == nil {
			closeStore()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("newPostgresStore error = %v, want deadline exceeded", err)
		}
		if !strings.Contains(err.Error(), "apply migrations") {
			t.Fatalf("error %q does not name the migration step", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("migration was not bounded by the init deadline")
	}
}

// A failed migration must stop startup rather than serve an unmigrated schema.
func TestNewPostgresStoreFailsWhenMigrationFails(t *testing.T) {
	_, databaseURL := testdb.NewEmptyWithURL(t)
	wantErr := errors.New("migration boom")
	steps := postgresInit{
		timeout: initTimeout,
		migrate: func(context.Context, *pgxpool.Pool) error { return wantErr },
	}
	store, closeStore, err := newPostgresStore(context.Background(), databaseURL, steps)
	if err == nil {
		closeStore()
		t.Fatalf("newPostgresStore returned store %v, want an error", store)
	}
	if !errors.Is(err, wantErr) || !strings.Contains(err.Error(), "apply migrations") {
		t.Fatalf("newPostgresStore error = %v, want apply migrations error wrapping %v", err, wantErr)
	}
}
