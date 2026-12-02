// Package wib is the one place that knows what a "day" is for the game: a day in WIB (Western Indonesia Time, UTC+7, no daylight saving) that starts at midnight.
// Everything else (the daily backup, and later the daily reward and the streak) asks here, so there is only one definition.
package wib

import "time"

// Zone is WIB. A fixed offset is exact, because Indonesia has no daylight saving, and it needs no timezone database.
var Zone = time.FixedZone("WIB", 7*60*60)

// Day is the WIB calendar day of t, written 2026-12-01. It sorts correctly as text.
func Day(t time.Time) string { return t.In(Zone).Format(time.DateOnly) }
