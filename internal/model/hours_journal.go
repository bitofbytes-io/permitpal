package model

import (
	"math"
	"time"
)

// HourEntry is a cumulative snapshot, not a drive. A zero RecordedOn marks
// an undated opening balance. Dated entries retain the server's local save
// date even if APP_TIMEZONE later changes.
type HourEntry struct {
	RecordedAt  time.Time
	RecordedOn  time.Time
	TotalTenths int
	NightTenths int
}

func hourTenths(hours float64) int { return int(math.Round(hours * 10)) }

// AppendHourEntry compares against the stored profile while its repository
// lock is held. Identical submissions and permit-only changes add no hours.
func AppendHourEntry(previous, next Profile, at time.Time) []HourEntry {
	entries := reconciledHourEntries(previous, at)
	return appendIfChanged(entries, next, at, startOfDay(at))
}

// Older binaries can change the stored totals without journaling. Record
// when we reconcile on save, but never infer a date for those hours.
func reconciledHourEntries(profile Profile, at time.Time) []HourEntry {
	entries := append([]HourEntry(nil), profile.HourEntries...)
	return appendIfChanged(entries, profile, at, time.Time{})
}

func appendIfChanged(entries []HourEntry, profile Profile, at, on time.Time) []HourEntry {
	var last HourEntry
	if len(entries) > 0 {
		last = entries[len(entries)-1]
	}
	total, night := hourTenths(profile.TotalHours), hourTenths(profile.NightHours)
	if last.TotalTenths == total && last.NightTenths == night {
		return entries
	}
	return append(entries, HourEntry{RecordedAt: at, RecordedOn: on, TotalTenths: total, NightTenths: night})
}
