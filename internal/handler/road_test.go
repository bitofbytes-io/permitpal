package handler

import (
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestRoadUpdates(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		f := newFormFixture(t, backend, time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC), time.UTC)
		check := func(body, scene string, total, night int, celebrate, swap bool) {
			t.Helper()
			tag := regexp.MustCompile(`<div id="road-state"[^>]*data-road="([^"]+)"[^>]*>`).FindStringSubmatch(body)
			if len(tag) != 2 || strings.Contains(tag[0], `hx-swap-oob="outerHTML"`) != swap {
				t.Fatal("missing or invalid road swap")
			}
			var state struct {
				Scene                           string
				Minutes, Night, WeekLeft, Lamps int
				Partial                         float64
				Celebrate                       bool
				Marks                           []float64
			}
			if err := json.Unmarshal([]byte(html.UnescapeString(tag[1])), &state); err != nil {
				t.Fatal(err)
			}
			if state.Scene != scene || state.Minutes != total || state.Night != night || state.Lamps != night/60 ||
				state.Partial != float64(night%60)/60 || state.WeekLeft != 600-total ||
				state.Celebrate != celebrate || len(state.Marks) != 121 {
				t.Fatalf("unexpected road %+v", state)
			}
		}
		check(f.dashboard(t), "mountains", 0, 0, false, false)
		drive := url.Values{
			"form_driver": {"aiden"}, "base_total": {"0"}, "base_night": {"0"},
			"base_entries": {"0"}, "add_day": {"10"}, "add_night": {"1.5"},
		}
		check(f.save(t, "/save/drive", drive), "mountains", 600, 90, true, true)
		check(f.save(t, "/profile", f.profileForm(t, "2.5", "0.5", "")), "mountains", 150, 30, false, true)
		body := f.save(t, "/requirements/quick-stop", url.Values{"rating": {"good"}})
		if strings.Contains(body, "road-state") || strings.Contains(body, "road-head") || !strings.Contains(body, "1 of 17") {
			t.Error("skill save must refresh mastery without replacing the road")
		}
	})
}
