package game

import (
	"fmt"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/wib"
)

// Repair actions supported by /galihadmin repair.
const (
	RepairClearOffer  = "clear_offer"
	RepairClearClaims = "clear_claims"
	RepairSetStreak   = "set_streak"
)

// Admin errors (all bad input / operator-facing notices).
var (
	ErrAdminNothingGiven = fmt.Errorf("%w: specify at least one of coins, fragments, tickets or item", ErrBadInput)
	ErrAdminBadItem      = fmt.Errorf("%w: item cannot be granted or removed directly", ErrBadInput)
	ErrAdminItemPlaced   = fmt.Errorf("%w: no free unplaced copies of that item to remove", ErrBadInput)
	ErrAdminBadRepair    = fmt.Errorf("%w: unknown repair action", ErrBadInput)
	ErrAdminBadStreak    = fmt.Errorf("%w: streak must be between 0 and 1000", ErrBadInput)
)

// InspectView is a read-only administrative snapshot of a player's save.
type InspectView struct {
	UserID       string
	Created      time.Time
	Coins        int
	Fragments    int
	Tickets      int
	Rooms        int
	Streak       int
	StreakLast   string
	MaxStreak    int
	DailyClaim   string
	WeeklyClaim  string
	TodayDay     string
	TodayCare    int
	TodayTrain   int
	TodayVisits  int
	VisitsTotal  int
	TrainedTotal int
	GachaPulls   int
	GachaPity    int
	Offer        string
	Extracts     int
	UniqueItems  int
	TotalItems   int
	AchClaimed   int
	AchReady     int
	AchTotal     int
	SetsClaimed  int
	SetsReady    int
	SetsTotal    int
	Galih        []GalihView
}

// Inspect loads a player's save read-only (never settles training or mutates disk state).
func (s *Service) Inspect(userID string) (InspectView, error) {
	p, ok, err := s.saves.Get(userID)
	if err != nil {
		return InspectView{}, err
	}
	if !ok {
		return InspectView{}, ErrNotStarted
	}
	now := s.now()
	st := s.statusOf(p, now, nil)
	ach := s.achievementsOf(&p)
	sets := s.setsOf(&p)

	totalItems := 0
	for _, n := range p.Inventory {
		totalItems += n
	}
	return InspectView{
		UserID:       p.UserID,
		Created:      p.Created,
		Coins:        p.Coins,
		Fragments:    p.Fragments,
		Tickets:      p.Inventory[catalog.PullToken],
		Rooms:        len(p.Rooms),
		Streak:       p.Streak.Count,
		StreakLast:   p.Streak.LastDay,
		MaxStreak:    max(p.Achievements[AchMaxStreak], p.Streak.Count),
		DailyClaim:   p.Claims.Daily,
		WeeklyClaim:  p.Claims.Weekly,
		TodayDay:     p.Today.Day,
		TodayCare:    p.Today.Care,
		TodayTrain:   p.Today.Train,
		TodayVisits:  len(p.Today.Visited),
		VisitsTotal:  p.Achievements[AchVisitsTotal],
		TrainedTotal: p.Achievements[AchTrainedTotal],
		GachaPulls:   p.Achievements[AchPulls],
		GachaPity:    p.Pity[PityKey],
		Offer:        st.Offer,
		Extracts:     len(p.Extracts),
		UniqueItems:  len(p.Inventory),
		TotalItems:   totalItems,
		AchClaimed:   ach.Claimed,
		AchReady:     ach.Ready,
		AchTotal:     ach.Total,
		SetsClaimed:  sets.Claimed,
		SetsReady:    sets.Ready,
		SetsTotal:    sets.Total,
		Galih:        st.Galih,
	}, nil
}

// AdminItems lists every live non-Galih item in catalog order for /galihadmin give and take autocomplete.
func (s *Service) AdminItems() []Choice {
	var out []Choice
	for _, it := range s.cat.Items() {
		if it.Status != catalog.Live || it.Kind == catalog.Galih {
			continue
		}
		out = append(out, Choice{ID: it.ID, Title: it.Title()})
	}
	return out
}

// AdminDelta specifies amounts to add (AdminGive) or subtract (AdminTake).
type AdminDelta struct {
	Coins     int
	Fragments int
	Tickets   int
	Item      string
	ItemCount int
}

// AdminDeltaResult reports what actually changed on the target player's save.
type AdminDeltaResult struct {
	UserID       string
	Coins        int
	Fragments    int
	Tickets      int
	ItemID       string
	ItemName     string
	ItemCount    int
	CoinsAfter   int
	FragsAfter   int
	TicketsAfter int
	ItemAfter    int
}

func (s *Service) validateAdminDelta(req AdminDelta) (catalog.Item, int, error) {
	if req.Coins < 0 || req.Fragments < 0 || req.Tickets < 0 || req.ItemCount < 0 {
		return catalog.Item{}, 0, ErrBadInput
	}
	if req.Coins == 0 && req.Fragments == 0 && req.Tickets == 0 && req.Item == "" {
		return catalog.Item{}, 0, ErrAdminNothingGiven
	}
	if req.Item == "" {
		return catalog.Item{}, 0, nil
	}
	it, ok := s.cat.Get(req.Item)
	if !ok || it.Kind == catalog.Galih {
		return catalog.Item{}, 0, ErrAdminBadItem
	}
	cnt := req.ItemCount
	if cnt == 0 {
		cnt = 1
	}
	if cnt > MaxBuy {
		return catalog.Item{}, 0, ErrBadInput
	}
	return it, cnt, nil
}

