package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/middleware"
	"github.com/drywaters/permitpal/internal/model"
	"github.com/drywaters/permitpal/internal/repository"
	"github.com/go-chi/chi/v5"
)

// formFixture serves dashboard requests as Aiden. Tests can advance now between saves.
type formFixture struct {
	handler *DashboardHandler
	driver  model.Driver
	router  http.Handler
	now     time.Time
}

func newFormFixture(t *testing.T, backend string, now time.Time, loc *time.Location) *formFixture {
	t.Helper()
	store := validationStore(t, backend)
	driver, err := store.EnsureDriver(context.Background(), "aiden", now)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewDashboardHandler(store, loc)
	router := chi.NewRouter()
	f := &formFixture{handler: handler, driver: driver, router: router, now: now}
	handler.now = func() time.Time { return f.now }
	router.Get("/", handler.Dashboard)
	router.Post("/profile", handler.UpdateProfile)
	router.Post("/save/drive", handler.AddDrive)
	router.Post("/requirements/{key}", handler.UpdateRequirement)
	return f
}

func (f *formFixture) serve(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req.WithContext(middleware.WithDriver(req.Context(), f.driver)))
	return rec
}

func (f *formFixture) dashboard(t *testing.T) string {
	t.Helper()
	return requireOK(t, f.serve(httptest.NewRequest(http.MethodGet, "/", nil)))
}

func (f *formFixture) submit(t *testing.T, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("HX-Request", "true")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return f.serve(req)
}

func (f *formFixture) load(t *testing.T) model.Tracker {
	t.Helper()
	return trackerFor(t, f.handler.store, f.driver)
}

func trackerFor(t *testing.T, store repository.Store, driver model.Driver) model.Tracker {
	t.Helper()
	tracker, err := store.GetTracker(context.Background(), driver.ID)
	if err != nil {
		t.Fatal(err)
	}
	return tracker
}

func (f *formFixture) save(t *testing.T, path string, form url.Values) string {
	t.Helper()
	return requireOK(t, f.submit(t, path, form))
}

func requireOK(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// requireRejected posts a form that must get a 400 containing want (any body
// when want is empty) and leave the stored tracker untouched.
func (f *formFixture) requireRejected(t *testing.T, path string, form url.Values, want string) {
	t.Helper()
	before := f.load(t)
	rec := f.submit(t, path, form)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("status=%d body=%q, want 400 %q", rec.Code, rec.Body.String(), want)
	}
	if !reflect.DeepEqual(before, f.load(t)) {
		t.Fatal("rejected input changed the tracker")
	}
}

func profileForm(total, night, permit string) url.Values {
	return url.Values{"total_hours": {total}, "night_hours": {night}, "permit_issue_date": {permit}}
}

func (f *formFixture) concurrentSaves(t *testing.T, paths []string, form url.Values) []string {
	t.Helper()
	bodies := make([]string, len(paths))
	var wg sync.WaitGroup
	for i, path := range paths {
		wg.Go(func() {
			rec := f.submit(t, path, form)
			if rec.Code != http.StatusOK {
				t.Errorf("save %s: %d %s", path, rec.Code, rec.Body.String())
			}
			bodies[i] = rec.Body.String()
		})
	}
	wg.Wait()
	return bodies
}

