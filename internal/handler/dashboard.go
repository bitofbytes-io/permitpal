package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/drywaters/permitpal/internal/middleware"
	"github.com/drywaters/permitpal/internal/model"
	"github.com/drywaters/permitpal/internal/repository"
	"github.com/drywaters/permitpal/internal/ui"
	"github.com/go-chi/chi/v5"
)

const maxNotesChars = 1000

var hoursPattern = regexp.MustCompile("^" + model.RecordedHoursPattern + "$")

type DashboardHandler struct {
	store repository.Store
	now   func() time.Time
	loc   *time.Location
}

// NewDashboardHandler uses loc to decide today's date and to parse submitted dates.
func NewDashboardHandler(store repository.Store, loc *time.Location) *DashboardHandler {
	return &DashboardHandler{store: store, now: time.Now, loc: loc}
}

func (h *DashboardHandler) localNow() time.Time {
	return h.now().In(h.loc)
}

func localDay(now time.Time) time.Time {
	year, month, day := now.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, now.Location())
}

// Dashboard controls are single-valued. Never substitute query parameters
// for a missing field or guess which of two submitted values was intended.
func readDashboardForm(w http.ResponseWriter, r *http.Request, driver model.Driver) bool {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Unable to read form", http.StatusBadRequest)
		return false
	}
	for _, values := range r.PostForm {
		if len(values) != 1 {
			http.Error(w, "Submit one value per field", http.StatusBadRequest)
			return false
		}
	}
	// A tab can outlive the account that opened it. The session determines
	// whose data we can access. This field only detects a stale form. Older
	// htmx forms on the original routes did not include it.
	if (r.PostForm.Has("form_driver") || strings.HasPrefix(r.URL.Path, "/save/")) && r.PostForm.Get("form_driver") != driver.Username {
		http.Error(w, "The signed-in driver changed. Reload the dashboard before saving.", http.StatusBadRequest)
		return false
	}
	return true
}

// These handlers run behind RequireAuth, which always puts the driver in the context.

func (h *DashboardHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	driver, _ := middleware.DriverFromContext(r.Context())
	tracker, err := h.store.GetTracker(r.Context(), driver.ID)
	if err != nil {
		middleware.ServerError(w, r, "Unable to load dashboard", err)
		return
	}
	render(w, r, ui.DashboardPage(model.NewDashboard(driver, tracker.Profile, tracker.Requirements, h.localNow())))
}

func (h *DashboardHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	driver, _ := middleware.DriverFromContext(r.Context())
	recordedAt := h.localNow()
	if !readDashboardForm(w, r, driver) {
		return
	}
	// A pre-upgrade form cannot distinguish a date edit from a correction
	// that would discard newer drives or the minutes it could not display.
	base := hourBaseline(r)
	if base == nil {
		http.Error(w, "Reload the dashboard before editing your totals.", http.StatusBadRequest)
		return
	}
	totalHours, err := parseHours(r.PostForm.Get("total_hours"))
	if err != nil {
		h.rejectSave(w, r, fmt.Sprintf("Total hours must be a number from 0 to %d. Use H:MM or one decimal place", model.MaxRecordedHours))
		return
	}
	nightHours, err := parseHours(r.PostForm.Get("night_hours"))
	if err != nil {
		h.rejectSave(w, r, fmt.Sprintf("Night hours must be a number from 0 to %d. Use H:MM or one decimal place", model.MaxRecordedHours))
		return
	}
	if nightHours > totalHours {
		h.rejectSave(w, r, "Night hours cannot be more than total hours")
		return
	}

	permitIssueDate, err := model.ParseDate(r.PostForm.Get("permit_issue_date"), h.loc)
	if err != nil {
		h.rejectSave(w, r, "Permit issue date must be a valid date in YYYY-MM-DD format")
		return
	}
	if permitIssueDate != nil && permitIssueDate.After(localDay(recordedAt)) {
		h.rejectSave(w, r, "Permit issue date cannot be in the future")
		return
	}

	// The appointment may be in the past and is only warned about, never
	// rejected, so a date that has since passed does not block other saves.
	roadTestDate, err := model.ParseDate(r.PostForm.Get("road_test_date"), h.loc)
	if err != nil {
		h.rejectSave(w, r, "Road test appointment must be a valid date in YYYY-MM-DD format")
		return
	}

	change := model.ProfileChange{
		TotalHours: totalHours, NightHours: nightHours, ExpectedHours: base,
		PermitIssueDate: permitIssueDate, KeepPermitIssueDate: !r.PostForm.Has("permit_issue_date"),
		RoadTestDate: roadTestDate, KeepRoadTestDate: !r.PostForm.Has("road_test_date"),
	}
	h.saveProfile(w, r, driver, change, recordedAt)
}

