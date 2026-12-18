// Package tuning holds every number that decides how generous the game is: reward sizes, the streak's grace, how fast bond grows, how far training can go.
//
// The numbers live in one file (assets/tuning.json), never in code, so balancing the game is editing that file. The file is read strictly:
// a misspelled field or a number that makes no sense is an error at start, not a surprise for a player. All numbers in the shipped file are placeholders until they are tuned by simulation.
package tuning

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Nadif243/fancord-bot/internal/wib"
)

// FormatVersion is the version number written in tuning.json.
const FormatVersion = 1

// Reward is what a daily or weekly claim gives: coins, and some of one food.
type Reward struct {
	Coins int    `json:"coins"`
	Food  string `json:"food,omitempty"` // a food item ID; empty means no food
	// FoodCount is how many of Food are given.
	FoodCount int `json:"food_count,omitempty"`
}

// Daily is the daily reward. The streak adds a little each day of the streak, up to a limit.
type Daily struct {
	Reward
	StreakBonusPerDay int `json:"streak_bonus_per_day"`
	StreakBonusMax    int `json:"streak_bonus_max"`
}

// CareRound is one press of "care all" in a day. The first round of the day pays the most; the next ones pay less, so extra play gives only a small bonus.
// When NoFood is true, the round is a free interaction that does not consume food and never adds to water-only decay days.
type CareRound struct {
	Coins       int  `json:"coins"`
	BondPercent int  `json:"bond_percent"` // how much of the full bond points the round gives (100 = all)
	NoFood      bool `json:"no_food,omitempty"`
}

// Care is feeding.
type Care struct {
	Rounds []CareRound `json:"rounds"`
	// WaterBond is the bond points free water gives (food gives what Foods says).
	WaterBond int `json:"water_bond"`
	// After this many days in a row on water only, each further such day costs WaterDecay bond progress. Food ends the run.
	WaterOnlyDaysBeforeDecay int `json:"water_only_days_before_decay"`
	WaterDecay               int `json:"water_decay"`
}

// Bond is how bond levels grow: reaching the next level takes NeedBase + NeedStep * level progress, so each level needs more than the last.
type Bond struct {
	NeedBase int `json:"need_base"`
	NeedStep int `json:"need_step"`
	MaxLevel int `json:"max_level"`
}

// Instant is the training that happens at once. PerDay is how many a player may do each day.
type Instant struct {
	Gain   int `json:"gain"`
	PerDay int `json:"per_day"`
	Coins  int `json:"coins"`
}

// Heavy is the training that takes hours and gives a bit more.
type Heavy struct {
	Gain  int `json:"gain"`
	Hours int `json:"hours"`
	Coins int `json:"coins"`
}

// Training: a trained stat can never pass the cap, which grows with bond level up to StatLimit.
type Training struct {
	StatLimit     int     `json:"stat_limit"`
	CapBase       int     `json:"cap_base"`
	CapPerBondLvl int     `json:"cap_per_bond_level"`
	Instant       Instant `json:"instant"`
	Heavy         Heavy   `json:"heavy"`
}

// ExtraRooms is how many rooms the shop sells: every player starts with one, and the game allows four.
const ExtraRooms = 3

// Shop is what the shop sells and for how much. Most of it rotates: every day a few chosen items are for sale, the same for everybody,
// and each player may buy only a few of each (so nobody has to be quick, and nobody can empty it for others).
type Shop struct {
	// Slots is how many rotating items are for sale each day.
	Slots int `json:"slots"`
	// Stock is how many copies of one rotating item a player may buy in a day, by rarity ("common", "rare").
	Stock map[string]int `json:"stock"`
	// Prices is the price in coins of one item, by rarity.
	Prices map[string]int `json:"prices"`
	// Overrides gives single items a price of their own (the foods, for example).
	Overrides map[string]int `json:"price_overrides,omitempty"`
	// Always lists the items that are for sale every day with no limit (food).
	Always []string `json:"always"`
	// Rooms is the price of the second, the third and the fourth room, in that order.
	Rooms []int `json:"rooms"`
}

