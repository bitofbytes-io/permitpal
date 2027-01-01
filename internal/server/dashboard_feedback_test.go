package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
	"github.com/drywaters/permitpal/internal/repository"
	"github.com/drywaters/permitpal/internal/testdb"
)

// TestDashboardSaveFeedbackInBrowser drives the dashboard forms with the bundled htmx.
func TestDashboardSaveFeedbackInBrowser(t *testing.T) {
	if os.Getenv("PERMITPAL_PLAYWRIGHT_MODULE") == "" {
		t.Skip("PERMITPAL_PLAYWRIGHT_MODULE is not set")
	}
	t.Chdir("../..") // The page loads htmx from ./static.
	scenarios := []struct {
		name  string
		setup func(*testing.T, *Server)
		check func(*testing.T, model.Tracker)
	}{
		{name: "save-feedback", check: checkSavedFeedback},
		{name: "drive-preview", check: checkDriveAtWeeklyLimit},
		{name: "minutes", check: checkMinutes},
		{name: "road", check: checkUnrated},
		{name: "image-budget", setup: seedCity, check: checkCity},
		{name: "crossing", setup: seedCity, check: checkCity},
		{name: "keyboard", check: checkDrive},
		{name: "fallback", check: checkDrive},
		{name: "cumulative-limit", setup: seedLastWeekHours, check: checkCumulativeHours},
	}
	for _, backend := range []string{"memory", "postgres"} {
		for _, scenario := range scenarios {
			t.Run(backend+"/"+scenario.name, func(t *testing.T) {
				app := newTestApp(t)
				if backend == "postgres" {
					app.store = repository.NewPostgresStore(testdb.NewWithLegacyData(t))
				}
				if scenario.setup != nil {
					scenario.setup(t, app)
				}
				scenario.check(t, runDashboardScenario(t, app, scenario.name, "aiden"))
			})
		}
	}
	t.Run("postgres/original-checklist", func(t *testing.T) {
		app := newTestApp(t)
		app.store = repository.NewPostgresStore(testdb.NewWithLegacyData(t))
		driver, err := app.store.DriverByUsername(t.Context(), "caleb")
		if err != nil {
			t.Fatal(err)
		}
		before, err := app.store.GetTracker(t.Context(), driver.ID)
		if err != nil || len(before.Requirements) != 13 {
			t.Fatalf("expected original tracker, got %d skills, err=%v", len(before.Requirements), err)
		}
		after := runDashboardScenario(t, app, "original-checklist", "caleb")
		if !reflect.DeepEqual(before, after) {
			t.Fatal("opening the checklist changed the original tracker")
		}
	})
}

func runDashboardScenario(t *testing.T, app *Server, scenario, username string) model.Tracker {
	t.Helper()
	ts := httptest.NewServer(app.Router())
	defer ts.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, "node", "internal/server/testdata/dashboard_feedback.cjs", ts.URL, scenario, username).CombinedOutput()
	if err != nil {
		t.Fatalf("browser check failed: %v\n%s", err, output)
	}
	driver, err := app.store.DriverByUsername(ctx, username)
	if err != nil {
		t.Fatal(err)
	}
	tracker, err := app.store.GetTracker(ctx, driver.ID)
	if err != nil {
		t.Fatal(err)
	}
	return tracker
}

func checkSavedFeedback(t *testing.T, tracker model.Tracker) {
	// The update sent after the held clear and the corrected progress must persist.
	req, ok := model.RequirementByKey(tracker.Requirements, "use-of-lane")
	if !ok || req.Rating != model.RatingFair || model.DateValue(req.RatedOn) != "2025-05-01" || req.Notes != "After clear" {
		t.Fatalf("saved use-of-lane = %+v, want fair, 2025-05-01, \"After clear\"", req)
	}
	if len(tracker.Profile.HourEntries) != 6 {
		t.Fatalf("journal has %d entries, want six changed saves; duplicate/permit-only/invalid saves must add none", len(tracker.Profile.HourEntries))
	}
	if tracker.Profile.TotalHours != 6 || tracker.Profile.NightHours != 2 {
		t.Fatalf("saved profile = %+v, want 6 total and 2 night hours", tracker.Profile)
	}
}

