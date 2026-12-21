// Package youtube reads a channel's recent streams, premieres and uploads from the YouTube Data API.
package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/Nadif243/fancord-bot/internal/broadcast"
)

const (
	defaultBaseURL = "https://www.googleapis.com/youtube/v3"
	defaultRSSBase = "https://www.youtube.com/feeds/videos.xml"
	defaultWebBase = "https://www.youtube.com"

	// The most videos the API lists per call. A call costs 1 quota unit whether it returns 5 videos or 50, so we always ask for the most.
	pageSize = 50

	// MaxPages caps how deep one RecentStreams call may look (5 x 50 = 250 videos).
	MaxPages = 5
)

// A channel ID is "UC" followed by 22 letters, digits, "-" or "_".
var channelIDPattern = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)

// YouTube writes lengths like PT1H2M3S (1h 2m 3s), PT45S, or P0D (nothing).
var isoDuration = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

type Client struct {
	apiKey     string
	baseURL    string // a field so tests can point it at a fake server
	rssBaseURL string // Atom RSS feed base URL (overridable in tests)
	webBaseURL string // www.youtube.com base URL for /channel/<id>/live hint (overridable in tests)
	http       *http.Client
	membersOf  string // the one channel whose members-only streams are read too (see WithMembers); empty: none
	now        func() time.Time

	mu         sync.Mutex
	caches     map[string]*channelCache
	rssMeta    map[string]*rssHeaderCache
	quotaUntil time.Time
}

func NewClient(apiKey string) *Client {
	return &Client{
		apiKey:     apiKey,
		baseURL:    defaultBaseURL,
		rssBaseURL: defaultRSSBase,
		webBaseURL: defaultWebBase,
		http:       &http.Client{Timeout: 10 * time.Second},
		now:        time.Now,
		caches:     map[string]*channelCache{},
		rssMeta:    map[string]*rssHeaderCache{},
	}
}

// WithMembers makes every scan of this channel, and of no other, read its members-only live streams as well. They are on a hidden list of their own (UUMV plus the rest of the channel ID) that the same API key can read, so no member account is involved. It returns the client, so it chains after NewClient.
func (c *Client) WithMembers(channelID string) *Client {
	c.membersOf = channelID
	return c
}

// RecentStreams looks at the channel's newest uploads, `pages` pages of 50 (1 to MaxPages), and returns the live streams and premieres among them in the order YouTube lists them (newest first). Each one's Kind says which.
//
// Uploads include Shorts and clips, so 50 uploads is not 50 streams, and a stream older than the window is simply not seen.
//
// Telling streams from premieres: YouTube describes both the same way, but every channel also has a hidden playlist that is exactly its Live tab (premieres are not on it). See kindOf for how the two are told apart.
//
// Cost per page: 1 unit for the uploads list, 1 for the details, and 1 for the Live tab list. On the channel given to WithMembers, a scan costs up to 2 more: the members-only list, and the details of what is on it.
func (c *Client) RecentStreams(ctx context.Context, channelID string, pages int) (broadcast.Scan, error) {
	return c.scan(ctx, channelID, pages, false)
}

// RecentActivity is RecentStreams plus the ordinary uploads: each one comes back as a Stream of Kind KindVideo, or KindShort when it is on the channel's Shorts list, whose StartAt is when it was published. It costs one more quota unit per page (the Shorts list).
func (c *Client) RecentActivity(ctx context.Context, channelID string, pages int) (broadcast.Scan, error) {
	return c.scan(ctx, channelID, pages, true)
}

// ActivitySource lets the poller use RecentActivity where it expects a RecentStreams.
type ActivitySource struct{ C *Client }

func (a ActivitySource) RecentStreams(ctx context.Context, channelID string, pages int) (broadcast.Scan, error) {
	return a.C.RecentActivity(ctx, channelID, pages)
}

