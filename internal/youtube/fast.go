package youtube

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Nadif243/fancord-bot/internal/broadcast"
)

// channelCache remembers the latest playlist snapshots and parsed stream/upload entries for one channel so routine polls only spend quota on newly appeared IDs and currently active (Upcoming/Live) streams.
type channelCache struct {
	uuIDs         []string
	uumvIDs       []string
	liveTab       map[string]bool
	shorts        map[string]bool
	shortsChecked map[string]bool
	memberIDs     map[string]bool
	byID          map[string]broadcast.Stream
	recheck       map[string]*recheckEntry
	lastFull      time.Time
}

// recheckEntry marks a video whose last YouTube answer was unconfirmed (ended with neither start nor end time, as a waiting room that was just created can briefly look). Delta scans re-read it for a while instead of trusting the cached record.
type recheckEntry struct {
	since time.Time // first time it was flagged
	last  time.Time // last re-read attempt
}

const (
	unconfirmedRecheckEvery = 1 * time.Minute
	unconfirmedWindow       = 30 * time.Minute
)

type rssHeaderCache struct {
	etag         string
	lastModified string
	lastIDs      []string
}

// FastSource methods on ActivitySource expose lean delta scanning, direct ID inspection,
// zero-quota RSS hints, and zero-quota /channel/<id>/live hints to the poller.
func (a ActivitySource) ScanDelta(ctx context.Context, channelID string, activeIDs []string, fullEvery time.Duration) (broadcast.Scan, error) {
	return a.C.ScanActivityDelta(ctx, channelID, activeIDs, fullEvery)
}

func (a ActivitySource) InspectIDs(ctx context.Context, channelID string, ids []string) ([]broadcast.Stream, error) {
	return a.C.InspectActivityIDs(ctx, channelID, ids)
}

func (a ActivitySource) FetchRSSIDs(ctx context.Context, channelID string) ([]string, bool, error) {
	return a.C.FetchRSSIDs(ctx, channelID)
}

func (a ActivitySource) FetchLivePageID(ctx context.Context, channelID string) (string, error) {
	return a.C.FetchLivePageID(ctx, channelID)
}

func (a ActivitySource) QuotaPausedUntil() (time.Time, bool) {
	return a.C.QuotaPausedUntil()
}

func (c *Client) getCache(channelID string) *channelCache {
	c.mu.Lock()
	defer c.mu.Unlock()
	cc, ok := c.caches[channelID]
	if !ok {
		cc = &channelCache{
			liveTab:       map[string]bool{},
			shorts:        map[string]bool{},
			shortsChecked: map[string]bool{},
			memberIDs:     map[string]bool{},
			byID:          map[string]broadcast.Stream{},
			recheck:       map[string]*recheckEntry{},
		}
		c.caches[channelID] = cc
	}
	return cc
}

