package migrate

import (
	"strings"
	"testing"

	"github.com/drywaters/permitpal/internal/testdb"
	"github.com/drywaters/permitpal/migrations"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestMinuteUpgradeRetainsOriginalTracker(t *testing.T) {
	pool := testdb.NewEmpty(t)
	ctx := t.Context()
	upgrade := func(version int64) {
		t.Helper()
		if err := applyIsolated(t, ctx, pool, migrationFS(t, version)); err != nil {
			t.Fatal(err)
		}
	}
	upgrade(5)
	// An existing install keeps the original driver through migration 006.
	if _, err := pool.Exec(ctx, "update goose_db_version set tstamp = now() - interval '1 year'"); err != nil {
		t.Fatal(err)
	}
	upgrade(8)
	if _, err := pool.Exec(ctx, `
		update app_profile set road_test_date='2027-03-12', total_hours=35.1;
		insert into hour_entries (driver_id, recorded_at, recorded_on, total_tenths, night_tenths)
		select id, '2026-05-11', '2026-05-11', 351, 60 from drivers where username='caleb'`); err != nil {
		t.Fatal(err)
	}
	snapshot := func() string {
		t.Helper()
		var data string
		err := pool.QueryRow(ctx, `select jsonb_build_array(to_jsonb(d),
			to_jsonb(p) - 'total_extra_minutes' - 'night_extra_minutes',
			(select jsonb_agg(to_jsonb(r) order by sort_order) from requirement_items r where driver_id=d.id),
			(select jsonb_agg(to_jsonb(e) - 'total_extra_minutes' - 'night_extra_minutes' order by id)
			 from hour_entries e where driver_id=d.id))::text
			from drivers d join app_profile p on p.driver_id=d.id where username='caleb'
			and (select count(*) from requirement_items where driver_id=d.id)=13
			and (select count(*) from hour_entries where driver_id=d.id)=2`).Scan(&data)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	before := snapshot()
	upgrade(testdb.ThroughLatest)
	if snapshot() != before {
		t.Fatal("migration changed original profile, checklist or journal")
	}
	var zero bool
	if err := pool.QueryRow(ctx, `select not exists (
		select from app_profile where total_extra_minutes<>0 or night_extra_minutes<>0
		union all select from hour_entries where total_extra_minutes<>0 or night_extra_minutes<>0)`).Scan(&zero); err != nil || !zero {
		t.Fatalf("nonzero initial minutes or query error: %v", err)
	}
}

func TestPreviousWriterCorrectsMinuteBalances(t *testing.T) {
	pool := testdb.NewEmpty(t)
	ctx := t.Context()
	if err := applyIsolated(t, ctx, pool, migrationFS(t, 9)); err != nil {
		t.Fatal(err)
	}
	// Seed exact times on a database that already ran 009.
	type correction struct {
		name                   string
		startTotal, startNight int // minutes
		total, night           int // old writer's tenths
		wantTotal, wantNight   int // minutes
	}
	cases := []correction{
		{"raise-night", 60, 59, 10, 10, 60, 60},
		{"lower-total", 67, 59, 9, 9, 59, 59},
		{"both-changed", 67, 59, 12, 12, 73, 73},
		{"ceiling", 59999, 59, 10000, 9, 60000, 59},
		{"both-at-ceiling", 59999, 59995, 10000, 10000, 60000, 60000},
		{"half-hour", 65, 58, 15, 9, 95, 58},
	}
	for _, c := range cases {
		_, err := pool.Exec(ctx, `with driver as (
			insert into drivers (username, display_name) values ($1, $1) returning id
		), profile as (
			insert into app_profile (driver_id,total_hours,night_hours,total_extra_minutes,night_extra_minutes)
			select id, ($2::int/6)/10.0, ($3::int/6)/10.0, $2%6, $3%6 from driver returning driver_id
		) insert into hour_entries (driver_id,recorded_at,recorded_on,total_tenths,night_tenths,total_extra_minutes,night_extra_minutes)
			select driver_id,now(),'2026-05-01',$2/6,$3/6,$2%6,$3%6 from profile`, c.name, c.startTotal, c.startNight)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := applyIsolated(t, ctx, pool, migrations.Files); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Mirror the previous release's signed-in save order, omitting both
			// remainder fields. A failure must not leave a partial save.
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			var id int64
			err = tx.QueryRow(ctx, `select driver_id from app_profile join drivers on driver_id=id
				where username=$1 and total_hours*60+total_extra_minutes=$2 and night_hours*60+night_extra_minutes=$3
				for update`, c.name, c.startTotal, c.startNight).Scan(&id)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, `insert into hour_entries (driver_id,recorded_at,recorded_on,total_tenths,night_tenths)
				values ($1,now(),'2026-05-12',$2,$3)`, id, c.total, c.night); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, `update app_profile set total_hours=$2::int/10.0,night_hours=$3::int/10.0
				where driver_id=$1`, id, c.total, c.night); err != nil {
				t.Fatal(err)
			}
			var ok bool
			err = tx.QueryRow(ctx, `select
				(total_hours*60)::int+p.total_extra_minutes=$2 and (night_hours*60)::int+p.night_extra_minutes=$3 and
				(select array_agg(total_tenths*6+total_extra_minutes order by id)=array[$4::int,$2::int]
				and array_agg(night_tenths*6+night_extra_minutes order by id)=array[$5::int,$3::int]
				from hour_entries where driver_id=p.driver_id)
				from app_profile p where driver_id=$1`, id, c.wantTotal, c.wantNight, c.startTotal, c.startNight).Scan(&ok)
			if err != nil || !ok {
				t.Fatalf("original snapshot changed or profile and journal disagree: %v", err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMinuteDowngradeProtectsJournal(t *testing.T) {
	pool := testdb.NewEmpty(t)
	ctx := t.Context()
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrationFS(t, 10), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	// The current profile is exactly one hour. A previous snapshot has minutes.
	if _, err := pool.Exec(ctx, `
		insert into drivers (username,display_name) values ('rollback','Rollback');
		insert into app_profile (driver_id,total_hours,night_hours)
			select id,1,0 from drivers where username='rollback';
		insert into hour_entries (driver_id,recorded_at,total_tenths,night_tenths,total_extra_minutes,night_extra_minutes)
			select id,now(),9,0,5,0 from drivers where username='rollback';
		insert into hour_entries (driver_id,recorded_at,total_tenths,night_tenths)
			select id,now(),10,0 from drivers where username='rollback'`); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Down(ctx); err == nil || !strings.Contains(err.Error(), "Cannot remove minute precision") {
		t.Fatalf("009 downgrade did not protect journal: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := pool.QueryRow(ctx, `select array_agg(total_tenths*6+total_extra_minutes order by id)=array[59,60]
		from hour_entries where driver_id=(select id from drivers where username='rollback')`).Scan(&ok); err != nil || !ok {
		t.Fatalf("journal changed during downgrade attempt: %v", err)
	}
}
