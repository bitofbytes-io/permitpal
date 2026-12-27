package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestTownReplicaPreservesRoadDraftForRetry(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		f := newFormFixture(t, backend, time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC), time.UTC)
		drive := url.Values{"form_driver": {"aiden"}, "base_total": {"0"}, "base_night": {"0"}, "base_entries": {"0"}, "add_day": {"1"}, "add_night": {"0"}}
		req := httptest.NewRequest(http.MethodPost, "/save/drive", strings.NewReader(drive.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("HX-Request", "true")
		req.Header.Set("X-PermitPal-Dashboard", "road")
		res := f.serve(req)
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "Try again") || len(f.load(t).Profile.HourEntries) != 0 {
			t.Fatal("a road save reached a town replica without a safe retry")
		}
		// This release still accepts the current dashboard.
		f.save(t, "/save/drive", drive)
		if len(f.load(t).Profile.HourEntries) != 1 {
			t.Fatal("expected exactly one drive")
		}
	})
}
