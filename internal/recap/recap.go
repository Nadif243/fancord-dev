// Package recap builds the weekly recap from the stream history and posts it every Sunday evening.
//
// A recap covers the seven days that end at the moment it is due (Sunday 20:00 WIB), so every stream belongs to exactly one recap.
package recap

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Nadif243/fancord-bot/internal/broadcast"
	"github.com/Nadif243/fancord-bot/internal/history"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

// WIB is Western Indonesia Time. Indonesia has no daylight saving, so a fixed offset is exact, and it does not depend on the computer having a timezone database (Windows often does not).
var WIB = time.FixedZone("WIB", 7*60*60)

const (
	dueWeekday = time.Sunday
	dueHour    = 20 // 20:00 WIB
	window     = 7 * 24 * time.Hour
)

const (
	// The collab reminder goes out this long before the recap: Saturday 12:00 WIB, which leaves a day and a half to check the week.
	remindBefore = 32 * time.Hour
	// A reminder that is more than this late is skipped.
	remindGrace = 12 * time.Hour
)

// ReminderDue is the most recent reminder moment at or before now, and the recap it is about (the next one after that moment).
func ReminderDue(now time.Time) (remind, recapDue time.Time) {
	recapDue = NextDue(now)
	remind = recapDue.Add(-remindBefore)
	if remind.After(now) {
		recapDue = recapDue.AddDate(0, 0, -7)
		remind = remind.AddDate(0, 0, -7)
	}
	return remind, recapDue
}

// NextDue is the recap that is coming up: the one that will cover the week in progress. A reminder or its preview is always about this one.
func NextDue(now time.Time) time.Time { return LastDue(now).AddDate(0, 0, 7) }

// LastDue is the most recent recap moment at or before now: the latest Sunday 20:00 WIB.
func LastDue(now time.Time) time.Time {
	t := now.In(WIB)
	d := time.Date(t.Year(), t.Month(), t.Day(), dueHour, 0, 0, 0, WIB)
	d = d.AddDate(0, 0, -int(t.Weekday()-dueWeekday))
	if d.After(t) { // it is Sunday, but before 20:00
		d = d.AddDate(0, 0, -7)
	}
	return d
}

// Matcher says who was in a stream. *collabs.Service satisfies it: the partners named in the title plus those added by hand, minus those removed by hand.
type Matcher interface {
	// Partners returns the display names of the partners who were in the stream.
	Partners(videoID, title string) []string
	// Summary shortens such a list for reading: a full team becomes its name.
	Summary(names []string) []string
	// SummaryFor is Summary for one stream, whose title is known: a duo named in the title comes back apart, because it is written without "bareng".
	SummaryFor(title string, names []string) (with, duos []string)
	// Unknown returns @handles in the title that the partner list does not know.
	Unknown(title string) []string
	// Checked says whether a person has confirmed who was in the stream.
	Checked(videoID string) bool
}

// Guest is a collab on somebody else's channel that took place in the week.
type Guest struct {
	VideoID             string
	Title, Channel, URL string
	Start               time.Time
	Duration            time.Duration // 0 when unknown
	Partners            []string      // partners.csv names, one each
}

// SpecialCollab is one confirmed stream in a weekly recap with its summary group/duo labels (used by the Galih game to award collab celebration bonuses).
type SpecialCollab struct {
	VideoID string
	Title   string
	URL     string
	Groups  []string
}

// CollabsIn extracts every stream (own and guest) with its matched group/duo summary labels in chronological order.
func CollabsIn(entries []history.Entry, guests []Guest, partners Matcher) []SpecialCollab {
	if partners == nil {
		return nil
	}
	type item struct {
		start time.Time
		c     SpecialCollab
	}
	var all []item
	for _, e := range entries {
		st, _ := streamOf(e, partners)
		labels := append(slices.Clone(st.With), st.Duos...)
		if len(labels) > 0 && e.VideoID != "" {
			all = append(all, item{
				start: e.StartedAt(),
				c:     SpecialCollab{VideoID: e.VideoID, Title: e.Title, URL: st.URL, Groups: labels},
			})
		}
	}
	for _, g := range guests {
		with, duos := partners.SummaryFor(g.Title, g.Partners)
		labels := append(with, duos...)
		if len(labels) > 0 && g.VideoID != "" {
			all = append(all, item{
				start: g.Start,
				c:     SpecialCollab{VideoID: g.VideoID, Title: g.Title, URL: g.URL, Groups: labels},
			})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].start.Before(all[j].start) })
	out := make([]SpecialCollab, len(all))
	for i, it := range all {
		out[i] = it.c
	}
	return out
}

// Guests lists the confirmed collabs on other channels that ended in [from, to). *outside.Service satisfies it.
type Guests interface {
	Guests(from, to time.Time) []Guest
}

