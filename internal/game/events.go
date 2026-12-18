package game

import (
	"fmt"
	"slices"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/tuning"
	"github.com/Nadif243/fancord-bot/internal/wib"
)

// Seasonal event errors (all player-facing refusals under ErrBadInput).
var (
	ErrNoActiveEvent       = fmt.Errorf("%w: no seasonal event is active right now", ErrBadInput)
	ErrEventClaimNotOpen   = fmt.Errorf("%w: the event claim window is not open yet", ErrBadInput)
	ErrEventClaimClosed    = fmt.Errorf("%w: the event claim window has ended", ErrBadInput)
	ErrEventAlreadyClaimed = fmt.Errorf("%w: event reward has already been claimed", ErrBadInput)
	ErrEventUnknownSet     = fmt.Errorf("%w: that item set is not offered by this event", ErrBadInput)
)

// EventClaimSet describes one item set selectable for an event's free one-time claim.
type EventClaimSet struct {
	ID    string
	Name  string
	Items []SetItemView
}

// EventShopEntry is one item sold in the active seasonal event's shop.
type EventShopEntry struct {
	ShopEntry
	Bought int // copies already bought by this player during this event
	Limit  int // max copies per event (0 means no per-event cap beyond style single-ownership)
}

// EventView is the active (or upcoming) seasonal event as one player sees it.
type EventView struct {
	Active         bool
	NextID         string
	NextName       string
	NextStart      string
	ID             string
	Name           string
	Theme          string
	Start          string
	ClaimStart     string
	ClaimEnd       string
	End            string
	LastDay        string
	ClaimOpen      bool
	ClaimClosed    bool
	ClaimedSet     string
	ClaimedSetName string
	Coins          int
	ClaimSets      []EventClaimSet
	Shop           []EventShopEntry
	Settled        []TrainDone
	Unlocked       []AchievementUnlocked
}

// EventClaimResult is the outcome of ClaimEvent.
type EventClaimResult struct {
	EventID      string
	EventName    string
	SetID        string
	SetName      string
	Granted      []string
	SkippedOwned []string
	Settled      []TrainDone
	Unlocked     []AchievementUnlocked
}

// EventBuyResult is the outcome of BuyEvent.
type EventBuyResult struct {
	EventID   string
	EventName string
	Item      string
	Name      string
	Count     int
	Spent     int
	Coins     int
	Left      int
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
}

func displaySetName(id string) string {
	if name := SetName(id); name != "" {
		return name
	}
	return id
}

func (s *Service) eventEntryFor(p *player.Player, ev tuning.Event, si tuning.EventShopItem, it catalog.Item) EventShopEntry {
	owned := s.owned(p, it)
	bought := 0
	if p.Claims.EventBought != nil {
		bought = p.Claims.EventBought[ev.ID][si.Item]
	}
	left := -1
	if si.Limit > 0 {
		left = max(0, si.Limit-bought)
	}
	if it.Kind == catalog.Floor || it.Kind == catalog.Wall {
		if owned > 0 {
			left = 0
		} else if left < 0 {
			left = 1
		} else {
			left = min(left, 1)
		}
	}
	return EventShopEntry{
		ShopEntry: ShopEntry{
			ID:     it.ID,
			Name:   it.Title(),
			Kind:   it.Kind,
			Rarity: it.Rarity,
			Set:    SetName(it.Set),
			Price:  si.Price,
			Left:   left,
			Owned:  owned,
		},
		Bought: bought,
		Limit:  si.Limit,
	}
}

func (s *Service) eventOf(p *player.Player, now time.Time) EventView {
	ev, ok := s.tune.ActiveEvent(now)
	if !ok {
		v := EventView{Active: false, Coins: p.Coins}
		if next, hasNext := s.tune.NextEvent(now); hasNext {
			v.NextID = next.ID
			v.NextName = next.Name
			v.NextStart = next.Start
		}
		return v
	}

	claimedSet := ""
	if p.Claims.Events != nil {
		claimedSet = p.Claims.Events[ev.ID]
	}
	claimEnd := ev.EffectiveClaimEnd()
	v := EventView{
		Active:      true,
		ID:          ev.ID,
		Name:        ev.Name,
		Theme:       ev.Theme,
		Start:       ev.Start,
		ClaimStart:  ev.ClaimStart,
		ClaimEnd:    claimEnd,
		End:         ev.End,
		LastDay:     ev.LastDay(),
		ClaimOpen:   ev.ClaimOpen(now),
		ClaimClosed: wib.Day(now) >= claimEnd,
		ClaimedSet:  claimedSet,
		Coins:       p.Coins,
	}
	if claimedSet != "" {
		v.ClaimedSetName = displaySetName(claimedSet)
	}

	for _, sid := range ev.ClaimSets {
		catItems := s.setItems(sid)
		shown := make([]SetItemView, 0, len(catItems))
		for _, it := range catItems {
			shown = append(shown, SetItemView{
				ID:    it.ID,
				Name:  it.Title(),
				Kind:  it.Kind,
				Owned: s.owned(p, it) > 0,
			})
		}
		v.ClaimSets = append(v.ClaimSets, EventClaimSet{
			ID:    sid,
			Name:  displaySetName(sid),
			Items: shown,
		})
	}

	for _, si := range ev.Shop {
		it, ok := s.cat.Get(si.Item)
		if !ok || it.Status != catalog.Live {
			continue
		}
		v.Shop = append(v.Shop, s.eventEntryFor(p, ev, si, it))
	}
	return v
}

