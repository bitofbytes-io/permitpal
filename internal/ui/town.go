package ui

import (
	"fmt"
	"math"

	"github.com/drywaters/permitpal/internal/model"
)

type townSkill struct {
	Key    string                  `json:"key"`
	Title  string                  `json:"title"`
	Rating model.RequirementRating `json:"rating"`
}

type townState struct {
	Houses    string      `json:"houses"`
	Credited  int         `json:"credited"`
	Night     int         `json:"night"`
	WeekLeft  int         `json:"weekLeft"`
	Skills    []townSkill `json:"skills"`
	Focus     []string    `json:"focus"`
	Test      string      `json:"test"`
	Celebrate bool        `json:"celebrate"`
}

func townData(d model.Dashboard) townState {
	tenths := func(hours float64) int { return int(math.Round(hours * 10)) }
	s := townState{
		Credited: tenths(d.HourCredit.TotalHours), Night: tenths(d.HourCredit.NightHours),
		WeekLeft: tenths(d.LastDrive.RemainingHours), Celebrate: len(d.Celebrations) > 0,
		Skills: make([]townSkill, 0, len(d.Requirements)), Focus: make([]string, 0, len(d.PracticeFocus)),
	}
	// A lot can straddle several increments. Count only the first sixty hours.
	lots := make([]byte, min((s.Credited+9)/10, int(model.TotalHoursRequired)))
	at := 0
	for _, span := range d.HourCredit.Timeline {
		for range min(span.Tenths, len(lots)*10-at) {
			if span.Night {
				lots[at/10]++
			}
			at++
		}
		if at == len(lots)*10 {
			break
		}
	}
	for i, night := range lots {
		lots[i] = 'd'
		if night >= 5 {
			lots[i] = 'n'
		}
	}
	s.Houses = string(lots)
	for _, req := range d.Requirements {
		s.Skills = append(s.Skills, townSkill{req.Key, req.Title, req.Rating})
	}
	for _, req := range d.PracticeFocus {
		s.Focus = append(s.Focus, req.Key)
	}
	a := d.Appointment
	switch {
	case a.Date == nil:
		s.Test = "No test booked"
	case a.Passed:
		s.Test = "Road test date passed"
	case a.DaysLeft == 0:
		s.Test = "Road test today"
	default:
		s.Test = fmt.Sprintf("Road test in %d %s", a.DaysLeft, daysWord(a.DaysLeft))
	}
	return s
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

func allUnrated(reqs []model.Requirement) bool {
	for _, r := range reqs {
		if r.Rating != model.RatingNotRated {
			return false
		}
	}
	return true
}
