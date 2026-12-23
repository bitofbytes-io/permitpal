package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
	"github.com/drywaters/permitpal/internal/testdb"
)

func TestRequirementMasteryRoundTrip(t *testing.T) {
	forEachStore(t, func(t *testing.T, store Store) {
		ctx := context.Background()
		today := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
		driver, err := store.EnsureDriver(ctx, "aiden", today)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []model.RequirementChange{
			{Key: "quick-stop", Rating: model.RatingGood, RatedOn: &today, Notes: "Signed off"},
			{Key: "quick-stop", Rating: model.RatingFair, Notes: "Needs practice"},
		} {
			saved, err := store.UpdateRequirement(ctx, driver.ID, want)
			if err != nil {
				t.Fatal(err)
			}
			tracker, err := store.GetTracker(ctx, driver.ID)
			if err != nil {
				t.Fatal(err)
			}
			stored, ok := model.RequirementByKey(tracker.Requirements, want.Key)
			if !ok {
				t.Fatalf("missing %s", want.Key)
			}
			for _, got := range []model.Requirement{saved.Requirements[0], stored} {
				if got.Rating != want.Rating || model.DateValue(got.RatedOn) != model.DateValue(want.RatedOn) || got.Notes != want.Notes {
					t.Fatalf("got %+v, want %+v", got, want)
				}
			}
		}
	})
}

func TestUpdateUnknownRequirement(t *testing.T) {
	forEachStore(t, func(t *testing.T, store Store) {
		ctx := t.Context()
		driver, err := store.EnsureDriver(ctx, "aiden", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		_, err = store.UpdateRequirement(ctx, driver.ID, model.RequirementChange{Key: "missing", Notes: "Practice"})
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("unknown skill: got %v, want ErrNotFound", err)
		}
	})
}

func TestConcurrentRatingAndNotes(t *testing.T) {
	db := testdb.NewWithLegacyData(t)
	store := NewPostgresStore(db)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	today := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
	driver, err := store.EnsureDriver(ctx, "aiden", today)
	if err != nil {
		t.Fatal(err)
	}

	// Queue both current writers behind the same profile lock.
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `select 1 from app_profile where driver_id=$1 for update`, driver.ID); err != nil {
		t.Fatal(err)
	}
	changes := []model.RequirementChange{
		{Key: "quick-stop", Rating: model.RatingGood, RatedOn: &today, KeepNotes: true},
		{Key: "quick-stop", Notes: "Kept both edits"},
	}
	done := make(chan error, len(changes))
	for _, change := range changes {
		go func() {
			_, err := store.UpdateRequirement(ctx, driver.ID, change)
			done <- err
		}()
	}
	// The second writer can queue behind the first, so count both blocked sessions.
	for {
		var waiting int
		err := tx.QueryRow(ctx, `select count(distinct pid) from pg_locks
			where database=(select oid from pg_database where datname=current_database())
			and relation='app_profile'::regclass and locktype='relation'
			and cardinality(pg_blocking_pids(pid)) > 0`).Scan(&waiting)
		if err != nil {
			t.Fatalf("waiting for both saves to block on the profile: %v", err)
		}
		if waiting == len(changes) {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("save finished while the profile was locked: %v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	for range changes {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}

	tracker, err := store.GetTracker(ctx, driver.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := model.RequirementByKey(tracker.Requirements, "quick-stop")
	if got.Rating != model.RatingGood || model.DateValue(got.RatedOn) != "2026-10-27" || got.Notes != "Kept both edits" {
		t.Fatalf("lost concurrent edits: %+v", got)
	}
}
