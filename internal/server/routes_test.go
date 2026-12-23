package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
	"github.com/drywaters/permitpal/internal/repository"
)

func TestAuthenticatedDashboardAndNativeUpdates(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	client := newCookieClient(t)
	body := signIn(t, client, ts.URL, "aiden")
	if !strings.Contains(body, "Road Test Skill Checklist") || !strings.Contains(body, "Use of lane") {
		t.Fatalf("dashboard missing checklist content: %s", body)
	}
	// A text keyboard allows the colon in H:MM as well as decimal hours.
	for _, id := range []string{"total_hours", "night_hours"} {
		tag := regexp.MustCompile(`<input\b[^>]*\bid="` + id + `"[^>]*>`).FindString(body)
		for _, attr := range []string{`name="` + id + `"`, `type="text"`, `inputmode="text"`, `pattern="`, `title="Enter 0 to`} {
			if !strings.Contains(tag, attr) {
				t.Fatalf("%s input missing %s: %s", id, attr, tag)
			}
		}
		if strings.Contains(tag, "oninput=") {
			t.Fatalf("%s input still mutates value on input: %s", id, tag)
		}
	}

	update := url.Values{
		"rating":   {"good"},
		"rated_on": {"2026-05-02"},
		"notes":    {"Clean mirror checks."},
	}
	res := doPostForm(t, client, ts.URL+"/requirements/use-of-lane", update)
	row := regexp.MustCompile(`(?s)<form[^>]*id="requirement-use-of-lane".*?</form>`).FindString(readBody(t, res))
	if !regexp.MustCompile(`<input[^>]*value="good"[^>]*\bchecked\b`).MatchString(row) || !strings.Contains(row, "Clean mirror checks.") {
		t.Fatalf("saved requirement missing updated content: %s", row)
	}

	progress := url.Values{
		"base_total": {"0"}, "base_night": {"0"}, "base_entries": {"0"},
		"total_hours":        {"42.5"},
		"night_hours":        {"8.5"},
		"permit_issue_date":  {"2025-10-18"},
		"unexpected_ignored": {"x"},
	}
	res = doPostForm(t, client, ts.URL+"/profile", progress)
	panel := readBody(t, res)
	if !strings.Contains(panel, "42.5 total hours") || !strings.Contains(panel, "8.5 night hours") {
		t.Fatalf("saved progress missing updated values: %s", panel)
	}

	// An older form can omit fields. Its retry page needs the saved defaults
	// for those fields, without substituting query values or losing the draft.
	res = doPostForm(t, client, ts.URL+"/profile?night_hours=0", url.Values{
		"total_hours": {"bad value"}, "base_total": {"42.5"}, "base_night": {"8.5"}, "base_entries": {"1"},
	})
	retry := readBody(t, res)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(retry, `value="bad value"`) || !strings.Contains(retry, `value="8.5"`) || !strings.Contains(retry, `value="2025-10-18"`) {
		t.Fatalf("progress retry missing draft or saved defaults: %s", retry)
	}
	res = doPostForm(t, client, ts.URL+"/requirements/use-of-lane", url.Values{"rating": {"fair"}, "rated_on": {"2099-05-03"}})
	retry = readBody(t, res)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(retry, `value="fair" checked`) || !strings.Contains(retry, `value="2099-05-03"`) || !strings.Contains(retry, "Clean mirror checks.") {
		t.Fatalf("skill retry missing draft or saved notes: %s", retry)
	}
	if !strings.Contains(retry, `name="form_driver" value="aiden"`) || !strings.Contains(retry, `name="notes" disabled`) {
		t.Fatal("retry lost the driver identity or made omitted notes writable")
	}

	// A sign-in in a different tab changes the cookie for every open form.
	signIn(t, client, ts.URL, "caleb")
	for path, form := range map[string]url.Values{
		"/save/profile":                  progress,
		"/save/requirements/use-of-lane": update,
	} {
		for _, driver := range []string{"", "aiden"} {
			if driver != "" {
				form.Set("form_driver", driver)
			}
			res = doPostForm(t, client, ts.URL+path, form)
			if body := readBody(t, res); res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "signed-in driver changed") {
				t.Errorf("%s accepted form driver %q: %d", path, driver, res.StatusCode)
			}
		}
	}
}

type unreachableStore struct{ repository.Store }

func (unreachableStore) Ping(context.Context) error { return errors.New("connection refused") }

func TestHealthAndReadySkipAuth(t *testing.T) {
	for name, tc := range map[string]struct {
		store      func(repository.Store) repository.Store
		path       string
		wantStatus int
		wantBody   string
	}{
		"health":         {func(s repository.Store) repository.Store { return s }, "/health", http.StatusOK, "ok"},
		"ready":          {func(s repository.Store) repository.Store { return s }, "/ready", http.StatusOK, `{"status":"ok","db":"ok"}`},
		"health db down": {func(s repository.Store) repository.Store { return unreachableStore{s} }, "/health", http.StatusOK, "ok"},
		"ready db down":  {func(s repository.Store) repository.Store { return unreachableStore{s} }, "/ready", http.StatusServiceUnavailable, `{"status":"degraded","db":"error"}`},
	} {
		t.Run(name, func(t *testing.T) {
			app := newTestApp(t)
			app.store = tc.store(app.store)
			ts := httptest.NewServer(app.Router())
			defer ts.Close()
			// No session cookie and no redirects: the probe must answer directly.
			client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			res := doGet(t, client, ts.URL+tc.path)
			if body := strings.TrimSpace(readBody(t, res)); res.StatusCode != tc.wantStatus || body != tc.wantBody {
				t.Fatalf("GET %s: status=%d body=%q; want %d %s", tc.path, res.StatusCode, body, tc.wantStatus, tc.wantBody)
			}
		})
	}
}

func TestHTTPServerSetsEveryTimeout(t *testing.T) {
	srv := newTestApp(t).HTTPServer()
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.WriteTimeout <= 0 || srv.IdleTimeout <= 0 {
		t.Fatalf("timeouts: header=%v read=%v write=%v idle=%v", srv.ReadHeaderTimeout, srv.ReadTimeout, srv.WriteTimeout, srv.IdleTimeout)
	}
	if srv.WriteTimeout <= requestTimeout {
		t.Fatalf("write timeout %v must outlast the request timeout %v", srv.WriteTimeout, requestTimeout)
	}
}

// deadlineStore records the deadline of the context each tracker load receives.
type deadlineStore struct {
	repository.Store
	deadline time.Time
}

func (s *deadlineStore) GetTracker(ctx context.Context, driverID int64) (model.Tracker, error) {
	s.deadline, _ = ctx.Deadline()
	return s.Store.GetTracker(ctx, driverID)
}

func TestRequestContextHasATimeout(t *testing.T) {
	app := newTestApp(t)
	store := &deadlineStore{Store: app.store}
	app.store = store
	ts := httptest.NewServer(app.Router())
	defer ts.Close()
	client := newCookieClient(t)
	start := time.Now()
	body := signIn(t, client, ts.URL, "aiden")
	if !strings.Contains(body, "Road Test Skill Checklist") {
		t.Fatal("login did not reach the dashboard")
	}
	if store.deadline.IsZero() || store.deadline.After(start.Add(requestTimeout+time.Second)) {
		t.Fatalf("store query deadline = %v, want about %v after the request started", store.deadline, requestTimeout)
	}
}
