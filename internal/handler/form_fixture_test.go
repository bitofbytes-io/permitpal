package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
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
	store := validationStore(t, backend, now)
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
