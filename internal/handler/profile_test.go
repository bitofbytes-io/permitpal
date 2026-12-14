package handler

import (
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
)

func TestParseHoursAllowsSingleDecimalPlace(t *testing.T) {
	tests := map[string]float64{
		"":     0,
		"0":    0,
		"6":    6,
		"6.0":  6,
		"34.5": 34.5,
		".5":   0.5,
	}

	for value, want := range tests {
		got, err := parseHours(value, 60)
		if err != nil {
			t.Fatalf("parseHours(%q) returned error: %v", value, err)
		}
		if got != want {
			t.Fatalf("parseHours(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestUpdateProfileReturnsProgressSavedFeedback(t *testing.T) {
	at := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	f := newFormFixture(t, "memory", at, time.UTC)
	body := f.save(t, "/profile", profileForm("12.5", "2.0", "2026-01-15"))
	if !strings.Contains(body, "Progress saved") || !strings.Contains(body, `id="whats-left"`) || !strings.Contains(body, "Oct 15, 2026") {
		t.Fatalf("want saved feedback and refreshed hold countdown: %s", body)
	}
	// Of the 12.5 hours recorded in one week, only 10 count toward readiness.
	if !strings.Contains(body, `id="road-test-readiness"`) || !strings.Contains(body, `hx-swap-oob="outerHTML"`) || !strings.Contains(body, "50.0 total hours left") || !strings.Contains(body, "8.0 night hours left") {
		t.Fatalf("body = %q, want credited hours still left", body)
	}
}

func TestProfileSaveUsesOneServerLocalEntryTimestamp(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2027, 1, 3, 23, 30, 0, 0, loc)
	f := newFormFixture(t, "memory", at.UTC(), loc)
	calls := 0
	f.handler.now = func() time.Time { calls++; return f.now }
	form := profileForm("15", "10", "2025-01-01")
	form.Set("recorded_on", "2027-01-04")
	body := f.save(t, "/profile", form)
	if calls != 1 {
		t.Fatalf("clock calls=%d", calls)
	}
	if entries := f.load(t).Profile.HourEntries; len(entries) != 1 || !entries[0].RecordedAt.Equal(at) || model.DateValue(&entries[0].RecordedOn) != "2027-01-03" {
		t.Fatalf("entries=%+v", entries)
	}
	for _, want := range []string{
		"Waiting on 10-hour weekly cap",
		"Jan 3, 2027",
		"Hours by entry week",
		"These 12 weeks credit 10.0 total and 10.0 night, the same weekly credited total shown above.",
		"Capped: week of Dec 28, 2026 (lost 5.0)",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("response missing %q: %s", want, body)
		}
	}
}

func TestCumulativeHoursCanPassCreditedRequirements(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		at := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
		f := newFormFixture(t, backend, at, time.UTC)
		f.save(t, "/profile", profileForm("60", "20", "2025-01-01"))
		f.now = at.AddDate(0, 0, 7)
		body := f.save(t, "/profile", profileForm("61", "21", "2025-01-01"))
		if !strings.Contains(body, "11.0 total, including 11.0 night") {
			t.Fatalf("next-week save: %s", body)
		}
		f.save(t, "/profile", profileForm("1000", "1000", "2025-01-01"))
		if profile := f.load(t).Profile; profile.TotalHours != 1000 || profile.NightHours != 1000 || len(profile.HourEntries) != 3 {
			t.Fatalf("maximum save: %+v", profile)
		}
	})
}
