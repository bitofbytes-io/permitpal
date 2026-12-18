package model

import (
	"testing"
	"time"
)

func TestWeeklyCapPushesFastEstimateBeyondMonthEnd(t *testing.T) {
	start := dateOn("2025-01-01")                                         // Hold is already complete.
	p := Profile{PermitIssueDate: &start, TotalHours: 50, NightHours: 10} // Undated opening.
	p = saveHours(p, 59, 10, dateOn("2026-01-31"))                        // Saturday, 9 credited this week.
	// Raw pace is slow after a long permit hold. Force a deliberately recent
	// observation start to test the future weekly cap itself independently.
	c := CreditHours(p)
	got := projectedCreditDays(c, dateOn("2026-01-31"), 15, 1, 60, 10)
	if got != 1 {
		t.Fatalf("one remaining hour fits Sunday: %d", got)
	}
	// Replace opening with a full 60-hour same-week entry: only 10 are credited.
	p = saveHours(Profile{PermitIssueDate: &start}, 60, 10, dateOn("2026-01-31"))
	estimate := newForecast(p, CreditHours(p), dateOn("2026-01-31")).estimate()
	if estimate.WaitingOn != ConstraintWeeklyCap || estimate.Date == nil || !estimate.Date.After(dateOn("2026-02-28")) {
		t.Fatalf("estimate=%+v", estimate)
	}
	// High pace, exhausted current week: each next Monday starts new capacity.
	if days := projectedCreditDays(CreditHours(p), dateOn("2026-01-31"), 20, 5, 60, 10); days != 30 {
		t.Fatalf("cap finish days=%d, want March 2 (30)", days)
	}
}

func TestWeeklyCapMonthEndAndHoldFloor(t *testing.T) {
	start := dateOn("2026-05-31")
	p := saveHours(Profile{PermitIssueDate: &start}, 60, 10, dateOn("2027-02-27"))
	estimate := newForecast(p, CreditHours(p), dateOn("2027-02-27")).estimate()
	if estimate.Date == nil || !estimate.Date.After(dateOn("2027-02-28")) || estimate.WaitingOn != ConstraintWeeklyCap {
		t.Fatalf("estimate=%+v", estimate)
	}
	// A future hold wins when it is strictly later than capped hours completion.
	start = dateOn("2027-02-01")
	p.PermitIssueDate = &start
	estimate = newForecast(p, CreditHours(p), dateOn("2027-02-27")).estimate()
	if DateValue(estimate.Date) != "2027-11-01" || estimate.WaitingOn != ConstraintPermitHold {
		t.Fatalf("estimate=%+v", estimate)
	}
}

func TestProjectionRecomputesNightAcrossWholeWeek(t *testing.T) {
	p := saveHours(Profile{}, 10, 0, dateOn("2026-02-02"))
	// Tuesday's projected night replaces daytime within Monday's full cap.
	if days := projectedCreditDays(CreditHours(p), dateOn("2026-02-02"), 2, 2, 10, 2); days != 1 {
		t.Fatalf("late-week night requires %d days", days)
	}
	// Extremely slow pace forecasts by week arithmetic, not daily iteration.
	if days := projectedCreditDays(HourCredit{}, dateOn("2026-02-02"), 0.000001, 0.000001, 60, 10); days != 60000000 {
		t.Fatalf("slow forecast=%d", days)
	}
}

func TestDaysSinceLastDrive(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	sunday := time.Date(2026, 3, 8, 23, 30, 0, 0, loc)
	monday := sunday.Add(time.Hour)
	today := dateOn("2026-10-27") // Tuesday
	future := dateOn("2026-10-28")
	opening := Profile{TotalHours: 20, NightHours: 3}
	stale := saveHours(opening, 26.5, 5, dateOn("2026-10-13"))
	journal := saveHours(stale, 31.5, 6, today)
	journal.TotalHours += 3 // An undated correction leaves today's five hours intact.
	logged := func(date string, total float64) HourCredit {
		return CreditHours(saveHours(Profile{}, total, 0, dateOn(date)))
	}
	for _, tt := range []struct {
		name      string
		credit    HourCredit
		now       time.Time
		recorded  string
		days      int
		stale     bool
		remaining float64
	}{
		{"empty", HourCredit{}, today, "", 0, false, 10},
		{"undated opening", CreditHours(opening), today, "", 0, false, 10},
		{"quiet boundary", logged("2026-10-20", 4), today, "2026-10-20", 7, false, 10},
		{"first stale day", logged("2026-10-19", 1), today, "2026-10-19", 8, true, 10},
		{"gap after opening", CreditHours(stale), today, "2026-10-13", 14, true, 10},
		{"today", logged("2026-10-27", 6.5), today, "2026-10-27", 0, false, 3.5},
		{"weekly cap", logged("2026-10-27", 12), today, "2026-10-27", 0, false, 0},
		{"fractional credit", logged("2026-10-26", 9.9), today, "2026-10-26", 1, false, 0.1},
		{"undated correction", CreditHours(journal), today, "2026-10-27", 0, false, 5},
		{"DST week boundary", CreditHours(saveHours(Profile{}, 2, 0, sunday)), monday, "2026-03-08", 1, false, 10},
		{"future", HourCredit{LastRecordedOn: &future}, today, "2026-10-28", 0, false, 10},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := DaysSinceLastDrive(tt.credit, tt.now)
			if got.Dated != (tt.recorded != "") || DateValue(got.RecordedOn) != tt.recorded || got.Days != tt.days || got.Stale != tt.stale || got.RemainingHours != tt.remaining {
				t.Fatalf("last drive %+v, want date %q, %d days, stale %t, %.1f hours left", got, tt.recorded, tt.days, tt.stale, tt.remaining)
			}
		})
	}
	dash := NewDashboard(NewDriver("aiden"), stale, nil, today)
	if !dash.LastDrive.Stale || dash.LastDrive.Days != 14 || DateValue(dash.LastDrive.RecordedOn) != "2026-10-13" {
		t.Fatalf("dashboard last drive %+v", dash.LastDrive)
	}
}