func (c *Client) scan(ctx context.Context, channelID string, pages int, uploads bool) (broadcast.Scan, error) {
	if !channelIDPattern.MatchString(channelID) {
		return broadcast.Scan{}, errors.New("channel ID must start with UC and be 24 characters long")
	}
	pages = min(max(pages, 1), MaxPages)

	// Every channel has playlists whose IDs are the channel ID with the leading "UC" replaced: "UU" = all uploads, "UULV" = the Live tab.
	rest := channelID[2:]
	liveTab, err := c.videoIDs(ctx, "UULV"+rest, pages)
	if err != nil {
		return broadcast.Scan{}, err
	}

	// "UUSH" is the channel's Shorts list. Without it (a failed read) every upload is called a video, which is only a wrong word, not a missed one, so the scan goes on and says so in its notes.
	var scan broadcast.Scan
	var shorts map[string]bool
	if uploads {
		if shorts, err = c.videoIDs(ctx, "UUSH"+rest, pages); err != nil {
			if ctx.Err() != nil {
				return broadcast.Scan{}, err // shutting down or too slow: not a Shorts problem
			}
			shorts = nil
			scan.Notes = append(scan.Notes, "The Shorts list could not be read, so Shorts are announced as videos ("+err.Error()+").")
		}
	}

	pageToken := ""
	for page := 0; page < pages; page++ {
		ids, next, err := c.playlistPage(ctx, "UU"+rest, pageToken)
		if err != nil {
			return broadcast.Scan{}, err
		}
		if len(ids) > 0 {
			found, err := c.streamsAmong(ctx, ids, liveTab, uploads, shorts)
			if err != nil {
				return broadcast.Scan{}, err
			}
			scan.Streams = append(scan.Streams, found...)
			scan.Checked += len(ids)
		}
		if next == "" { // that was the last page
			break
		}
		pageToken = next
	}

	// The members-only streams are not on the lists above, so they come from their own list. The ordinary streams found so far are still good if this read fails, so the scan goes on and says so (Incomplete: nothing may be concluded from a stream being absent).
	if channelID == c.membersOf {
		found, checked, err := c.memberStreams(ctx, rest, liveTab, scan.Streams)
		switch {
		case err == nil:
			scan.Streams = append(scan.Streams, found...) // the order between the two lists does not matter: each stream is handled on its own
			scan.Checked += checked
		case ctx.Err() != nil:
			return broadcast.Scan{}, err // shutting down or too slow: not a members problem
		default:
			scan.Incomplete = true
			scan.Notes = append(scan.Notes, "The members-only list could not be read, so members-only streams are not announced ("+err.Error()+").")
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
	return scan, nil
}

// memberStreams reads the first page of the channel's members-only live streams (newest first) and their details. A channel with none has no such list: that is an empty result, not an error. A stream that is already among `already` (one opened to everyone afterwards, so on the ordinary lists) is left out here, because it is no longer members-only. Every video on this list is a stream, but none is on the Live tab, so each is added to it for kindOf. The second result is how many videos the list held.
func (c *Client) memberStreams(ctx context.Context, rest string, liveTab map[string]bool, already []broadcast.Stream) ([]broadcast.Stream, int, error) {
	ids, _, err := c.playlistPage(ctx, "UUMV"+rest, "")
	if err != nil {
		var se *statusError
		if errors.As(err, &se) && se.status == http.StatusNotFound {
			return nil, 0, nil
		}
		return nil, 0, err
	}

	have := make(map[string]bool, len(already))
	for _, st := range already {
		have[st.VideoID] = true
	}
	tab := make(map[string]bool, len(liveTab)+len(ids))
	maps.Copy(tab, liveTab) // a copy: the caller's map must not learn about these streams
	var fresh []string
	for _, id := range ids {
		if !have[id] {
			fresh = append(fresh, id)
			tab[id] = true
		}
	}
	if len(fresh) == 0 {
		return nil, len(ids), nil
	}

	found, err := c.streamsAmong(ctx, fresh, tab, false, nil)
	if err != nil {
		return nil, 0, err
	}
	for i := range found {
		found[i].Members = true
	}
	return found, len(ids), nil
}

// videoIDs collects the video IDs on up to `pages` pages of a playlist. A playlist that does not exist (for example a channel that never streamed) is an empty result, not an error.
func (c *Client) videoIDs(ctx context.Context, playlistID string, pages int) (map[string]bool, error) {
	set := map[string]bool{}
	pageToken := ""
	for page := 0; page < pages; page++ {
		ids, next, err := c.playlistPage(ctx, playlistID, pageToken)
		if err != nil {
			var se *statusError
			if errors.As(err, &se) && se.status == http.StatusNotFound {
				return set, nil
			}
			return nil, err
		}
		for _, id := range ids {
			set[id] = true
		}
		if next == "" {
			break
		}
		pageToken = next
	}
	return set, nil
}

// playlistPage returns the video IDs on one page of a playlist, and the
// token for the next page ("" when there is none).
func (c *Client) playlistPage(ctx context.Context, playlistID, pageToken string) (ids []string, next string, err error) {
	q := url.Values{
		"part":       {"contentDetails"},
		"playlistId": {playlistID},
		"maxResults": {strconv.Itoa(pageSize)},
	}
	if pageToken != "" {
		q.Set("pageToken", pageToken)
	}
	var list playlistItemsResponse
	if err := c.get(ctx, "playlistItems", q, &list); err != nil {
		return nil, "", err
	}
	for _, item := range list.Items {
		ids = append(ids, item.ContentDetails.VideoID)
	}
	return ids, list.NextPageToken, nil
}

// Video is what the bot needs to know about one video on any channel.
type Video struct {
	ID           string
	Title        string
	Description  string
	ChannelID    string
	ChannelTitle string

	// State and Kind are zero for an ordinary upload (a cover song, say) and
	// set for a live stream or premiere. Without the channel's Live tab to
	// consult, a video that has already ended is called a stream.
	State broadcast.State
	Kind  broadcast.Kind

	Start time.Time // zero when unknown
	End   time.Time // zero until it has ended
}

// Videos looks up videos by ID, on any channel, 50 at a time, for 1 quota unit per 50. A video that is private, deleted or does not exist is simply not in the answer.
func (c *Client) Videos(ctx context.Context, ids []string) (map[string]Video, error) {
	found, err := c.fetchVideos(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Video, len(found))
	for _, v := range found {
		info := Video{
			ID: v.ID, Title: v.Snippet.Title, Description: v.Snippet.Description,
			ChannelID: v.Snippet.ChannelID, ChannelTitle: v.Snippet.ChannelTitle,
		}
		if st, isStream := toStream(v, nil); isStream {
			info.State, info.Kind, info.Start, info.End = st.State, st.Kind, st.StartAt, st.EndAt
		}
		out[v.ID] = info
	}
	return out, nil
}

// fetchVideos asks for the details of these videos, 50 per call. YouTube may answer in any order and leaves out videos it cannot show.
func (c *Client) fetchVideos(ctx context.Context, ids []string) ([]apiVideo, error) {
	var out []apiVideo
	for len(ids) > 0 {
		batch := ids[:min(len(ids), pageSize)]
		ids = ids[len(batch):]

		var details videosResponse
		err := c.get(ctx, "videos", url.Values{
			"part": {"snippet,liveStreamingDetails,contentDetails"},
			"id":   {strings.Join(batch, ",")},
		}, &details)
		if err != nil {
			return nil, err
		}
		out = append(out, details.Items...)
	}
	return out, nil
}

// streamsAmong asks for the details of these videos (up to 50 at once) and keeps the streams and premieres, in the order of ids; with uploads set, the ordinary uploads too. Only streams and premieres carry liveStreamingDetails, which is how we tell them from ordinary uploads.
func (c *Client) streamsAmong(ctx context.Context, ids []string, liveTab map[string]bool, uploads bool, shorts map[string]bool) ([]broadcast.Stream, error) {
	found, err := c.fetchVideos(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]apiVideo, len(found))
	for _, v := range found {
		byID[v.ID] = v
	}

	var streams []broadcast.Stream
	for _, id := range ids { // walk our own order, not YouTube's
		v, ok := byID[id]
		if !ok {
			continue
		}
		if st, isStream := toStream(v, liveTab); isStream {
			streams = append(streams, st)
		} else if uploads && v.LiveStreamingDetails == nil {
			streams = append(streams, toUpload(v, shorts))
		}
	}
	return streams, nil
}

// toStream turns YouTube's video record into our own Stream. The second result is false for ordinary uploads and for states we do not understand.
func toStream(v apiVideo, liveTab map[string]bool) (broadcast.Stream, bool) {
	d := v.LiveStreamingDetails
	if d == nil {
		return broadcast.Stream{}, false
	}
	st := broadcast.Stream{VideoID: v.ID, Title: v.Snippet.Title}

	switch v.Snippet.LiveBroadcastContent {
	case "upcoming":
		st.State = broadcast.Upcoming
		st.StartAt = firstTime(d.ScheduledStartTime, d.ActualStartTime)
	case "live":
		st.State = broadcast.Live
		st.StartAt = firstTime(d.ActualStartTime, d.ScheduledStartTime)
	case "none": // a stream with details that is no longer live has ended
		st.State = broadcast.Ended
		st.StartAt = firstTime(d.ActualStartTime, d.ScheduledStartTime)
	default:
		return broadcast.Stream{}, false
	}
	st.EndAt = firstTime(d.ActualEndTime)
	st.Kind = kindOf(st.State, v.ID, v.ContentDetails.Duration, liveTab)
	return st, true
}

// toUpload turns an ordinary upload into a Stream. It has no live state; the published time (zero when YouTube did not give one) is what the poller uses to tell a new video from an old one.
func toUpload(v apiVideo, shorts map[string]bool) broadcast.Stream {
	kind := broadcast.KindVideo
	if shorts[v.ID] {
		kind = broadcast.KindShort
	}
	return broadcast.Stream{
		VideoID: v.ID, Title: v.Snippet.Title, Kind: kind,
		State: broadcast.Ended, StartAt: firstTime(v.Snippet.PublishedAt),
	}
}

// kindOf decides stream or premiere, using two clues.
//
//  1. On the Live tab list: a stream. (Premieres are listed under Videos.)
//  2. Otherwise it depends on the state:
//     - Upcoming or live: a stream has no length yet ("P0D"), but a premiere
//     is a finished video and already has one.
//     - Ended: not on the Live tab, so a premiere. If we could not read the
//     Live tab at all, we cannot tell and call it a stream, as before.
//
// Weak spot: a stream that ended a minute ago may not be on the Live tab list yet. The poller will therefore remember what it decided while the stream was still live, instead of asking again.
func kindOf(state broadcast.State, id, duration string, liveTab map[string]bool) broadcast.Kind {
	if liveTab[id] {
		return broadcast.KindStream
	}
	switch state {
	case broadcast.Upcoming, broadcast.Live:
		if length, ok := parseDuration(duration); ok && length > 0 {
			return broadcast.KindPremiere
		}
		return broadcast.KindStream
	default:
		if len(liveTab) == 0 {
			return broadcast.KindStream
		}
		return broadcast.KindPremiere
	}
}

// parseDuration reads YouTube's ISO 8601 lengths such as "PT1H2M3S".
func parseDuration(s string) (time.Duration, bool) {
	m := isoDuration.FindStringSubmatch(s)
	if m == nil || s == "P" {
		return 0, false
	}
	n := func(i int) time.Duration {
		v, _ := strconv.Atoi(m[i]) // empty (a missing part) reads as 0
		return time.Duration(v)
	}
	return n(1)*24*time.Hour + n(2)*time.Hour + n(3)*time.Minute + n(4)*time.Second, true
}

// firstTime returns the first value that parses as a time, else the zero time.
func firstTime(values ...string) time.Time {
	for _, v := range values {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t
		}
	}
	return time.Time{}
}

