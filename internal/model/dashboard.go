package model

import (
	"sort"
	"time"
)

type Dashboard struct {
	Driver        Driver
	Profile       Profile
	Requirements  []Requirement
	PracticeFocus []Requirement
	ReadyEstimate ReadyEstimate
	PermitHold    PermitHold
	Appointment   RoadTestAppointment
	Readiness     RoadTestReadiness
	TotalPercent  int
	NightPercent  int
	HourCredit    HourCredit
	WeekChart     WeekCreditChart
	LastDrive     LastDrive
	Milestones    []Milestone
	// Celebrations are the badges the save that built this dashboard earned.
	// Only that save response sets them, so the banner shows once.
	Celebrations []Milestone
}

func NewDashboard(driver Driver, profile Profile, requirements []Requirement, now time.Time) Dashboard {
	ordered := append([]Requirement(nil), requirements...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].SortOrder < ordered[j].SortOrder })
	focus := make([]Requirement, 0, 3)
	for _, rating := range []RequirementRating{RatingBad, RatingFair, RatingNotRated} {
		for _, req := range ordered {
			if req.Rating == rating && len(focus) < 3 {
				focus = append(focus, req)
			}
		}
	}
	credit := CreditHours(profile)
	forecast := newForecast(profile, credit, now)
	return Dashboard{
		Driver:        driver,
		Profile:       profile,
		Requirements:  ordered,
		PracticeFocus: focus,
		ReadyEstimate: forecast.estimate(),
		PermitHold:    forecast.hold,
		Appointment:   forecast.appointment(profile.RoadTestDate),
		TotalPercent:  Percent(profile.TotalHours, TotalHoursRequired),
		NightPercent:  Percent(profile.NightHours, NightHoursRequired),
		HourCredit:    credit,
		WeekChart:     WeeklyCreditChart(credit, now),
		LastDrive:     DaysSinceLastDrive(credit, now),
		Milestones:    Milestones(profile),
		Readiness:     NewRoadTestReadiness(credit, ordered),
	}
}

func Percent(value, target float64) int {
	targetTenths := hourTenths(target)
	if targetTenths <= 0 {
		return 0
	}
	return max(0, min(100, hourTenths(value)*100/targetTenths))
}

// ReadyConstraint names the requirement that sets a ready estimate's date.
type ReadyConstraint string

const (
	ConstraintTotalHours ReadyConstraint = "total_hours"
	ConstraintNightHours ReadyConstraint = "night_hours"
	ConstraintPermitHold ReadyConstraint = "permit_hold"
	ConstraintWeeklyCap  ReadyConstraint = "weekly_cap"
)

// ReadyEstimate is the projected date the hour requirements will be met and
// the permit hold will have passed, with the constraint that sets it, or,
// when there is none, a hint about what the driver should do next.
type ReadyEstimate struct {
	Date      *time.Time
	WaitingOn ReadyConstraint
	Hint      string
}

func (f forecast) estimate() ReadyEstimate {
	switch {
	case f.hold.Ends == nil:
		return ReadyEstimate{Hint: "Add permit issue date to estimate"}
	case f.totalDays == noPace:
		return ReadyEstimate{Hint: "Add hours to estimate"}
	case f.nightDays == noPace:
		return ReadyEstimate{Hint: "Add night hours to estimate"}
	}
	days := max(f.totalDays, f.nightDays)
	waitingOn := ConstraintTotalHours
	switch {
	case f.hold.DaysLeft > days:
		return ReadyEstimate{Date: f.hold.Ends, WaitingOn: ConstraintPermitHold}
	case days == 0:
		return ReadyEstimate{Hint: "Ready when every skill is rated Good"}
	case days > f.uncappedDays:
		waitingOn = ConstraintWeeklyCap
	case f.nightDays > f.totalDays:
		waitingOn = ConstraintNightHours
	}
	readyDate := f.today.AddDate(0, 0, days)
	return ReadyEstimate{Date: &readyDate, WaitingOn: waitingOn}
}

// PermitHold counts down to the day the permit hold ends. Ends is nil until
// the permit issue date is set; DaysLeft is 0 once the hold is over.
type PermitHold struct {
	Ends     *time.Time
	DaysLeft int
}

func NewPermitHold(profile Profile, now time.Time) PermitHold {
	if profile.PermitIssueDate == nil {
		return PermitHold{}
	}
	ends := permitHoldEnd(startOfDay(*profile.PermitIssueDate))
	days := daysBetween(startOfDay(now), ends)
	return PermitHold{Ends: &ends, DaysLeft: max(days, 0)}
}
