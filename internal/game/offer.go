package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// What can go wrong with a waiting Galih and with extracted stats. All of them are things the player can fix, so they are bad input.
var (
	ErrNoOffer          = fmt.Errorf("%w: no Galih is waiting for a decision", ErrBadInput)
	ErrNothingToExtract = fmt.Errorf("%w: that Galih has no trained points", ErrBadInput)
	ErrTrainingBusy     = fmt.Errorf("%w: that Galih is in a heavy training", ErrBadInput)
	ErrTooManyExtracts  = fmt.Errorf("%w: too many extracted-stat items", ErrBadInput)
	ErrNoSuchExtract    = fmt.Errorf("%w: no such extracted-stat item", ErrBadInput)
	ErrNoRoomForStats   = fmt.Errorf("%w: nothing from that item fits that Galih", ErrBadInput)
)

// slotError is the refusal for a team slot that does not exist (slot counts from 0).
func slotError(slot, have int) error {
	return fmt.Errorf("%w: %w: slot %d (the player has %d)", ErrBadInput, ErrNoSuchGalih, slot+1, have)
}

// OfferSlot is one place in the team, with what a swap would cost there.
type OfferSlot struct {
	Slot      int // counts from 0
	Name      string
	Trained   catalog.Stats
	BondLevel int
	Progress  int
	Training  string // the stat of a heavy training under way ("" when none)
}

// Costly says whether swapping this Galih out would throw something away: trained points, bond, or a training in progress.
func (o OfferSlot) Costly() bool {
	return o.Trained.Total() > 0 || o.BondLevel > 0 || o.Progress > 0 || o.Training != ""
}

func (s *Service) slotOf(g player.Galih, slot int) OfferSlot {
	o := OfferSlot{Slot: slot, Name: s.nameOf(g.Variant), Trained: g.Trained, BondLevel: g.Bond.Level, Progress: g.Bond.Progress}
	if g.Training != nil {
		o.Training = g.Training.Stat
	}
	return o
}

// OfferView is the Galih that waits for a decision, and the places it could go.
type OfferView struct {
	Variant   string
	Name      string
	Rarity    catalog.Rarity
	Base      catalog.Stats
	Slots     []OfferSlot
	Fragments int // what turning it into fragments gives
	Price     int // what extracting a Galih's trained points costs
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
}

// fragmentsFor is how many fragments an item of a rarity turns into.
func (s *Service) fragmentsFor(id string) (int, catalog.Rarity) {
	it, ok := s.cat.Get(id)
	if !ok {
		return s.tune.Gacha.DuplicateFragments["common"], catalog.Common
	}
	return s.tune.Gacha.DuplicateFragments[string(it.Rarity)], it.Rarity
}

// Offer shows the Galih that waits for a decision.
func (s *Service) Offer(userID string) (OfferView, error) {
	var v OfferView
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		if p.Offer == "" {
			return false, ErrNoOffer
		}
		v = OfferView{Variant: p.Offer, Name: s.nameOf(p.Offer), Price: s.tune.Extract.Price}
		v.Fragments, v.Rarity = s.fragmentsFor(p.Offer)
		if it, ok := s.cat.Get(p.Offer); ok && it.BaseStats != nil {
			v.Base = *it.BaseStats
		}
		for n, g := range p.Galih {
			v.Slots = append(v.Slots, s.slotOf(g, n))
		}
		return false, nil
	})
	if err != nil {
		return OfferView{}, err
	}
	v.Settled, v.Unlocked = settled, unlocked
	return v, nil
}

// SwapResult is the answer to Swap.
type SwapResult struct {
	// NeedsConfirm is true when nothing was done because the Galih in that slot has something that would be lost and the player has not agreed yet.
	NeedsConfirm bool
	Slot         int    // counts from 0
	Variant      string // catalog ID of the incoming waiting Galih
	In           string
	Out          string
	Lost         OfferSlot // what the swapped-out Galih had
	Price        int       // what extracting its trained points would have cost
	Settled      []TrainDone
	Unlocked     []AchievementUnlocked
}

