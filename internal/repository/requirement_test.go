package repository

import (
	"context"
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

// The previous release writes skills directly without locking app_profile.
// Hold its update open until the new save has reached the same skill.
func TestNotesPreserveConcurrentLegacyRating(t *testing.T) {
	db := testdb.NewWithLegacyData(t)
	store := NewPostgresStore(db)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	driver, err := store.EnsureDriver(ctx, "aiden", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = legacy.Rollback(ctx) }()
	_, err = legacy.Exec(ctx, `update requirement_items set status='good', rated_on='2026-10-27'
		where driver_id=$1 and key='quick-stop'`, driver.ID)
	if err != nil {
		t.Fatal(err)
	}

	change := model.RequirementChange{Key: "quick-stop", Notes: "Kept both edits"}
	var saved model.Tracker
	done := make(chan error, 1)
	go func() {
		var saveErr error
		saved, saveErr = store.UpdateRequirement(ctx, driver.ID, change)
		done <- saveErr
	}()
	// Wait for actual contention rather than assuming a goroutine schedule.
	for {
		var blocked bool
		err = legacy.QueryRow(ctx, `select exists (
			select from pg_locks where not granted and pg_backend_pid() = any(pg_blocking_pids(pid))
		)`).Scan(&blocked)
		if err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := legacy.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	stored, err := store.GetTracker(ctx, driver.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tracker := range []model.Tracker{saved, stored} {
		got, _ := model.RequirementByKey(tracker.Requirements, change.Key)
		if got.Rating != model.RatingGood || model.DateValue(got.RatedOn) != "2026-10-27" || got.Notes != change.Notes {
			t.Fatalf("lost concurrent edits: %+v", got)
		}
	}
}
