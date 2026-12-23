package model

import "time"

// Milestone is a badge on the way to the hour requirements. Reached is true
// while the recorded hours are at or above the line. On is the entry date of
// the save that crossed it, and is nil when the hours were already there as
// an undated opening balance.
type Milestone struct {
	Key     string
	Label   string
	Reached bool
	On      *time.Time
}

type milestoneLine struct {
	key, label string
	minutes    int
	night      bool
}

// milestoneLines are the badge lines in display order: total hours at 10, 30,
// 45 and 60, then the night requirement.
var milestoneLines = []milestoneLine{
	{key: "total-10", label: "10 total hours", minutes: 10 * 60},
	{key: "total-30", label: "30 total hours", minutes: 30 * 60},
	{key: "total-45", label: "45 total hours", minutes: 45 * 60},
	{key: "total-60", label: "60 total hours", minutes: Minutes(TotalHoursRequired)},
	{key: "night-10", label: "Night hours complete", minutes: Minutes(NightHoursRequired), night: true},
}

// Milestones replays the recorded cumulative snapshots. A badge is dated by
// the entry that started the run of snapshots now at or above its line, so a
// correction that drops back below the line removes the badge, and the save
// that later crosses it again re-dates it. Like the hour gauges, it counts
// recorded totals, before the weekly credit cap.
func Milestones(profile Profile) []Milestone {
	entries := reconciledHourEntries(profile, time.Time{})
	milestones := make([]Milestone, len(milestoneLines))
	for i, line := range milestoneLines {
		milestones[i] = Milestone{Key: line.key, Label: line.label}
		for _, entry := range entries {
			minutes := entry.TotalMinutes
			if line.night {
				minutes = entry.NightMinutes
			}
			if minutes < line.minutes {
				milestones[i] = Milestone{Key: line.key, Label: line.label}
				continue
			}
			if milestones[i].Reached {
				continue
			}
			milestones[i].Reached = true
			if !entry.RecordedOn.IsZero() {
				on := entry.RecordedOn
				milestones[i].On = &on
			}
		}
	}
	return milestones
}

// NewMilestones compares the totals actually changed under the store lock.
// Two submissions can share a timestamp and only the first earns the badge.
func NewMilestones(previous, next Profile) []Milestone {
	var earned []Milestone
	for _, line := range milestoneLines {
		before, after := previous.TotalHours, next.TotalHours
		if line.night {
			before, after = previous.NightHours, next.NightHours
		}
		if Minutes(before) < line.minutes && Minutes(after) >= line.minutes {
			on := startOfDay(next.UpdatedAt)
			earned = append(earned, Milestone{Key: line.key, Label: line.label, Reached: true, On: &on})
		}
	}
	return earned
}
