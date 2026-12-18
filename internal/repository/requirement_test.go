package repository

import (
	"context"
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
