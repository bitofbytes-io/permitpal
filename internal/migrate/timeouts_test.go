package migrate

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/drywaters/permitpal/internal/testdb"
	"github.com/drywaters/permitpal/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

// holdMigrationLock holds the advisory lock lockID on its own connection until
// the returned release func runs (or the test ends). Use a private testLockID
// so the lock doesn't stall migrations in other test packages.
func holdMigrationLock(t *testing.T, pool *pgxpool.Pool, lockID int64) func() {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", lockID); err != nil {
		conn.Release()
		t.Fatal(err)
	}
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, err := conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", lockID)
		conn.Release()
		if err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(release)
	return release
}

func TestApplyLockWaitIsBounded(t *testing.T) {
	for _, mode := range []string{"retry limit", "caller deadline", "caller cancellation"} {
		t.Run(mode, func(t *testing.T) {
			pool := testdb.NewEmpty(t)
			lockID := testLockID(t)
			release := holdMigrationLock(t, pool, lockID)
			maxElapsed := 2 * time.Second
			if mode == "retry limit" {
				// Allow for Goose's one-second retry pause plus setup and scheduling.
				maxElapsed = 5 * time.Second
			}
			budget := maxElapsed + time.Second
			if mode == "caller deadline" {
				budget = 150 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(context.Background(), budget)
			defer cancel()
			wantErr := context.DeadlineExceeded
			if mode == "caller cancellation" {
				wantErr = context.Canceled
				timer := time.AfterFunc(150*time.Millisecond, cancel)
				defer timer.Stop()
			}
			fsys := fstest.MapFS{"001_probe.sql": {Data: []byte("-- +goose Up\nCREATE TABLE deadline_probe (id INT);\n")}}
			start := time.Now()
			err := apply(ctx, pool, fsys, discard, lockID, 1)
			if mode == "retry limit" {
				if err == nil || !strings.Contains(err.Error(), "failed to acquire lock") {
					t.Fatalf("apply error = %v, want Goose lock acquisition failure", err)
				}
			} else if !errors.Is(err, wantErr) {
				t.Fatalf("apply error = %v, want %v", err, wantErr)
			}
			if elapsed := time.Since(start); elapsed > maxElapsed {
				t.Fatalf("lock wait took %v, want at most %v", elapsed, maxElapsed)
			}
			var versionTable *string
			if err := pool.QueryRow(context.Background(), "SELECT to_regclass('goose_db_version')::text").Scan(&versionTable); err != nil {
				t.Fatal(err)
			}
			// Goose may initialize its version table while checking for pending
			// work, but it must not record or execute a migration without the lock.
			if versionTable != nil && len(appliedVersions(t, pool)) != 0 {
				t.Fatal("lock waiter recorded a migration before acquiring the lock")
			}
			var probeTable *string
			if err := pool.QueryRow(context.Background(), "SELECT to_regclass('deadline_probe')::text").Scan(&probeTable); err != nil {
				t.Fatal(err)
			}
			if probeTable != nil {
				t.Fatal("lock waiter executed migration DDL")
			}
			release()
			if err := apply(context.Background(), pool, fsys, discard, lockID, startupLockRetries); err != nil {
				t.Fatalf("retry after releasing lock: %v", err)
			}
			if got := appliedVersions(t, pool); len(got) != 1 || got[0] != 1 {
				t.Fatalf("versions = %v, want [1]", got)
			}
		})
	}
}

func TestApplyInterruptedSQLRollsBackAndReleasesLock(t *testing.T) {
	for _, mode := range []string{"caller deadline", "caller cancellation"} {
		t.Run(mode, func(t *testing.T) {
			pool := testdb.NewEmpty(t)
			first := fstest.MapFS{"001_probe.sql": {Data: []byte("-- +goose Up\nCREATE TABLE deadline_probe (id INT);\n")}}
			// A private lock ID keeps this test's short deadline independent of
			// other packages that migrate (and so hold the shared lock) concurrently.
			lockID := testLockID(t)
			if err := apply(context.Background(), pool, first, discard, lockID, startupLockRetries); err != nil {
				t.Fatal(err)
			}
			pending := fstest.MapFS{
				"001_probe.sql": first["001_probe.sql"],
				"002_slow.sql":  {Data: []byte("-- +goose Up\nALTER TABLE deadline_probe ADD COLUMN note TEXT;\nSELECT pg_sleep(10) /* migration_cancel_probe */;\n")},
			}
			// The slow SQL sleeps far longer than the deadline, which leaves
			// ample margin to observe it start before the deadline expires.
			budget := 1500 * time.Millisecond
			wantErr := context.DeadlineExceeded
			if mode == "caller cancellation" {
				budget = 5 * time.Second
				wantErr = context.Canceled
			}
			ctx, cancel := context.WithTimeout(context.Background(), budget)
			defer cancel()
			done := make(chan error, 1)
			start := time.Now()
			go func() { done <- apply(ctx, pool, pending, discard, lockID, startupLockRetries) }()
			// Observe the SQL in PostgreSQL so cancellation definitely interrupts the
			// migration itself, after its ALTER TABLE and lock acquisition.
			waitCtx, stopWait := context.WithTimeout(context.Background(), 3*time.Second)
			defer stopWait()
			ticker := time.NewTicker(10 * time.Millisecond)
			defer ticker.Stop()
			for {
				var active bool
				if err := pool.QueryRow(waitCtx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND state = 'active' AND query LIKE '%pg_sleep(10)%migration_cancel_probe%')`).Scan(&active); err != nil {
					t.Fatal(err)
				}
				if active {
					break
				}
				select {
				case err := <-done:
					t.Fatalf("migration ended before slow SQL was observed: %v", err)
				case <-waitCtx.Done():
					t.Fatal("slow SQL never became active")
				case <-ticker.C:
				}
			}
			if mode == "caller cancellation" {
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, wantErr) {
					t.Fatalf("apply error = %v, want %v", err, wantErr)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("interrupted migration did not stop")
			}
			if elapsed := time.Since(start); elapsed > 4*time.Second {
				t.Fatalf("migration exceeded test budget: %v", elapsed)
			}
			if got := appliedVersions(t, pool); len(got) != 1 || got[0] != 1 {
				t.Fatalf("versions = %v, want [1]", got)
			}
			var columns int
			if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'deadline_probe' AND column_name = 'note'").Scan(&columns); err != nil {
				t.Fatal(err)
			}
			if columns != 0 {
				t.Fatal("canceled migration left partial DDL")
			}
			pending["002_slow.sql"].Data = []byte("-- +goose Up\nALTER TABLE deadline_probe ADD COLUMN note TEXT;\n")
			// A distinct pool proves the failed migration did not retain a session lock.
			retryPool, err := pgxpool.NewWithConfig(context.Background(), pool.Config())
			if err != nil {
				t.Fatal(err)
			}
			defer retryPool.Close()
			retryCtx, stopRetry := context.WithTimeout(context.Background(), 3*time.Second)
			defer stopRetry()
			if err := apply(retryCtx, retryPool, pending, discard, lockID, startupLockRetries); err != nil {
				t.Fatalf("retry after interruption: %v", err)
			}
			if got := appliedVersions(t, pool); len(got) != 2 || got[1] != 2 {
				t.Fatalf("retry versions = %v, want [1 2]", got)
			}
		})
	}
}

func TestApplyBoundsStalledUnlock(t *testing.T) {
	pool := testdb.NewEmpty(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Shadow the unlock function in this test's schema. Goose calls it with a
	// detached context, so the startup deadline alone cannot stop this query.
	if _, err := pool.Exec(ctx, `
		CREATE FUNCTION pg_advisory_unlock(bigint) RETURNS boolean LANGUAGE sql AS $$
			SELECT pg_catalog.pg_advisory_unlock($1) FROM pg_catalog.pg_sleep(12)
		$$
	`); err != nil {
		t.Fatal(err)
	}
	cfg := pool.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] += ",pg_catalog"
	stallingPool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer stallingPool.Close()

	fsys := fstest.MapFS{"001_probe.sql": {Data: []byte("-- +goose Up\nSELECT 1;\n")}}
	start := time.Now()
	err = applyIsolated(t, ctx, stallingPool, fsys)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "pg_advisory_unlock") {
		t.Fatalf("apply error = %v, want unlock deadline exceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 9*time.Second {
		t.Fatalf("unlock exceeded test budget: %v", elapsed)
	}
}

func TestApplyWaitsForAdvisoryLock(t *testing.T) {
	pool := testdb.NewEmpty(t)
	lockID := testLockID(t)
	release := holdMigrationLock(t, pool, lockID)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- apply(ctx, pool, migrations.Files, discard, lockID, startupLockRetries) }()
	select {
	case err := <-done:
		t.Fatalf("Apply finished while the lock was held: %v", err)
	case <-time.After(1500 * time.Millisecond):
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("apply after unlock: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("Apply did not finish after lock release")
	}
	if got := appliedVersions(t, pool); len(got) != embeddedCount(t) {
		t.Fatalf("versions = %v, want all embedded versions", got)
	}
}

func TestApplyLockIDsAreIndependent(t *testing.T) {
	pool := testdb.NewEmpty(t)
	held, other := testLockID(t), testLockID(t)
	if held == other {
		t.Fatal("testLockID returned the same lock ID twice")
	}
	holdMigrationLock(t, pool, held)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := apply(ctx, pool, migrations.Files, discard, other, startupLockRetries); err != nil {
		t.Fatalf("apply under a different lock ID waited on another holder: %v", err)
	}
	if got := appliedVersions(t, pool); len(got) != embeddedCount(t) {
		t.Fatalf("versions = %v, want all embedded versions", got)
	}
}