// ScanActivityDelta is a quota-efficient version of RecentActivity(ctx, channelID, 1) for periodic polling.
//
// On the first call and once every fullEvery (e.g. 15m), it runs a full scan (syncing UULV, UUSH, UU, UUMV, and all 50 video records).
// On routine ticks in between, it fetches only UU (+ UUMV for members-only) = 1-2 quota units when nothing changed,
// calling videos.list / UULV / UUSH only for brand-new video IDs or currently active (Upcoming/Live) streams.
func (c *Client) ScanActivityDelta(ctx context.Context, channelID string, activeIDs []string, fullEvery time.Duration) (broadcast.Scan, error) {
	if !channelIDPattern.MatchString(channelID) {
		return broadcast.Scan{}, errors.New("channel ID must start with UC and be 24 characters long")
	}

	c.mu.Lock()
	cc := c.caches[channelID]
	needFull := cc == nil || cc.lastFull.IsZero() || (fullEvery > 0 && time.Since(cc.lastFull) >= fullEvery)
	c.mu.Unlock()

	if needFull {
		return c.fullCachedScan(ctx, channelID)
	}

	rest := channelID[2:]
	uuIDs, _, err := c.playlistPage(ctx, "UU"+rest, "")
	if err != nil {
		return broadcast.Scan{}, err
	}

	var (
		scan       broadcast.Scan
		uumvIDs    []string
		uumvFailed bool
	)
	if channelID == c.membersOf {
		ids, _, merr := c.playlistPage(ctx, "UUMV"+rest, "")
		switch {
		case merr == nil:
			uumvIDs = ids
		case isNotFound(merr):
			// channel has no members-only list yet
		case ctx.Err() != nil:
			return broadcast.Scan{}, merr
		default:
			uumvFailed = true
			scan.Incomplete = true
			scan.Notes = append(scan.Notes, "The members-only list could not be read, so members-only streams are not announced ("+merr.Error()+").")
		}
	}

	// Snapshot cached maps to identify what is new vs already known.
	c.mu.Lock()
	cc = c.caches[channelID]
	knownIDs := make(map[string]bool, len(cc.byID)+len(cc.uuIDs)+len(cc.uumvIDs))
	for id := range cc.byID {
		knownIDs[id] = true
	}
	for _, id := range cc.uuIDs {
		knownIDs[id] = true
	}
	for _, id := range cc.uumvIDs {
		knownIDs[id] = true
	}
	liveTab := maps.Clone(cc.liveTab)
	shorts := maps.Clone(cc.shorts)
	prevByID := maps.Clone(cc.byID)
	prevMemberIDs := maps.Clone(cc.memberIDs)
	prevRecheck := make(map[string]recheckEntry, len(cc.recheck))
	for id, rc := range cc.recheck {
		if rc != nil {
			prevRecheck[id] = *rc
		}
	}
	c.mu.Unlock()

	activeSet := make(map[string]bool, len(activeIDs))
	for _, id := range activeIDs {
		activeSet[id] = true
	}
	uuSet := make(map[string]bool, len(uuIDs))
	for _, id := range uuIDs {
		uuSet[id] = true
	}

	var newPublic, fetchPublic []string
	seenFetchPub := map[string]bool{}
	addPub := func(id string) {
		if !seenFetchPub[id] {
			seenFetchPub[id] = true
			fetchPublic = append(fetchPublic, id)
		}
	}
	for _, id := range uuIDs {
		if !knownIDs[id] {
			newPublic = append(newPublic, id)
			addPub(id)
		} else if activeSet[id] {
			addPub(id)
		}
	}

	var newMembers, fetchMembers []string
	seenFetchMem := map[string]bool{}
	addMem := func(id string) {
		if !seenFetchMem[id] {
			seenFetchMem[id] = true
			fetchMembers = append(fetchMembers, id)
		}
	}
	memberSet := map[string]bool{}
	if !uumvFailed {
		for _, id := range uumvIDs {
			if uuSet[id] {
				continue // opened to everyone now
			}
			memberSet[id] = true
			if !knownIDs[id] {
				newMembers = append(newMembers, id)
				addMem(id)
			} else if activeSet[id] {
				addMem(id)
			}
		}
	} else {
		memberSet = prevMemberIDs
	}

	now := c.now()
	recheckNow := make(map[string]*recheckEntry, len(prevRecheck))
	for id, rc := range prevRecheck {
		cp := rc
		recheckNow[id] = &cp
		if now.Sub(rc.since) >= unconfirmedWindow || now.Sub(rc.last) < unconfirmedRecheckEvery {
			continue
		}
		if memberSet[id] {
			addMem(id)
		} else {
			addPub(id)
		}
	}
	markRecheck := func(id string) {
		rc := recheckNow[id]
		if rc == nil {
			rc = &recheckEntry{since: now}
			recheckNow[id] = rc
		}
		rc.last = now
	}

	// Only spend UULV / UUSH quota when brand-new public videos appeared.
	if len(newPublic) > 0 {
		if lt, lerr := c.videoIDs(ctx, "UULV"+rest, 1); lerr == nil {
			liveTab = lt
		} else if ctx.Err() != nil {
			return broadcast.Scan{}, lerr
		}
		if sh, serr := c.videoIDs(ctx, "UUSH"+rest, 1); serr == nil {
			shorts = sh
		} else if ctx.Err() != nil {
			return broadcast.Scan{}, serr
		}
	}

	// Fetch updated details only for new or currently active IDs (0 quota units when idle!).
	if len(fetchPublic) > 0 {
		found, err := c.streamsAmong(ctx, fetchPublic, liveTab, true, shorts)
		if err != nil {
			return broadcast.Scan{}, err
		}
		returned := make(map[string]bool, len(found))
		for _, st := range found {
			prevByID[st.VideoID] = st
			returned[st.VideoID] = true
			if st.Unconfirmed() {
				markRecheck(st.VideoID)
			} else {
				delete(recheckNow, st.VideoID)
			}
		}
		for _, id := range fetchPublic {
			if !returned[id] {
				delete(recheckNow, id)
			}
		}
	}
	if len(fetchMembers) > 0 {
		tab := maps.Clone(liveTab)
		for _, id := range fetchMembers {
			tab[id] = true
		}
		found, err := c.streamsAmong(ctx, fetchMembers, tab, false, nil)
		if err != nil {
			if ctx.Err() != nil {
				return broadcast.Scan{}, err
			}
			scan.Incomplete = true
			scan.Notes = append(scan.Notes, "The members-only list could not be read, so members-only streams are not announced ("+err.Error()+").")
		} else {
			returned := make(map[string]bool, len(found))
			for _, st := range found {
				st.Members = true
				prevByID[st.VideoID] = st
				returned[st.VideoID] = true
				if st.Unconfirmed() {
					markRecheck(st.VideoID)
				} else {
					delete(recheckNow, st.VideoID)
				}
			}
			for _, id := range fetchMembers {
				if !returned[id] {
					delete(recheckNow, id)
				}
			}
		}
	}

	// Rebuild the full ordered stream list matching UU + UUMV so poller.tidy() stays 100% accurate.
	emitted := map[string]bool{}
	for _, id := range uuIDs {
		if st, ok := prevByID[id]; ok {
			st.Members = false
			scan.Streams = append(scan.Streams, st)
			emitted[id] = true
		}
	}
	if !uumvFailed {
		for _, id := range uumvIDs {
			if emitted[id] {
				continue
			}
			if st, ok := prevByID[id]; ok {
				st.Members = true
				scan.Streams = append(scan.Streams, st)
				emitted[id] = true
			}
		}
	}
	scan.Checked = len(uuIDs) + len(uumvIDs)

	// Persist updated cache.
	c.mu.Lock()
	cc = c.caches[channelID]
	if cc != nil {
		cc.uuIDs = uuIDs
		if !uumvFailed {
			cc.uumvIDs = uumvIDs
			cc.memberIDs = memberSet
		}
		cc.liveTab = liveTab
		cc.shorts = shorts
		cc.byID = prevByID
		cc.recheck = recheckNow
	}
	c.mu.Unlock()

	return scan, nil
}

