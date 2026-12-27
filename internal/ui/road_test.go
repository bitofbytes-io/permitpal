package ui

import (
	"strings"
	"testing"

	"github.com/drywaters/permitpal/internal/model"
)

func TestLandscapeBoundariesAndIdlePreload(t *testing.T) {
	for _, tc := range []struct {
		minutes     int
		scene, next string
	}{
		{0, "mountains", ""}, {379, "mountains", ""}, {607, "mountains", ""}, {608, "mountains", "foothills"},
		{727, "mountains", "foothills"}, {728, "foothills", ""}, {1268, "foothills", ""}, {1800, "foothills", ""},
		{2104, "foothills", "city"}, {2105, "city", ""}, {2263, "city", ""}, {2264, "city", "coast"},
		{2383, "city", "coast"}, {2384, "coast", ""}, {3009, "coast", ""}, {3600, "coast", ""},
	} {
		s := roadData(model.Dashboard{HourCredit: model.HourCredit{TotalHours: model.Hours(tc.minutes)}})
		if s.Scene != tc.scene || s.Next != tc.next {
			t.Errorf("at %d got %q then %q", tc.minutes, s.Scene, s.Next)
		}
	}
}

func TestRoadDrawsCreditedTimelineAndHandlesOldProfiles(t *testing.T) {
	d := model.Dashboard{Profile: model.Profile{TotalHours: 61, NightHours: 11}, HourCredit: model.HourCredit{TotalHours: 11, NightHours: 6.5}}
	s := roadData(d)
	if s.Minutes != 660 || s.Lamps != 6 || s.Partial != .5 || s.Scene != "mountains" {
		t.Fatal("recorded hours moved the car or lit lamps")
	}
	body := renderComponent(t, DashboardPage(d))
	for _, want := range []string{"Hendersonville", "61 h recorded", "11 h credited of 60 h", "mountains-phone-6.webp", "mountains-phone-7.webp", model.RoutePath(0, 660)} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if nightPath(d.HourCredit) != "" {
		t.Error("missing journal invented night stretches")
	}
	d.HourCredit = model.HourCredit{TotalHours: 72, NightHours: 15, Timeline: []model.CreditSpan{
		{Minutes: 45}, {Night: true, Minutes: 17}, {Minutes: 3500}, {Night: true, Minutes: 758},
	}}
	if got := nightPath(d.HourCredit); got != model.RoutePath(45, 62)+model.RoutePath(3562, 3600) {
		t.Error("night stretches did not stop at Manteo")
	}
	s = roadData(d)
	if s.Minutes != 3600 || s.Lamps != 10 || s.Partial != 0 || s.Credited != 4320 {
		t.Error("odometer and road must cap separately")
	}
	body = renderComponent(t, DashboardPage(d))
	if !strings.Contains(body, "72 h credited of 60 h") || !strings.Contains(body, "Hours complete") || strings.Contains(body, "coast-phone-11") {
		t.Error("incorrect arrival")
	}
	d.HourCredit.NightHours = 8
	if !strings.Contains(renderComponent(t, DashboardPage(d)), "2 h of night left") {
		t.Error("arrival needs remaining night hours")
	}
}
