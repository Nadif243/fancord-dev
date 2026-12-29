// Package poller checks YouTube on a timer and hands the streams it finds to the announcer.
package poller

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Nadif243/fancord-bot/internal/broadcast"
	"github.com/Nadif243/fancord-bot/internal/youtube"
)

const (
	// An upcoming stream scheduled further ahead than this is a placeholder (a permanent "free chat" room, say), not an announcement. It is picked up once its start time comes within range.
	maxAhead = 14 * 24 * time.Hour

	// A waiting room whose start time passed longer ago than this was left behind, not delayed. Announcing it would only confuse people.
	staleAfter = 12 * time.Hour

	// The longest one check may take, however slow YouTube is.
	checkTimeout = 30 * time.Second

	// An upload older than this is not new. It also keeps a first run on a channel from announcing the whole back catalogue.
	maxVideoAge = 48 * time.Hour

	// An announced waiting room that is missing from this many checks in a row is taken to be gone. More than one, so a single odd answer from YouTube cannot cancel a real one.
	vanishedAfter = 3

	// Adaptive fast-detection intervals (used when Source implements FastSource, e.g. youtube.ActivitySource).
	fullSyncEvery       = 30 * time.Minute // periodic full playlist + Shorts + Live-tab sync
	fastWatchTick       = 10 * time.Second // cadence for checking imminent upcoming streams (1 quota unit)
	liveWatchEvery      = 30 * time.Second // cadence for checking active live streams for ending (1 quota unit)
	zeroStartWatchEvery = 2 * time.Minute  // throttle for upcoming streams without a scheduled start time
	launchLeadWindow    = 5 * time.Minute  // start fast-watching an upcoming stream this long before ScheduledStartTime
	launchLateWindow    = 45 * time.Minute // keep fast-watching if a stream starts late
	activeDeltaHorizon  = 1 * time.Hour    // delta scans only refresh upcoming streams starting within this horizon
	rssPollEvery        = 15 * time.Second // zero-quota Atom RSS wakeup trigger
	livePageEvery       = 20 * time.Second // zero-quota /channel/<id>/live wakeup trigger
	rssRetryBackoff     = 5 * time.Minute  // cooldown before retrying an RSS ID whose inspect failed
	unconfirmedRetry    = 30 * time.Second // quick retry for an RSS ID YouTube answered in an unconfirmed shape
	rssUnconfirmedLimit = 30 * time.Minute // give up quick retries for an ID that stays unconfirmed this long (the periodic full sync still revisits it)
	liveHintCooldown    = 3 * time.Minute  // cooldown when /live returns an ID that is ended/non-live/stale
	quotaFallbackWait   = 15 * time.Minute // fallback backoff if Source lacks QuotaPausedUntil
	hintTimeout         = 12 * time.Second
)

// Source lists a channel's recent streams. *youtube.Client satisfies it, and youtube.ActivitySource satisfies it with the ordinary uploads included.
type Source interface {
	RecentStreams(ctx context.Context, channelID string, pages int) (broadcast.Scan, error)
}

// FastSource is an optional extension of Source (implemented by youtube.ActivitySource) that cuts idle API quota
// and adds sub-minute detection via direct videos.list fast-watch plus zero-quota RSS and /live wakeup hints.
type FastSource interface {
	ScanDelta(ctx context.Context, channelID string, activeIDs []string, fullEvery time.Duration) (broadcast.Scan, error)
	InspectIDs(ctx context.Context, channelID string, ids []string) ([]broadcast.Stream, error)
	FetchRSSIDs(ctx context.Context, channelID string) (ids []string, changed bool, err error)
	FetchLivePageID(ctx context.Context, channelID string) (videoID string, err error)
}

// Recorder keeps a history of the streams seen. *history.File satisfies it. A Poller may have none (a nil interface, not a nil *history.File).
type Recorder interface {
	Record(broadcast.Stream) error
}