func (c *Client) fullCachedScan(ctx context.Context, channelID string) (broadcast.Scan, error) {
	rest := channelID[2:]
	liveTab, err := c.videoIDs(ctx, "UULV"+rest, 1)
	if err != nil {
		return broadcast.Scan{}, err
	}
	var (
		scan   broadcast.Scan
		shorts map[string]bool
	)
	if shorts, err = c.videoIDs(ctx, "UUSH"+rest, 1); err != nil {
		if ctx.Err() != nil {
			return broadcast.Scan{}, err
		}
		shorts = map[string]bool{}
		scan.Notes = append(scan.Notes, "The Shorts list could not be read, so Shorts are announced as videos ("+err.Error()+").")
	}

	uuIDs, _, err := c.playlistPage(ctx, "UU"+rest, "")
	if err != nil {
		return broadcast.Scan{}, err
	}
	byID := map[string]broadcast.Stream{}
	if len(uuIDs) > 0 {
		found, err := c.streamsAmong(ctx, uuIDs, liveTab, true, shorts)
		if err != nil {
			return broadcast.Scan{}, err
		}
		scan.Streams = append(scan.Streams, found...)
		scan.Checked += len(uuIDs)
		for _, st := range found {
			byID[st.VideoID] = st
		}
	}

	var uumvIDs []string
	memberSet := map[string]bool{}
	if channelID == c.membersOf {
		ids, _, merr := c.playlistPage(ctx, "UUMV"+rest, "")
		switch {
		case merr == nil:
			uumvIDs = ids
			tab := maps.Clone(liveTab)
			var fresh []string
			for _, id := range ids {
				if _, already := byID[id]; !already {
					fresh = append(fresh, id)
					tab[id] = true
					memberSet[id] = true
				}
			}
			if len(fresh) > 0 {
				found, err := c.streamsAmong(ctx, fresh, tab, false, nil)
				if err != nil {
					if ctx.Err() != nil {
						return broadcast.Scan{}, err
					}
					scan.Incomplete = true
					scan.Notes = append(scan.Notes, "The members-only list could not be read, so members-only streams are not announced ("+err.Error()+").")
				} else {
					for i := range found {
						found[i].Members = true
						byID[found[i].VideoID] = found[i]
					}
					scan.Streams = append(scan.Streams, found...)
				}
			}
			scan.Checked += len(ids)
		case isNotFound(merr):
		case ctx.Err() != nil:
			return broadcast.Scan{}, merr
		default:
			scan.Incomplete = true
			scan.Notes = append(scan.Notes, "The members-only list could not be read, so members-only streams are not announced ("+merr.Error()+").")
		}
	}

	if len(liveTab) == 0 {
		for _, st := range scan.Streams {
			if st.State == broadcast.Ended {
				scan.Notes = append(scan.Notes,
					"The Live tab list could not be read, so premieres cannot be told apart from streams that already ended.")
				break
			}
		}
	}

	cc := c.getCache(channelID)
	now := c.now()
	c.mu.Lock()
	cc.uuIDs = uuIDs
	cc.uumvIDs = uumvIDs
	cc.liveTab = liveTab
	cc.shorts = shorts
	cc.shortsChecked = map[string]bool{}
	cc.memberIDs = memberSet
	cc.byID = byID
	recheck := map[string]*recheckEntry{}
	for _, st := range scan.Streams {
		if !st.Unconfirmed() {
			continue
		}
		since := now
		if old := cc.recheck[st.VideoID]; old != nil {
			since = old.since
		}
		recheck[st.VideoID] = &recheckEntry{since: since, last: now}
	}
	cc.recheck = recheck
	cc.lastFull = time.Now()
	c.mu.Unlock()

	return scan, nil
}

