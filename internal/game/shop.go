package game

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"slices"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/wib"
)

// What can go wrong in the shop. All of them are things the player can fix, so all are bad input.
var (
	ErrNotForSale     = fmt.Errorf("%w: that is not for sale today", ErrBadInput)
	ErrSoldOut        = fmt.Errorf("%w: the stock of that item is used up for today", ErrBadInput)
	ErrNotEnoughCoins = fmt.Errorf("%w: not enough coins", ErrBadInput)
	ErrAlreadyHave    = fmt.Errorf("%w: the player already has that style", ErrBadInput)
	ErrNoMoreRooms    = fmt.Errorf("%w: every room is already unlocked", ErrBadInput)
)

// MaxBuy is the most copies one purchase may ask for. (A day's stock is far smaller; this only keeps a silly number out.)
const MaxBuy = 99

// ShopEntry is one item for sale, as one player sees it today.
type ShopEntry struct {
	ID     string
	Name   string
	Kind   catalog.Kind
	Rarity catalog.Rarity
	Set    string // display name of the item set this belongs to ("" when standalone)
	Price  int
	// Left is how many copies this player may still buy today: 0 means none, and -1 means no limit.
	Left int
	// Owned is how many copies the player has (a starter style counts as owned).
	Owned int
}

// ShopRoom is the room the shop offers next.
type ShopRoom struct {
	Have  int  // rooms the player has
	Next  int  // the number of the room for sale, from 1 (0 when every room is unlocked)
	Price int  // what it costs (0 when every room is unlocked)
	Full  bool // every room is unlocked
}

// ShopView is the shop as one player sees it on one day.
type ShopView struct {
	Day      string // the WIB day the stock is for
	Coins    int
	Rotating []ShopEntry // today's chosen items, in catalog order
	Always   []ShopEntry // what is for sale every day (food)
	Room     ShopRoom
	Settled  []TrainDone
	Unlocked []AchievementUnlocked
}

// dayHash orders the shop's pool for one day. It depends only on the day and the item's ID, so every player sees the same stock and nothing has to be saved.
func dayHash(day, id string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(day))
	h.Write([]byte{'|'})
	h.Write([]byte(id))
	return h.Sum64()
}

// stockFor is the rotating stock of one WIB day: Slots items picked from everything the shop can sell, the same for everybody, shown in catalog order.
// The result for the active day is cached on the service so repeated /shop views, buys, and autocomplete keystrokes do not rehash and sort the catalog.
func (s *Service) stockFor(day string) []catalog.Item {
	s.stockMu.RLock()
	if s.stockDay == day && s.stock != nil {
		cached := s.stock
		s.stockMu.RUnlock()
		return cached
	}
	s.stockMu.RUnlock()

	pool := s.cat.Rotating()
	type hashedItem struct {
		id   string
		hash uint64
	}
	byHash := make([]hashedItem, len(pool))
	for i, it := range pool {
		byHash[i] = hashedItem{id: it.ID, hash: dayHash(day, it.ID)}
	}
	slices.SortFunc(byHash, func(a, b hashedItem) int {
		if c := cmp.Compare(a.hash, b.hash); c != 0 {
			return c
		}
		return cmp.Compare(a.id, b.id)
	})
	chosen := make(map[string]bool, min(len(byHash), s.tune.Shop.Slots))
	for _, h := range byHash[:min(len(byHash), s.tune.Shop.Slots)] {
		chosen[h.id] = true
	}
	out := make([]catalog.Item, 0, len(chosen))
	for _, it := range pool {
		if chosen[it.ID] {
			out = append(out, it)
		}
	}

	s.stockMu.Lock()
	s.stockDay = day
	s.stock = out
	s.stockMu.Unlock()
	return out
}

// owned is how many copies a player has. A starter style is always theirs, so it counts as one.
func (s *Service) owned(p *player.Player, it catalog.Item) int {
	n := p.Inventory[it.ID]
	if n == 0 && (it.Kind == catalog.Floor || it.Kind == catalog.Wall) && it.HasSource(catalog.Starter) {
		return 1
	}
	return n
}

// entryFor makes the shop line of an item for one player. rotating items have a daily limit; the others do not.
func (s *Service) entryFor(p *player.Player, it catalog.Item, rotating bool, today string) (ShopEntry, bool) {
	price, ok := s.tune.Price(it.ID, string(it.Rarity))
	if !ok {
		return ShopEntry{}, false // a rarity the shop does not sell; the catalog check refuses it, this only keeps the shop standing
	}
	e := ShopEntry{ID: it.ID, Name: it.Title(), Kind: it.Kind, Rarity: it.Rarity, Set: SetName(it.Set), Price: price, Left: -1, Owned: s.owned(p, it)}
	if !rotating {
		return e, true
	}
	bought := 0
	if p.Today.Day == today {
		bought = p.Today.Bought[it.ID]
	}
	e.Left = max(0, s.tune.Shop.Stock[string(it.Rarity)]-bought)
	if (it.Kind == catalog.Floor || it.Kind == catalog.Wall) && e.Owned > 0 {
		e.Left = 0 // a second copy of a style is no use
	} else if it.Kind == catalog.Floor || it.Kind == catalog.Wall {
		e.Left = min(e.Left, 1)
	}
	return e, true
}