// Announcer takes the latest known state of a stream. *broadcast.Announcer satisfies it.
type Announcer interface {
	Update(broadcast.Stream) error
	Knows(videoID string) bool // is there already an announcement for it?
}

// Canceller is what the announcer offers for tidying up a waiting room that is gone. *broadcast.Announcer satisfies it; an Announcer without it is fine.
type Canceller interface {
	Waiting() []string
	Cancel(videoID string) error
}

// Poller is one channel's checking loop. Make one with New and start it with Run.
type Poller struct {
	source    Source
	announcer Announcer
	recorder  Recorder // may be nil: the community channel keeps no history
	channelID string
	every     time.Duration
	log       *slog.Logger
	now       func() time.Time // a field so tests can set the clock
	premieres bool             // announce premieres like streams (see WithPremieres)
	first     func()           // runs once, after the first check that worked; may be nil

	// Only the goroutine running Run touches these, so they need no lock.
	checked          bool                        // has one check succeeded yet?
	warned           map[string]bool             // notes already logged, so they are not repeated every time
	missing          map[string]int              // announced waiting rooms: checks in a row without finding them
	tracked          map[string]broadcast.Stream // currently Upcoming or Live streams for adaptive Fast-Watch
	seenIDs          map[string]bool             // video IDs already inspected/known from API or RSS
	rssPending       map[string]bool             // new RSS IDs waiting for a successful InspectIDs
	rssPendingSince  map[string]time.Time        // when an RSS ID was first queued, to bound unconfirmed retries
	rssFailUntil     map[string]time.Time        // per-ID backoff after transient RSS inspect errors
	liveHintCooldown map[string]time.Time        // cooldown for stale/non-live /channel/<id>/live detections
	rssSeeded        bool                        // true after first RSS read seeds seenIDs
	lastLiveCheck    time.Time                   // throttles live-stream end checks to liveWatchEvery
	lastZeroWatch    time.Time                   // throttles zero-StartAt upcoming fastWatch checks
	quotaPausedUntil time.Time                   // suppresses API polling + repeated warnings until reset
}

func New(source Source, announcer Announcer, recorder Recorder, channelID string, every time.Duration, log *slog.Logger) *Poller {
	return &Poller{
		source: source, announcer: announcer, recorder: recorder, channelID: channelID,
		every: every, log: log, now: time.Now,
		warned:           map[string]bool{},
		missing:          map[string]int{},
		tracked:          map[string]broadcast.Stream{},
		seenIDs:          map[string]bool{},
		rssPending:       map[string]bool{},
		rssPendingSince:  map[string]time.Time{},
		rssFailUntil:     map[string]time.Time{},
		liveHintCooldown: map[string]time.Time{},
	}
}

// WithPremieres makes premieres count as streams: they get the same waiting room, live and ended messages.
func (p *Poller) WithPremieres() *Poller {
	p.premieres = true
	return p
}

// OnFirstCheck registers a function that runs once, right after the first check that worked (when the history and the announcements are up to date with what happened while the bot was off).
func (p *Poller) OnFirstCheck(f func()) *Poller {
	p.first = f
	return p
}

// Run checks right away (so a restart does not wait a whole interval), then runs discovery plus (when available) adaptive Fast-Watch and zero-quota RSS / /live wakeup loops until ctx is cancelled.
func (p *Poller) Run(ctx context.Context) {
	fast, _ := p.source.(FastSource)
	p.check(ctx, fast)
	if fast != nil {
		p.seedRSS(ctx, fast)
	}

	discovery := time.NewTicker(p.every)
	defer discovery.Stop()

	var (
		watchC    <-chan time.Time
		rssC      <-chan time.Time
		livePageC <-chan time.Time
	)
	if fast != nil {
		wt := time.NewTicker(fastWatchTick)
		defer wt.Stop()
		watchC = wt.C

		rt := time.NewTicker(rssPollEvery)
		defer rt.Stop()
		rssC = rt.C

		lt := time.NewTicker(livePageEvery)
		defer lt.Stop()
		livePageC = lt.C
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-discovery.C:
			p.check(ctx, fast)
		case <-watchC:
			p.fastWatch(ctx, fast)
		case <-rssC:
			p.checkRSS(ctx, fast)
		case <-livePageC:
			p.checkLivePage(ctx, fast)
		}
	}
}