// ErrQuotaExceeded is returned when YouTube rejects API requests because the project's daily quota is exhausted.
var ErrQuotaExceeded = errors.New("youtube daily quota exceeded")

// QuotaPausedUntil reports whether the client has paused API calls until the next daily quota reset.
func (c *Client) QuotaPausedUntil() (time.Time, bool) {
	c.mu.Lock()
	until := c.quotaUntil
	c.mu.Unlock()
	if !until.IsZero() && c.clock().Before(until) {
		return until, true
	}
	return time.Time{}, false
}

func (c *Client) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// nextQuotaReset returns 00:02 on the next Pacific calendar day (with 2m buffer after midnight PT when YouTube resets daily quota).
func nextQuotaReset(now time.Time) time.Time {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		loc = time.FixedZone("PST", -8*60*60)
	}
	pt := now.In(loc)
	nextDay := time.Date(pt.Year(), pt.Month(), pt.Day()+1, 0, 2, 0, 0, loc)
	return nextDay
}

// get calls one API endpoint and decodes the JSON answer into out.
func (c *Client) get(ctx context.Context, endpoint string, q url.Values, out any) error {
	if until, paused := c.QuotaPausedUntil(); paused {
		return &quotaPausedError{endpoint: endpoint, until: until}
	}
	q.Set("key", c.apiKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/"+endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return fmt.Errorf("youtube %s: %w", endpoint, withoutURL(err))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("youtube %s: %w", endpoint, withoutURL(err))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("youtube %s: read response: %w", endpoint, err)
	}
	if resp.StatusCode != http.StatusOK {
		err := newStatusError(endpoint, resp.StatusCode, body)
		if errors.Is(err, ErrQuotaExceeded) {
			c.mu.Lock()
			c.quotaUntil = nextQuotaReset(c.clock())
			c.mu.Unlock()
		}
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("youtube %s: unreadable response: %w", endpoint, err)
	}
	return nil
}

