package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A pre-switch htmx tab has no dashboard header and cannot swap road markup.
// Keep its account menu, town and checklist usable without reloading drafts.
func TestTownTabSavesAfterSwitch(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		f := newFormFixture(t, backend, time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC), time.UTC)
		townSave := func(path string, form url.Values, want ...string) {
			t.Helper()
			form.Set("form_driver", f.driver.Username)
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("HX-Request", "true")
			res := f.serve(req)
			body := requireOK(t, res)
			if res.Header().Get("HX-Refresh") != "" || strings.Contains(body, `id="road-state"`) || strings.Contains(body, `id="mastered-count"`) {
				t.Fatal("town tab received an incompatible update")
			}
			for _, s := range append(want, `id="town-state"`, `id="town-head"`, `id="ready-estimate"`, `id="practice-focus"`) {
				if !strings.Contains(body, s) {
					t.Errorf("%s missing %s", path, s)
				}
			}
		}
		drive := f.withBaseline(t, url.Values{"add_day": {"1"}, "add_night": {"0"}})
		townSave("/save/drive", drive, `id="progress-panel"`, `class="account"`, `class="ticks"`, `id="drive-time"`)
		townSave("/save/profile", f.profileForm(t, "1.5", "0.5", ""), `class="account"`, `id="whats-left"`)
		townSave("/save/requirements/quick-stop", url.Values{"rating": {"good"}}, `id="practice-next"`, `class="car-icon car-good"`)
		p := f.load(t).Profile
		if p.TotalHours != 1.5 || p.NightHours != 0.5 || len(p.HourEntries) != 2 {
			t.Fatalf("unexpected profile after town saves: %+v", p)
		}
	})
}
