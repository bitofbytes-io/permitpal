package repository

import (
	"context"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
)

func TestRequirementMasteryRoundTrip(t *testing.T) {
	factories := map[string]func(*testing.T) Store{
		"memory": func(t *testing.T) Store { return NewMemoryStore(time.Now()) },
		"postgres": func(t *testing.T) Store {
			pool := testSchemaPool(t)
			migrate(t, pool, 1, allMigrations)
			return NewPostgresStore(pool)
		},
	}
	for name, factory := range factories {
		t.Run(name, func(t *testing.T) {
			store := factory(t)
			ctx := context.Background()
			today := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
			driver, err := store.EnsureDriver(ctx, "aiden", today)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []model.Requirement{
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
				for _, got := range []model.Requirement{saved, stored} {
					if got.Rating != want.Rating || model.DateValue(got.RatedOn) != model.DateValue(want.RatedOn) || got.Notes != want.Notes {
						t.Fatalf("got %+v, want %+v", got, want)
					}
				}
			}
		})
	}
}
