package model

import (
	"testing"
	"time"
)

func TestEstimateReadyDate(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	// The issue date comes back from Postgres at UTC midnight. The clock
	// is already on the next UTC day late in the New York evening.
	late := time.Date(2026, 9, 26, 23, 30, 0, 0, loc)
	issueDay := time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name, issued string
		now          time.Time
		total, night float64
		date         string
		waitingOn    ReadyConstraint
		hint         string
	}{
		{"total pace", "2025-07-24", dateOn("2026-05-01"), 34.5, 6, "2026-11-25", ConstraintTotalHours, ""},
		{"night pace", "2025-01-01", dateOn("2025-10-28"), 30, 2, "2029-02-09", ConstraintNightHours, ""},
		{"local date", "2026-09-01", late, 2, 10, "2028-09-20", ConstraintTotalHours, ""},
		{"no night hours", "2026-01-15", dateOn("2026-05-01"), 60, 0, "", "", "Add night hours to estimate"},
		{"started on issue date", "2026-01-01", issueDay, 60, 4, "", "", "Add hours to estimate"},
		{"complete on issue date", "2026-01-01", issueDay, 60, 10, "2026-10-01", ConstraintPermitHold, ""},
		{"pace ahead of hold", "2026-01-01", dateOn("2026-03-02"), 40, 10, "2026-10-01", ConstraintPermitHold, ""},
		{"complete before hold", "2026-01-01", dateOn("2026-05-01"), 60, 10, "2026-10-01", ConstraintPermitHold, ""},
		{"last evening", "2026-01-01", time.Date(2026, 9, 30, 23, 0, 0, 0, time.UTC), 60, 10, "2026-10-01", ConstraintPermitHold, ""},
		{"hold ends today", "2026-01-01", dateOn("2026-10-01"), 60, 10, "", "", "Ready when every skill is rated Good"},
		{"hold over", "2025-01-01", dateOn("2025-10-28"), 60, 10, "", "", "Ready when every skill is rated Good"},
		{"February", "2026-05-31", dateOn("2026-06-01"), 60, 10, "2027-02-28", ConstraintPermitHold, ""},
		{"leap year", "2027-05-31", dateOn("2027-06-01"), 60, 10, "2028-02-29", ConstraintPermitHold, ""},
		{"April", "2026-07-31", dateOn("2026-08-01"), 60, 10, "2027-04-30", ConstraintPermitHold, ""},
		{"May 30", "2026-05-30", dateOn("2026-05-31"), 60, 10, "2027-02-28", ConstraintPermitHold, ""},
		{"mid month", "2026-05-15", dateOn("2026-05-16"), 60, 10, "2027-02-15", ConstraintPermitHold, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			start := dateOn(tt.issued)
			p := Profile{PermitIssueDate: &start, TotalHours: tt.total, NightHours: tt.night}
			got := newForecast(p, CreditHours(p), tt.now).estimate()
			if DateValue(got.Date) != tt.date || got.WaitingOn != tt.waitingOn || got.Hint != tt.hint {
				t.Fatalf("got %+v, want date %q, constraint %q, hint %q", got, tt.date, tt.waitingOn, tt.hint)
			}
		})
	}
}

func TestPercentUsesExactTenths(t *testing.T) {
	for _, tc := range []struct {
		value, target float64
		want          int
	}{
		{75, 60, 100}, {59.7, 60, 99}, {16.2, 60, 27}, {0.7, 10, 7},
	} {
		if got := Percent(tc.value, tc.target); got != tc.want {
			t.Errorf("Percent(%g, %g) = %d, want %d", tc.value, tc.target, got, tc.want)
		}
	}
}

func TestFractionalWeeksMeetExactTargets(t *testing.T) {
	start := dateOn("2025-01-01")
	p := Profile{PermitIssueDate: &start}
	for i := 1; i <= 25; i++ {
		p = saveHours(p, float64(i*24)/10, float64(i*4)/10, start.AddDate(0, 0, 7*i))
	}
	credit := CreditHours(p)
	if credit.TotalHours != 60 || credit.NightHours != 10 {
		t.Fatalf("credited %v total, %v night", credit.TotalHours, credit.NightHours)
	}
}