type quotaAwareSource interface {
	QuotaPausedUntil() (time.Time, bool)
}

func (p *Poller) quotaPaused(now time.Time) bool {
	if qa, ok := p.source.(quotaAwareSource); ok {
		if until, paused := qa.QuotaPausedUntil(); paused {
			if !p.quotaPausedUntil.Equal(until) {
				p.quotaPausedUntil = until
				p.log.Warn("youtube daily quota exceeded; pausing youtube checks until reset", "until", until.Format(time.RFC3339))
			}
			return true
		}
	}
	if !p.quotaPausedUntil.IsZero() {
		if now.Before(p.quotaPausedUntil) {
			return true
		}
		p.quotaPausedUntil = time.Time{}
		p.log.Info("youtube quota window reset; resuming youtube checks")
	}
	return false
}

func (p *Poller) handleQuotaError(err error, now time.Time) bool {
	if !errors.Is(err, youtube.ErrQuotaExceeded) {
		return false
	}
	until := now.Add(quotaFallbackWait)
	if qa, ok := p.source.(quotaAwareSource); ok {
		if u, paused := qa.QuotaPausedUntil(); paused {
			until = u
		}
	}
	if !p.quotaPausedUntil.Equal(until) {
		p.quotaPausedUntil = until
		p.log.Warn("youtube daily quota exceeded; pausing youtube checks until reset", "until", until.Format(time.RFC3339))
	}
	return true
}

func (p *Poller) activeIDs(now time.Time) []string {
	if len(p.tracked) == 0 {
		return nil
	}
	ids := make([]string, 0, len(p.tracked))
	for id, st := range p.tracked {
		if st.State == broadcast.Live {
			ids = append(ids, id)
			continue
		}
		if st.State == broadcast.Upcoming && (st.StartAt.IsZero() || now.Before(st.StartAt.Add(launchLateWindow)) && now.After(st.StartAt.Add(-activeDeltaHorizon))) {
			ids = append(ids, id)
		}
	}
	return ids
}

// check is one discovery round: look at the channel, then pass on what is worth announcing. A failure only skips this round; the next one tries again.
func (p *Poller) check(parent context.Context, fast FastSource) {
	now := p.now()
	if p.quotaPaused(now) {
		return
	}
	ctx, cancel := context.WithTimeout(parent, checkTimeout)
	defer cancel()

	var (
		scan broadcast.Scan
		err  error
	)
	if fast != nil {
		scan, err = fast.ScanDelta(ctx, p.channelID, p.activeIDs(now), fullSyncEvery)
	} else {
		scan, err = p.source.RecentStreams(ctx, p.channelID, 1)
	}
	if err != nil {
		if parent.Err() != nil {
			return // shutting down, not a failure
		}
		if p.handleQuotaError(err, p.now()) {
			return
		}
		p.log.Warn("youtube check failed, will try again", "err", err, "in", p.every)
		return
	}
	for _, note := range scan.Notes {
		if !p.warned[note] {
			p.warned[note] = true
			p.log.Warn("youtube check", "note", note)
		}
	}

	now = p.now()
	passed := p.processStreams(scan.Streams, now)
	p.tidy(scan, now)

	if !p.checked {
		p.checked = true
		p.log.Info("first youtube check done",
			"videos", scan.Checked, "streams", len(scan.Streams), "passed_on", passed, "every", p.every, "fast_mode", fast != nil)
		if p.first != nil {
			p.first()
		}
	} else {
		p.log.Debug("youtube check done", "videos", scan.Checked, "streams", len(scan.Streams), "passed_on", passed)
	}
}