// InspectActivityIDs directly fetches up to 50 video records via videos.list (1 quota unit)
// without touching playlistItems, used by Fast-Watch and RSS / /live wakeup triggers.
func (c *Client) InspectActivityIDs(ctx context.Context, channelID string, ids []string) ([]broadcast.Stream, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	cc := c.getCache(channelID)
	c.mu.Lock()
	liveTab := maps.Clone(cc.liveTab)
	shorts := maps.Clone(cc.shorts)
	shortsChecked := maps.Clone(cc.shortsChecked)
	memberIDs := maps.Clone(cc.memberIDs)
	c.mu.Unlock()

	// Add known members-only IDs into liveTab copy so ended member streams stay KindStream.
	for id := range memberIDs {
		liveTab[id] = true
	}

	found, err := c.fetchVideos(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]apiVideo, len(found))
	for _, v := range found {
		byID[v.ID] = v
	}

	// If any brand-new plain upload came in via RSS and hasn't been checked against UUSH yet, refresh UUSH once (1 unit) so Shorts get labeled accurately.
	needShortsRefresh := false
	var newlyChecked []string
	for _, id := range ids {
		if v, ok := byID[id]; ok && v.LiveStreamingDetails == nil && !shorts[id] && !shortsChecked[id] {
			needShortsRefresh = true
			newlyChecked = append(newlyChecked, id)
		}
	}
	if needShortsRefresh && channelIDPattern.MatchString(channelID) {
		if sh, serr := c.videoIDs(ctx, "UUSH"+channelID[2:], 1); serr == nil {
			shorts = sh
			c.mu.Lock()
			cc.shorts = sh
			for _, id := range newlyChecked {
				cc.shortsChecked[id] = true
			}
			c.mu.Unlock()
		} else {
			c.mu.Lock()
			for _, id := range newlyChecked {
				cc.shortsChecked[id] = true
			}
			c.mu.Unlock()
		}
	}

	var out []broadcast.Stream
	for _, id := range ids {
		v, ok := byID[id]
		if !ok {
			continue
		}
		// Never leak a video from a different channel if an unexpected ID was queried.
		if v.Snippet.ChannelID != "" && v.Snippet.ChannelID != channelID {
			continue
		}
		var st broadcast.Stream
		if s, isStream := toStream(v, liveTab); isStream {
			st = s
		} else if v.LiveStreamingDetails == nil {
			st = toUpload(v, shorts)
		} else {
			continue
		}
		if memberIDs[id] {
			st.Members = true
		}
		out = append(out, st)
	}

	c.mu.Lock()
	now := c.now()
	returned := make(map[string]bool, len(out))
	for _, st := range out {
		returned[st.VideoID] = true
		cc.byID[st.VideoID] = st
		if st.Unconfirmed() {
			rc := cc.recheck[st.VideoID]
			if rc == nil {
				rc = &recheckEntry{since: now}
				cc.recheck[st.VideoID] = rc
			}
			rc.last = now
		} else {
			delete(cc.recheck, st.VideoID)
		}
	}
	for _, id := range ids {
		if !returned[id] {
			delete(cc.recheck, id)
		}
	}
	c.mu.Unlock()
	return out, nil
}

