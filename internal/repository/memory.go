package repository

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/drywaters/permitpal/internal/model"
)

type driverState struct {
	driver       model.Driver
	profile      model.Profile
	requirements []model.Requirement
}

type MemoryStore struct {
	mu      sync.RWMutex
	drivers map[string]*driverState
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{drivers: make(map[string]*driverState)}
}

func (s *MemoryStore) Ping(context.Context) error { return nil }

func (s *MemoryStore) EnsureDriver(_ context.Context, username string, now time.Time) (model.Driver, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if state, ok := s.drivers[username]; ok {
		return state.driver, nil
	}
	driver := model.NewDriver(username)
	driver.ID = int64(len(s.drivers) + 1)
	s.drivers[username] = &driverState{driver, model.NewDriverProfile(now), model.DefaultRequirements(now)}
	return driver, nil
}

func (s *MemoryStore) DriverByUsername(_ context.Context, username string) (model.Driver, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if state, ok := s.drivers[username]; ok {
		return state.driver, nil
	}
	return model.Driver{}, ErrNotFound
}

func (s *MemoryStore) EndSessions(_ context.Context, username string, generation int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if state, ok := s.drivers[username]; ok && state.driver.SessionGeneration == generation {
		state.driver.SessionGeneration++
	}
	return nil
}

func (s *MemoryStore) stateByID(id int64) *driverState {
	for _, state := range s.drivers {
		if state.driver.ID == id {
			return state
		}
	}
	return nil
}

func copyDate(date *time.Time) *time.Time {
	if date == nil {
		return nil
	}
	d := *date
	return &d
}

func (s *MemoryStore) GetTracker(_ context.Context, driverID int64) (model.Tracker, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state := s.stateByID(driverID)
	if state == nil {
		return model.Tracker{}, ErrNotFound
	}
	return state.tracker(), nil
}

func (state *driverState) tracker() model.Tracker {
	profile := state.profile
	profile.PermitIssueDate = copyDate(profile.PermitIssueDate)
	profile.RoadTestDate = copyDate(profile.RoadTestDate)
	profile.HourEntries = slices.Clone(profile.HourEntries)
	requirements := slices.Clone(state.requirements)
	for i, req := range requirements {
		requirements[i].RatedOn = copyDate(req.RatedOn)
	}
	return model.Tracker{Profile: profile, Requirements: requirements}
}

func (s *MemoryStore) UpdateProfile(_ context.Context, driverID int64, change model.ProfileChange, recordedAt time.Time) (ProfileSave, error) {
	if err := validateProfileHours(change); err != nil {
		return ProfileSave{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.stateByID(driverID)
	if state == nil {
		return ProfileSave{}, ErrNotFound
	}
	previous := state.profile
	if !change.MatchesHours(previous) {
		return ProfileSave{}, ErrHoursChanged
	}
	change.PermitIssueDate = copyDate(change.PermitIssueDate)
	change.RoadTestDate = copyDate(change.RoadTestDate)
	state.profile = change.Apply(previous, recordedAt)
	return ProfileSave{Tracker: state.tracker(), Celebrations: model.NewMilestones(previous, state.profile)}, nil
}

func (s *MemoryStore) UpdateRequirement(_ context.Context, driverID int64, change model.RequirementChange) (model.Tracker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.stateByID(driverID)
	if state == nil {
		return model.Tracker{}, ErrNotFound
	}
	for i, existing := range state.requirements {
		if existing.Key == change.Key {
			req := change.Apply(existing)
			req.UpdatedAt = time.Now()
			req.RatedOn = copyDate(req.RatedOn)
			state.requirements[i] = req
			return state.tracker(), nil
		}
	}
	return model.Tracker{}, ErrNotFound
}
