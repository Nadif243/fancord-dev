package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Nadif243/fancord-bot/internal/atomicfile"
	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// Stream reward kinds.
const (
	StreamKindNormal = "normal"
	StreamKindCollab = "collab"
)

// Stream reward claim refusals (all bad input / player-facing notices).
var (
	ErrStreamNotFound       = fmt.Errorf("%w: unknown stream reward", ErrBadInput)
	ErrStreamExpired        = fmt.Errorf("%w: stream reward claim window has expired", ErrBadInput)
	ErrStreamAlreadyClaimed = fmt.Errorf("%w: stream reward already claimed", ErrBadInput)
)

const (
	maxClaimedStreams  = 200
	pruneExpiredAfter  = 14 * 24 * time.Hour
	streamButtonPrefix = "stream:"
)

// StreamReward is one claimable stream or weekly-recap collab event stored on disk so buttons keep working across restarts.
type StreamReward struct {
	Key       string    `json:"key"`
	Kind      string    `json:"kind"` // StreamKindNormal or StreamKindCollab
	VideoID   string    `json:"video_id"`
	Title     string    `json:"title"`
	URL       string    `json:"url,omitempty"`
	Group     string    `json:"group,omitempty"` // collab group/duo name for StreamKindCollab
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// StreamStore persists registered claimable stream rewards at <GameDir>/streams.json.
// When path is empty (e.g. in unit tests), it keeps rewards in memory only.
type StreamStore struct {
	mu    sync.Mutex
	path  string
	items map[string]StreamReward
}

type streamFileData struct {
	Items []StreamReward `json:"items"`
}

// OpenStreamStore loads an existing streams.json or starts an empty store at path.
func OpenStreamStore(path string) (*StreamStore, error) {
	st := &StreamStore{path: path, items: map[string]StreamReward{}}
	if path == "" {
		return st, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read stream rewards %s: %w", path, err)
	}
	var fd streamFileData
	if err := json.Unmarshal(data, &fd); err != nil {
		return nil, fmt.Errorf("parse stream rewards %s: %w", path, err)
	}
	for _, it := range fd.Items {
		if it.Key != "" {
			st.items[it.Key] = it
		}
	}
	return st, nil
}

func (st *StreamStore) saveLocked(now time.Time) error {
	if st.path == "" {
		return nil
	}
	cutoff := now.Add(-pruneExpiredAfter)
	list := make([]StreamReward, 0, len(st.items))
	for k, it := range st.items {
		if !it.ExpiresAt.IsZero() && it.ExpiresAt.Before(cutoff) {
			delete(st.items, k)
			continue
		}
		list = append(list, it)
	}
	slices.SortFunc(list, func(a, b StreamReward) int {
		if a.CreatedAt.Before(b.CreatedAt) {
			return -1
		}
		if a.CreatedAt.After(b.CreatedAt) {
			return 1
		}
		return strings.Compare(a.Key, b.Key)
	})
	raw, err := json.MarshalIndent(streamFileData{Items: list}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode stream rewards: %w", err)
	}
	return atomicfile.Write(st.path, append(raw, '\n'))
}

func streamRewardKey(kind, videoID string) string { return kind + ":" + videoID }

// StreamButtonID builds the Discord component custom ID for a stream reward claim button.
func StreamButtonID(kind, videoID string) string { return streamButtonPrefix + kind + ":" + videoID }

// ParseStreamButton parses a Discord component custom ID created by StreamButtonID.
func ParseStreamButton(customID string) (kind, videoID string, ok bool) {
	rest, found := strings.CutPrefix(customID, streamButtonPrefix)
	if !found {
		return "", "", false
	}
	kind, videoID, ok = strings.Cut(rest, ":")
	if !ok || videoID == "" || (kind != StreamKindNormal && kind != StreamKindCollab) {
		return "", "", false
	}
	return kind, videoID, true
}

// StreamGalihGain records the bond gained by one Galih from a normal stream reward.
type StreamGalihGain struct {
	Slot         int
	Variant      string
	Name         string
	Points       int
	LevelsGained int
	Level        int
	Progress     int
	Need         int
}

// StreamClaimResult is the outcome of claiming a normal stream or weekly-recap collab reward.
type StreamClaimResult struct {
	Kind    string
	VideoID string
	Title   string
	Group   string
	// Normal stream rewards:
	Bond      int
	Fragments int
	FragTotal int
	Galih     []StreamGalihGain
	// Collab stream rewards:
	Coins     int
	CoinsLeft int
	Tickets   int
	Food      string
	FoodName  string
	FoodCount int
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
}

// StreamRewardInfo describes the configured stream reward values for embed previews.
type StreamRewardInfo struct {
	ClaimDays     int
	BondMin       int
	BondMax       int
	FragmentsMin  int
	FragmentsMax  int
	CollabGroups  []string
	CollabCoins   int
	CollabTickets int
	CollabFood    string
	CollabFoodCnt int
}

// StreamInfo returns the configured stream reward rules for building #game announcement embeds.
func (s *Service) StreamInfo() StreamRewardInfo {
	st := s.tune.Stream
	bondMax := st.Normal.BondMin + max(0, len(st.Normal.BondWeights)-1)
	foodName := ""
	if st.Collab.Food != "" {
		foodName = s.nameOf(st.Collab.Food)
	}
	return StreamRewardInfo{
		ClaimDays:     st.ClaimDays,
		BondMin:       st.Normal.BondMin,
		BondMax:       bondMax,
		FragmentsMin:  st.Normal.FragmentsMin,
		FragmentsMax:  st.Normal.FragmentsMax,
		CollabGroups:  slices.Clone(st.Collab.Groups),
		CollabCoins:   st.Collab.Coins,
		CollabTickets: st.Collab.Tickets,
		CollabFood:    foodName,
		CollabFoodCnt: st.Collab.FoodCount,
	}
}

// MatchesCollabGroup returns the first configured special collab group name present in names (case-insensitive), or "".
func (s *Service) MatchesCollabGroup(names []string) string {
	for _, want := range s.tune.Stream.Collab.Groups {
		for _, got := range names {
			if strings.EqualFold(strings.TrimSpace(got), strings.TrimSpace(want)) {
				return want
			}
		}
	}
	return ""
}

// RegisterStreamReward records a claimable stream or collab event. created is false when the same (kind, videoID) was already registered.
func (s *Service) RegisterStreamReward(kind, videoID, title, url, group string) (ev StreamReward, created bool, err error) {
	if (kind != StreamKindNormal && kind != StreamKindCollab) || strings.TrimSpace(videoID) == "" {
		return StreamReward{}, false, ErrBadInput
	}
	key := streamRewardKey(kind, videoID)
	now := s.now().UTC()
	st := s.streams
	st.mu.Lock()
	defer st.mu.Unlock()
	if existing, ok := st.items[key]; ok {
		return existing, false, nil
	}
	ev = StreamReward{
		Key:       key,
		Kind:      kind,
		VideoID:   videoID,
		Title:     title,
		URL:       url,
		Group:     group,
		CreatedAt: now,
		ExpiresAt: now.Add(time.Duration(s.tune.Stream.ClaimDays) * 24 * time.Hour),
	}
	st.items[key] = ev
	if err := st.saveLocked(now); err != nil {
		return ev, true, err
	}
	return ev, true, nil
}

// ResetStreamReward replaces any existing reward record for (kind, videoID), used by /devstream so staff can test the flow repeatedly.
func (s *Service) ResetStreamReward(kind, videoID, title, url, group string) (StreamReward, error) {
	key := streamRewardKey(kind, videoID)
	now := s.now().UTC()
	st := s.streams
	st.mu.Lock()
	defer st.mu.Unlock()
	ev := StreamReward{
		Key:       key,
		Kind:      kind,
		VideoID:   videoID,
		Title:     title,
		URL:       url,
		Group:     group,
		CreatedAt: now,
		ExpiresAt: now.Add(time.Duration(s.tune.Stream.ClaimDays) * 24 * time.Hour),
	}
	st.items[key] = ev
	return ev, st.saveLocked(now)
}

func (s *Service) rollWeightedBond() int {
	n := s.tune.Stream.Normal
	total := 0
	for _, w := range n.BondWeights {
		total += w
	}
	if total <= 0 {
		return n.BondMin
	}
	r := s.pick(total)
	acc := 0
	for i, w := range n.BondWeights {
		acc += w
		if r < acc {
			return n.BondMin + i
		}
	}
	return n.BondMin + len(n.BondWeights) - 1
}

// ClaimStreamReward grants a player their one-time reward for a registered stream or weekly-recap collab event.
func (s *Service) ClaimStreamReward(userID, kind, videoID string) (StreamClaimResult, error) {
	key := streamRewardKey(kind, videoID)
	s.streams.mu.Lock()
	ev, ok := s.streams.items[key]
	s.streams.mu.Unlock()
	if !ok {
		return StreamClaimResult{}, ErrStreamNotFound
	}
	if !ev.ExpiresAt.IsZero() && s.now().After(ev.ExpiresAt) {
		return StreamClaimResult{}, ErrStreamExpired
	}

	var res StreamClaimResult
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		if slices.Contains(p.Claims.Streams, key) {
			return false, ErrStreamAlreadyClaimed
		}
		p.Claims.Streams = append(p.Claims.Streams, key)
		if len(p.Claims.Streams) > maxClaimedStreams {
			p.Claims.Streams = p.Claims.Streams[len(p.Claims.Streams)-maxClaimedStreams:]
		}
		res = StreamClaimResult{Kind: ev.Kind, VideoID: ev.VideoID, Title: ev.Title, Group: ev.Group}

		switch ev.Kind {
		case StreamKindNormal:
			bond := s.rollWeightedBond()
			n := s.tune.Stream.Normal
			frags := n.FragmentsMin
			if span := n.FragmentsMax - n.FragmentsMin + 1; span > 1 {
				frags += s.pick(span)
			}
			res.Bond = bond
			res.Fragments = frags
			p.Fragments += frags
			res.FragTotal = p.Fragments
			for i := range p.Galih {
				g := &p.Galih[i]
				gained := s.addBond(&g.Bond, bond)
				need := 0
				if g.Bond.Level < s.tune.Bond.MaxLevel {
					need = s.tune.BondNeed(g.Bond.Level)
				}
				res.Galih = append(res.Galih, StreamGalihGain{
					Slot: i, Variant: g.Variant, Name: s.nameOf(g.Variant),
					Points: bond, LevelsGained: gained,
					Level: g.Bond.Level, Progress: g.Bond.Progress, Need: need,
				})
			}
		case StreamKindCollab:
			c := s.tune.Stream.Collab
			p.Coins += c.Coins
			res.Coins, res.CoinsLeft = c.Coins, p.Coins
			if c.Tickets > 0 {
				p.Inventory[catalog.PullToken] += c.Tickets
				res.Tickets = c.Tickets
			}
			if c.Food != "" && c.FoodCount > 0 {
				p.Inventory[c.Food] += c.FoodCount
				res.Food, res.FoodName, res.FoodCount = c.Food, s.nameOf(c.Food), c.FoodCount
			}
		default:
			return false, ErrStreamNotFound
		}
		return true, nil
	})
	if err != nil {
		return StreamClaimResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	return res, nil
}