// AdminGive grants coins, fragments, pull tickets, and/or catalog items to an existing player.
func (s *Service) AdminGive(userID string, req AdminDelta) (AdminDeltaResult, error) {
	it, itemCnt, err := s.validateAdminDelta(req)
	if err != nil {
		return AdminDeltaResult{}, err
	}
	var res AdminDeltaResult
	_, _, _, err = s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		p.Coins += req.Coins
		p.Fragments += req.Fragments
		if req.Tickets > 0 {
			p.Inventory[catalog.PullToken] += req.Tickets
		}
		if req.Item != "" {
			p.Inventory[it.ID] += itemCnt
		}
		res = AdminDeltaResult{
			UserID:       userID,
			Coins:        req.Coins,
			Fragments:    req.Fragments,
			Tickets:      req.Tickets,
			ItemID:       it.ID,
			ItemName:     it.Title(),
			ItemCount:    itemCnt,
			CoinsAfter:   p.Coins,
			FragsAfter:   p.Fragments,
			TicketsAfter: p.Inventory[catalog.PullToken],
		}
		if req.Item != "" {
			res.ItemAfter = p.Inventory[it.ID]
		}
		return true, nil
	})
	if err != nil {
		return AdminDeltaResult{}, err
	}
	return res, nil
}

// AdminTake removes coins, fragments, pull tickets, and/or unplaced catalog items from an existing player.
// Currency removals clamp at 0; furniture/decor removals never take placed copies, and floor/wall styles currently equipped in any room are protected.
func (s *Service) AdminTake(userID string, req AdminDelta) (AdminDeltaResult, error) {
	it, itemCnt, err := s.validateAdminDelta(req)
	if err != nil {
		return AdminDeltaResult{}, err
	}
	var res AdminDeltaResult
	_, _, _, err = s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		takeItem := 0
		if req.Item != "" {
			avail := p.Inventory[it.ID]
			switch it.Kind {
			case catalog.Furniture, catalog.WallDecor:
				avail = max(0, freeCopies(p, it.ID))
			case catalog.Floor, catalog.Wall:
				for _, r := range p.Rooms {
					if r.Floor == it.ID || r.Wall == it.ID {
						avail = 0
						break
					}
				}
			}
			if avail == 0 {
				return false, ErrAdminItemPlaced
			}
			takeItem = min(itemCnt, avail)
		}

		takeCoins := min(req.Coins, p.Coins)
		takeFrags := min(req.Fragments, p.Fragments)
		takeTickets := min(req.Tickets, p.Inventory[catalog.PullToken])

		p.Coins -= takeCoins
		p.Fragments -= takeFrags
		if takeTickets > 0 {
			if p.Inventory[catalog.PullToken] -= takeTickets; p.Inventory[catalog.PullToken] == 0 {
				delete(p.Inventory, catalog.PullToken)
			}
		}
		if takeItem > 0 {
			if p.Inventory[it.ID] -= takeItem; p.Inventory[it.ID] == 0 {
				delete(p.Inventory, it.ID)
			}
		}

		changed := takeCoins > 0 || takeFrags > 0 || takeTickets > 0 || takeItem > 0
		res = AdminDeltaResult{
			UserID:       userID,
			Coins:        takeCoins,
			Fragments:    takeFrags,
			Tickets:      takeTickets,
			ItemID:       it.ID,
			ItemName:     it.Title(),
			ItemCount:    takeItem,
			CoinsAfter:   p.Coins,
			FragsAfter:   p.Fragments,
			TicketsAfter: p.Inventory[catalog.PullToken],
		}
		if req.Item != "" {
			res.ItemAfter = p.Inventory[it.ID]
		}
		return changed, nil
	})
	if err != nil {
		return AdminDeltaResult{}, err
	}
	return res, nil
}

// AdminRepairResult describes what a repair action changed on a player's save.
type AdminRepairResult struct {
	UserID       string
	Action       string
	ClearedOffer string
	StreakBefore int
	StreakAfter  int
	Changed      bool
}

// AdminRepair fixes stuck player state (pending offer, daily/weekly claims & today limits, or streak count).
func (s *Service) AdminRepair(userID, action string, streak int) (AdminRepairResult, error) {
	switch action {
	case RepairClearOffer, RepairClearClaims:
	case RepairSetStreak:
		if streak < 0 || streak > 1000 {
			return AdminRepairResult{}, ErrAdminBadStreak
		}
	default:
		return AdminRepairResult{}, ErrAdminBadRepair
	}

	var res AdminRepairResult
	_, _, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		res = AdminRepairResult{UserID: userID, Action: action}
		switch action {
		case RepairClearOffer:
			if p.Offer == "" {
				return false, nil
			}
			res.ClearedOffer = s.nameOf(p.Offer)
			p.Offer = ""
			res.Changed = true
			return true, nil
		case RepairClearClaims:
			if p.Claims.Daily == "" && p.Claims.Weekly == "" && p.Today.Day == "" {
				return false, nil
			}
			p.Claims.Daily = ""
			p.Claims.Weekly = ""
			p.Today = player.Today{}
			res.Changed = true
			return true, nil
		case RepairSetStreak:
			res.StreakBefore = p.Streak.Count
			res.StreakAfter = streak
			if streak == 0 {
				p.Streak = player.Streak{}
			} else {
				p.Streak = player.Streak{Count: streak, LastDay: wib.Day(now)}
				if streak > p.Achievements[AchMaxStreak] {
					p.Achievements[AchMaxStreak] = streak
				}
			}
			res.Changed = true
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		return AdminRepairResult{}, err
	}
	return res, nil
}
