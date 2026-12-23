package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestOverlappingSkillSavesReturnConsistentReadiness(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		f := newFormFixture(t, backend, time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC), time.UTC)
		bodies := f.concurrentSaves(t, []string{quickStop, "/requirements/backing"}, url.Values{"rating": {"good"}})
		last := 0
		for _, body := range bodies {
			if !strings.Contains(body, `href="#requirement-quick-stop"`) && !strings.Contains(body, `href="#requirement-backing"`) {
				last++
			}
		}
		if last != 1 {
			t.Fatalf("got %d responses reflecting both saves, want one", last)
		}
	})
}

func TestOverlappingProfileSavesCelebrateOnce(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		start := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
		f := newFormFixture(t, backend, start, time.UTC)
		f.save(t, "/profile", f.profileForm(t, "5", "0", "2025-01-01"))
		// Both requests have the exact same save time.
		form := f.profileForm(t, "10", "0", "2025-01-01")
		results := make(chan *httptest.ResponseRecorder, 2)
		for range 2 {
			go func() { results <- f.submit(t, "/profile", form) }()
		}
		first, second := <-results, <-results
		if first.Code != http.StatusOK {
			first, second = second, first
		}
		if !strings.Contains(requireOK(t, first), "milestone-banner") ||
			second.Code != http.StatusBadRequest || !strings.Contains(second.Body.String(), "hours changed") {
			t.Fatal("expected one celebration and one stale save rejection")
		}
	})
}

func TestProfileSaveCelebratesOnlyTheSaveThatCrossesAMilestone(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		at := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
		f := newFormFixture(t, backend, at, time.UTC)
		submit := func(total string) string {
			t.Helper()
			return f.save(t, "/profile", f.profileForm(t, total, "0", "2025-01-01"))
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
