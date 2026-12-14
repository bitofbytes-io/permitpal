package handler

import (
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
)

func TestProfileValidation(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		// "now" is 2026-05-01 in the app time zone.
		f := newFormFixture(t, backend, time.Date(2026, 5, 1, 0, 0, 0, 0, time.Local), time.Local)
		f.save(t, "/profile", profileForm("12.5", "2.0", "2026-01-15"))
		f.requireRejected(t, "/profile", profileForm("4", "4.5", ""), "Night hours cannot be more than total hours")
		f.requireRejected(t, "/profile", profileForm("4", "1", "2026-05-02"), "Permit issue date cannot be in the future")
		for _, date := range []string{"not-a-date", "2026-02-30", "2026-13-01", "2026-01-15T12:00:00Z"} {
			t.Run("invalid-profile-date/"+date, func(t *testing.T) {
				f.requireRejected(t, "/profile", profileForm("12.5", "2.0", date), "Permit issue date")
			})
		}
		for field, want := range map[string]string{"total_hours": "Total hours must be a number", "night_hours": "Night hours must be a number"} {
			for _, value := range []string{"NaN", "Inf", "+Inf", "-Inf", "Infinity", "0x1p-4", "1e1", "1e100", "1.23", "34.50", "6.01", "-1", "1000.1", "1001", "99999"} {
				t.Run(field+"/"+value, func(t *testing.T) {
					form := profileForm("1000", "2.0", "2026-01-15")
					form.Set(field, value)
					f.requireRejected(t, "/profile", form, want)
				})
			}
		}
		t.Run("today-and-equal-hours-are-allowed", func(t *testing.T) {
			f.save(t, "/profile", profileForm("4", "4", "2026-05-01"))
			profile := f.load(t).Profile
			if model.DateValue(profile.PermitIssueDate) != "2026-05-01" || profile.TotalHours != 4 || profile.NightHours != 4 {
				t.Fatalf("boundary profile was not saved: %+v", profile)
			}
		})
		for _, date := range []string{"2026-01-15", "", "  "} {
			t.Run("valid-or-cleared-date/"+date, func(t *testing.T) {
				f.save(t, "/profile", profileForm("12.5", "2.0", date))
				profile := f.load(t).Profile
				if model.DateValue(profile.PermitIssueDate) != strings.TrimSpace(date) || profile.TotalHours != 12.5 || profile.NightHours != 2 {
					t.Fatalf("unexpected saved profile: %+v", profile)
				}
			})
		}
	})
}