// RareStep sets the rare drop percentage up through pull UpTo (1-based within a pity cycle).
type RareStep struct {
	UpTo    int `json:"up_to"`
	Percent int `json:"percent"`
}

// Gacha is the numbers of the pull machine.
type Gacha struct {
	// PullCost is the price of one pull in coins (a pull ticket pays for one pull as well).
	PullCost int `json:"pull_cost"`
	// RarePercent is the base/fallback chance in percent that one pull is rare (used when RareSteps is omitted or exceeded).
	RarePercent int `json:"rare_percent"`
	// RareSteps optionally varies the rare chance by pity count (pull 1..PityAfter-1 within a cycle).
	RareSteps []RareStep `json:"rare_steps,omitempty"`
	// PityAfter is the comfort rule: the PityAfter-th pull in a row without a rare is a rare for sure.
	PityAfter int `json:"pity_after"`
	// RareGalihPercent is the chance (1..99) that a rare drop is a Rare Galih rather than rare furniture/decor/style. 0 uses a flat pool.
	RareGalihPercent int `json:"rare_galih_percent,omitempty"`
	// DuplicateFragments is how many fragments a pull of something the player already has turns into, by rarity ("common", "rare").
	DuplicateFragments map[string]int `json:"duplicate_fragments"`
	// CraftCost is how many fragments make one pull ticket. A duplicate always gives fewer fragments than this, so a fragment is always worth less than a pull.
	CraftCost int `json:"craft_cost"`
}

// RareChance returns the rare drop chance (%) for the given 1-based pull number within the current pity cycle.
func (g Gacha) RareChance(pullInCycle int) int {
	for _, st := range g.RareSteps {
		if pullInCycle <= st.UpTo {
			return st.Percent
		}
	}
	return g.RarePercent
}

// Extract is the numbers of stat extraction.
type Extract struct {
	// Price is what extracting one Galih's trained stats into an item costs, in coins. It must be at least as much as any other price in the game.
	Price int `json:"price"`
}

// NormalStreamReward is the weighted random reward granted per normal stream claim.
type NormalStreamReward struct {
	BondMin      int   `json:"bond_min"`      // smallest bond value (e.g. 5); BondWeights[i] is the relative weight for BondMin+i
	BondWeights  []int `json:"bond_weights"`  // relative weights for each bond value from BondMin upward
	FragmentsMin int   `json:"fragments_min"` // uniform minimum fragments
	FragmentsMax int   `json:"fragments_max"` // uniform maximum fragments (inclusive)
}

// CollabStreamReward is the celebratory reward granted for confirmed special collabs in the weekly recap.
type CollabStreamReward struct {
	Groups    []string `json:"groups"`               // partner group/duo names that qualify (e.g. CHAER1Sé, YuuGuRe)
	Coins     int      `json:"coins"`                // coins granted
	Tickets   int      `json:"tickets"`              // pull crystals granted
	Food      string   `json:"food,omitempty"`       // optional food item ID
	FoodCount int      `json:"food_count,omitempty"` // copies of Food granted
}

// Stream is the numbers for stream tie-in rewards.
type Stream struct {
	ClaimDays int                `json:"claim_days"` // how many days a claim button remains valid
	Normal    NormalStreamReward `json:"normal"`
	Collab    CollabStreamReward `json:"collab"`
}

// EventShopItem is one limited-time item sold in a seasonal event shop.
// Limit caps how many copies one player may buy per event (0 means uncapped except single-ownership for styles).
type EventShopItem struct {
	Item  string `json:"item"`
	Price int    `json:"price"`
	Limit int    `json:"limit"`
}

