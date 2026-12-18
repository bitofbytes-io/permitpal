package model

import (
	"testing"
	"time"
)

func TestApplyRequirementUpdateMasteredDate(t *testing.T) {
	today := dateOn("2026-10-27")
	signed := dateOn("2026-08-15")
	other := dateOn("2026-09-01")
	fresh := Requirement{Rating: RatingNotRated}
	mastered := Requirement{Rating: RatingGood, RatedOn: &signed}

	for _, tt := range []struct {
		name      string
		existing  Requirement
		rating    RequirementRating
		submitted *time.Time
		wantDate  string
	}{
		{"first sign-off", fresh, RatingGood, nil, "2026-10-27"},
		{"backdated sign-off", fresh, RatingGood, &signed, "2026-08-15"},
		{"keep sign-off", mastered, RatingGood, &signed, "2026-08-15"},
		{"edit sign-off", mastered, RatingGood, &other, "2026-09-01"},
		{"clear rating", mastered, RatingNotRated, &signed, ""},
		{"first practice", fresh, RatingFair, nil, "2026-10-27"},
		{"fair with sign-off", mastered, RatingFair, &signed, ""},
		{"fair without date", mastered, RatingFair, nil, ""},
		{"bad with sign-off", mastered, RatingBad, &signed, ""},
		{"bad without date", mastered, RatingBad, nil, ""},
		{"new practice date", mastered, RatingFair, &other, "2026-09-01"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := (RequirementChange{Rating: tt.rating, RatedOn: tt.submitted, Notes: "practice note", Today: today}).Apply(tt.existing)
			if got.Rating != tt.rating || DateValue(got.RatedOn) != tt.wantDate || got.Notes != "practice note" {
				t.Fatalf("got %+v, want %s dated %q with note", got, tt.rating, tt.wantDate)
			}
		})
	}
}