// Build turns the streams that ended in [from, to) into what the recap says.
// partners may be nil: the recap then has no collab line.
//
// The guests (collabs on other channels) are listed in their own section and their partners count in the collab line, but they add nothing to her stream count, total time, longest stream or busiest day: those are about her own channel.
func Build(entries []history.Entry, guests []Guest, from, to time.Time, partners Matcher) msg.RecapWeek {
	w := msg.RecapWeek{From: from.In(WIB), To: to.In(WIB)}

	var own []streamWho
	for _, e := range entries {
		st, who := streamOf(e, partners)
		own = append(own, streamWho{stream: st, names: who})
	}
	sortByStart(own)
	for _, it := range own {
		w.Streams = append(w.Streams, it.stream)
		w.Total += it.stream.Duration
	}

	// With one stream (or one day) "longest" and "busiest" say nothing new, so those lines are left out.
	if len(w.Streams) >= 2 {
		w.Longest = longest(w.Streams)
		w.Busiest = busiestDay(w.Streams)
	}

	guests = slices.Clone(guests)
	sort.SliceStable(guests, func(i, j int) bool { return guests[i].Start.Before(guests[j].Start) })
	all := slices.Clone(own)
	for _, g := range guests {
		st := msg.RecapStream{Title: g.Title, URL: g.URL, Start: g.Start.In(WIB), Duration: g.Duration, Channel: g.Channel}
		if partners != nil {
			st.With = partners.Summary(g.Partners)
		}
		w.Guests = append(w.Guests, st)
		all = append(all, streamWho{stream: st, names: g.Partners})
	}
	// countCollabs wants oldest first, and the guests were added after her own.
	sortByStart(all)
	w.Collabs = countCollabs(all)
	return w
}

func sortByStart(list []streamWho) {
	sort.SliceStable(list, func(i, j int) bool { return list[i].stream.Start.Before(list[j].stream.Start) })
}

// streamOf describes one history entry for a message, and returns who was in it (one name each, before any team is shortened). partners may be nil.
func streamOf(e history.Entry, partners Matcher) (msg.RecapStream, []string) {
	st := msg.RecapStream{
		Title:    e.Title,
		URL:      broadcast.WatchURL(e.VideoID),
		Start:    e.StartedAt().In(WIB),
		Duration: e.Duration(),
		Members:  e.Members,
	}
	var who []string
	if partners != nil {
		who = partners.Partners(e.VideoID, e.Title)
		st.With, st.Duos = partners.SummaryFor(e.Title, who)
	}
	return st, who
}

// streamWho is a stream (its start in WIB) and who was in it, one name each.
type streamWho struct {
	stream msg.RecapStream
	names  []string
}

// countCollabs counts, for every partner who was in a stream, the streams they were in and on which days. The streams must be oldest first, so the days come out in order. Most streams first; a tie goes to the name that comes first alphabetically.
func countCollabs(streams []streamWho) []msg.RecapCollab {
	tally := map[string]*msg.RecapCollab{}
	for _, s := range streams {
		y, m, d := s.stream.Start.Date()
		day := time.Date(y, m, d, 0, 0, 0, 0, WIB)
		for _, name := range s.names { // each name once per stream
			c := tally[name]
			if c == nil {
				c = &msg.RecapCollab{Name: name}
				tally[name] = c
			}
			c.Streams++
			if n := len(c.Days); n == 0 || !c.Days[n-1].Equal(day) {
				c.Days = append(c.Days, day) // two streams on one day: the day once
			}
		}
	}
	var out []msg.RecapCollab
	for _, c := range tally {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Streams != out[j].Streams {
			return out[i].Streams > out[j].Streams
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// UnknownHandles lists the @handles in these streams' titles that the partner list does not know, each once, oldest stream first.
func UnknownHandles(entries []history.Entry, m Matcher) []string {
	if m == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, e := range entries {
		for _, h := range m.Unknown(e.Title) {
			if k := strings.ToLower(h); !seen[k] {
				seen[k] = true
				out = append(out, h)
			}
		}
	}
	return out
}

// longest is the stream that ran the longest; the earlier one wins a tie.
// It is nil when no duration is known.
func longest(streams []msg.RecapStream) *msg.RecapStream {
	var best *msg.RecapStream
	for i := range streams {
		if streams[i].Duration > 0 && (best == nil || streams[i].Duration > best.Duration) {
			best = &streams[i]
		}
	}
	return best
}

// busiestDay is the calendar day (WIB, by start time) with the most time on air. A tie goes to the day with more streams, then to the earlier day. It is nil when everything happened on one day.
func busiestDay(streams []msg.RecapStream) *msg.RecapDay {
	type key struct {
		y int
		m time.Month
		d int
	}
	days := map[key]*msg.RecapDay{}
	var order []key // first-seen order = oldest first, because streams are sorted
	for _, st := range streams {
		y, m, d := st.Start.Date()
		k := key{y, m, d}
		day, ok := days[k]
		if !ok {
			day = &msg.RecapDay{Day: time.Date(y, m, d, 0, 0, 0, 0, WIB)}
			days[k] = day
			order = append(order, k)
		}
		day.Count++
		day.Total += st.Duration
	}
	if len(days) < 2 {
		return nil
	}
	var best *msg.RecapDay
	for _, k := range order {
		d := days[k]
		if best == nil || d.Total > best.Total || (d.Total == best.Total && d.Count > best.Count) {
			best = d
		}
	}
	return best
}