// Event defines one scheduled seasonal event window (dates are WIB YYYY-MM-DD; end and claim_end are exclusive at 00:00 WIB).
type Event struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Theme      string          `json:"theme"`
	Start      string          `json:"start"`
	ClaimStart string          `json:"claim_start"`
	ClaimEnd   string          `json:"claim_end,omitempty"`
	End        string          `json:"end"`
	ClaimSets  []string        `json:"claim_sets"`
	Shop       []EventShopItem `json:"shop"`
}

// Active reports whether the event (and its event shop) is open at t.
func (e Event) Active(t time.Time) bool {
	d := wib.Day(t)
	return d >= e.Start && d < e.End
}

// EffectiveClaimEnd returns ClaimEnd when set, or falls back to End.
func (e Event) EffectiveClaimEnd() string {
	if e.ClaimEnd != "" {
		return e.ClaimEnd
	}
	return e.End
}

// ClaimOpen reports whether the event's free set claim window is open at t.
func (e Event) ClaimOpen(t time.Time) bool {
	d := wib.Day(t)
	return d >= e.ClaimStart && d < e.EffectiveClaimEnd()
}

// LastDay returns the final inclusive WIB day of the event (one calendar day before End).
func (e Event) LastDay() string {
	t, err := time.Parse(time.DateOnly, e.End)
	if err != nil {
		return e.End
	}
	return t.AddDate(0, 0, -1).Format(time.DateOnly)
}

// Tuning is the whole file.
type Tuning struct {
	Version int `json:"version"`
	Streak  struct {
		// GraceDays is how many whole days a player may miss without losing the streak.
		GraceDays int `json:"grace_days"`
	} `json:"streak"`
	Daily   Daily          `json:"daily"`
	Weekly  Reward         `json:"weekly"`
	Foods   map[string]int `json:"foods"` // food item ID -> bond points it gives
	Care    Care           `json:"care"`
	Bond    Bond           `json:"bond"`
	Train   Training       `json:"training"`
	Shop    Shop           `json:"shop"`
	Gacha   Gacha          `json:"gacha"`
	Extract Extract        `json:"extract"`
	Stream  Stream         `json:"stream"`
	Events  []Event        `json:"events,omitempty"`
}

// Parse reads and checks the file. It reports every problem it finds, so one run shows everything to fix.
func Parse(r io.Reader) (*Tuning, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read tuning: %w", err)
	}
	var t Tuning
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields() // a misspelled number would otherwise be ignored and left at zero
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("tuning is not valid: %w", err)
	}
	if dec.More() {
		return nil, errors.New("tuning is not valid: extra text after the closing brace")
	}
	if t.Version != FormatVersion {
		return nil, fmt.Errorf("tuning has format version %d, but this bot understands version %d", t.Version, FormatVersion)
	}
	if problems := t.check(); len(problems) > 0 {
		return nil, errors.New("tuning: " + strings.Join(problems, "; "))
	}
	return &t, nil
}

