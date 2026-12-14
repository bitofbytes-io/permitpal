package handler

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
	"github.com/drywaters/permitpal/internal/repository"
)

// bothRead holds each GetTracker call until two have been made, so two saves
// both read the stored hours before either writes them.
type bothRead struct {
	repository.Store
	arrived sync.WaitGroup
}

func (s *bothRead) GetTracker(ctx context.Context, driverID int64) (model.Tracker, error) {
	tracker, err := s.Store.GetTracker(ctx, driverID)
	s.arrived.Done()
	s.arrived.Wait()
	return tracker, err
}

func TestOverlappingProfileSavesCelebrateOnce(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		start := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
		f := newFormFixture(t, backend, start, time.UTC)
		f.save(t, "/profile", profileForm("5", "0", "2025-01-01"))
		store := &bothRead{Store: f.handler.store}
		store.arrived.Add(2)
		f.handler.store = store
		var calls atomic.Int64
		f.handler.now = func() time.Time { return start.Add(time.Duration(calls.Add(1)) * time.Minute) }
		bodies := make([]string, 2)
		var wg sync.WaitGroup
		for i := range bodies {
			wg.Go(func() {
				rec := f.submit(t, "/profile", profileForm("10", "0", "2025-01-01"))
				if rec.Code != http.StatusOK {
					t.Errorf("save %d: %d %s", i, rec.Code, rec.Body.String())
				}
				bodies[i] = rec.Body.String()
			})
		}
		wg.Wait()
		celebrated := 0
		for _, body := range bodies {
			if strings.Contains(body, "milestone-banner") {
				celebrated++
			}
		}
		if celebrated != 1 {
			t.Fatalf("%d of two overlapping saves celebrated the 10 hour milestone, want 1", celebrated)
		}
	})
}

func TestProfileSaveCelebratesOnlyTheSaveThatCrossesAMilestone(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		at := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
		f := newFormFixture(t, backend, at, time.UTC)
		submit := func(total string) string {
			t.Helper()
			return f.save(t, "/profile", profileForm(total, "0", "2025-01-01"))
		}
		if body := submit("5"); strings.Contains(body, "milestone-banner") {
			t.Fatalf("save below every line celebrated: %s", body)
		}
		f.now = f.now.AddDate(0, 0, 1)
		body := submit("12")
		if !strings.Contains(body, "milestone-banner") || !strings.Contains(body, "10 total hours") || !strings.Contains(body, `datetime="2026-01-06"`) {
			t.Fatalf("crossing 10 hours was not celebrated and dated: %s", body)
		}
		f.now = f.now.Add(time.Minute)
		if strings.Contains(submit("12"), "milestone-banner") {
			t.Fatal("resubmitting celebrated again")
		}
		// Dropping back below the line removes the badge; crossing again
		// celebrates again, with the new date.
		f.now = f.now.AddDate(0, 0, 1)
		if body := submit("8"); strings.Contains(body, "milestone-banner") || strings.Contains(body, `datetime="2026-01-06"`) {
			t.Fatalf("correction kept the badge or celebrated: %s", body)
		}
		f.now = f.now.AddDate(0, 0, 1)
		if body := submit("10"); !strings.Contains(body, "milestone-banner") || !strings.Contains(body, `datetime="2026-01-08"`) {
			t.Fatalf("re-crossing was not celebrated with the new date: %s", body)
		}
	})
}
