package ui

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/drywaters/permitpal/internal/model"
)

// FormState identifies the driver who opened a form. A rejected native
// POST also carries a draft. Optional controls absent from that draft must
// stay out of the retry so they cannot overwrite a more recent edit.
type FormState struct {
	Username string
	Draft    url.Values
}

func (f FormState) value(field, stored string) string {
	if f.Draft.Has(field) {
		return f.Draft.Get(field)
	}
	return stored
}

func (f FormState) omitted(field string) bool {
	return f.Draft != nil && !f.Draft.Has(field)
}

func milestoneClass(milestone model.Milestone) string {
	if milestone.Reached {
		return "milestone milestone--reached"
	}
	return "milestone"
}

// milestoneNames joins badge labels for the celebration banner.
func milestoneNames(earned []model.Milestone) string {
	labels := make([]string, len(earned))
	for i, milestone := range earned {
		labels[i] = milestone.Label
	}
	return strings.Join(labels, ", ")
}

// masteredOn is the sign-off date of a good rating, or empty when the skill
// is not mastered.
func masteredOn(req model.Requirement) string {
	if req.Rating != model.RatingGood || req.RatedOn == nil {
		return ""
	}
	return model.DateValue(req.RatedOn)
}

// masteredStatus is the checklist status for a mastered skill, for example
// "Mastered Oct 27, 2026". It is empty until the skill has a sign-off date.
func masteredStatus(req model.Requirement) string {
	if masteredOn(req) == "" {
		return ""
	}
	return "Mastered " + model.DisplayDate(req.RatedOn)
}

func requirementRowClass(rating model.RequirementRating) string {
	switch rating {
	case model.RatingBad, model.RatingFair, model.RatingGood:
		return "skill-row skill-row--" + string(rating)
	default:
		return "skill-row"
	}
}

// estimateLabel introduces the ready date: an hours-pace projection, or the
// fixed day the permit hold ends. The hold label claims no more than that,
// since the age requirement is not tracked.
func estimateLabel(waitingOn model.ReadyConstraint) string {
	if waitingOn == model.ConstraintPermitHold {
		return "Hold ends"
	}
	return "On pace for"
}

// estimateHint is the ready estimate's text when it has no date. Once the
// hour and skill requirements are met, the sign agrees with the readiness card.
func estimateHint(dashboard model.Dashboard) string {
	if dashboard.Readiness.Ready && dashboard.ReadyEstimate.Date == nil {
		return "Hours and skills are met"
	}
	return dashboard.ReadyEstimate.Hint
}

// estimateNote names the constraint that sets the ready date.
func estimateNote(waitingOn model.ReadyConstraint) string {
	switch waitingOn {
	case model.ConstraintPermitHold:
		return fmt.Sprintf("Waiting on %d-month hold", model.MinPermitHoldMonths)
	case model.ConstraintWeeklyCap:
		return fmt.Sprintf("Waiting on %d-hour weekly cap", model.WeeklyHourCap)
	case model.ConstraintNightHours:
		return "Waiting on night hours"
	case model.ConstraintTotalHours:
		return "Waiting on total hours"
	default:
		return ""
	}
}

func daysWord(days int) string {
	if days == 1 {
		return "day"
	}
	return "days"
}

func driveNudgeClass(stale bool) string {
	if stale {
		return "drive-nudge drive-nudge--stale"
	}
	return "drive-nudge"
}

func driveDuration(hours float64) string {
	minutes := model.Minutes(hours)
	switch {
	case minutes%60 == 0:
		return fmt.Sprintf("%d h", minutes/60)
	case minutes < 60:
		return fmt.Sprintf("%d min", minutes)
	default:
		return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
	}
}

func initial(name string) string {
	for _, r := range name {
		return strings.ToUpper(string(r))
	}
	return ""
}

func lastEntry(d model.LastDrive) string {
	switch {
	case !d.Dated:
		return "No entries yet"
	case d.Days == 0:
		return "Last entry · Today"
	default:
		return fmt.Sprintf("Last entry · %d %s ago", d.Days, daysWord(d.Days))
	}
}

func masteredCount(requirements []model.Requirement) string {
	count := 0
	for _, req := range requirements {
		if req.Rating == model.RatingGood {
			count++
		}
	}
	return fmt.Sprintf("%d of %d", count, len(requirements))
}

func ratingText(r model.RequirementRating) string {
	switch r {
	case model.RatingBad:
		return "Bad"
	case model.RatingFair:
		return "Fair"
	case model.RatingGood:
		return "Good"
	default:
		return "Not rated"
	}
}