type quotaPausedError struct {
	endpoint string
	until    time.Time
}

func (e *quotaPausedError) Error() string {
	return fmt.Sprintf("youtube %s: daily quota exceeded (paused until %s)", e.endpoint, e.until.Format(time.RFC3339))
}

func (e *quotaPausedError) Unwrap() error { return ErrQuotaExceeded }

// withoutURL strips the request URL from a network error. net/http errors quote the whole URL, and ours contains the API key, which must never reach a log or a Discord message.
func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// statusError is YouTube answering with an error status. It is its own type so callers can look at the status (see videoIDs).
type statusError struct {
	endpoint string
	status   int
	reason   string // YouTube's short code, such as "quotaExceeded"
	message  string
}

func (e *statusError) Unwrap() error {
	if e.status == http.StatusForbidden && (e.reason == "quotaExceeded" || e.reason == "dailyLimitExceeded") {
		return ErrQuotaExceeded
	}
	return nil
}

// apiError turns an error answer from YouTube into a short readable error.
func (e *statusError) Error() string {
	if e.message == "" {
		return fmt.Sprintf("youtube %s: HTTP %d", e.endpoint, e.status)
	}
	reason := ""
	if e.reason != "" {
		reason = " (" + e.reason + ")"
	}
	text := e.message
	if r := []rune(text); len(r) > 200 {
		text = string(r[:200]) + "…"
	}
	return fmt.Sprintf("youtube %s: HTTP %d%s: %s", e.endpoint, e.status, reason, text)
}