func (s *Service) shopOf(p *player.Player, now time.Time) ShopView {
	today := wib.Day(now)
	v := ShopView{Day: today, Coins: p.Coins}
	for _, it := range s.stockFor(today) {
		if e, ok := s.entryFor(p, it, true, today); ok {
			v.Rotating = append(v.Rotating, e)
		}
	}
	for _, id := range s.tune.Shop.Always {
		if it, ok := s.cat.Get(id); ok && it.Status == catalog.Live {
			if e, ok := s.entryFor(p, it, false, today); ok {
				v.Always = append(v.Always, e)
			}
		}
	}
	switch have := len(p.Rooms); {
	case have < 1 || have >= player.MaxRooms || have-1 >= len(s.tune.Shop.Rooms):
		v.Room = ShopRoom{Have: have, Full: true}
	default:
		v.Room = ShopRoom{Have: have, Next: have + 1, Price: s.tune.Shop.Rooms[have-1]}
	}
	return v
}

// Shop shows what is for sale today. Opening it also collects any heavy training that has finished, like every command of the game.
func (s *Service) Shop(userID string) (ShopView, error) {
	var view ShopView
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		view = s.shopOf(p, now)
		return false, nil
	})
	if err != nil {
		return ShopView{}, err
	}
	view.Settled, view.Unlocked = settled, unlocked
	return view, nil
}

// ForSale lists everything a player can buy right now (the rotating items they may still buy, then the daily food). It changes nothing, so a menu can call it on every keystroke.
func (s *Service) ForSale(userID string) ([]ShopEntry, error) {
	p, ok, err := s.saves.Get(userID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotStarted
	}
	v := s.shopOf(&p, s.now())
	var out []ShopEntry
	for _, e := range append(v.Rotating, v.Always...) {
		if e.Left != 0 {
			out = append(out, e)
		}
	}
	return out, nil
}

// BuyResult is the answer to Buy.
type BuyResult struct {
	Item     string
	Name     string
	Count    int
	Spent    int
	Coins    int // coins left
	Left     int // copies the player may still buy today (-1: no limit)
	Settled  []TrainDone
	Unlocked []AchievementUnlocked
}

// Buy buys `count` copies of an item that is for sale today. The coins are taken and the copies added in one save, or nothing changes.
func (s *Service) Buy(userID, item string, count int) (BuyResult, error) {
	if count < 1 || count > MaxBuy {
		return BuyResult{}, fmt.Errorf("%w: cannot buy %d", ErrBadInput, count)
	}
	var res BuyResult
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		today := wib.Day(now)
		resetDay(p, today)
		var entry ShopEntry
		rotating := false
		for _, it := range s.stockFor(today) {
			if it.ID == item {
				e, ok := s.entryFor(p, it, true, today)
				if !ok {
					return false, ErrNotForSale
				}
				entry, rotating = e, true
			}
		}
		if !rotating {
			if !slices.Contains(s.tune.Shop.Always, item) {
				return false, ErrNotForSale
			}
			it, ok := s.cat.Get(item)
			if !ok || it.Status != catalog.Live {
				return false, ErrNotForSale
			}
			e, ok := s.entryFor(p, it, false, today)
			if !ok {
				return false, ErrNotForSale
			}
			entry = e
		}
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
		left := -1
		if rotating {
			if p.Today.Bought == nil {
				p.Today.Bought = map[string]int{}
			}
			p.Today.Bought[item] += count
			left = entry.Left - count
		}
		res = BuyResult{Item: item, Name: entry.Name, Count: count, Spent: total, Coins: p.Coins, Left: left}
		return true, nil
	})
	if err != nil {
		return BuyResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	return res, nil
}

// UnlockResult is the answer to UnlockRoom.
type UnlockResult struct {
	Room     int // the number of the new room, from 1
	Spent    int
	Coins    int
	Picture  []byte // the new, empty room; nil when it could not be drawn
	Settled  []TrainDone
	Unlocked []AchievementUnlocked
}

// UnlockRoom buys the next room. The new room has the starter floor and wall and nothing in it.
func (s *Service) UnlockRoom(userID string) (UnlockResult, error) {
	floors, walls := s.cat.Starters(catalog.Floor), s.cat.Starters(catalog.Wall)
	if len(floors) == 0 || len(walls) == 0 {
		return UnlockResult{}, fmt.Errorf("the catalog has no starter floor or wall") // the catalog check should make this impossible
	}
	var res UnlockResult
	settled, unlocked, after, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		have := len(p.Rooms)
		if have < 1 || have >= player.MaxRooms || have-1 >= len(s.tune.Shop.Rooms) {
			return false, ErrNoMoreRooms
		}
		price := s.tune.Shop.Rooms[have-1]
		if p.Coins < price {
			return false, ErrNotEnoughCoins
		}
		p.Coins -= price
		p.Rooms = append(p.Rooms, player.Room{Floor: floors[0].ID, Wall: walls[0].ID, Placed: []player.Placed{}})
		res = UnlockResult{Room: len(p.Rooms), Spent: price, Coins: p.Coins}
		return true, nil
	})
	if err != nil {
		return UnlockResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	res.Picture = s.picture(after, res.Room-1)
	return res, nil
}
