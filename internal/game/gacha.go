package game

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// What can go wrong at the gacha. The first four are things the player can fix, so they are bad input.
var (
	ErrOfferPending       = fmt.Errorf("%w: a won Galih is still waiting for a decision", ErrBadInput)
	ErrNoTicket           = fmt.Errorf("%w: no pull ticket", ErrBadInput)
	ErrNotEnoughFragments = fmt.Errorf("%w: not enough fragments", ErrBadInput)
	ErrBadPayment         = fmt.Errorf("%w: pay with coins or a ticket", ErrBadInput)
	ErrEmptyPool          = errors.New("the gacha has nothing to give") // a fault of the data, not of the player
)

// How a pull may be paid.
const (
	PayAuto   = ""       // a ticket when the player has one, otherwise coins
	PayCoins  = "coins"  // coins, even when the player has tickets
	PayTicket = "ticket" // a ticket, and nothing else
)

// MaxCraft is the most tickets one crafting may make.
const MaxCraft = 99

// PityKey is the name of the gacha's counter in Player.Pity: how many pulls in a row gave no rare item.
const PityKey = "gacha"

// The achievement counters the gacha writes. A variant counts once it has been in the team.
const (
	AchPulls         = "gacha_pulls"
	AchVariantPrefix = "variant:"
)

// VariantAchievement is the achievement key of a Galih variant that has been in the player's team.
func VariantAchievement(variant string) string { return AchVariantPrefix + variant }

// Outcome is what a pull did for the player.
type Outcome string

const (
	OutcomeNew       Outcome = "new"       // the item went into the bag
	OutcomeTeam      Outcome = "team"      // a new Galih joined the team
	OutcomeOffer     Outcome = "offer"     // a new Galih waits for a decision because the team is full
	OutcomeDuplicate Outcome = "duplicate" // the player had it already, so it became fragments
)

// PoolEntry is one thing the gacha can give.
type PoolEntry struct {
	Name   string
	Kind   catalog.Kind
	Rarity catalog.Rarity
	Have   bool // the player has it (a variant in the team, a style, or any copy of furniture or decoration)
}

// RareStepView describes one pity-range rare chance step for display in /gacha info.
type RareStepView struct {
	From    int // 1-based pull number within a pity cycle
	To      int // inclusive
	Percent int
}

// GachaView is the gacha as one player sees it.
type GachaView struct {
	PullCost           int
	Coins              int
	Tickets            int
	Fragments          int
	CraftCost          int
	RarePercent        int            // player's current pull rare chance (%)
	RareSteps          []RareStepView // stepped rare curve when configured
	RareGalihPercent   int            // chance (%) a rare drop is a Rare Galih (0 = flat pool)
	PityAfter          int
	DuplicateFragments map[string]int
	Pulls              int    // pulls so far
	UntilRare          int    // pulls until the next rare is certain (1 means the very next one)
	Offer              string // the display name of a Galih waiting for a decision ("" when none)
	Pool               []PoolEntry
	Settled            []TrainDone
	Unlocked           []AchievementUnlocked
}

// hasGalih says whether a variant is in the player's team.
func hasGalih(p *player.Player, variant string) bool {
	return slices.ContainsFunc(p.Galih, func(g player.Galih) bool { return g.Variant == variant })
}

// have says whether the player has a pool item.
func (s *Service) have(p *player.Player, it catalog.Item) bool {
	if it.Kind == catalog.Galih {
		return hasGalih(p, it.ID) || p.Offer == it.ID
	}
	return s.owned(p, it) > 0
}