// Event returns the active seasonal event overview (or upcoming event info when inactive).
func (s *Service) Event(userID string) (EventView, error) {
	var view EventView
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		view = s.eventOf(p, now)
		return false, nil
	})
	if err != nil {
		return EventView{}, err
	}
	view.Settled, view.Unlocked = settled, unlocked
	return view, nil
}

// EventForSale returns purchasable event shop items for slash-command autocomplete.
func (s *Service) EventForSale(userID string) ([]EventShopEntry, error) {
	p, ok, err := s.saves.Get(userID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotStarted
	}
	v := s.eventOf(&p, s.now())
	if !v.Active {
		return nil, nil
	}
	var out []EventShopEntry
	for _, e := range v.Shop {
		if e.Left != 0 {
			out = append(out, e)
		}
	}
	return out, nil
}

// EventClaimChoices lists selectable item sets in the currently active event (nil when no event is active).
func (s *Service) EventClaimChoices() (eventName string, claimOpen bool, choices []Choice) {
	ev, ok := s.tune.ActiveEvent(s.now())
	if !ok {
		return "", false, nil
	}
	choices = make([]Choice, 0, len(ev.ClaimSets))
	for _, sid := range ev.ClaimSets {
		choices = append(choices, Choice{ID: sid, Title: displaySetName(sid)})
	}
	return ev.Name, ev.ClaimOpen(s.now()), choices
}

// ClaimEvent claims the player's free one-time seasonal set reward for the active event.
// When setID is empty and the event offers a single set, that set is chosen automatically.
func (s *Service) ClaimEvent(userID, setID string) (EventClaimResult, error) {
	var res EventClaimResult
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		ev, ok := s.tune.ActiveEvent(now)
		if !ok {
			return false, ErrNoActiveEvent
		}
		if !ev.ClaimOpen(now) {
			if wib.Day(now) >= ev.EffectiveClaimEnd() {
				return false, ErrEventClaimClosed
			}
			return false, ErrEventClaimNotOpen
		}
		if p.Claims.Events != nil && p.Claims.Events[ev.ID] != "" {
			return false, ErrEventAlreadyClaimed
		}
		chosen := setID
		if chosen == "" && len(ev.ClaimSets) == 1 {
			chosen = ev.ClaimSets[0]
		}
		if !slices.Contains(ev.ClaimSets, chosen) {
			return false, ErrEventUnknownSet
		}

		res = EventClaimResult{
			EventID:   ev.ID,
			EventName: ev.Name,
			SetID:     chosen,
			SetName:   displaySetName(chosen),
		}
		for _, it := range s.setItems(chosen) {
			if (it.Kind == catalog.Floor || it.Kind == catalog.Wall) && s.owned(p, it) > 0 {
				res.SkippedOwned = append(res.SkippedOwned, it.Title())
				continue
			}
			p.Inventory[it.ID]++
			res.Granted = append(res.Granted, it.Title())
		}
		if p.Claims.Events == nil {
			p.Claims.Events = map[string]string{}
		}
		p.Claims.Events[ev.ID] = chosen
		return true, nil
	})
	if err != nil {
		return EventClaimResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	return res, nil
}

// BuyEvent buys `count` copies of an item from the active seasonal event shop.
func (s *Service) BuyEvent(userID, item string, count int) (EventBuyResult, error) {
	if count < 1 || count > MaxBuy {
		return EventBuyResult{}, fmt.Errorf("%w: cannot buy %d", ErrBadInput, count)
	}
	var res EventBuyResult
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		ev, ok := s.tune.ActiveEvent(now)
		if !ok {
			return false, ErrNoActiveEvent
		}
		var si tuning.EventShopItem
		found := false
		for _, candidate := range ev.Shop {
			if candidate.Item == item {
				si = candidate
				found = true
				break
			}
		}
		if !found {
			return false, ErrNotForSale
		}
		it, ok := s.cat.Get(item)
		if !ok || it.Status != catalog.Live {
			return false, ErrNotForSale
		}
		entry := s.eventEntryFor(p, ev, si, it)
		if (entry.Kind == catalog.Floor || entry.Kind == catalog.Wall) && entry.Owned > 0 {
			return false, ErrAlreadyHave
		}
		if entry.Left >= 0 && count > entry.Left {
			return false, ErrSoldOut
		}
		total := entry.Price * count
		if p.Coins < total {
			return false, ErrNotEnoughCoins
		}
		p.Coins -= total
		p.Inventory[item] += count
		if p.Claims.EventBought == nil {
			p.Claims.EventBought = map[string]map[string]int{}
		}
		if p.Claims.EventBought[ev.ID] == nil {
			p.Claims.EventBought[ev.ID] = map[string]int{}
		}
		p.Claims.EventBought[ev.ID][item] += count

		left := -1
		if entry.Left >= 0 {
			left = entry.Left - count
		}
		res = EventBuyResult{
			EventID:   ev.ID,
			EventName: ev.Name,
			Item:      item,
			Name:      entry.Name,
			Count:     count,
			Spent:     total,
			Coins:     p.Coins,
			Left:      left,
		}
		return true, nil
	})
	if err != nil {
		return EventBuyResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	return res, nil
}

// EventShelf renders the active event shop catalog as one composite PNG shelf.
func (s *Service) EventShelf(v EventView) []byte {
	if !v.Active || len(v.Shop) == 0 {
		return nil
	}
	entries := make([]ShopEntry, 0, len(v.Shop))
	for _, e := range v.Shop {
		entries = append(entries, e.ShopEntry)
	}
	return s.renderEntryShelf(entries, "event", v.ID)
}
