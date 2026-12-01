// Package migrate applies the embedded Goose migrations at startup.
package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"time"

	"github.com/drywaters/permitpal/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// Apply runs any pending SQL migrations bundled with the binary. It uses the
// same goose_db_version table as the goose CLI (`make migrate`), so versions
// already applied by hand are never re-run. The session advisory lock it takes
// serializes app replicas only, not the goose CLI.
func Apply(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	return apply(ctx, pool, migrations.Files, logger, lock.DefaultLockID, startupLockRetries)
}

func apply(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS, logger *slog.Logger, lockID int64, lockRetries uint64) (retErr error) {
	// One deadline includes connection acquisition, lock waiting, SQL, and the
	// final version check. Cleanup has a separate, bounded allowance.
	ctx, cancel := context.WithTimeout(ctx, StartupTimeout)
	defer cancel()
	defer func() {
		if err := ctx.Err(); err != nil {
			// Do not log the SQL or connection details from a canceled operation.
			retErr = fmt.Errorf("migrate: startup interrupted: %w", err)
		}
	}()
	locker, err := lock.NewPostgresSessionLocker(
		lock.WithLockID(lockID),
		lock.WithLockTimeout(1, lockRetries),
		lock.WithUnlockTimeout(1, unlockRetries),
	)
	if err != nil {
		return fmt.Errorf("migrate: create session locker: %w", err)
	}
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()

	provider, err := goose.NewProvider(goose.DialectPostgres, db, fsys,
		goose.WithSessionLocker(boundedUnlock{locker}),
		goose.WithDisableGlobalRegistry(true),
	)
	if err != nil {
		return fmt.Errorf("migrate: create goose provider: %w", err)
	}

	results, err := provider.Up(ctx)
	var partial *goose.PartialError
	if errors.As(err, &partial) {
		results = partial.Applied
	}
	for _, result := range results {
		logger.Info("migration applied",
			"source", path.Base(result.Source.Path),
			"duration", result.Duration)
	}
	if partial != nil && partial.Failed != nil {
		return fmt.Errorf("migrate: apply %s: %w", path.Base(partial.Failed.Source.Path), err)
	}
	if err != nil {
		return fmt.Errorf("migrate: goose up: %w", err)
	}

	// GetVersions reads without acquiring the session lock again. Up already
	// serialized pending work; logging must not restart the lock-wait budget.
	version, _, err := provider.GetVersions(ctx)
	if err != nil {
		return fmt.Errorf("migrate: read goose version: %w", err)
	}
	if len(results) == 0 {
		logger.Info("database migrations up to date", "version", version)
	} else {
		logger.Info("database migrations applied", "count", len(results), "version", version)
	}
	return nil
}

type boundedUnlock struct{ lock.SessionLocker }

func (l boundedUnlock) SessionUnlock(ctx context.Context, conn *sql.Conn) error {
	// Goose detaches cleanup from the startup deadline. Its retry limit bounds
	// the pauses between attempts, so set a deadline for the unlock query too.
	ctx, cancel := context.WithTimeout(ctx, unlockRetries*time.Second)
	defer cancel()
	return l.SessionLocker.SessionUnlock(ctx, conn)
}
