package handler

import (
	"context"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
)

const quickStop = "/requirements/quick-stop"

func TestRequirementValidation(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		// "now" is 2026-05-01 in the app time zone.
		f := newFormFixture(t, backend, time.Date(2026, 5, 1, 0, 0, 0, 0, time.Local), time.Local)
		for _, date := range []string{"not-a-date", "2026-02-30", "2026-13-01", "2026-01-15T12:00:00Z"} {
			for _, status := range []string{"good", "fair"} {
				t.Run("invalid-date/"+status+"/"+date, func(t *testing.T) {
					form := url.Values{"rating": {status}, "notes": {"must not be saved"}, "rated_on": {date}}
					f.requireRejected(t, quickStop, form, "Last rated date")
				})
			}
		}
		t.Run("future-rated-on-date", func(t *testing.T) {
			form := url.Values{"rating": {"good"}, "rated_on": {"2026-05-02"}}
			f.requireRejected(t, quickStop, form, "Last rated date cannot be in the future")
		})
		t.Run("clearing-a-saved-future-date", func(t *testing.T) {
			// A rating saved before future dates were rejected can still be cleared.
			req, _ := model.RequirementByKey(f.load(t).Requirements, "turn-about")
			future := f.now.AddDate(0, 0, 3)
			req.Rating, req.RatedOn = model.RatingGood, &future
			if _, err := f.handler.store.UpdateRequirement(context.Background(), f.driver.ID, req); err != nil {
				t.Fatal(err)
			}
			f.save(t, "/requirements/turn-about", url.Values{"rating": {"good"}, "rated_on": {future.Format("2006-01-02")}, "clear_rating": {"true"}})
			if cleared, _ := model.RequirementByKey(f.load(t).Requirements, "turn-about"); cleared.Rating != model.RatingNotRated || cleared.RatedOn != nil {
				t.Fatalf("requirement not cleared: %+v", cleared)
			}
		})
		f.requireRejected(t, quickStop, url.Values{"rating": {"fair"}, "notes": {strings.Repeat("a", maxNotesChars+1)}}, "Notes must be 1000 characters or fewer")
		for _, tt := range []struct {
			name, date, notes, wantDate string
		}{
			{"today", "2026-05-01", "updated", "2026-05-01"},
			{"past", "2026-01-15", "updated", "2026-01-15"},
			{"empty date", "", "updated", "2026-05-01"},
			{"blank date", "  ", "updated", "2026-05-01"},
			{"notes at rune limit", "", strings.Repeat("é", maxNotesChars), "2026-05-01"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				body := f.save(t, quickStop, url.Values{"rating": {"good"}, "notes": {tt.notes}, "rated_on": {tt.date}})
				req, ok := model.RequirementByKey(f.load(t).Requirements, "quick-stop")
				if !ok || req.Rating != model.RatingGood || req.Notes != tt.notes || model.DateValue(req.RatedOn) != tt.wantDate {
					t.Fatalf("unexpected saved requirement: %+v", req)
				}
				if !strings.Contains(body, "Saved") {
					t.Fatal("missing Saved feedback")
				}
			})
		}
	})
}

func TestRatingValuesAndDriverIsolation(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		ctx := context.Background()
		now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.Local)
		f := newFormFixture(t, backend, now, time.Local)
		caleb, err := f.handler.store.EnsureDriver(ctx, "caleb", now)
		if err != nil {
			t.Fatal(err)
		}
		before := trackerFor(t, f.handler.store, caleb)
		for _, rating := range []string{"mastered", "needs_practice", "great", "BAD"} {
			f.requireRejected(t, quickStop, url.Values{"rating": {rating}}, "Rating must be")
		}
		for _, rating := range []string{"bad", "fair", "good", "not_rated", ""} {
			body := f.save(t, quickStop, url.Values{"rating": {rating}, "notes": {"Aiden only"}})
			if !strings.Contains(body, `id="practice-focus"`) || !strings.Contains(body, `hx-swap-oob="outerHTML"`) {
				t.Fatal("response did not update practice focus out of band")
			}
			ratedOn := f.load(t).Requirements[0].RatedOn
			if rating == "" || rating == "not_rated" {
				if ratedOn != nil {
					t.Fatal("not rated kept date")
				}
			} else if model.DateValue(ratedOn) != "2026-05-01" {
				t.Fatal("rating missing today's date")
			}
		}
		f.save(t, "/profile", url.Values{"total_hours": {"20"}, "night_hours": {"3"}})
		after := trackerFor(t, f.handler.store, caleb)
		if !reflect.DeepEqual(before, after) {
			t.Fatal("Aiden update changed Caleb")
		}
		if backend == "postgres" {
			if len(after.Requirements) != 13 || after.Profile.TotalHours != 34.5 || after.Profile.NightHours != 6 || after.Requirements[0].Rating != model.RatingGood || model.DateValue(after.Requirements[0].RatedOn) != "2026-03-08" {
				t.Fatalf("Caleb migration failed: %+v", after)
			}
		}
	})
}

func TestClearRatingPreservesNotesAndUpdatesFocus(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		// Pin "now" after the submitted rated_on date.
		f := newFormFixture(t, backend, time.Date(2026, 5, 2, 0, 0, 0, 0, time.Local), time.Local)
		form := url.Values{"rating": {"good"}, "rated_on": {"2026-05-01"}, "notes": {"Keep this practice note"}}
		f.save(t, quickStop, form)
		form.Set("clear_rating", "true")
		body := f.save(t, quickStop, form)
		tracker := f.load(t)
		req := tracker.Requirements[0]
		if req.Rating != model.RatingNotRated || req.RatedOn != nil || req.Notes != "Keep this practice note" {
			t.Fatalf("cleared requirement=%+v", req)
		}
		if focus := model.NewDashboard(f.driver, tracker.Profile, tracker.Requirements, f.now).PracticeFocus; len(focus) == 0 || focus[0].Key != "quick-stop" {
			t.Fatal("clear did not restore practice focus")
		}
		if strings.Contains(body, `checked`) || !strings.Contains(body, `hx-swap-oob="outerHTML"`) || !strings.Contains(body, "Clear rating for Quick stop") {
			t.Fatal("clear response did not reset selection and refresh focus")
		}
	})
}