func newStatusError(endpoint string, status int, body []byte) error {
	var e struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	se := &statusError{endpoint: endpoint, status: status}
	if json.Unmarshal(body, &e) == nil {
		se.message = e.Error.Message
		if len(e.Error.Errors) > 0 {
			se.reason = e.Error.Errors[0].Reason
		}
	}
	return se
}

// The shapes below are only the parts of YouTube's answers that we read. encoding/json ignores everything else.

type playlistItemsResponse struct {
	NextPageToken string `json:"nextPageToken"`
	Items         []struct {
		ContentDetails struct {
			VideoID string `json:"videoId"`
		} `json:"contentDetails"`
	} `json:"items"`
}

type videosResponse struct {
	Items []apiVideo `json:"items"`
}

// apiVideo is one video as YouTube describes it (Video, above, is what we keep).
type apiVideo struct {
	ID      string `json:"id"`
	Snippet struct {
		Title        string `json:"title"`
		Description  string `json:"description"`
		ChannelID    string `json:"channelId"`
		ChannelTitle string `json:"channelTitle"`
		PublishedAt  string `json:"publishedAt"`
		// "upcoming", "live" or "none"
		LiveBroadcastContent string `json:"liveBroadcastContent"`
	} `json:"snippet"`
	ContentDetails struct {
		Duration string `json:"duration"` // "P0D" while a stream has no length yet
	} `json:"contentDetails"`
	// A pointer, so a plain upload (no such field) is nil instead of empty.
	LiveStreamingDetails *struct {
		ScheduledStartTime string `json:"scheduledStartTime"`
		ActualStartTime    string `json:"actualStartTime"`
		ActualEndTime      string `json:"actualEndTime"`
	} `json:"liveStreamingDetails"`
}