type atomFeed struct {
	Entries []struct {
		VideoID string `xml:"http://www.youtube.com/xml/schemas/2015 videoId"`
	} `xml:"entry"`
}

// FetchRSSIDs reads YouTube's public Atom RSS feed for channelID (0 API quota) using conditional ETag / If-Modified-Since headers.
// When the feed has not changed (HTTP 304), changed is false and ids is nil.
func (c *Client) FetchRSSIDs(ctx context.Context, channelID string) (ids []string, changed bool, err error) {
	if !channelIDPattern.MatchString(channelID) {
		return nil, false, errors.New("channel ID must start with UC and be 24 characters long")
	}
	u := c.rssBaseURL + "?channel_id=" + url.QueryEscape(channelID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, false, fmt.Errorf("youtube rss: %w", err)
	}
	req.Header.Set("User-Agent", "fancord-bot/1.0")

	c.mu.Lock()
	meta := c.rssMeta[channelID]
	if meta != nil {
		if meta.etag != "" {
			req.Header.Set("If-None-Match", meta.etag)
		}
		if meta.lastModified != "" {
			req.Header.Set("If-Modified-Since", meta.lastModified)
		}
	}
	c.mu.Unlock()

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("youtube rss: %w", withoutURL(err))
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return nil, false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("youtube rss: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, false, fmt.Errorf("youtube rss: read: %w", err)
	}
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, false, fmt.Errorf("youtube rss: parse: %w", err)
	}

	out := make([]string, 0, len(feed.Entries))
	for _, e := range feed.Entries {
		if id := strings.TrimSpace(e.VideoID); id != "" {
			out = append(out, id)
		}
	}

	c.mu.Lock()
	var prevIDs []string
	if prev := c.rssMeta[channelID]; prev != nil {
		prevIDs = prev.lastIDs
	}
	sameIDs := prevIDs != nil && slices.Equal(prevIDs, out)
	c.rssMeta[channelID] = &rssHeaderCache{
		etag:         resp.Header.Get("ETag"),
		lastModified: resp.Header.Get("Last-Modified"),
		lastIDs:      out,
	}
	c.mu.Unlock()

	if sameIDs {
		return out, false, nil
	}
	return out, true, nil
}

var canonicalWatchRe = regexp.MustCompile(`<link\s+rel="canonical"\s+href="https://www\.youtube\.com/watch\?v=([A-Za-z0-9_-]{11})"`)

// FetchLivePageID checks YouTube's /channel/<id>/live page (0 API quota) as a fast wakeup hint for guerrilla live streams.
// It returns a video ID only when the canonical watch link AND an active live marker are both present.
// Callers must always verify the returned video ID through the official videos.list API before announcing.
func (c *Client) FetchLivePageID(ctx context.Context, channelID string) (string, error) {
	if !channelIDPattern.MatchString(channelID) {
		return "", errors.New("channel ID must start with UC and be 24 characters long")
	}
	u := strings.TrimRight(c.webBaseURL, "/") + "/channel/" + url.PathEscape(channelID) + "/live"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", fmt.Errorf("youtube live page: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; fancord-bot/1.0)")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("youtube live page: %w", withoutURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("youtube live page: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 768<<10))
	if err != nil {
		return "", fmt.Errorf("youtube live page: read: %w", err)
	}
	html := string(body)
	m := canonicalWatchRe.FindStringSubmatch(html)
	if m == nil {
		return "", nil
	}
	if !strings.Contains(html, `"isLiveNow":true`) && !strings.Contains(html, `"isLive":true`) {
		return "", nil
	}
	return m[1], nil
}

func isNotFound(err error) bool {
	var se *statusError
	return errors.As(err, &se) && se.status == http.StatusNotFound
}