func TestPartialPostsPreserveStoredProgress(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		f := newFormFixture(t, backend, time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), time.UTC)
		form := profileForm("15", "2", "2026-01-15")
		form.Set("road_test_date", "2027-01-01")
		f.save(t, "/profile", form)
		f.requireRejected(t, "/profile", nil, "Total hours")
		f.requireRejected(t, "/profile?total_hours=1&night_hours=0", url.Values{"road_test_date": {""}}, "Total hours")
		f.requireRejected(t, "/profile", url.Values{"total_hours": {"1"}}, "Night hours")
		f.requireRejected(t, "/profile", url.Values{"total_hours": {"1", "2"}, "night_hours": {"0"}}, "")
		f.save(t, "/profile?road_test_date=bad&permit_issue_date=bad", url.Values{"total_hours": {"15"}, "night_hours": {"2"}})
		p := f.load(t).Profile
		if model.DateValue(p.PermitIssueDate) != "2026-01-15" || model.DateValue(p.RoadTestDate) != "2027-01-01" || len(p.HourEntries) != 1 {
			t.Fatalf("omitted dates or journal changed: %+v", p)
		}

		calls := 0
		f.handler.now = func() time.Time { calls++; return f.now }
		f.save(t, quickStop, url.Values{"rating": {"good"}, "notes": {"first"}, "rated_on": {"2026-03-05"}})
		if calls != 1 {
			t.Fatalf("skill save read clock %d times", calls)
		}
		f.requireRejected(t, quickStop+"?rating=bad", nil, "rating or notes")
		f.save(t, quickStop+"?clear_rating=true", url.Values{"notes": {"second"}})
		req := f.load(t).Requirements[0]
		if req.Notes != "second" || req.Rating != model.RatingGood || model.DateValue(req.RatedOn) != "2026-03-05" {
			t.Fatalf("notes-only save: %+v", req)
		}
		f.save(t, quickStop, url.Values{"clear_rating": {"true"}})
		if req := f.load(t).Requirements[0]; req.Rating != model.RatingNotRated || req.Notes != "second" || req.RatedOn != nil {
			t.Fatalf("clear: %+v", req)
		}
	})
}

func TestAddDrive(t *testing.T) {
	const path = "/save/drive"
	forEachBackend(t, func(t *testing.T, backend string) {
		f := newFormFixture(t, backend, time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC), time.UTC)
		initial := profileForm("9.3", "1.7", "2025-09-15")
		initial.Set("road_test_date", "2026-10-15")
		f.save(t, "/profile", initial)
		drive := url.Values{
			"form_driver": {"aiden"}, "base_total": {"9.3"}, "base_night": {"1.7"},
			"base_entries": {"1"},
			"add_day":      {"0.5"}, "add_night": {"0.5"},
		}
		for key, value := range map[string]string{
			"form_driver": "caleb", "base_total": "9", "base_night": "1.5",
			"add_day": "-1", "add_night": "0.05", "base_entries": "",
		} {
			original := drive.Get(key)
			drive.Set(key, value)
			f.requireRejected(t, path, drive, "")
			drive.Set(key, original)
		}
		drive.Set("add_day", "999")
		f.requireRejected(t, path, drive, "cannot exceed")
		drive.Set("add_day", "0")
		drive.Set("add_night", "0")
		f.requireRejected(t, path, drive, "Enter driving time")
		drive.Set("add_day", "0.5")
		drive.Set("add_night", "0.5")

		// Both clicks were based on the same dashboard. Only one may succeed.
		results := make(chan int, 2)
		for range 2 {
			go func() { results <- f.submit(t, path, drive).Code }()
		}
		codes := map[int]int{}
		for range 2 {
			codes[<-results]++
		}
		if codes[200] != 1 || codes[400] != 1 {
			t.Fatalf("drive statuses = %v", codes)
		}
		f.requireRejected(t, path, drive, "hours changed")
		p := f.load(t).Profile
		if p.TotalHours != 10.3 || p.NightHours != 2.2 || len(p.HourEntries) != 2 ||
			model.DateValue(p.PermitIssueDate) != "2025-09-15" || model.DateValue(p.RoadTestDate) != "2026-10-15" {
			t.Fatalf("drive changed dates or recorded wrong hours: %+v", p)
		}
		if credit := model.CreditHours(p); credit.TotalHours != 10 || credit.NightHours != 2.2 {
			t.Fatalf("weekly credit = %+v", credit)
		}
		// A correction can restore the same totals. A retry of the old
		// quick add must not undo it, even with an identical timestamp.
		f.save(t, "/profile", initial)
		f.requireRejected(t, path, drive, "hours changed")
		drive.Set("base_entries", "3")
		f.save(t, path, drive)
	})
}
