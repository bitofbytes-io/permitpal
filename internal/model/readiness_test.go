package model

import (
	"slices"
	"testing"
)

func TestRoadTestReadinessNotReadyUntilHoursAndSkillsAreMet(t *testing.T) {
	now := dateOn("2026-10-27")
	fresh := NewDashboard(NewDriver("aiden"), NewDriverProfile(now), DefaultRequirements(now), now)
	if fresh.Readiness.Ready || fresh.Readiness.TotalHoursLeft != TotalHoursRequired || fresh.Readiness.NightHoursLeft != NightHoursRequired {
		t.Fatalf("fresh readiness = %+v", fresh.Readiness)
	}
	if got, want := len(fresh.Readiness.Groups), 3; got != want {
		t.Fatalf("groups = %d, want %d", got, want)
	}
	var listed int
	for _, group := range fresh.Readiness.Groups {
		listed += len(group.Items)
	}
	if listed != len(fresh.Requirements) {
		t.Fatalf("listed %d skills, want all %d", listed, len(fresh.Requirements))
	}
	if fresh.Readiness.Groups[0].Category != categoryManeuvers || fresh.Readiness.Groups[0].Items[0].Key != "quick-stop" {
		t.Fatalf("first group = %+v", fresh.Readiness.Groups[0])
	}

	reqs := mastered(fresh.Requirements)
	for i, req := range reqs {
		switch req.Key {
		case "turn-about", "following":
			reqs[i].Rating = RatingNotRated
		case "backing":
			reqs[i].Rating = RatingFair
		case "left-turns":
			reqs[i].Rating = RatingBad
		}
	}
	partial := NewDashboard(fresh.Driver, Profile{TotalHours: 42, NightHours: 6.5}, reqs, now).Readiness
	if partial.Ready || partial.TotalHoursLeft != 18 || partial.NightHoursLeft != 3.5 {
		t.Fatalf("partial = %+v", partial)
	}
	want := []struct {
		category string
		keys     []string
	}{
		{categoryManeuvers, []string{"turn-about", "backing"}},
		{categoryIntersections, []string{"left-turns"}},
		{categoryGeneralDriving, []string{"following"}},
	}
	if len(partial.Groups) != len(want) {
		t.Fatalf("groups = %+v", partial.Groups)
	}
	for i, group := range partial.Groups {
		if group.Category != want[i].category || !slices.Equal(requirementKeys(group.Items), want[i].keys) {
			t.Errorf("group %d = %+v, want %+v", i, group, want[i])
		}
	}

	ready := NewDashboard(fresh.Driver, Profile{TotalHours: 70, NightHours: 12}, mastered(fresh.Requirements), now).Readiness
	if !ready.Ready || ready.TotalHoursLeft != 0 || ready.NightHoursLeft != 0 || len(ready.Groups) != 0 {
		t.Fatalf("over-credit ready = %+v", ready)
	}
}

func TestRoadTestReadinessUsesCreditedHours(t *testing.T) {
	// Sixty recorded hours in one week credit only the weekly cap.
	start := dateOn("2026-03-02")
	reqs := mastered(DefaultRequirements(start))
	capped := saveHours(Profile{}, 60, 10, start)
	credit := CreditHours(capped)
	if credit.TotalHours != 10 || credit.NightHours != 10 {
		t.Fatalf("credit = %+v, want 10/10", credit)
	}
	got := NewRoadTestReadiness(credit, reqs)
	if got.Ready || got.TotalHoursLeft != 50 || got.NightHoursLeft != 0 || len(got.Groups) != 0 {
		t.Fatalf("capped readiness = %+v", got)
	}

	// Night can be shorter than the total that is still required.
	shortNight := NewRoadTestReadiness(HourCredit{TotalHours: 55, NightHours: 2}, reqs)
	if shortNight.Ready || shortNight.TotalHoursLeft != 5 || shortNight.NightHoursLeft != 8 {
		t.Fatalf("short night = %+v", shortNight)
	}

	spread := Profile{}
	for i, total := range []float64{10, 20, 30, 40, 50, 60} {
		night := []float64{2, 4, 6, 8, 9, 10}[i]
		spread = saveHours(spread, total, night, start.AddDate(0, 0, 7*i))
	}
	spreadCredit := CreditHours(spread)
	if spreadCredit.TotalHours != 60 || spreadCredit.NightHours != 10 {
		t.Fatalf("spread credit = %+v", spreadCredit)
	}
	if got := NewRoadTestReadiness(spreadCredit, reqs); !got.Ready {
		t.Fatalf("spread readiness = %+v", got)
	}
}

func TestRoadTestReadinessGroupsUnmasteredSkills(t *testing.T) {
	reqs := []Requirement{
		{Key: "mystery", Title: "Mystery skill", Rating: RatingFair, SortOrder: 1},
		{Key: "quick-stop", Title: "Quick stop", Rating: RatingBad, SortOrder: 3},
		{Key: "three-point-turn", Title: "Three point turn", Rating: RatingNotRated, SortOrder: 2},
		{Key: "parking", Title: "Parking", Rating: RatingGood, SortOrder: 4},
	}
	got := NewRoadTestReadiness(HourCredit{TotalHours: 60, NightHours: 10}, reqs)
	if got.Ready || got.TotalHoursLeft != 0 || got.NightHoursLeft != 0 {
		t.Fatalf("hours should be met: %+v", got)
	}
	if len(got.Groups) != 2 || got.Groups[0].Category != categoryManeuvers || got.Groups[1].Category != categoryOther {
		t.Fatalf("groups = %+v", got.Groups)
	}
	if keys := requirementKeys(got.Groups[0].Items); len(keys) != 2 || keys[0] != "three-point-turn" || keys[1] != "quick-stop" {
		t.Fatalf("maneuvers = %v", keys)
	}
	if got.Groups[1].Items[0].Key != "mystery" {
		t.Fatalf("other = %+v", got.Groups[1])
	}
}

func TestRoadTestReadinessCountsARemainingTenth(t *testing.T) {
	got := NewRoadTestReadiness(HourCredit{TotalHours: 59.9, NightHours: 10}, mastered(DefaultRequirements(dateOn("2026-10-27"))))
	if got.Ready || FormatHours(got.TotalHoursLeft) != "0.1" || got.NightHoursLeft != 0 || len(got.Groups) != 0 {
		t.Fatalf("%+v", got)
	}
}

func mastered(requirements []Requirement) []Requirement {
	out := append([]Requirement(nil), requirements...)
	for i := range out {
		out[i].Rating = RatingGood
	}
	return out
}

func requirementKeys(requirements []Requirement) []string {
	keys := make([]string, len(requirements))
	for i, req := range requirements {
		keys[i] = req.Key
	}
	return keys
}