func TestParseDateUsesGivenLocation(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseDate("2026-05-02", loc)
	if err != nil || got == nil {
		t.Fatalf("ParseDate returned %v, %v", got, err)
	}
	if got.Location() != loc || DateValue(got) != "2026-05-02" {
		t.Fatalf("ParseDate = %v, want 2026-05-02 in %v", got, loc)
	}
}

func TestParseRatingRejectsUnknownValues(t *testing.T) {
	if _, ok := ParseRating("done"); ok {
		t.Fatal("ParseRating accepted unknown value")
	}
}

func TestNewDriverDefaultsAndFocus(t *testing.T) {
	now := time.Now()
	requirements := DefaultRequirements(now)
	want := []string{"Quick stop", "Turn about", "Stop on grade", "Start on grade", "Backing", "Approach corner", "Right turns", "Left turns", "Traffic lights", "Use of controls", "Starts", "Use of lane", "Use of brake", "Following", "Attention", "Stop signs", "Parking"}
	if len(requirements) != len(want) {
		t.Fatal("wrong checklist length")
	}
	for i, req := range requirements {
		if req.Title != want[i] || req.SortOrder != i+1 || req.Rating != RatingNotRated || req.RatedOn != nil || req.Description == "" {
			t.Fatalf("bad default: %+v", req)
		}
	}
	requirements[5].Rating = RatingFair
	requirements[9].Rating = RatingBad
	requirements[10].Rating = RatingBad
	requirements[0].Rating = RatingGood
	dash := NewDashboard(NewDriver("aiden"), NewDriverProfile(now), requirements, now)
	if dash.Driver.DisplayName != "Aiden" || dash.PracticeFocus[0].SortOrder != 10 || dash.PracticeFocus[1].SortOrder != 11 || dash.PracticeFocus[2].SortOrder != 6 {
		t.Fatalf("dashboard=%+v", dash)
	}
	if dash.ReadyEstimate != (ReadyEstimate{Hint: "Add permit issue date to estimate"}) {
		t.Fatalf("%+v", dash.ReadyEstimate)
	}
	if rating, ok := ParseRating(""); !ok || rating != RatingNotRated {
		t.Fatal("empty rating should be not rated")
	}
}

func TestPermitHoldCountsDownToHoldEnd(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	// Postgres returns dates as UTC midnight.
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		now  time.Time
		days int
	}{
		{"issue date", time.Date(2026, 1, 1, 8, 0, 0, 0, loc), 273},
		{"late evening counts the local date", time.Date(2026, 9, 29, 23, 30, 0, 0, loc), 2},
		{"day before hold ends", time.Date(2026, 9, 30, 0, 0, 0, 0, loc), 1},
		{"hold ends today", time.Date(2026, 10, 1, 0, 0, 0, 0, loc), 0},
		{"hold over", time.Date(2027, 3, 1, 0, 0, 0, 0, loc), 0},
	}
	for _, tt := range tests {
		hold := NewPermitHold(Profile{PermitIssueDate: &start}, tt.now)
		if hold.Ends == nil || DateValue(hold.Ends) != "2026-10-01" || hold.DaysLeft != tt.days {
			t.Errorf("%s: NewPermitHold() = %v, %d days; want 2026-10-01, %d days", tt.name, DisplayDate(hold.Ends), hold.DaysLeft, tt.days)
		}
	}

	// The countdown shares the estimate's month-end clamp.
	mayEnd := time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC)
	if hold := NewPermitHold(Profile{PermitIssueDate: &mayEnd}, mayEnd); DateValue(hold.Ends) != "2027-02-28" {
		t.Errorf("May 31 hold ends %s, want 2027-02-28", DateValue(hold.Ends))
	}

	if hold := NewPermitHold(Profile{}, start); hold != (PermitHold{}) {
		t.Errorf("no issue date: NewPermitHold() = %+v, want zero", hold)
	}
}