func (t *Tuning) check() []string {
	var bad []string
	add := func(format string, args ...any) { bad = append(bad, fmt.Sprintf(format, args...)) }
	inRange := func(name string, v, lo, hi int) {
		if v < lo || v > hi {
			add("%s is %d; it must be between %d and %d", name, v, lo, hi)
		}
	}

	inRange("streak.grace_days", t.Streak.GraceDays, 0, 14)

	for _, rw := range []struct {
		name string
		r    Reward
	}{{"daily", t.Daily.Reward}, {"weekly", t.Weekly}} {
		inRange(rw.name+".coins", rw.r.Coins, 0, 100000)
		switch {
		case rw.r.Food == "" && rw.r.FoodCount != 0:
			add("%s.food_count is %d but there is no %s.food", rw.name, rw.r.FoodCount, rw.name)
		case rw.r.Food != "":
			if _, ok := t.Foods[rw.r.Food]; !ok {
				add("%s.food %q is not listed under foods", rw.name, rw.r.Food)
			}
			inRange(rw.name+".food_count", rw.r.FoodCount, 1, 99)
		}
	}
	inRange("daily.streak_bonus_per_day", t.Daily.StreakBonusPerDay, 0, 10000)
	inRange("daily.streak_bonus_max", t.Daily.StreakBonusMax, 0, 100000)

	if len(t.Foods) == 0 {
		add("foods is empty: care would have nothing better than water")
	}
	for id, bond := range t.Foods {
		if !strings.HasPrefix(id, "food_") {
			add("foods: %q is not a food ID (food_...)", id)
		}
		inRange("foods."+id, bond, 1, 10000)
	}

	if n := len(t.Care.Rounds); n < 1 || n > 5 {
		add("care.rounds has %d entries; use 1 to 5 presses per day", n)
	}
	for i, r := range t.Care.Rounds {
		inRange(fmt.Sprintf("care.rounds[%d].coins", i), r.Coins, 0, 100000)
		inRange(fmt.Sprintf("care.rounds[%d].bond_percent", i), r.BondPercent, 0, 100)
	}
	if len(t.Care.Rounds) > 0 && t.Care.Rounds[0].BondPercent != 100 {
		add("care.rounds[0].bond_percent must be 100: the first press of the day gives the full amount")
	}
	inRange("care.water_bond", t.Care.WaterBond, 0, 10000)
	inRange("care.water_only_days_before_decay", t.Care.WaterOnlyDaysBeforeDecay, 1, 365)
	inRange("care.water_decay", t.Care.WaterDecay, 0, 10000)

	inRange("bond.need_base", t.Bond.NeedBase, 1, 100000)
	inRange("bond.need_step", t.Bond.NeedStep, 0, 100000)
	inRange("bond.max_level", t.Bond.MaxLevel, 1, 500)

	tr := t.Train
	inRange("training.stat_limit", tr.StatLimit, 1, 10000)
	inRange("training.cap_base", tr.CapBase, 1, 10000)
	inRange("training.cap_per_bond_level", tr.CapPerBondLvl, 0, 10000)
	if tr.CapBase > tr.StatLimit {
		add("training.cap_base %d is above training.stat_limit %d", tr.CapBase, tr.StatLimit)
	}
	inRange("training.instant.gain", tr.Instant.Gain, 1, 1000)
	inRange("training.instant.per_day", tr.Instant.PerDay, 1, 100)
	inRange("training.instant.coins", tr.Instant.Coins, 0, 100000)
	inRange("training.heavy.gain", tr.Heavy.Gain, 1, 1000)
	inRange("training.heavy.hours", tr.Heavy.Hours, 1, 72)
	inRange("training.heavy.coins", tr.Heavy.Coins, 0, 100000)
	if tr.Heavy.Gain < tr.Instant.Gain {
		add("training.heavy.gain %d is below training.instant.gain %d; heavy training must give a bit more", tr.Heavy.Gain, tr.Instant.Gain)
	}
	t.checkShop(inRange, add)
	t.checkGacha(inRange, add)
	t.checkExtract(inRange, add)
	t.checkStream(inRange, add)
	t.checkEvents(inRange, add)
	slices.Sort(bad)
	return bad
}

// shopRarities are the rarities the shop can sell: a special item comes only from events and the stream.
var shopRarities = []string{"common", "rare"}

