package testdb

import (
	"cmp"
	"context"
	"io/fs"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
)

// ThroughLatest includes all remaining migrations in a version range.
const ThroughLatest int64 = math.MaxInt64

type Migration struct {
	Name    string
	Version int64
	SQL     []byte
}

// Migrations returns the embedded SQL files in Goose version order.
func Migrations(t *testing.T) []Migration {
	t.Helper()
	names, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil || len(names) == 0 {
		t.Fatalf("find embedded migrations: %v", err)
	}
	var files []Migration
	for _, name := range names {
		version, err := goose.NumericComponent(name)
		if err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
		data, err := migrations.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, Migration{name, version, data})
	}
	slices.SortFunc(files, func(a, b Migration) int { return cmp.Compare(a.Version, b.Version) })
	return files
}

// NewWithLegacyData applies all SQL without Goose history so migration 006
// keeps Caleb's original tracker, as on an existing install.
func NewWithLegacyData(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := NewEmpty(t)
	ApplySQL(t, pool, 1, ThroughLatest)
	return pool
}

// ApplySQL runs the Up sections from first through last without recording versions.
func ApplySQL(t *testing.T, pool *pgxpool.Pool, first, last int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	for _, file := range Migrations(t) {
		if file.Version < first || file.Version > last {
			continue
		}
		up, _ := file.sections(t)
		if _, err := pool.Exec(ctx, up); err != nil {
			t.Fatalf("apply %s: %v", file.Name, err)
		}
	}
}

// RollbackSQL runs a single embedded Down section without changing Goose history.
func RollbackSQL(t *testing.T, pool *pgxpool.Pool, version int64) {
	t.Helper()
	for _, file := range Migrations(t) {
		if file.Version != version {
			continue
		}
		_, down := file.sections(t)
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, down); err != nil {
			t.Fatalf("roll back %s: %v", file.Name, err)
		}
		return
	}
	t.Fatalf("no migration for version %d", version)
}

func (m Migration) sections(t *testing.T) (string, string) {
	t.Helper()
	up, down, ok := strings.Cut(string(m.SQL), "-- +goose Down")
	if !ok {
		t.Fatalf("migration %s has no down boundary", m.Name)
	}
	return up, down
}

// AppliedVersions returns the positive versions in Goose insertion order.
func AppliedVersions(t *testing.T, pool *pgxpool.Pool) []int64 {
	t.Helper()
	rows, err := pool.Query(t.Context(),
		`SELECT version_id FROM goose_db_version WHERE version_id > 0 AND is_applied ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	versions, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatal(err)
	}
	return versions
}

// RequireAllApplied checks that Goose applied every embedded migration exactly once.
func RequireAllApplied(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	var want []int64
	for _, file := range Migrations(t) {
		want = append(want, file.Version)
	}
	if got := AppliedVersions(t, pool); !slices.Equal(got, want) {
		t.Fatalf("applied versions = %v, want %v", got, want)
	}
}