// processStreams updates seenIDs/tracked and forwards worthy streams (oldest first) to the recorder and announcer.
func (p *Poller) processStreams(streams []broadcast.Stream, now time.Time) int {
	passed := 0
	// YouTube lists newest first. Going from the end announces the oldest first, so several new streams appear in the order they were made.
	for i := len(streams) - 1; i >= 0; i-- {
		st := streams[i]
		if st.Unconfirmed() {
			// YouTube's answer is not settled yet: do not mark it seen, record or announce it, and keep any tracked state as it was so the next check picks it up again.
			continue
		}
		p.seenIDs[st.VideoID] = true
		delete(p.rssPending, st.VideoID)
		delete(p.rssPendingSince, st.VideoID)
		delete(p.rssFailUntil, st.VideoID)
		p.updateTracked(st, now)
		if !worthAnnouncing(st, now, p.announcer.Knows(st.VideoID), p.premieres) {
			continue
		}
		passed++
		if p.recorder != nil { // none for the community channel: it stays out of the history
			if err := p.recorder.Record(st); err != nil {
				p.log.Warn("saving to the history failed, will try again", "video", st.VideoID, "err", err)
			}
		}
		if err := p.announcer.Update(st); err != nil {
			p.log.Warn("announcing failed, will try again", "video", st.VideoID, "err", err)
		}
	}
	return passed
}

func (p *Poller) updateTracked(st broadcast.Stream, now time.Time) {
	if st.IsUpload() {
		delete(p.tracked, st.VideoID)
		return
	}
	switch st.State {
	case broadcast.Live:
		p.tracked[st.VideoID] = st
	case broadcast.Upcoming:
		if !st.StartAt.IsZero() && (st.StartAt.After(now.Add(maxAhead)) || abandoned(st, now)) {
			delete(p.tracked, st.VideoID)
		} else {
			p.tracked[st.VideoID] = st
		}
	default:
		delete(p.tracked, st.VideoID)
	}
}