// A stored balance from before migration 005 can have more night than total
// hours. Allow it for comparison so the totals editor can repair it.
func hourBaseline(r *http.Request) *model.RecordedHours {
	entries, err := strconv.Atoi(r.PostForm.Get("base_entries"))
	total, totalErr := parseHours(r.PostForm.Get("base_total"))
	night, nightErr := parseHours(r.PostForm.Get("base_night"))
	if err != nil || entries < 0 || totalErr != nil || nightErr != nil {
		return nil
	}
	return &model.RecordedHours{Total: total, Night: night, Entries: entries}
}

// AddDrive checks the starting totals and journal length so a retry or a stale tab
// cannot count a drive twice. Date changes belong to the full editor.
func (h *DashboardHandler) AddDrive(w http.ResponseWriter, r *http.Request) {
	driver, _ := middleware.DriverFromContext(r.Context())
	if !readDashboardForm(w, r, driver) {
		return
	}
	base := hourBaseline(r)
	if base == nil {
		http.Error(w, "Reload the dashboard before adding time.", http.StatusBadRequest)
		return
	}
	if base.Night > base.Total {
		http.Error(w, "Correct night hours in Edit current totals before adding time.", http.StatusBadRequest)
		return
	}
	daytime, dayErr := parseHours(r.PostForm.Get("add_day"))
	afterDark, darkErr := parseHours(r.PostForm.Get("add_night"))
	if dayErr != nil || darkErr != nil || daytime+afterDark == 0 {
		http.Error(w, "Enter driving time as hours and minutes (1:45) or decimal hours (1.5).", http.StatusBadRequest)
		return
	}
	change := model.ProfileChange{
		TotalHours:          model.Hours(model.Minutes(base.Total) + model.Minutes(daytime) + model.Minutes(afterDark)),
		NightHours:          model.Hours(model.Minutes(base.Night) + model.Minutes(afterDark)),
		ExpectedHours:       base,
		KeepPermitIssueDate: true, KeepRoadTestDate: true,
	}
	if change.TotalHours > model.MaxRecordedHours {
		http.Error(w, fmt.Sprintf("Total hours cannot exceed %d.", model.MaxRecordedHours), http.StatusBadRequest)
		return
	}
	h.saveProfile(w, r, driver, change, h.localNow())
}

func (h *DashboardHandler) saveProfile(w http.ResponseWriter, r *http.Request, driver model.Driver, change model.ProfileChange, recordedAt time.Time) {
	saved, err := h.store.UpdateProfile(r.Context(), driver.ID, change, recordedAt)
	if errors.Is(err, repository.ErrHoursChanged) {
		http.Error(w, "Your hours changed. Reload to check your totals before saving.", http.StatusBadRequest)
		return
	}
	if err != nil {
		middleware.ServerError(w, r, "Unable to save progress", err)
		return
	}

	slog.Info("profile updated", "total_hours", saved.Profile.TotalHours, "night_hours", saved.Profile.NightHours,
		"has_permit_issue_date", saved.Profile.PermitIssueDate != nil, "has_road_test_date", saved.Profile.RoadTestDate != nil)
	if r.Header.Get("HX-Request") != "true" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	dashboard := model.NewDashboard(driver, saved.Profile, saved.Requirements, recordedAt)
	dashboard.Celebrations = saved.Celebrations
	if !roadDashboard(r) {
		render(w, r, ui.TownProfileUpdate(dashboard))
		return
	}
	render(w, r, ui.ProfileUpdate(dashboard))
}

