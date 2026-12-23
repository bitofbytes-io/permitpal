package handler

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
)

func TestRoadTestAppointmentOnDashboard(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.Local)
		f := newFormFixture(t, backend, now, time.Local)
		form := func(permit, appointment, total, night string) url.Values {
			values := f.profileForm(t, total, night, permit)
			values.Set("road_test_date", appointment)
			return values
		}

		if body := f.dashboard(t); !strings.Contains(body, `id="road_test_date"`) || !strings.Contains(body, "Add the date you booked") {
			t.Fatalf("empty dashboard missing the appointment field or prompt: %s", body)
		}

		// The appointment is too early for both the hold and the observed pace.
		body := f.save(t, "/profile", form("2026-06-01", "2026-12-01", "12.5", "2.0"))
		for _, want := range []string{"<strong>15</strong> days to go", "Appointment is Dec 1, 2026", `data-warning="before_eligible"`, "must be Mar 1, 2027 or later", `data-warning="total_hours"`, `data-warning="night_hours"`} {
			if !strings.Contains(body, want) {
				t.Errorf("save response missing %q: %s", want, body)
			}
		}
		body = f.dashboard(t)
		for _, want := range []string{`value="2026-12-01"`, "<strong>15</strong> days to go", `data-warning="before_eligible"`} {
			if !strings.Contains(body, want) {
				t.Errorf("dashboard missing %q", want)
			}
		}

		// A form from before the field existed leaves the appointment alone.
		f.save(t, "/profile", f.profileForm(t, "13", "2.0", "2026-06-01"))
		if stored := f.load(t).Profile; model.DateValue(stored.RoadTestDate) != "2026-12-01" || stored.TotalHours != 13 {
			t.Fatalf("stored profile = %+v", stored)
		}

		// A distant appointment allows enough time even under the weekly cap.
		// A past appointment is kept without a warning too.
		for _, tt := range []struct{ date, want string }{
			{"2028-01-01", "<strong>411</strong> days to go"},
			{"2026-11-10", "Date has passed"},
		} {
			body := f.save(t, "/profile", form("2026-01-15", tt.date, "60", "10"))
			if !strings.Contains(body, tt.want) || strings.Contains(body, "appointment-warnings") {
				t.Fatalf("appointment %s: %s", tt.date, body)
			}
		}

		for _, bad := range []string{"not-a-date", "2026-02-30", "2026-13-01", "2026-12-01T12:00:00Z"} {
			f.requireRejected(t, "/profile", form("2026-01-15", bad, "20", "3"), "Road test appointment")
		}

		body = f.save(t, "/profile", form("2026-01-15", "", "60", "10"))
		if !strings.Contains(body, "Add the date you booked") || f.load(t).Profile.RoadTestDate != nil {
			t.Fatalf("appointment not cleared: %s", body)
		}
	})
}