// fastWatch refreshes imminent Upcoming streams (every 10s) and active Live streams (every 20s) via a single 1-unit videos.list batch, bypassing playlistItems cache entirely.
func (p *Poller) fastWatch(parent context.Context, fast FastSource) {
	now := p.now()
	if len(p.tracked) == 0 || p.quotaPaused(now) {
		return
	}
	checkLive := p.lastLiveCheck.IsZero() || now.Sub(p.lastLiveCheck) >= liveWatchEvery
	checkZero := p.lastZeroWatch.IsZero() || now.Sub(p.lastZeroWatch) >= zeroStartWatchEvery
	var (
		ids      []string
		usedLive bool
		usedZero bool
	)
	for id, st := range p.tracked {
		switch st.State {
		case broadcast.Upcoming:
			if st.StartAt.IsZero() {
				if checkZero {
					ids = append(ids, id)
					usedZero = true
				}
			} else if now.After(st.StartAt.Add(-launchLeadWindow)) && now.Before(st.StartAt.Add(launchLateWindow)) {
				ids = append(ids, id)
			}
		case broadcast.Live:
			if checkLive {
				ids = append(ids, id)
				usedLive = true
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	if usedLive {
		p.lastLiveCheck = now
	}
	if usedZero {
		p.lastZeroWatch = now
	}
	ctx, cancel := context.WithTimeout(parent, hintTimeout)
	defer cancel()
	streams, err := fast.InspectIDs(ctx, p.channelID, ids)
	if err != nil {
		if parent.Err() == nil && !p.handleQuotaError(err, p.now()) {
			p.log.Debug("youtube fast-watch failed", "err", err, "ids", len(ids))
		}
		return
	}
	p.processStreams(streams, p.now())
}

// seedRSS performs the initial zero-quota RSS fetch so existing RSS entries are recorded in seenIDs without re-fetching.
func (p *Poller) seedRSS(parent context.Context, fast FastSource) {
	ctx, cancel := context.WithTimeout(parent, hintTimeout)
	defer cancel()
	ids, _, err := fast.FetchRSSIDs(ctx, p.channelID)
	if err != nil {
		p.log.Debug("initial youtube rss seed failed", "err", err)
		return
	}
	for _, id := range ids {
		p.seenIDs[id] = true
	}
	p.rssSeeded = true
}

// checkRSS checks YouTube's free Atom feed for brand-new video IDs and immediately verifies them via official videos.list.
func (p *Poller) checkRSS(parent context.Context, fast FastSource) {
	now := p.now()
	if p.quotaPaused(now) {
		return
	}
	ctx, cancel := context.WithTimeout(parent, hintTimeout)
	defer cancel()
	ids, changed, err := fast.FetchRSSIDs(ctx, p.channelID)
	if err != nil {
		if parent.Err() == nil {
			p.log.Debug("youtube rss check failed", "err", err)
		}
		return
	}
	if changed && len(ids) > 0 {
		if !p.rssSeeded {
			for _, id := range ids {
				p.seenIDs[id] = true
			}
			p.rssSeeded = true
		} else {
			for _, id := range ids {
				if !p.seenIDs[id] && !p.rssPending[id] {
					p.rssPending[id] = true
					p.rssPendingSince[id] = now
				}
			}
		}
	}
	if len(p.rssPending) == 0 {
		return
	}
	var fresh []string
	for id := range p.rssPending {
		if p.seenIDs[id] {
			delete(p.rssPending, id)
			delete(p.rssPendingSince, id)
			delete(p.rssFailUntil, id)
			continue
		}
		if retryAt, failing := p.rssFailUntil[id]; failing && now.Before(retryAt) {
			continue
		}
		fresh = append(fresh, id)
	}
	if len(fresh) == 0 {
		return
	}
	p.log.Info("youtube rss detected new video(s)", "count", len(fresh), "ids", fresh)
	streams, err := fast.InspectIDs(ctx, p.channelID, fresh)
	if err != nil {
		if parent.Err() != nil {
			return
		}
		if p.handleQuotaError(err, p.now()) {
			return
		}
		until := p.now().Add(rssRetryBackoff)
		for _, id := range fresh {
			p.rssFailUntil[id] = until
		}
		p.log.Warn("youtube rss inspect failed", "err", err, "retry_after", rssRetryBackoff)
		return
	}
	// Mark every inspected RSS ID as seen even if videos.list returned no item (e.g. deleted/private video), so RSS never re-queries it every tick — except an unconfirmed answer, which stays pending for a quick retry.
	unconfirmed := map[string]bool{}
	for _, st := range streams {
		if st.Unconfirmed() {
			unconfirmed[st.VideoID] = true
		}
	}
	retryAt := p.now().Add(unconfirmedRetry)
	for _, id := range fresh {
		if unconfirmed[id] {
			if since := p.rssPendingSince[id]; !since.IsZero() && p.now().Sub(since) >= rssUnconfirmedLimit {
				// stays unconfirmed for too long: stop retrying quickly, the periodic full sync still revisits it
				p.seenIDs[id] = true
				delete(p.rssPending, id)
				delete(p.rssPendingSince, id)
				delete(p.rssFailUntil, id)
				continue
			}
			p.rssFailUntil[id] = retryAt
			continue
		}
		p.seenIDs[id] = true
		delete(p.rssPending, id)
		delete(p.rssPendingSince, id)
		delete(p.rssFailUntil, id)
	}
	p.processStreams(streams, p.now())
}

// checkLivePage checks YouTube's /channel/<id>/live page (0 API quota) to catch surprise guerrilla live streams quickly,
// always verifying any detected video ID through the official videos.list API before announcing.
func (p *Poller) checkLivePage(parent context.Context, fast FastSource) {
	now := p.now()
	if p.quotaPaused(now) {
		return
	}
	ctx, cancel := context.WithTimeout(parent, hintTimeout)
	defer cancel()
	videoID, err := fast.FetchLivePageID(ctx, p.channelID)
	if err != nil {
		if parent.Err() == nil {
			p.log.Debug("youtube live page hint failed", "err", err)
		}
		return
	}
	if videoID == "" {
		return
	}
	if st, ok := p.tracked[videoID]; ok && st.State == broadcast.Live {
		return // already known to be live
	}
	if until, cooled := p.liveHintCooldown[videoID]; cooled && now.Before(until) {
		return
	}
	p.log.Info("youtube /live hint detected active stream", "video", videoID)
	streams, err := fast.InspectIDs(ctx, p.channelID, []string{videoID})
	if err != nil {
		if parent.Err() != nil {
			return
		}
		if p.handleQuotaError(err, p.now()) {
			return
		}
		p.liveHintCooldown[videoID] = p.now().Add(liveHintCooldown)
		p.log.Warn("youtube /live hint inspect failed", "video", videoID, "err", err)
		return
	}
	now = p.now()
	p.processStreams(streams, now)
	if st, ok := p.tracked[videoID]; !ok || st.State != broadcast.Live {
		p.liveHintCooldown[videoID] = now.Add(liveHintCooldown)
	}
}

// tidy cancels the announcement of a waiting room that is no longer there: deleted or cancelled on YouTube, or abandoned (its start time long past and it never went live).
func (p *Poller) tidy(scan broadcast.Scan, now time.Time) {
	c, ok := p.announcer.(Canceller)
	if !ok || scan.Checked == 0 || scan.Incomplete {
		return // an empty or partial look says nothing about what exists
	}
	here := map[string]bool{}
	for _, st := range scan.Streams {
		if st.State == broadcast.Upcoming && abandoned(st, now) {
			continue
		}
		here[st.VideoID] = true
	}
	missing := map[string]int{}
	for _, id := range c.Waiting() {
		if here[id] {
			continue
		}
		missing[id] = p.missing[id] + 1
		if missing[id] < vanishedAfter {
			continue
		}
		if err := c.Cancel(id); err != nil {
			p.log.Warn("cancelling a vanished waiting room failed, will try again", "video", id, "err", err)
			continue
		}
		p.log.Info("a waiting room is gone; its announcement was marked cancelled", "video", id)
		delete(p.tracked, id)
		delete(missing, id)
	}
	p.missing = missing
}

// abandoned says a waiting room's start time passed long ago.
func abandoned(st broadcast.Stream, now time.Time) bool {
	return !st.StartAt.IsZero() && st.StartAt.Before(now.Add(-staleAfter))
}

// worthAnnouncing is the bot's policy on what counts. (Whether a stream that is already over gets a message is the announcer's decision, not ours.)
//
// known says the stream already has an announcement. Then it was judged to be a stream while it was still upcoming or live, which is more reliable than the guess made once it is over (a stream that just ended may not be on the Live tab list yet, and would look like a premiere). So it keeps being updated.
//
// premieres says premieres count as streams.
func worthAnnouncing(st broadcast.Stream, now time.Time, known, premieres bool) bool {
	switch {
	case st.IsUpload():
		// Only a new video is news. A publish time we do not know is not "new".
		return known || (!st.StartAt.IsZero() && now.Sub(st.StartAt) <= maxVideoAge)
	case st.Kind == broadcast.KindPremiere && !known && !premieres:
		return false // a video release, not a stream
	}
	if st.State == broadcast.Upcoming && !st.StartAt.IsZero() {
		if st.StartAt.After(now.Add(maxAhead)) {
			return false // placeholder room, too far ahead
		}
		if abandoned(st, now) {
			return false // abandoned room
		}
	}
	return true
}