func (t *Tuning) checkShop(inRange func(string, int, int, int), add func(string, ...any)) {
	sh := t.Shop
	inRange("shop.slots", sh.Slots, 1, 12)
	for _, kind := range []struct {
		name string
		m    map[string]int
		hi   int
	}{{"shop.stock", sh.Stock, 20}, {"shop.prices", sh.Prices, 1000000}} {
		for _, r := range shopRarities {
			v, ok := kind.m[r]
			if !ok {
				add("%s has no %q entry", kind.name, r)
				continue
			}
			inRange(kind.name+"."+r, v, 1, kind.hi)
		}
		for r := range kind.m {
			if !slices.Contains(shopRarities, r) {
				add("%s.%s: the shop sells only common and rare items", kind.name, r)
			}
		}
	}
	if sh.Prices["rare"] < sh.Prices["common"] {
		add("shop.prices: a rare item (%d) costs less than a common one (%d)", sh.Prices["rare"], sh.Prices["common"])
	}
	for id, price := range sh.Overrides {
		if id == "" {
			add("shop.price_overrides has an empty item ID")
		}
		inRange("shop.price_overrides."+id, price, 1, 1000000)
	}
	seen := map[string]bool{}
	for _, id := range sh.Always {
		switch {
		case id == "":
			add("shop.always has an empty item ID")
		case seen[id]:
			add("shop.always lists %q twice", id)
		}
		seen[id] = true
	}
	if len(sh.Rooms) != ExtraRooms {
		add("shop.rooms has %d prices; it needs %d (rooms 2, 3 and 4)", len(sh.Rooms), ExtraRooms)
	}
	for i, price := range sh.Rooms {
		inRange(fmt.Sprintf("shop.rooms[%d]", i), price, 1, 10000000)
		if i > 0 && price <= sh.Rooms[i-1] {
			add("shop.rooms[%d] is %d, not more than the room before it (%d): each room must cost more", i, price, sh.Rooms[i-1])
		}
	}
}

func (t *Tuning) checkGacha(inRange func(string, int, int, int), add func(string, ...any)) {
	g := t.Gacha
	inRange("gacha.pull_cost", g.PullCost, 1, 1000000)
	inRange("gacha.rare_percent", g.RarePercent, 1, 50)
	inRange("gacha.pity_after", g.PityAfter, 2, 500)
	if g.RareGalihPercent != 0 {
		inRange("gacha.rare_galih_percent", g.RareGalihPercent, 1, 99)
	}
	prevUpTo := 0
	for i, st := range g.RareSteps {
		name := fmt.Sprintf("gacha.rare_steps[%d]", i)
		inRange(name+".up_to", st.UpTo, 1, g.PityAfter-1)
		inRange(name+".percent", st.Percent, 1, 50)
		if st.UpTo <= prevUpTo {
			add("%s.up_to (%d) must be greater than the previous step (%d)", name, st.UpTo, prevUpTo)
		}
		prevUpTo = st.UpTo
	}
	inRange("gacha.craft_cost", g.CraftCost, 2, 1000)
	for _, r := range shopRarities {
		v, ok := g.DuplicateFragments[r]
		if !ok {
			add("gacha.duplicate_fragments has no %q entry", r)
			continue
		}
		inRange("gacha.duplicate_fragments."+r, v, 1, 1000)
		if v >= g.CraftCost {
			add("gacha.duplicate_fragments.%s is %d, not less than gacha.craft_cost (%d): a fragment must be worth less than a pull", r, v, g.CraftCost)
		}
	}
	for r := range g.DuplicateFragments {
		if !slices.Contains(shopRarities, r) {
			add("gacha.duplicate_fragments.%s: the gacha has only common and rare items", r)
		}
	}
	if g.DuplicateFragments["rare"] < g.DuplicateFragments["common"] {
		add("gacha.duplicate_fragments: a rare duplicate (%d) gives less than a common one (%d)", g.DuplicateFragments["rare"], g.DuplicateFragments["common"])
	}
}

// extractTimes is the minimum ratio of extract price to the dearest other price in the game (at least 1x).
const extractTimes = 1

func (t *Tuning) checkExtract(inRange func(string, int, int, int), add func(string, ...any)) {
	inRange("extract.price", t.Extract.Price, 1, 10000000)
	dearest := t.Gacha.PullCost
	for _, price := range t.Shop.Prices {
		dearest = max(dearest, price)
	}
	for _, price := range t.Shop.Overrides {
		dearest = max(dearest, price)
	}
	for _, price := range t.Shop.Rooms {
		dearest = max(dearest, price)
	}
	if t.Extract.Price < extractTimes*dearest {
		add("extract.price %d is less than the dearest other price (%d): moving trained stats must cost at least as much", t.Extract.Price, dearest)
	}
}