func (h *DashboardHandler) UpdateRequirement(w http.ResponseWriter, r *http.Request) {
	driver, _ := middleware.DriverFromContext(r.Context())
	if !readDashboardForm(w, r, driver) {
		return
	}
	now := h.localNow()
	form := r.PostForm
	change := model.RequirementChange{
		Key: chi.URLParam(r, "key"), Today: localDay(now),
		Notes: strings.TrimSpace(form.Get("notes")), KeepNotes: !form.Has("notes"),
	}
	switch {
	case form.Get("clear_rating") == "true":
		change.Rating = model.RatingNotRated
	case form.Has("rating"):
		rating, ok := model.ParseRating(form.Get("rating"))
		if !ok {
			h.rejectSave(w, r, "Rating must be not_rated, bad, fair, or good")
			return
		}
		change.Rating = rating
	case change.KeepNotes:
		h.rejectSave(w, r, "Submit a rating or notes")
		return
	}
	ratedOn, err := model.ParseDate(form.Get("rated_on"), h.loc)
	if err != nil {
		h.rejectSave(w, r, "Last rated date must be a valid date in YYYY-MM-DD format")
		return
	}
	// Clearing discards the date, so a future date saved before this check
	// must not block it.
	if change.Rating != model.RatingNotRated && ratedOn != nil && ratedOn.After(change.Today) {
		h.rejectSave(w, r, "Last rated date cannot be in the future")
		return
	}
	change.RatedOn = ratedOn
	if !utf8.ValidString(change.Notes) || strings.IndexByte(change.Notes, 0) >= 0 {
		h.rejectSave(w, r, "Notes must be valid text")
		return
	}
	if utf8.RuneCountInString(change.Notes) > maxNotesChars {
		h.rejectSave(w, r, fmt.Sprintf("Notes must be %d characters or fewer", maxNotesChars))
		return
	}
	tracker, err := h.store.UpdateRequirement(r.Context(), driver.ID, change)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		middleware.ServerError(w, r, "Unable to save requirement", err)
		return
	}
	updated, _ := model.RequirementByKey(tracker.Requirements, change.Key)
	slog.Info("requirement updated", "requirement", updated.Key, "status", updated.Rating, "has_rated_on", updated.RatedOn != nil)
	if r.Header.Get("HX-Request") != "true" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	dashboard := model.NewDashboard(driver, tracker.Profile, tracker.Requirements, now)
	if !roadDashboard(r) {
		render(w, r, ui.TownRequirementUpdate(updated, dashboard))
		return
	}
	render(w, r, ui.RequirementUpdate(updated, dashboard))
}

// Only select response markup after a successful htmx save. A tab opened
// before the switch still owns the town panel and may contain other drafts.
func roadDashboard(r *http.Request) bool {
	return r.Header.Get("X-PermitPal-Dashboard") == "road"
}

// htmx displays a plain-text validation error in the existing form.
// A native POST navigates, so send back the editable draft instead. Only
// use saved values for fields the caller omitted.
func (h *DashboardHandler) rejectSave(w http.ResponseWriter, r *http.Request, message string) {
	if r.Header.Get("HX-Request") == "true" {
		http.Error(w, message, http.StatusBadRequest)
		return
	}
	driver, _ := middleware.DriverFromContext(r.Context())
	tracker, err := h.store.GetTracker(r.Context(), driver.ID)
	if err != nil {
		middleware.ServerError(w, r, "Unable to load dashboard", err)
		return
	}
	form := ui.FormState{Username: driver.Username, Draft: r.PostForm}
	key := chi.URLParam(r, "key")
	if key == "" {
		renderStatus(w, r, http.StatusBadRequest, ui.SaveError(message, ui.ProgressForm(tracker.Profile, form)))
		return
	}
	req, ok := model.RequirementByKey(tracker.Requirements, key)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// Never check a radio the submitted draft omitted. Doing so could
	// turn a notes-only retry into a stale rating update.
	req.Rating, _ = model.ParseRating(r.PostForm.Get("rating"))
	if r.PostForm.Get("clear_rating") == "true" {
		message += " Then choose Clear rating again."
	}
	renderStatus(w, r, http.StatusBadRequest, ui.SaveError(message, ui.RequirementTable([]model.Requirement{req}, form)))
}

func parseHours(value string) (float64, error) {
	if !hoursPattern.MatchString(value) {
		return 0, errors.New("invalid hours")
	}
	if h, m, ok := strings.Cut(value, ":"); ok {
		// The form pattern has already bounded hours and the two minute digits.
		hours, _ := strconv.Atoi(h)
		minutes, _ := strconv.Atoi(m)
		return model.Hours(hours*60 + minutes), nil
	}
	return strconv.ParseFloat(value, 64)
}
