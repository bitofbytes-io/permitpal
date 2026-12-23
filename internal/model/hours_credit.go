package model

import (
	"sort"
	"time"
)

type hourLot struct {
	date       time.Time
	day, night int
}
type WeeklyHours struct {
	Starts                 time.Time
	TotalHours, NightHours float64
	RawTotal, RawNight     float64
}

// CreditSpan is the credited part of one journal increment. A zero
// RecordedOn identifies an undated opening balance.
type CreditSpan struct {
	RecordedOn time.Time
	Night      bool
	Tenths     int
}

type HourCredit struct {
	Timeline                   []CreditSpan
	TotalHours, NightHours     float64
	UndatedTotal, UndatedNight float64
	Weeks                      []WeeklyHours
	LastRecordedOn             *time.Time
}

// CreditHours replays day and night independently. A correction removes the
// newest matching hours first, then the undated opening balance. Reclassifying
// day to night therefore records the newly classified night hours today.
// Each ISO Monday–Sunday week grants at most 10 total hours, choosing night
// hours first so credited night is always a subset of credited total.
func CreditHours(profile Profile) HourCredit {
	entries := reconciledHourEntries(profile, time.Time{})
	if len(entries) == 0 { // Old profiles supplied without a journal remain unverified.
		return HourCredit{TotalHours: profile.TotalHours, NightHours: profile.NightHours, UndatedTotal: profile.TotalHours, UndatedNight: profile.NightHours}
	}
	lots := []hourLot{}
	previousDay, previousNight := 0, 0
	credit := HourCredit{}
	var last time.Time
	for _, entry := range entries {
		night := min(entry.TotalTenths, entry.NightTenths)
		day := entry.TotalTenths - night
		dayDelta, nightDelta := day-previousDay, night-previousNight
		// Reverse latest dated lots before the opening balance, regardless of
		// snapshot order. Within each bucket reductions cannot create new credit.
		for _, undated := range []bool{false, true} {
			for i := len(lots) - 1; i >= 0 && (dayDelta < 0 || nightDelta < 0); i-- {
				if lots[i].date.IsZero() != undated {
					continue
				}
				if dayDelta < 0 {
					take := min(lots[i].day, -dayDelta)
					lots[i].day -= take
					dayDelta += take
				}
				if nightDelta < 0 {
					take := min(lots[i].night, -nightDelta)
					lots[i].night -= take
					nightDelta += take
				}
			}
		}
		if dayDelta > 0 || nightDelta > 0 {
			lots = append(lots, hourLot{entry.RecordedOn, max(0, dayDelta), max(0, nightDelta)})
		}
		previousDay, previousNight = day, night
		if !entry.RecordedOn.IsZero() {
			last = entry.RecordedOn
		}
	}
	if !last.IsZero() {
		credit.LastRecordedOn = &last
	}
	var undatedTotal, undatedNight int
	weeks := map[time.Time]hourLot{}
	for _, lot := range lots {
		if lot.date.IsZero() {
			undatedTotal += lot.day + lot.night
			undatedNight += lot.night
			continue
		}
		week := isoWeekStart(lot.date)
		sum := weeks[week]
		sum.day += lot.day
		sum.night += lot.night
		weeks[week] = sum
	}
	credit.UndatedTotal, credit.UndatedNight = float64(undatedTotal)/10, float64(undatedNight)/10
	totalTenths, nightTenths := undatedTotal, undatedNight
	for date, lot := range weeks {
		total := min(WeeklyHourCap*10, lot.day+lot.night)
		night := min(total, lot.night)
		// Reserve night credit first, then spend each budget in journal order.
		weeks[date] = hourLot{day: total - night, night: night}
		totalTenths += total
		nightTenths += night
		credit.Weeks = append(credit.Weeks, WeeklyHours{date, float64(total) / 10, float64(night) / 10, float64(lot.day+lot.night) / 10, float64(lot.night) / 10})
	}
	for _, lot := range lots {
		if !lot.date.IsZero() {
			week := isoWeekStart(lot.date)
			left := weeks[week]
			lot.day = min(lot.day, left.day)
			lot.night = min(lot.night, left.night)
			left.day -= lot.day
			left.night -= lot.night
			weeks[week] = left
		}
		if lot.day > 0 {
			credit.Timeline = append(credit.Timeline, CreditSpan{RecordedOn: lot.date, Tenths: lot.day})
		}
		if lot.night > 0 {
			credit.Timeline = append(credit.Timeline, CreditSpan{RecordedOn: lot.date, Night: true, Tenths: lot.night})
		}
	}
	credit.TotalHours, credit.NightHours = float64(totalTenths)/10, float64(nightTenths)/10
	sort.Slice(credit.Weeks, func(i, j int) bool { return credit.Weeks[i].Starts.Before(credit.Weeks[j].Starts) })
	return credit
}