// Swap puts the waiting Galih into a team slot (counts from 0) in place of the Galih there, which is gone for good with its trained points,
// its bond and any training under way. When that Galih has any of these, the swap is only done with confirm; without it the answer says what would be lost.
func (s *Service) Swap(userID string, slot int, confirm bool) (SwapResult, error) {
	var res SwapResult
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		if p.Offer == "" {
			return false, ErrNoOffer
		}
		if slot < 0 || slot >= len(p.Galih) {
			return false, slotError(slot, len(p.Galih))
		}
		old := s.slotOf(p.Galih[slot], slot)
		res = SwapResult{Slot: slot, Variant: p.Offer, In: s.nameOf(p.Offer), Out: old.Name, Lost: old, Price: s.tune.Extract.Price}
		if old.Costly() && !confirm {
			res.NeedsConfirm = true
			return false, nil
		}
		var keepSpot *player.GalihSpot
		if slot == 0 {
			s.ensureMainSpot(p)
			if p.Galih[0].Spot != nil {
				cp := *p.Galih[0].Spot
				keepSpot = &cp
			}
		}
		p.Galih[slot] = player.Galih{Variant: p.Offer, Spot: keepSpot}
		p.Achievements[VariantAchievement(p.Offer)] = 1
		p.Offer = ""
		return true, nil
	})
	if err != nil {
		return SwapResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	return res, nil
}

// ScrapResult is the answer to Scrap.
type ScrapResult struct {
	Variant   string // catalog ID of the scrapped waiting Galih
	Name      string
	Fragments int // fragments it gave
	Total     int // fragments the player has now
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
}

// Scrap turns the waiting Galih into fragments, the same number a duplicate of its rarity gives.
func (s *Service) Scrap(userID string) (ScrapResult, error) {
	var res ScrapResult
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		if p.Offer == "" {
			return false, ErrNoOffer
		}
		n, _ := s.fragmentsFor(p.Offer)
		res = ScrapResult{Variant: p.Offer, Name: s.nameOf(p.Offer), Fragments: n}
		p.Fragments += n
		p.Offer = ""
		res.Total = p.Fragments
		return true, nil
	})
	if err != nil {
		return ScrapResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	return res, nil
}

// ExtractResult is the answer to Extract.
type ExtractResult struct {
	// NeedsConfirm is true when nothing was done because the player has not agreed to the price yet.
	NeedsConfirm bool
	Slot         int    // counts from 0
	Variant      string // catalog ID of the Galih being extracted
	Name         string
	Stats        catalog.Stats // the trained points that were (or would be) taken out
	Price        int
	Index        int // the new item's number (from 1) among the player's extracted-stat items
	Coins        int // coins left
	Settled      []TrainDone
	Unlocked     []AchievementUnlocked
}

// Extract takes all the trained points out of one Galih (slot counts from 0) into an item that costs Price coins, and sets the Galih's trained points back to zero.
// Its bond stays. The item can be used on any Galih with Apply. Without confirm nothing is done and the answer says what it would take and cost.
func (s *Service) Extract(userID string, slot int, confirm bool) (ExtractResult, error) {
	var res ExtractResult
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		if slot < 0 || slot >= len(p.Galih) {
			return false, slotError(slot, len(p.Galih))
		}
		g := &p.Galih[slot]
		price := s.tune.Extract.Price
		res = ExtractResult{Slot: slot, Variant: g.Variant, Name: s.nameOf(g.Variant), Stats: g.Trained, Price: price}
		switch {
		case g.Training != nil:
			return false, ErrTrainingBusy
		case g.Trained.Total() == 0:
			return false, ErrNothingToExtract
		case len(p.Extracts) >= player.MaxExtracts:
			return false, ErrTooManyExtracts
		case p.Coins < price:
			return false, ErrNotEnoughCoins
		case !confirm:
			res.NeedsConfirm = true
			return false, nil
		}
		p.Coins -= price
		p.Extracts = append(p.Extracts, g.Trained)
		g.Trained = catalog.Stats{}
		res.Index, res.Coins = len(p.Extracts), p.Coins
		return true, nil
	})
	if err != nil {
		return ExtractResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	return res, nil
}

// ApplyResult is the answer to Apply.
type ApplyResult struct {
	Item     int    // the item's number (from 1)
	Slot     int    // counts from 0
	Variant  string // catalog ID of the target Galih
	Name     string
	Moved    catalog.Stats // what went into the Galih
	Left     catalog.Stats // what stays in the item (zero when the item is used up)
	UsedUp   bool
	Trained  catalog.Stats // the Galih's trained points now
	Cap      int           // the most trained points one stat may have at its bond level
	Settled  []TrainDone
	Unlocked []AchievementUnlocked
}

