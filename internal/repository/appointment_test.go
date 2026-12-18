package repository

import (
	"context"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
)

func TestRoadTestDateStorageParity(t *testing.T) {
	forEachStore(t, func(t *testing.T, store Store) {
		ctx := context.Background()
		now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
		driver, err := store.EnsureDriver(ctx, "appointment-driver", now)
		if err != nil {
			t.Fatal(err)
		}
		other, err := store.EnsureDriver(ctx, "other-driver", now)
		if err != nil {
			t.Fatal(err)
		}
		tracker := func(id int64) model.Tracker {
			t.Helper()
			got, err := store.GetTracker(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		if got := tracker(driver.ID).Profile.RoadTestDate; got != nil {
			t.Fatalf("new driver has appointment %v", got)
		}

		date := time.Date(2027, 3, 4, 0, 0, 0, 0, time.UTC)
		saved, err := store.UpdateProfile(ctx, driver.ID, model.ProfileChange{TotalHours: 12, NightHours: 2, RoadTestDate: &date}, now)
		if err != nil {
			t.Fatal(err)
		}
		if model.DateValue(saved.Profile.RoadTestDate) != "2027-03-04" {
			t.Fatalf("saved appointment = %v", saved.Profile.RoadTestDate)
		}
		got := tracker(driver.ID).Profile
		if model.DateValue(got.RoadTestDate) != "2027-03-04" || got.TotalHours != 12 {
			t.Fatalf("reloaded profile = %+v", got)
		}
		if tracker(other.ID).Profile.RoadTestDate != nil {
			t.Fatal("appointment leaked to another driver")
		}

		// Callers share no date pointer with the store.
		*got.RoadTestDate = time.Time{}
		*saved.Profile.RoadTestDate = time.Time{}
		date = time.Time{}
		if model.DateValue(tracker(driver.ID).Profile.RoadTestDate) != "2027-03-04" {
			t.Fatal("stored appointment changed through a returned or passed pointer")
		}

		// An hours-only change keeps the date the caller sends back, and a
		// nil date clears it.
		kept := model.ProfileChange{TotalHours: 14, NightHours: 2, RoadTestDate: tracker(driver.ID).Profile.RoadTestDate}
		if _, err := store.UpdateProfile(ctx, driver.ID, kept, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if model.DateValue(tracker(driver.ID).Profile.RoadTestDate) != "2027-03-04" {
			t.Fatal("appointment lost on an hours save")
		}
		kept.RoadTestDate = nil
		if _, err := store.UpdateProfile(ctx, driver.ID, kept, now.Add(2*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if got := tracker(driver.ID).Profile.RoadTestDate; got != nil {
			t.Fatalf("cleared appointment = %v", got)
		}
	})
}
