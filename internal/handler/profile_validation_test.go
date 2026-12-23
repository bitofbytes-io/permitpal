package handler

import (
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
)

func TestProfileValidation(t *testing.T) {
	// "now" is 2026-05-01 in the app time zone.
	f := newFormFixture(t, "memory", time.Date(2026, 5, 1, 0, 0, 0, 0, time.Local), time.Local)
	f.save(t, "/profile", f.profileForm(t, "12.5", "2.0", "2026-01-15"))
	f.requireRejected(t, "/profile", f.profileForm(t, "4", "4.5", ""), "Night hours cannot be more than total hours")
	f.requireRejected(t, "/profile", f.profileForm(t, "4", "1", "2026-05-02"), "Permit issue date cannot be in the future")
	for _, date := range []string{"not-a-date", "2026-02-30", "2026-13-01", "2026-01-15T12:00:00Z"} {
		t.Run("invalid-profile-date/"+date, func(t *testing.T) {
			f.requireRejected(t, "/profile", f.profileForm(t, "12.5", "2.0", date), "Permit issue date")
		})
	}
	// Both controls use the same syntax. Exercise the full parser once,
	// then check that each control enforces the boundaries.
	for _, value := range []string{" 6", "6.", "-0", "+6", "00001", "1_0", "NaN", "Inf", "+Inf", "-Inf", "Infinity", "0x1p-4", "1e1", "1e100", "34.50", "6.01", "1001", "99999"} {
		t.Run("syntax/"+value, func(t *testing.T) {
			f.requireRejected(t, "/profile", f.profileForm(t, value, "0", ""), "Total hours must be a number")
		})
	}
	for _, value := range []string{"", "-1", "1.23", "1000.1"} {
		t.Run("boundary/"+value, func(t *testing.T) {
			f.requireRejected(t, "/profile", f.profileForm(t, value, "0", ""), "Total hours must be a number")
			f.requireRejected(t, "/profile", f.profileForm(t, "1000", value, ""), "Night hours must be a number")
		})
	}
	t.Run("today-and-equal-hours-are-allowed", func(t *testing.T) {
		f.save(t, "/profile", f.profileForm(t, "4", "4", "2026-05-01"))
		profile := f.load(t).Profile
		if model.DateValue(profile.PermitIssueDate) != "2026-05-01" || profile.TotalHours != 4 || profile.NightHours != 4 {
			t.Fatalf("boundary profile was not saved: %+v", profile)
		}
	})
	for _, date := range []string{"2026-01-15", "", "  "} {
		t.Run("valid-or-cleared-date/"+date, func(t *testing.T) {
			f.save(t, "/profile", f.profileForm(t, "12.5", "2.0", date))
			profile := f.load(t).Profile
			if model.DateValue(profile.PermitIssueDate) != strings.TrimSpace(date) || profile.TotalHours != 12.5 || profile.NightHours != 2 {
				t.Fatalf("unexpected saved profile: %+v", profile)
			}
		})
	}
}