func (s *Service) gachaOf(p *player.Player) GachaView {
	g := s.tune.Gacha
	pullInCycle := p.Pity[PityKey] + 1
	curRare := g.RareChance(pullInCycle)
	if pullInCycle >= g.PityAfter {
		curRare = 100
	}
	v := GachaView{
		PullCost: g.PullCost, Coins: p.Coins, Tickets: p.Inventory[catalog.PullToken], Fragments: p.Fragments, CraftCost: g.CraftCost,
		RarePercent: curRare, RareGalihPercent: g.RareGalihPercent, PityAfter: g.PityAfter, DuplicateFragments: map[string]int{}, Pulls: p.Achievements[AchPulls],
		UntilRare: max(1, g.PityAfter-p.Pity[PityKey]),
	}
	prev := 1
	for _, st := range g.RareSteps {
		v.RareSteps = append(v.RareSteps, RareStepView{From: prev, To: st.UpTo, Percent: st.Percent})
		prev = st.UpTo + 1
	}
	if len(v.RareSteps) > 0 && prev < g.PityAfter {
		v.RareSteps = append(v.RareSteps, RareStepView{From: prev, To: g.PityAfter - 1, Percent: g.RarePercent})
	}
	for r, n := range g.DuplicateFragments {
		v.DuplicateFragments[r] = n
	}
	if p.Offer != "" {
		v.Offer = s.nameOf(p.Offer)
	}
	for _, it := range s.cat.GachaPool() {
		v.Pool = append(v.Pool, PoolEntry{Name: it.Title(), Kind: it.Kind, Rarity: it.Rarity, Have: s.have(p, it)})
	}
	return v
}

// Gacha shows the gacha: what a pull costs, the chances, the comfort rule, what the player has, and what can be pulled.
func (s *Service) Gacha(userID string) (GachaView, error) {
	var view GachaView
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		view = s.gachaOf(p)
		return false, nil
	})
	if err != nil {
		return GachaView{}, err
	}
	view.Settled, view.Unlocked = settled, unlocked
	return view, nil
}

// PullResult is the answer to Pull.
type PullResult struct {
	Item      string
	Name      string
	Kind      catalog.Kind
	Rarity    catalog.Rarity
	Set       string // display name of the item set this belongs to ("" when standalone)
	Outcome   Outcome
	Slot      int  // the team place (from 1) a new Galih took; 0 otherwise
	Fragments int  // fragments this pull gave (a duplicate)
	Forced    bool // the comfort rule decided this pull: it is rare for sure
	Ticket    bool // paid with a ticket (otherwise with coins)
	Spent     int  // coins paid (0 for a ticket)
	Coins     int  // coins left
	Tickets   int  // tickets left
	Total     int  // fragments the player has now
	UntilRare int  // pulls until the next rare is certain
	Pulls     int  // pulls so far, this one included
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
}