func (t *Tuning) checkStream(inRange func(string, int, int, int), add func(string, ...any)) {
	st := t.Stream
	inRange("stream.claim_days", st.ClaimDays, 1, 60)

	n := st.Normal
	inRange("stream.normal.bond_min", n.BondMin, 1, 1000)
	if len(n.BondWeights) == 0 || len(n.BondWeights) > 50 {
		add("stream.normal.bond_weights has %d entries; use 1 to 50", len(n.BondWeights))
	}
	for i, w := range n.BondWeights {
		inRange(fmt.Sprintf("stream.normal.bond_weights[%d]", i), w, 1, 10000)
	}
	inRange("stream.normal.fragments_min", n.FragmentsMin, 0, 1000)
	inRange("stream.normal.fragments_max", n.FragmentsMax, 0, 1000)
	if n.FragmentsMax < n.FragmentsMin {
		add("stream.normal.fragments_max (%d) is below fragments_min (%d)", n.FragmentsMax, n.FragmentsMin)
	}

	c := st.Collab
	inRange("stream.collab.coins", c.Coins, 0, 100000)
	inRange("stream.collab.tickets", c.Tickets, 0, 100)
	switch {
	case c.Food == "" && c.FoodCount != 0:
		add("stream.collab.food_count is %d but stream.collab.food is empty", c.FoodCount)
	case c.Food != "":
		if _, ok := t.Foods[c.Food]; !ok {
			add("stream.collab.food %q is not listed under foods", c.Food)
		}
		inRange("stream.collab.food_count", c.FoodCount, 1, 99)
	}
	for _, g := range c.Groups {
		if strings.TrimSpace(g) == "" {
			add("stream.collab.groups contains an empty group name")
		}
	}
}

