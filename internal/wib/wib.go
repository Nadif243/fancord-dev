// Package wib is the one place that knows what a "day" is for the game: a day in WIB (Western Indonesia Time, UTC+7, no daylight saving) that starts at midnight.
// Everything else (the daily backup, and later the daily reward and the streak) asks here, so there is only one definition.
package wib

import (
	"fmt"
	"time"
)

// Zone is WIB. A fixed offset is exact, because Indonesia has no daylight saving, and it needs no timezone database.
var Zone = time.FixedZone("WIB", 7*60*60)

// Day is the WIB calendar day of t, written 2026-12-01. It sorts correctly as text.
func Day(t time.Time) string { return t.In(Zone).Format(time.DateOnly) }

// DaysBetween is how many days later `to` is than `from`, both written as WIB days (2026-12-01). It is negative when `to` is earlier.
// Days are counted on the calendar, not by dividing hours, so it is right across any midnight.
func DaysBetween(from, to string) (int, error) {
	a, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return 0, fmt.Errorf("day %q: %w", from, err)
	}
	b, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return 0, fmt.Errorf("day %q: %w", to, err)
	}
	return int(b.Sub(a).Hours() / 24), nil // both are UTC midnights, so the difference is a whole number of days
}

// Week is the game's week of t: the WIB day of the Monday that starts it, such as 2026-11-30. A new week starts at midnight WIB between Sunday and Monday.
func Week(t time.Time) string {
	d := t.In(Zone)
	back := (int(d.Weekday()) + 6) % 7 // Monday is 0 days back, Sunday is 6
	return d.AddDate(0, 0, -back).Format(time.DateOnly)
}