// Pull makes one pull. pay says how to pay (PayAuto, PayCoins or PayTicket). The payment, the item, the pity counter and the achievements are saved together or not at all.
func (s *Service) Pull(userID, pay string) (PullResult, error) {
	if pay != PayAuto && pay != PayCoins && pay != PayTicket {
		return PullResult{}, ErrBadPayment
	}
	var common, rare, rareGalih, rareOther []catalog.Item
	for _, it := range s.cat.GachaPool() {
		if it.Rarity == catalog.Rare {
			rare = append(rare, it)
			if it.Kind == catalog.Galih {
				rareGalih = append(rareGalih, it)
			} else {
				rareOther = append(rareOther, it)
			}
		} else {
			common = append(common, it)
		}
	}
	g := s.tune.Gacha
	var res PullResult
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		if p.Offer != "" {
			return false, ErrOfferPending
		}
		if len(common) == 0 && len(rare) == 0 {
			return false, ErrEmptyPool
		}
		tickets := p.Inventory[catalog.PullToken]
		useTicket := tickets > 0
		switch pay {
		case PayTicket:
			if tickets < 1 {
				return false, ErrNoTicket
			}
		case PayCoins:
			useTicket = false
		}
		if !useTicket && p.Coins < g.PullCost {
			return false, ErrNotEnoughCoins
		}

		// the rarity: certain after enough pulls without a rare, otherwise by stepped/base chance
		pullInCycle := p.Pity[PityKey] + 1
		forced := pullInCycle >= g.PityAfter
		wantRare := forced || s.pick(100) < g.RareChance(pullInCycle)
		list := common
		if wantRare {
			list = rare
			if g.RareGalihPercent > 0 && len(rareGalih) > 0 && len(rareOther) > 0 {
				if s.pick(100) < g.RareGalihPercent {
					list = rareGalih
				} else {
					list = rareOther
				}
			}
		}
		if len(list) == 0 { // a rarity with nothing in it (the asset check refuses that file; this only keeps the game standing)
			if wantRare {
				list = common
			} else {
				list = rare
			}
			forced = false
		}
		it := list[s.pick(len(list))]

		// pay
		if useTicket {
			if p.Inventory[catalog.PullToken]--; p.Inventory[catalog.PullToken] == 0 {
				delete(p.Inventory, catalog.PullToken)
			}
		} else {
			p.Coins -= g.PullCost
		}

		// the pity counter
		if it.Rarity == catalog.Rare {
			p.Pity[PityKey] = 0
		} else {
			p.Pity[PityKey]++
		}
		p.Achievements[AchPulls]++

		// what the item does for the player
		res = PullResult{Item: it.ID, Name: it.Title(), Kind: it.Kind, Rarity: it.Rarity, Set: SetName(it.Set), Forced: forced && it.Rarity == catalog.Rare, Ticket: useTicket}
		duplicate := false
		switch it.Kind {
		case catalog.Galih:
			switch {
			case hasGalih(p, it.ID):
				duplicate = true
			case len(p.Galih) < player.MaxGalih:
				p.Galih = append(p.Galih, player.Galih{Variant: it.ID})
				p.Achievements[VariantAchievement(it.ID)] = 1
				res.Outcome, res.Slot = OutcomeTeam, len(p.Galih)
			default:
				p.Offer = it.ID
				res.Outcome = OutcomeOffer
			}
		case catalog.Floor, catalog.Wall:
			if s.owned(p, it) > 0 {
				duplicate = true
			} else {
				p.Inventory[it.ID]++
				res.Outcome = OutcomeNew
			}
		default: // furniture and decoration: another copy can always be used
			p.Inventory[it.ID]++
			res.Outcome = OutcomeNew
		}
		if duplicate {
			res.Outcome = OutcomeDuplicate
			res.Fragments = g.DuplicateFragments[string(it.Rarity)]
			p.Fragments += res.Fragments
		}

		if !useTicket {
			res.Spent = g.PullCost
		}
		res.Coins, res.Tickets, res.Total = p.Coins, p.Inventory[catalog.PullToken], p.Fragments
		res.Pulls = p.Achievements[AchPulls]
		res.UntilRare = max(1, g.PityAfter-p.Pity[PityKey])
		return true, nil
	})
	if err != nil {
		return PullResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	return res, nil
}

// CraftResult is the answer to Craft.
type CraftResult struct {
	Count     int // tickets made
	Spent     int // fragments used
	Fragments int // fragments left
	Tickets   int // tickets now
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
}

// Craft turns fragments into pull tickets, CraftCost fragments for each.
func (s *Service) Craft(userID string, count int) (CraftResult, error) {
	if count < 1 || count > MaxCraft {
		return CraftResult{}, fmt.Errorf("%w: cannot craft %d", ErrBadInput, count)
	}
	var res CraftResult
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		cost := s.tune.Gacha.CraftCost * count
		if p.Fragments < cost {
			return false, ErrNotEnoughFragments
		}
		p.Fragments -= cost
		p.Inventory[catalog.PullToken] += count
		res = CraftResult{Count: count, Spent: cost, Fragments: p.Fragments, Tickets: p.Inventory[catalog.PullToken]}
		return true, nil
	})
	if err != nil {
		return CraftResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	return res, nil
}
