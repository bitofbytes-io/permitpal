package repository

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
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
	forEachStore(t, func(t *testing.T, store Store) {
		ctx := t.Context()
		today := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
		driver, err := store.EnsureDriver(ctx, "aiden", today)
		if err != nil {
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		for _, change := range []model.RequirementChange{
			{Key: "quick-stop", Rating: model.RatingGood, RatedOn: &today, KeepNotes: true},
			{Key: "quick-stop", Notes: "Kept both edits"},
		} {
			wg.Go(func() {
				if _, err := store.UpdateRequirement(ctx, driver.ID, change); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()

		tracker, err := store.GetTracker(ctx, driver.ID)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := model.RequirementByKey(tracker.Requirements, "quick-stop")
		if got.Rating != model.RatingGood || model.DateValue(got.RatedOn) != "2026-10-27" || got.Notes != "Kept both edits" {
			t.Fatalf("lost concurrent edits: %+v", got)
		}
	})
}
