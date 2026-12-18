package model

import (
	"fmt"
	"time"
)

// AppointmentWarningKind names why a road-test appointment looks unrealistic.
type AppointmentWarningKind string

const (
	// WarnNoPermitDate means the appointment cannot be checked against the
	// permit hold or the driver's pace until the permit issue date is set.
	WarnNoPermitDate AppointmentWarningKind = "no_permit_date"
	// WarnBeforeEligible means the appointment falls before the permit hold ends.
	WarnBeforeEligible AppointmentWarningKind = "before_eligible"
	// WarnTotalHours means the 60 credited total hours will not be reached by
	// the appointment at the observed pace.
	WarnTotalHours AppointmentWarningKind = "total_hours"
	// WarnNightHours is WarnTotalHours for the 10 credited night hours.
	WarnNightHours AppointmentWarningKind = "night_hours"
)

// AppointmentWarning is one reason to doubt the appointment date.
type AppointmentWarning struct {
	Kind    AppointmentWarningKind
	Message string
}

// RoadTestAppointment counts down to the saved road-test appointment and
// lists what makes that date unrealistic. Date is nil when none is saved.
// DaysLeft is 0 on the day itself and after it; Passed marks a date that is
// already behind, which gets no warnings because there is nothing to change.
type RoadTestAppointment struct {
	Date     *time.Time
	DaysLeft int
	Passed   bool
	Warnings []AppointmentWarning
}

func (f forecast) appointment(date *time.Time) RoadTestAppointment {
	if date == nil {
		return RoadTestAppointment{}
	}
	day := startOfDay(*date)
	days := daysBetween(f.today, day)
	appointment := RoadTestAppointment{Date: &day, DaysLeft: max(days, 0), Passed: days < 0}
	if appointment.Passed {
		return appointment
	}
	if f.hold.Ends == nil {
		appointment.Warnings = append(appointment.Warnings, AppointmentWarning{
			Kind:    WarnNoPermitDate,
			Message: fmt.Sprintf("Add your permit issue date to check this date against the %d-month hold and your pace.", MinPermitHoldMonths),
		})
		return appointment
	}
	if f.hold.Ends.After(day) {
		appointment.Warnings = append(appointment.Warnings, AppointmentWarning{
			Kind:    WarnBeforeEligible,
			Message: "This is before the permit hold ends. The test date must be " + DisplayDate(f.hold.Ends) + " or later.",
		})
	}
	// With no elapsed day there is no observed pace to compare yet.
	if f.elapsed <= 0 {
		return appointment
	}
	warn := func(kind AppointmentWarningKind, label string, required float64, projected int) {
		if projected == noPace {
			appointment.Warnings = append(appointment.Warnings, AppointmentWarning{
				Kind:    kind,
				Message: fmt.Sprintf("No %s hours are recorded yet, so %g %s hours cannot be reached by this date.", label, required, label),
			})
			return
		}
		if projected > days {
			ready := f.today.AddDate(0, 0, projected)
			appointment.Warnings = append(appointment.Warnings, AppointmentWarning{
				Kind:    kind,
				Message: fmt.Sprintf("At your current pace you reach %g %s hours on %s, after this date.", required, label, DisplayDate(&ready)),
			})
		}
	}
	warn(WarnTotalHours, "total", TotalHoursRequired, f.totalDays)
	warn(WarnNightHours, "night", NightHoursRequired, f.nightDays)
	return appointment
}