func (t *Tuning) checkEvents(inRange func(string, int, int, int), add func(string, ...any)) {
	seenIDs := map[string]bool{}
	for idx, ev := range t.Events {
		prefix := fmt.Sprintf("events[%d]", idx)
		if strings.TrimSpace(ev.ID) == "" {
			add("%s.id is empty", prefix)
		} else if seenIDs[ev.ID] {
			add("%s.id %q is duplicated", prefix, ev.ID)
		} else {
			seenIDs[ev.ID] = true
		}
		if strings.TrimSpace(ev.Name) == "" {
			add("%s.name is empty", prefix)
		}
		if strings.TrimSpace(ev.Theme) == "" {
			add("%s.theme is empty", prefix)
		}
		_, errStart := time.Parse(time.DateOnly, ev.Start)
		if errStart != nil {
			add("%s.start %q is not YYYY-MM-DD", prefix, ev.Start)
		}
		_, errClaim := time.Parse(time.DateOnly, ev.ClaimStart)
		if errClaim != nil {
			add("%s.claim_start %q is not YYYY-MM-DD", prefix, ev.ClaimStart)
		}
		_, errEnd := time.Parse(time.DateOnly, ev.End)
		if errEnd != nil {
			add("%s.end %q is not YYYY-MM-DD", prefix, ev.End)
		}
		if ev.ClaimEnd != "" {
			_, errClaimEnd := time.Parse(time.DateOnly, ev.ClaimEnd)
			if errClaimEnd != nil {
				add("%s.claim_end %q is not YYYY-MM-DD", prefix, ev.ClaimEnd)
			} else {
				if errClaim == nil && ev.ClaimStart >= ev.ClaimEnd {
					add("%s.claim_start (%s) must be before claim_end (%s)", prefix, ev.ClaimStart, ev.ClaimEnd)
				}
				if errEnd == nil && ev.ClaimEnd > ev.End {
					add("%s.claim_end (%s) is after end (%s)", prefix, ev.ClaimEnd, ev.End)
				}
			}
		}
		if errStart == nil && errClaim == nil && ev.ClaimStart < ev.Start {
			add("%s.claim_start (%s) is before start (%s)", prefix, ev.ClaimStart, ev.Start)
		}
		if errClaim == nil && errEnd == nil && ev.ClaimStart >= ev.End {
			add("%s.claim_start (%s) must be before end (%s)", prefix, ev.ClaimStart, ev.End)
		}
		if errStart == nil && errEnd == nil && ev.Start >= ev.End {
			add("%s.start (%s) must be before end (%s)", prefix, ev.Start, ev.End)
		}
		if len(ev.ClaimSets) == 0 {
			add("%s.claim_sets must have at least one item set", prefix)
		}
		seenSets := map[string]bool{}
		for j, sid := range ev.ClaimSets {
			if strings.TrimSpace(sid) == "" {
				add("%s.claim_sets[%d] is empty", prefix, j)
			} else if seenSets[sid] {
				add("%s.claim_sets has duplicate %q", prefix, sid)
			} else {
				seenSets[sid] = true
			}
		}
		seenShop := map[string]bool{}
		for j, it := range ev.Shop {
			sp := fmt.Sprintf("%s.shop[%d]", prefix, j)
			if strings.TrimSpace(it.Item) == "" {
				add("%s.item is empty", sp)
			} else if seenShop[it.Item] {
				add("%s.item %q is duplicated", sp, it.Item)
			} else {
				seenShop[it.Item] = true
			}
			inRange(sp+".price", it.Price, 1, 100000)
			inRange(sp+".limit", it.Limit, 0, 99)
		}
		for prev := 0; prev < idx; prev++ {
			o := t.Events[prev]
			if ev.Start < o.End && o.Start < ev.End {
				add("events[%d] (%s) overlaps events[%d] (%s)", prev, o.ID, idx, ev.ID)
			}
		}
	}
}

// ActiveEvent returns the event whose [start, end) WIB window includes t.
func (t *Tuning) ActiveEvent(now time.Time) (Event, bool) {
	for _, ev := range t.Events {
		if ev.Active(now) {
			return ev, true
		}
	}
	return Event{}, false
}

// NextEvent returns the soonest upcoming event starting after t, if any.
func (t *Tuning) NextEvent(now time.Time) (Event, bool) {
	day := wib.Day(now)
	var best Event
	found := false
	for _, ev := range t.Events {
		if ev.Start > day && (!found || ev.Start < best.Start) {
			best = ev
			found = true
		}
	}
	return best, found
}

// Price is what one item costs: its own price when it has one, otherwise the price of its rarity. ok is false when neither exists (a rarity the shop does not sell).
func (t *Tuning) Price(id, rarity string) (price int, ok bool) {
	if p, has := t.Shop.Overrides[id]; has {
		return p, true
	}
	price, ok = t.Shop.Prices[rarity]
	return price, ok
}

// BondNeed is the progress needed to go from bond level `level` to the next one.
func (t *Tuning) BondNeed(level int) int { return t.Bond.NeedBase + t.Bond.NeedStep*level }

// StatCap is how many trained points one stat may have at a bond level.
func (t *Tuning) StatCap(bondLevel int) int {
	return min(t.Train.StatLimit, t.Train.CapBase+t.Train.CapPerBondLvl*bondLevel)
}

// BestFood picks the food in an inventory that gives the most bond (the lower ID on a tie, so the choice never changes between two looks).
func (t *Tuning) BestFood(inventory map[string]int) (id string, ok bool) {
	for food, bond := range t.Foods {
		if inventory[food] <= 0 {
			continue
		}
		if !ok || bond > t.Foods[id] || (bond == t.Foods[id] && food < id) {
			id, ok = food, true
		}
	}
	return id, ok
}
