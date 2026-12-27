package ui

import (
	"fmt"
	"strings"

	"github.com/drywaters/permitpal/internal/model"
)

type roadState struct {
	Minutes   int          `json:"minutes"`
	Credited  int          `json:"credited"`
	Night     int          `json:"night"`
	WeekLeft  int          `json:"weekLeft"`
	Scene     string       `json:"scene"`
	Next      string       `json:"next,omitempty"`
	Lamps     int          `json:"lamps"`
	Partial   float64      `json:"partial"`
	Celebrate bool         `json:"celebrate"`
	Marks     [121]float64 `json:"marks"`
}

// Use the previous or next landscape for stretches without their own art.
var scenes = []struct {
	start int
	name  string
}{
	{0, "mountains"}, {379, "mountains"}, {728, "foothills"}, {1268, "foothills"},
	{1800, "foothills"}, {2105, "city"}, {2384, "coast"}, {3009, "coast"},
}

var routeMarks = model.RouteMarks()
var fullPath = model.RoutePath(0, 3600)

func roadData(d model.Dashboard) roadState {
	credited := model.Minutes(d.HourCredit.TotalHours)
	night := min(600, model.Minutes(d.HourCredit.NightHours))
	s := roadState{Credited: credited, Minutes: min(credited, 3600), Night: night,
		WeekLeft: model.Minutes(d.LastDrive.RemainingHours), Lamps: night / 60, Partial: float64(night%60) / 60,
		Celebrate: len(d.Celebrations) > 0, Marks: routeMarks}
	for _, scene := range scenes {
		if scene.start <= s.Minutes {
			s.Scene = scene.name
		} else if scene.start <= s.Minutes+120 && scene.name != s.Scene {
			s.Next = scene.name
			break
		}
	}
	return s
}

func nightPath(credit model.HourCredit) string {
	var b strings.Builder
	at := 0
	for _, span := range credit.Timeline {
		end := min(3600, at+span.Minutes)
		if span.Night {
			b.WriteString(model.RoutePath(at, end))
		}
		if end == 3600 {
			break
		}
		at = end
	}
	return b.String()
}

func shortTime(minutes int) string {
	return strings.ReplaceAll(driveDuration(model.Hours(minutes)), " min", " m")
}

func frameURL(scene, view string, lamps int, suffix string) string {
	return fmt.Sprintf("/static/road/v1/%s-%s-%d%s.webp", scene, view, lamps, suffix)
}

func sceneLabel(s roadState) string {
	return fmt.Sprintf("US 64 at dusk, %s view. %d of 10 street lamps fully lit. %s of night driving.", s.Scene, s.Lamps, shortTime(s.Night))
}

func position(minutes int) string {
	x, y := model.RoutePoint(minutes)
	return fmt.Sprintf("translate(%.2f %.2f)", x, y)
}
