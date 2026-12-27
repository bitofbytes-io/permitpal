package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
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
	router.Post("/save/profile", handler.UpdateProfile)
	router.Post("/save/drive", handler.AddDrive)
	router.Post("/requirements/{key}", handler.UpdateRequirement)
	router.Post("/save/requirements/{key}", handler.UpdateRequirement)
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
	req.Header.Set("X-PermitPal-Dashboard", "road")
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

func (f *formFixture) profileForm(t *testing.T, total, night, permit string) url.Values {
	t.Helper()
	return f.withBaseline(t, url.Values{"total_hours": {total}, "night_hours": {night}, "permit_issue_date": {permit}})
}

func (f *formFixture) withBaseline(t *testing.T, form url.Values) url.Values {
	t.Helper()
	p := f.load(t).Profile
	form.Set("base_total", model.FormatHours(p.TotalHours))
	form.Set("base_night", model.FormatHours(p.NightHours))
	form.Set("base_entries", strconv.Itoa(len(p.HourEntries)))
	return form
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
		form := f.profileForm(t, "15", "2", "2026-01-15")
		form.Set("road_test_date", "2027-01-01")
		f.save(t, "/profile", form)
		f.requireRejected(t, "/profile", f.withBaseline(t, url.Values{}), "Total hours")
		f.requireRejected(t, "/profile?total_hours=1&night_hours=0", f.withBaseline(t, url.Values{"road_test_date": {""}}), "Total hours")
		f.requireRejected(t, "/profile", f.withBaseline(t, url.Values{"total_hours": {"1"}}), "Night hours")
		f.requireRejected(t, "/profile", url.Values{"total_hours": {"1", "2"}, "night_hours": {"0"}}, "")
		f.save(t, "/profile?road_test_date=bad&permit_issue_date=bad", f.withBaseline(t, url.Values{"total_hours": {"15"}, "night_hours": {"2"}}))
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
		initial := f.profileForm(t, "9.3", "1.7", "2025-09-15")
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
		f.save(t, "/profile", f.withBaseline(t, initial))
		f.requireRejected(t, path, drive, "hours changed")
		drive.Set("base_entries", "3")
		f.save(t, path, drive)
	})
}

func TestMinuteDrivesAndCorrections(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		f := newFormFixture(t, backend, time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC), time.UTC)
		f.save(t, "/profile", f.profileForm(t, "9.3", "1.7", "2025-09-15"))
		drive := url.Values{
			"form_driver": {"aiden"}, "base_total": {"9.3"}, "base_night": {"1.7"},
			"base_entries": {"1"}, "add_day": {"0:45"}, "add_night": {"0:17"},
		}
		for _, invalid := range []string{"1:60", "1:-1", ":12", "1:2", "1:2.5", "1000:01"} {
			drive.Set("add_day", invalid)
			f.requireRejected(t, "/save/drive", drive, "Enter driving time")
		}
		drive.Set("add_day", "0:45")
		f.save(t, "/save/drive", drive)
		f.requireRejected(t, "/save/drive", drive, "hours changed")
		got := f.load(t).Profile
		if got.TotalHours != model.Hours(620) || got.NightHours != model.Hours(119) || len(got.HourEntries) != 2 {
			t.Fatalf("minute drive lost precision: %+v", got)
		}
		if c := model.CreditHours(got); c.TotalHours != 10 || c.NightHours != model.Hours(119) || !model.WeeklyCreditChart(c, f.now).Weeks[model.ChartWeeks-1].Capped {
			t.Fatalf("credit=%+v", c)
		}
		dates := f.profileForm(t, "10:20", "1:59", "2025-09-14")
		dates.Set("base_entries", "1")
		dates.Set("base_total", "9.3")
		dates.Set("base_night", "1.7")
		f.requireRejected(t, "/profile", dates, "hours changed")
		dates.Set("base_entries", "2")
		dates.Set("base_total", "10:20")
		dates.Set("base_night", "1:59")
		f.save(t, "/profile", dates)
		if updated := f.load(t).Profile; !reflect.DeepEqual(updated.HourEntries, got.HourEntries) || model.DateValue(updated.PermitIssueDate) != "2025-09-14" {
			t.Fatalf("date edit changed the journal: %+v", updated)
		}

		f.now = f.now.AddDate(0, 0, 7)
		drive.Set("base_total", "10:20")
		drive.Set("base_night", "1:59")
		drive.Set("base_entries", "2")
		drive.Set("add_day", "0:00")
		drive.Set("add_night", "0:01")
		f.save(t, "/save/drive", drive)
		if c := model.CreditHours(f.load(t).Profile); c.TotalHours != model.Hours(601) || c.NightHours != 2 {
			t.Fatalf("single night minute in new week: %+v", c)
		}
		f.save(t, "/profile", f.profileForm(t, "10:20", "1:59", "2025-09-14"))
		if c := model.CreditHours(f.load(t).Profile); c.TotalHours != 10 || c.NightHours != model.Hours(119) {
			t.Fatalf("minute correction=%+v", c)
		}
	})
}

func TestHourFormatRoundTripsEveryMinute(t *testing.T) {
	for i := 0; i <= model.MaxRecordedHours*60; i++ {
		want := model.Hours(i)
		got, err := parseHours(model.FormatHours(want))
		if err != nil || got != want {
			t.Fatalf("minute %d returned %v, %v", i, got, err)
		}
	}
}