// Apply puts the points of an extracted-stat item (item counts from 1) into a Galih (slot counts from 0), stat by stat, without passing the Galih's cap.
// What does not fit stays in the item, which is thrown away only when it is empty.
func (s *Service) Apply(userID string, item, slot int) (ApplyResult, error) {
	var res ApplyResult
	settled, unlocked, _, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		if item < 1 || item > len(p.Extracts) {
			return false, fmt.Errorf("%w: item %d (the player has %d)", ErrNoSuchExtract, item, len(p.Extracts))
		}
		if slot < 0 || slot >= len(p.Galih) {
			return false, slotError(slot, len(p.Galih))
		}
		g := &p.Galih[slot]
		capNow := s.tune.StatCap(g.Bond.Level)
		left := p.Extracts[item-1]
		var moved catalog.Stats
		for _, stat := range catalog.StatNames {
			have, _ := left.Get(stat)
			cur, _ := g.Trained.Get(stat)
			n := min(have, max(0, capNow-cur))
			g.Trained, _ = g.Trained.With(stat, cur+n)
			left, _ = left.With(stat, have-n)
			moved, _ = moved.With(stat, n)
		}
		if moved.Total() == 0 {
			return false, ErrNoRoomForStats
		}
		res = ApplyResult{Item: item, Slot: slot, Variant: g.Variant, Name: s.nameOf(g.Variant), Moved: moved, Left: left, Trained: g.Trained, Cap: capNow}
		if left.Total() == 0 {
			res.UsedUp = true
			p.Extracts = slices.Delete(p.Extracts, item-1, item)
		} else {
			p.Extracts[item-1] = left
		}
		return true, nil
	})
	if err != nil {
		return ApplyResult{}, err
	}
	res.Settled, res.Unlocked = settled, unlocked
	return res, nil
}

// ---- button IDs for offer actions and swap/extract confirmations ----

// OfferButtonKind identifies which button under /galih offer, swap or extract was pressed.
type OfferButtonKind string

const (
	ButtonOfferSwap      OfferButtonKind = "offer_swap"
	ButtonOfferScrap     OfferButtonKind = "offer_scrap"
	ButtonConfirmSwap    OfferButtonKind = "confirm_swap"
	ButtonConfirmExtract OfferButtonKind = "confirm_extract"
	ButtonCancel         OfferButtonKind = "cancel"
)

// OfferButton is the parsed payload of a game offer/confirmation button custom ID.
// Owner is the Discord user ID of the player who opened the prompt, so other people in a public channel cannot click it.
type OfferButton struct {
	Kind  OfferButtonKind
	Owner string
	Slot  int // counted from 0 (used by swap and extract buttons)
}

func OfferSwapButtonID(owner string, slot int) string {
	return fmt.Sprintf("galih:offer:swap:%s:%d", owner, slot)
}
func OfferScrapButtonID(owner string) string { return "galih:offer:scrap:" + owner }
func ConfirmSwapID(owner string, slot int) string {
	return fmt.Sprintf("galih:confirm:swap:%s:%d", owner, slot)
}
func ConfirmExtractID(owner string, slot int) string {
	return fmt.Sprintf("galih:confirm:extract:%s:%d", owner, slot)
}
func CancelOfferButtonID(owner string) string { return "galih:cancel:" + owner }

func isOwnerID(s string) bool {
	if s == "" || len(s) > 20 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// ParseOfferButton parses a Discord component custom ID produced by this package.
func ParseOfferButton(id string) (OfferButton, bool) {
	parts := strings.Split(id, ":")
	if len(parts) < 3 || parts[0] != "galih" {
		return OfferButton{}, false
	}
	switch {
	case len(parts) == 3 && parts[1] == "cancel" && isOwnerID(parts[2]):
		return OfferButton{Kind: ButtonCancel, Owner: parts[2]}, true
	case len(parts) == 4 && parts[1] == "offer" && parts[2] == "scrap" && isOwnerID(parts[3]):
		return OfferButton{Kind: ButtonOfferScrap, Owner: parts[3]}, true
	case len(parts) == 5 && isOwnerID(parts[3]):
		slot, err := strconv.Atoi(parts[4])
		if err != nil || slot < 0 || slot >= player.MaxGalih {
			return OfferButton{}, false
		}
		switch {
		case parts[1] == "offer" && parts[2] == "swap":
			return OfferButton{Kind: ButtonOfferSwap, Owner: parts[3], Slot: slot}, true
		case parts[1] == "confirm" && parts[2] == "swap":
			return OfferButton{Kind: ButtonConfirmSwap, Owner: parts[3], Slot: slot}, true
		case parts[1] == "confirm" && parts[2] == "extract":
			return OfferButton{Kind: ButtonConfirmExtract, Owner: parts[3], Slot: slot}, true
		}
	}
	return OfferButton{}, false
}
