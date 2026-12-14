package handler

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/drywaters/permitpal/internal/model"
)

func TestMasteredDateTransitions(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend string) {
		now := time.Date(2026, 10, 27, 15, 4, 0, 0, time.Local)
		f := newFormFixture(t, backend, now, time.Local)
		form := url.Values{"rating": {"good"}, "notes": {"Signed off"}}
		if body := f.save(t, quickStop, form); !strings.Contains(body, "Mastered Oct 27, 2026") {
			t.Fatalf("missing default mastery date: %s", body)
		}

		form.Set("rated_on", "2026-08-15")
		if body := f.save(t, quickStop, form); !strings.Contains(body, "Mastered Aug 15, 2026") || strings.Contains(body, "Last rated") {
			t.Fatalf("edited mastery date: %s", body)
		}

		// The form posts the old sign-off date when switching back to practice.
		form.Set("rating", "fair")
		form.Set("notes", "Needs practice")
		if body := f.save(t, quickStop, form); strings.Contains(body, "Mastered") {
			t.Fatalf("practice still shows mastery: %s", body)
		}
		req, ok := model.RequirementByKey(f.load(t).Requirements, "quick-stop")
		if !ok || req.Rating != model.RatingFair || req.RatedOn != nil || req.Notes != "Needs practice" {
			t.Fatalf("practice did not clear the mastered date: %+v", req)
		}
	})
}
