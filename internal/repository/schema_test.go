package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
	"github.com/drywaters/permitpal/internal/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMultiDriverMigrationRollbackPreservesCalebHistory(t *testing.T) {
	pool := testdb.NewEmpty(t)
	testdb.ApplySQL(t, pool, 1, 3)
	snapshot := func() string {
		t.Helper()
		var history string
		err := pool.QueryRow(t.Context(), `
			select json_build_object(
				'profile', (select row_to_json(p) from (
					select permit_issue_date, total_hours, night_hours, updated_at from app_profile
				) p),
				'requirements', (select json_agg(r order by sort_order) from (
					select key, title, description, status, rated_on, notes, sort_order, updated_at
					from requirement_items
				) r)
			)::text`).Scan(&history)
		if err != nil {
			t.Fatal(err)
		}
		return history
	}

	before := snapshot()
	testdb.RollbackSQL(t, pool, 3)
	testdb.ApplySQL(t, pool, 3, 3)
	if snapshot() != before {
		t.Fatal("migration 003 down/up changed Caleb history")
	}
}

func TestNightHoursConstraintMigration(t *testing.T) {
	ctx := context.Background()
	constraintValidated := func(t *testing.T, pool *pgxpool.Pool) bool {
		t.Helper()
		var validated bool
		if err := pool.QueryRow(ctx, `select convalidated from pg_constraint where conrelid = 'app_profile'::regclass and conname = 'app_profile_night_hours_within_total'`).Scan(&validated); err != nil {
			t.Fatal(err)
		}
		return validated
	}
	saveHours := func(pool *pgxpool.Pool, driverID int64, total, night float64) error {
		_, err := pool.Exec(ctx, `insert into app_profile (driver_id,total_hours,night_hours) values ($1,$2,$3) on conflict (driver_id) do update set total_hours=excluded.total_hours,night_hours=excluded.night_hours`, driverID, total, night)
		return err
	}

	t.Run("existing data within the rule", func(t *testing.T) {
		pool := testdb.NewEmpty(t)
		testdb.ApplySQL(t, pool, 1, 5)
		if !constraintValidated(t, pool) {
			t.Fatal("constraint was not validated although every row satisfies it")
		}
		if err := saveHours(pool, 1, 3, 4); err == nil || !strings.Contains(err.Error(), "app_profile_night_hours_within_total") {
			t.Fatalf("night hours above total were saved: %v", err)
		}
	})

	t.Run("existing row breaks the rule", func(t *testing.T) {
		pool := testdb.NewEmpty(t)
		testdb.ApplySQL(t, pool, 1, 4)
		var aiden int64
		if err := pool.QueryRow(ctx, `insert into drivers (username, display_name) values ('aiden', 'Aiden') returning id`).Scan(&aiden); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `insert into app_profile (driver_id, total_hours, night_hours) values ($1, 3, 5)`, aiden); err != nil {
			t.Fatal(err)
		}
		testdb.ApplySQL(t, pool, 5, 5)
		if constraintValidated(t, pool) {
			t.Fatal("constraint marked valid over a row that breaks it")
		}
		var total, night float64
		if err := pool.QueryRow(ctx, `select total_hours, night_hours from app_profile where driver_id = $1`, aiden).Scan(&total, &night); err != nil || total != 3 || night != 5 {
			t.Fatalf("existing row changed to total=%v night=%v (%v)", total, night, err)
		}
		if err := saveHours(pool, aiden, 3, 5); err == nil {
			t.Fatal("re-saving night hours above total was accepted")
		}
		if err := saveHours(pool, aiden, 6, 5); err != nil {
			t.Fatalf("a corrected save failed: %v", err)
		}
	})
}

func TestUnusedSeedIsRemovedFromNewInstalls(t *testing.T) {
	ctx := context.Background()
	// install applies migrations 001-005 and records them as goose does:
	// 000-002 applied created ago and 003-005 applied migrated ago.
	install := func(t *testing.T, created, migrated time.Duration) *pgxpool.Pool {
		t.Helper()
		pool := testdb.NewEmpty(t)
		testdb.ApplySQL(t, pool, 1, 5)
		if _, err := pool.Exec(ctx, `create table goose_db_version (id serial primary key, version_id bigint not null, is_applied boolean not null, tstamp timestamp default now())`); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `insert into goose_db_version (version_id, is_applied, tstamp) select v, true, localtimestamp - case when v < 3 then $1::interval else $2::interval end from generate_series(0, 5) v`,
			fmt.Sprintf("%d seconds", int(created.Seconds())), fmt.Sprintf("%d seconds", int(migrated.Seconds()))); err != nil {
			t.Fatal(err)
		}
		return pool
	}
	calebTracker := func(t *testing.T, pool *pgxpool.Pool) (int, error) {
		t.Helper()
		store := NewPostgresStore(pool)
		driver, err := store.DriverByUsername(ctx, "caleb")
		if err != nil {
			return 0, err
		}
		requirements, err := store.getRequirements(ctx, driver.ID)
		return len(requirements), err
	}

	t.Run("new install", func(t *testing.T) {
		pool := install(t, 0, 0)
		testdb.ApplySQL(t, pool, 6, 6)
		if _, err := calebTracker(t, pool); !errors.Is(err, ErrNotFound) {
			t.Fatalf("seeded caleb driver still present: %v", err)
		}
		var rows int
		if err := pool.QueryRow(ctx, `select (select count(*) from app_profile) + (select count(*) from requirement_items)`).Scan(&rows); err != nil || rows != 0 {
			t.Fatalf("%d seeded rows left (%v)", rows, err)
		}
		if _, err := NewPostgresStore(pool).EnsureDriver(ctx, "caleb", time.Now()); err != nil {
			t.Fatal(err)
		}
		if skills, err := calebTracker(t, pool); err != nil || skills != 17 {
			t.Fatalf("caleb's first login got %d skills (%v), want a fresh 17", skills, err)
		}
	})

	t.Run("original install", func(t *testing.T) {
		pool := install(t, 150*24*time.Hour, 7*24*time.Hour)
		testdb.ApplySQL(t, pool, 6, 6)
		if skills, err := calebTracker(t, pool); err != nil || skills != 13 {
			t.Fatalf("original tracker has %d skills (%v), want 13", skills, err)
		}
	})

	t.Run("install created by an earlier goose run", func(t *testing.T) {
		// Someone may have signed in to the seeded tracker since, without saving.
		pool := install(t, 2*time.Hour, 2*time.Hour)
		testdb.ApplySQL(t, pool, 6, 6)
		if skills, err := calebTracker(t, pool); err != nil || skills != 13 {
			t.Fatalf("tracker has %d skills (%v), want 13", skills, err)
		}
	})

	t.Run("new install whose seed was used", func(t *testing.T) {
		pool := install(t, 0, 0)
		store := NewPostgresStore(pool)
		caleb, err := store.DriverByUsername(ctx, "caleb")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.UpdateRequirement(ctx, caleb.ID, model.Requirement{Key: "backing", Rating: model.RatingGood}); err != nil {
			t.Fatal(err)
		}
		testdb.ApplySQL(t, pool, 6, 6)
		if skills, err := calebTracker(t, pool); err != nil || skills != 13 {
			t.Fatalf("used tracker has %d skills (%v), want 13", skills, err)
		}
	})

	t.Run("without goose records", func(t *testing.T) {
		pool := testdb.NewEmpty(t)
		testdb.ApplySQL(t, pool, 1, 6)
		if skills, err := calebTracker(t, pool); err != nil || skills != 13 {
			t.Fatalf("tracker has %d skills (%v), want 13", skills, err)
		}
	})
}
