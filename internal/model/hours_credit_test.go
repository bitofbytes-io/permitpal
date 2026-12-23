package model

import (
	"slices"
	"testing"
	"time"
)

func TestRecordedWeeklyCreditAndCorrections(t *testing.T) {
	p := saveHours(Profile{}, 15, 2, dateOn("2026-01-30"))
	check := func(total, night float64) {
		t.Helper()
		got := CreditHours(p)
		if got.TotalHours != total || got.NightHours != night {
			t.Fatalf("credit=%+v, want %v total/%v night", got, total, night)
		}
	}
	check(10, 2)
	p = saveHours(p, 15, 2, dateOn("2026-01-31"))
	if len(p.HourEntries) != 1 {
		t.Fatal("identical resubmission journaled")
	}
	p = saveHours(p, 12, 2, dateOn("2026-01-31"))
	check(10, 2)
	p = saveHours(p, 8, 2, dateOn("2026-02-01"))
	check(8, 2)
	p = saveHours(p, 13, 3, dateOn("2026-02-02"))
	check(13, 3)
	// A later-week reduction must remove newest matching lots, not only this
	// week's credit, or the old over-cap hours would incorrectly stay credited.
	p = saveHours(p, 6, 1, dateOn("2026-02-09"))
	check(6, 1)
	p = saveHours(p, 6, 3, dateOn("2026-02-10"))
	check(6, 3)
	if last := p.HourEntries[len(p.HourEntries)-1]; DateValue(&last.RecordedOn) != "2026-02-10" {
		t.Fatal(last)
	}
}

func TestRecordedTotalsBeyondRequirementsCanEarnLaterWeekCredit(t *testing.T) {
	first := dateOn("2026-01-05")
	p := saveHours(Profile{}, 60, 20, first)
	if c := CreditHours(p); c.TotalHours != 10 || c.NightHours != 10 {
		t.Fatal(c)
	}
	p = saveHours(p, 60, 20, first.AddDate(0, 0, 7))
	if len(p.HourEntries) != 1 {
		t.Fatal("unchanged submission added credit")
	}
	p = saveHours(p, 61, 21, first.AddDate(0, 0, 7))
	if c := CreditHours(p); c.TotalHours != 11 || c.NightHours != 11 {
		t.Fatalf("later credit=%+v", c)
	}
	// Keep recording new increments through enough weeks to meet both goals.
	for week := 2; week <= 6; week++ {
		p = saveHours(p, 61+10*float64(week-1), 21, first.AddDate(0, 0, 7*week))
	}
	if c := CreditHours(p); c.TotalHours != 61 || c.NightHours != 11 {
		t.Fatalf("goals remain unreachable: %+v", c)
	}
}

func TestCreditTimeline(t *testing.T) {
	p := Profile{TotalHours: 2.5, NightHours: 0.5}
	check := func(want ...CreditSpan) {
		t.Helper()
		c := CreditHours(p)
		var total, night int
		for _, s := range c.Timeline {
			total += s.Minutes
			if s.Night {
				night += s.Minutes
			}
		}
		if total != Minutes(c.TotalHours) || night != Minutes(c.NightHours) || !slices.Equal(c.Timeline, want) {
			t.Fatalf("credit %+v, want spans %+v", c, want)
		}
	}
	d, n := CreditSpan{Minutes: 120}, CreditSpan{Night: true, Minutes: 30}
	check(d, n)
	mon := dateOn("2026-01-05")
	tue, next := mon.AddDate(0, 0, 1), mon.AddDate(0, 0, 7)
	p = saveHours(p, 13.5, 1.5, mon)
	p = saveHours(p, 15.5, 3.5, tue)
	check(d, n, CreditSpan{mon, false, 420}, CreditSpan{mon, true, 60}, CreditSpan{tue, true, 120})
	p = saveHours(p, 11.5, 2.5, next)
	check(d, n, CreditSpan{mon, false, 420}, CreditSpan{mon, true, 60}, CreditSpan{tue, true, 60})
	p = saveHours(p, 11.5, 4.5, next)
	check(d, n, CreditSpan{mon, false, 300}, CreditSpan{mon, true, 60}, CreditSpan{tue, true, 60}, CreditSpan{next, true, 120})
	p = saveHours(p, 0, 0, time.Date(2026, 1, 13, 0, 0, 0, 0, time.UTC))
	check()
}

func TestLastMinuteOfRequirement(t *testing.T) {
	p := Profile{TotalHours: Hours(3599), NightHours: Hours(599)}
	credit := CreditHours(p)
	if hoursShort(credit.TotalHours, 60) != Hours(1) || hoursShort(credit.NightHours, 10) != Hours(1) || Percent(credit.TotalHours, 60) != 99 {
		t.Fatalf("credited the final minute early: %+v", credit)
	}
	next := saveHours(p, 60, 10, dateOn("2026-05-01"))
	if earned := NewMilestones(p, next); len(earned) != 2 {
		t.Fatalf("expected both badges on the final minute, got %v", earned)
	}
}
