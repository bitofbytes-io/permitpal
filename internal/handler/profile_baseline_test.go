package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
	"github.com/drywaters/permitpal/internal/repository"
	"github.com/drywaters/permitpal/internal/testdb"
)

func TestOldTotalsFormsCannotRemoveMinutes(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		f := newFormFixture(t, backend, time.Now(), time.UTC)
		f.save(t, "/profile", f.profileForm(t, "49:35", "6:30", ""))
		for _, path := range []string{"/profile", "/save/profile"} {
			// A previous replica rendered only the tenths. Even a date-only
			// submission of that form would subtract five minutes.
			old := url.Values{"form_driver": {"aiden"}, "total_hours": {"49.5"},
				"night_hours": {"6.5"}, "road_test_date": {"2027-03-25"}}
			f.requireRejected(t, path, old, "Reload")
			old.Set("base_entries", "1")
			f.requireRejected(t, path, old, "Reload")
		}
	})
}

func TestNativeRetryKeepsOriginalHours(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		f := newFormFixture(t, backend, time.Now(), time.UTC)
		form := f.profileForm(t, "0", "0", "2099-01-01")
		form.Set("form_driver", "aiden")
		f.save(t, "/save/drive", url.Values{"form_driver": {"aiden"}, "base_entries": {"0"},
			"base_total": {"0"}, "base_night": {"0"}, "add_day": {"0:17"}, "add_night": {"0:05"}})
		req := httptest.NewRequest(http.MethodPost, "/save/profile", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res := f.serve(req)
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "in the future") {
			t.Fatalf("expected a validation retry, got %d", res.Code)
		}
		// Submit the actual returned inputs after correcting only the date.
		retry := url.Values{}
		for _, input := range regexp.MustCompile(`<input [^>]*name="([^"]+)"[^>]*value="([^"]*)"`).FindAllStringSubmatch(res.Body.String(), -1) {
			retry.Set(input[1], input[2])
		}
		retry.Set("permit_issue_date", "2025-01-01")
		f.requireRejected(t, "/save/profile", retry, "hours changed")
		if p := f.load(t).Profile; model.Minutes(p.TotalHours) != 22 || model.Minutes(p.NightHours) != 5 || len(p.HourEntries) != 1 {
			t.Fatalf("lost drive on retry: %+v", p)
		}
	})
}

func TestCorrectPre005Balance(t *testing.T) {
	pool := testdb.NewEmpty(t)
	// Reproduce a balance recorded before the night <= total constraint.
	for _, file := range testdb.Migrations(t) {
		up, _, _ := strings.Cut(string(file.SQL), "-- +goose Down")
		if _, err := pool.Exec(t.Context(), up); err != nil {
			t.Fatal(err)
		}
		if file.Version == 4 {
			if _, err := pool.Exec(t.Context(), "update app_profile set total_hours=3, night_hours=5"); err != nil {
				t.Fatal(err)
			}
		}
	}
	store := repository.NewPostgresStore(pool)
	driver, err := store.DriverByUsername(t.Context(), "caleb")
	if err != nil {
		t.Fatal(err)
	}
	f := newFormFixture(t, "memory", time.Now(), time.UTC)
	f.handler.store, f.driver = store, driver
	form := f.profileForm(t, "6", "5", "2025-07-24")
	form.Set("form_driver", driver.Username)
	form.Set("add_day", "3")
	form.Set("add_night", "0")
	f.requireRejected(t, "/save/drive", form, "Correct night hours")
	f.save(t, "/save/profile", form)
	p := f.load(t).Profile
	if p.TotalHours != 6 || p.NightHours != 5 || len(p.HourEntries) != 2 ||
		p.HourEntries[0].TotalMinutes != 180 || p.HourEntries[0].NightMinutes != 300 || !p.HourEntries[0].RecordedOn.IsZero() {
		t.Fatalf("correction changed opening balance: %+v", p)
	}
}
