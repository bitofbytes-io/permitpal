package model

import (
	"math"
	"slices"
	"time"
)

// HourEntry is a cumulative snapshot, not a drive. A zero RecordedOn marks
// an undated opening balance. Dated entries retain the server's local save
// date even if APP_TIMEZONE later changes.
type HourEntry struct {
	RecordedAt   time.Time
	RecordedOn   time.Time
	TotalMinutes int
	NightMinutes int
}

// Minutes converts the public hour values to the integer unit used for
// journal snapshots, credit, comparisons and time arithmetic.
func Minutes(hours float64) int { return int(math.Round(hours * 60)) }
func Hours(minutes int) float64 { return float64(minutes) / 60 }

// Older binaries can change the stored totals without journaling. Record
// when we reconcile on save, but never infer a date for those hours.
func reconciledHourEntries(profile Profile, at time.Time) []HourEntry {
	// Readers can share the immutable prefix. Appending must never overwrite a caller's spare capacity.
	entries := slices.Clip(profile.HourEntries)
	return appendIfChanged(entries, profile, at, time.Time{})
}

func appendIfChanged(entries []HourEntry, profile Profile, at, on time.Time) []HourEntry {
	var last HourEntry
	if len(entries) > 0 {
		last = entries[len(entries)-1]
	}
	total, night := Minutes(profile.TotalHours), Minutes(profile.NightHours)
	if last.TotalMinutes == total && last.NightMinutes == night {
		return entries
	}
	return append(entries, HourEntry{RecordedAt: at, RecordedOn: on, TotalMinutes: total, NightMinutes: night})
}