// remainingWeekCredit is the cap minus the credited total HourCredit already
// assigned to today's ISO week. It does not replay hour lots.
func remainingWeekCredit(credit HourCredit, today time.Time) float64 {
	week := isoWeekStart(today)
	creditedTenths := 0
	for _, entry := range credit.Weeks {
		if entry.Starts.Equal(week) {
			creditedTenths = hourTenths(entry.TotalHours)
			break
		}
	}
	remaining := WeeklyHourCap*10 - creditedTenths
	if remaining < 0 {
		return 0
	}
	return float64(remaining) / 10
}

// WeekCreditBar is one Monday–Sunday entry week: hours logged that week and
// the hours credited after the weekly cap. Capped weeks logged more than the cap.
type WeekCreditBar struct {
	Starts                       time.Time
	LoggedTotal, LoggedNight     float64
	CreditedTotal, CreditedNight float64
	Capped                       bool
}

// WeekCreditChart is the recent entry weeks ending at today. Credited hours in
// the window, earlier weeks, later weeks, and the undated opening balance add
// up to TotalHours and NightHours, which are the HourCredit totals shown on
// the dashboard.
type WeekCreditChart struct {
	Weeks                      []WeekCreditBar
	WindowTotal, WindowNight   float64
	EarlierTotal, EarlierNight float64
	LaterTotal, LaterNight     float64
	UndatedTotal, UndatedNight float64
	TotalHours, NightHours     float64
}

// WeeklyCreditChart shows the last ChartWeeks ISO weeks through today.
// Hours outside the window still count toward the dashboard totals.
func WeeklyCreditChart(credit HourCredit, today time.Time) WeekCreditChart {
	end := isoWeekStart(today)
	start := end.AddDate(0, 0, -7*(ChartWeeks-1))
	chart := WeekCreditChart{
		Weeks:        make([]WeekCreditBar, ChartWeeks),
		UndatedTotal: credit.UndatedTotal,
		UndatedNight: credit.UndatedNight,
		TotalHours:   credit.TotalHours,
		NightHours:   credit.NightHours,
	}
	for i := range chart.Weeks {
		chart.Weeks[i].Starts = start.AddDate(0, 0, 7*i)
	}
	for _, week := range credit.Weeks {
		switch {
		case week.Starts.Before(start):
			chart.EarlierTotal += week.TotalHours
			chart.EarlierNight += week.NightHours
		case week.Starts.After(end):
			chart.LaterTotal += week.TotalHours
			chart.LaterNight += week.NightHours
		default:
			// ISO week starts are UTC midnights, exactly seven days apart.
			index := week.Starts.Sub(start) / (7 * 24 * time.Hour)
			bar := &chart.Weeks[index]
			bar.LoggedTotal = week.RawTotal
			bar.LoggedNight = week.RawNight
			bar.CreditedTotal = week.TotalHours
			bar.CreditedNight = week.NightHours
			bar.Capped = hourTenths(week.RawTotal) > WeeklyHourCap*10
			chart.WindowTotal += week.TotalHours
			chart.WindowNight += week.NightHours
		}
	}
	return chart
}

func isoWeekStart(date time.Time) time.Time {
	date = startOfDay(date)
	return date.AddDate(0, 0, -(int(date.Weekday())+6)%7)
}