// The weekly cap can exclude most recorded hours, so cumulative inputs must
// remain usable after either credited requirement has been exceeded in raw totals.
func seedLastWeekHours(t *testing.T, app *Server) {
	now := time.Now().In(app.cfg.Location)
	driver, err := app.store.EnsureDriver(t.Context(), "aiden", now)
	if err != nil {
		t.Fatal(err)
	}
	issue := now.AddDate(-2, 0, 0)
	if _, err = app.store.UpdateProfile(t.Context(), driver.ID, model.ProfileChange{PermitIssueDate: &issue, TotalHours: 60, NightHours: 20}, now.AddDate(0, 0, -7)); err != nil {
		t.Fatal(err)
	}
}

func checkCumulativeHours(t *testing.T, tracker model.Tracker) {
	if tracker.Profile.TotalHours != 61 || tracker.Profile.NightHours != 21 || len(tracker.Profile.HourEntries) != 4 {
		t.Fatalf("saved progress=%+v", tracker.Profile)
	}
	if credit := model.CreditHours(tracker.Profile); credit.TotalHours != 11 || credit.NightHours != 11 {
		t.Fatalf("credit=%+v", credit)
	}
}

func TestDashboardScriptIsServedAsJavaScript(t *testing.T) {
	t.Chdir("../..")
	ts := newTestServer(t)
	defer ts.Close()
	res := doGet(t, http.DefaultClient, ts.URL+"/static/dashboard.js")
	body := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("Content-Type = %q", ct)
	}
	// What the script does is covered by TestDashboardSaveFeedbackInBrowser.
	if body == "" {
		t.Fatal("dashboard.js is empty")
	}
}

func checkDrive(t *testing.T, tracker model.Tracker) {
	p := tracker.Profile
	if p.TotalHours != 2 || p.NightHours != 1 || len(p.HourEntries) != 2 {
		t.Fatalf("expected two quick entries, got %+v", p)
	}
}

func checkDriveAtWeeklyLimit(t *testing.T, tracker model.Tracker) {
	p := tracker.Profile
	want := [][2]int{{90, 30}, {120, 60}, {600, 60}, {660, 120}}
	if p.TotalHours != 11 || p.NightHours != 2 || len(p.HourEntries) != len(want) {
		t.Fatalf("expected two quick entries, a correction and a night drive, got %+v", p)
	}
	for i, entry := range p.HourEntries {
		if entry.TotalMinutes != want[i][0] || entry.NightMinutes != want[i][1] {
			t.Errorf("entry %d = %+v, want total and night minutes %v", i, entry, want[i])
		}
	}
}

func checkUnrated(t *testing.T, tracker model.Tracker) {
	t.Helper()
	for _, skill := range tracker.Requirements {
		if skill.Rating != model.RatingNotRated {
			t.Fatalf("demonstration rated %s", skill.Key)
		}
	}
	if len(tracker.Profile.HourEntries) > 0 {
		t.Fatal("demonstration recorded a drive")
	}
}

func checkMinutes(t *testing.T, tracker model.Tracker) {
	p := tracker.Profile
	if p.TotalHours != model.Hours(63) || p.NightHours != model.Hours(18) || len(p.HourEntries) != 2 {
		t.Fatalf("minute entries changed: %+v", p)
	}
}

// A half-lit seventh lamp needs two frames. Pick a point with no idle preload.
func seedCity(t *testing.T, app *Server) {
	now := time.Now().In(app.cfg.Location)
	driver, err := app.store.EnsureDriver(t.Context(), "aiden", now)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		_, err = app.store.UpdateProfile(t.Context(), driver.ID, model.ProfileChange{TotalHours: float64(i * 9), NightHours: 6.5}, now.AddDate(0, 0, (i-5)*7))
		if err != nil {
			t.Fatal(err)
		}
	}
}
func checkCity(t *testing.T, tracker model.Tracker) {
	credit := model.CreditHours(tracker.Profile)
	if credit.TotalHours != 36 || credit.NightHours != 6.5 {
		t.Fatalf("credit changed: %+v", credit)
	}
}
