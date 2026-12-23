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

func TestTownUpdates(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		f := newFormFixture(t, backend, time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC), time.UTC)
		check := func(body, houses, rating string, total, night int, celebrate, swap bool) {
			t.Helper()
			tag := regexp.MustCompile(`<div id="town-state"[^>]*data-town="([^"]+)"[^>]*>`).FindStringSubmatch(body)
			if len(tag) != 2 || strings.Contains(tag[0], `hx-swap-oob="outerHTML"`) != swap {
				t.Fatal("missing or invalid town swap")
			}
			var state struct {
				Houses, Test              string
				Skills                    []struct{ Key, Rating string }
				Focus                     []string
				Credited, Night, WeekLeft int
				Celebrate                 bool
			}
			if err := json.Unmarshal([]byte(html.UnescapeString(tag[1])), &state); err != nil {
				t.Fatal(err)
			}
			if state.Houses != houses || state.Credited != total || state.Night != night || state.WeekLeft != 600-total ||
				len(state.Skills) != 17 || state.Skills[0].Key != "quick-stop" || state.Skills[0].Rating != rating ||
				state.Celebrate != celebrate || len(state.Focus) != 3 || state.Test != "No test booked" {
				t.Fatalf("unexpected town %+v", state)
			}
		}
		check(f.dashboard(t), "", "not_rated", 0, 0, false, false)
		drive := url.Values{
			"form_driver": {"aiden"}, "base_total": {"0"}, "base_night": {"0"},
			"base_entries": {"0"}, "add_day": {"10"}, "add_night": {"1.5"},
		}
		check(f.save(t, "/save/drive", drive), "ddddddddnn", "not_rated", 600, 90, true, true)
		check(f.save(t, "/profile", f.profileForm(t, "2.5", "0.5", "")), "ddn", "not_rated", 150, 30, false, true)
		check(f.save(t, "/requirements/quick-stop", url.Values{"rating": {"good"}}), "ddn", "good", 150, 30, false, true)
	})
}
