package game

import (
	"fmt"
	"slices"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/wib"
)

// Counter and state keys stored inside Player.Achievements (all non-negative ints, v1-compatible).
const (
	AchMaxStreak    = "max_streak"
	AchTrainedTotal = "trained_total"
	AchVisitsTotal  = "visits_total"
	achStatePrefix  = "ach:"
)

// AchievementState says whether one achievement is locked, unlocked and waiting to be claimed, or already claimed.
type AchievementState int

const (
	AchLocked  AchievementState = 0
	AchReady   AchievementState = 1
	AchClaimed AchievementState = 2
)

// AchievementCategory groups achievements into pages inside /galih achievements.
type AchievementCategory string

const (
	AchCatDaily      AchievementCategory = "harian"
	AchCatTrainGacha AchievementCategory = "latihan"
	AchCatCollection AchievementCategory = "koleksi"
)

// AchievementCategories is the display order of tabs in /galih achievements.
var AchievementCategories = []AchievementCategory{
	AchCatDaily,
	AchCatTrainGacha,
	AchCatCollection,
}

// Achievement claim errors (all bad input / player-facing refusals).
var (
	ErrUnknownAchievement      = fmt.Errorf("%w: unknown achievement", ErrBadInput)
	ErrAchievementLocked       = fmt.Errorf("%w: achievement is not unlocked yet", ErrBadInput)
	ErrAchievementClaimed      = fmt.Errorf("%w: achievement reward already claimed", ErrBadInput)
	ErrNoClaimableAchievements = fmt.Errorf("%w: no achievements ready to claim", ErrBadInput)
)

// AchievementReward is the one-time payout granted when a player claims an achievement.
type AchievementReward struct {
	Coins     int
	Fragments int
	Tickets   int
	Food      string
	FoodName  string
	FoodCount int
}

// AchievementFoodGrant is one food stack granted across one or more claimed achievements.
type AchievementFoodGrant struct {
	ID    string
	Name  string
	Count int
}

// AchievementUnlocked is a lightweight summary of an achievement or item set that just unlocked during a command.
type AchievementUnlocked struct {
	ID     string
	Name   string
	Reward AchievementReward
	IsSet  bool // true when this unlock is a completed Item Set (claimed in /room sets)
}

// AchievementView is one achievement as shown in /galih achievements.
type AchievementView struct {
	ID       string
	Category AchievementCategory
	Name     string
	Desc     string
	Progress int
	Target   int
	State    AchievementState
	Reward   AchievementReward
}

// AchievementsView is the full achievement overview for one player.
type AchievementsView struct {
	Items     []AchievementView
	Total     int
	Completed int // ready + claimed
	Claimed   int
	Ready     int
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
}

// AchievementClaimResult is the outcome of claiming one achievement or all ready achievements.
type AchievementClaimResult struct {
	Claimed   []AchievementUnlocked
	Coins     int
	Fragments int
	Tickets   int
	Foods     []AchievementFoodGrant
	ReadyLeft int
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
}

type achievementDef struct {
	id       string
	category AchievementCategory
	name     string
	desc     func(target int) string
	target   func(s *Service) int
	progress func(s *Service, p *player.Player) int
	reward   AchievementReward
}

func fixedTarget(n int) func(*Service) int { return func(*Service) int { return n } }
func fixedDesc(s string) func(int) string  { return func(int) string { return s } }

var achievementDefs = []achievementDef{
	// ---- Category 1: Harian & Kunjungan (10) ----
	{
		id: "streak_1", category: AchCatDaily, name: "Rajin Harian I",
		desc:     fixedDesc("Capai streak harian 7 hari"),
		target:   fixedTarget(7),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchMaxStreak] },
		reward:   AchievementReward{Coins: 60, Food: "food_dango", FoodCount: 2},
	},
	{
		id: "streak_2", category: AchCatDaily, name: "Rajin Harian II",
		desc:     fixedDesc("Capai streak harian 14 hari"),
		target:   fixedTarget(14),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchMaxStreak] },
		reward:   AchievementReward{Coins: 100, Fragments: 3},
	},
	{
		id: "streak_3", category: AchCatDaily, name: "Rajin Harian III",
		desc:     fixedDesc("Capai streak harian 30 hari"),
		target:   fixedTarget(30),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchMaxStreak] },
		reward:   AchievementReward{Coins: 200, Tickets: 1},
	},
	{
		id: "streak_4", category: AchCatDaily, name: "Rajin Harian IV",
		desc:     fixedDesc("Capai streak harian 60 hari"),
		target:   fixedTarget(60),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchMaxStreak] },
		reward:   AchievementReward{Coins: 300, Tickets: 2},
	},
	{
		id: "streak_5", category: AchCatDaily, name: "Rajin Harian V",
		desc:     fixedDesc("Capai streak harian 100 hari"),
		target:   fixedTarget(100),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchMaxStreak] },
		reward:   AchievementReward{Coins: 500, Tickets: 3, Food: "food_bamboo", FoodCount: 2},
	},
	{
		id: "visit_1", category: AchCatDaily, name: "Tamu Ramah I",
		desc:     fixedDesc("Kunjungi kamar pemain lain 5 kali (maks 1×/pemain/hari)"),
		target:   fixedTarget(5),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchVisitsTotal] },
		reward:   AchievementReward{Coins: 40, Food: "food_berry", FoodCount: 2},
	},
	{
		id: "visit_2", category: AchCatDaily, name: "Tamu Ramah II",
		desc:     fixedDesc("Kunjungi kamar pemain lain 15 kali (maks 1×/pemain/hari)"),
		target:   fixedTarget(15),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchVisitsTotal] },
		reward:   AchievementReward{Coins: 80, Food: "food_dango", FoodCount: 2},
	},
	{
		id: "visit_3", category: AchCatDaily, name: "Tamu Ramah III",
		desc:     fixedDesc("Kunjungi kamar pemain lain 35 kali (maks 1×/pemain/hari)"),
		target:   fixedTarget(35),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchVisitsTotal] },
		reward:   AchievementReward{Coins: 120, Fragments: 5},
	},
	{
		id: "visit_4", category: AchCatDaily, name: "Tamu Ramah IV",
		desc:     fixedDesc("Kunjungi kamar pemain lain 75 kali (maks 1×/pemain/hari)"),
		target:   fixedTarget(75),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchVisitsTotal] },
		reward:   AchievementReward{Coins: 200, Tickets: 1},
	},
	{
		id: "visit_5", category: AchCatDaily, name: "Tamu Ramah V",
		desc:     fixedDesc("Kunjungi kamar pemain lain 150 kali (maks 1×/pemain/hari)"),
		target:   fixedTarget(150),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchVisitsTotal] },
		reward:   AchievementReward{Coins: 300, Tickets: 2},
	},

	// ---- Category 2: Latihan & Gacha (10) ----
	{
		id: "train_1", category: AchCatTrainGacha, name: "Pelatih Tekun I",
		desc:     fixedDesc("Kumpulkan 30 poin stat dari latihan"),
		target:   fixedTarget(30),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchTrainedTotal] },
		reward:   AchievementReward{Coins: 60, Food: "food_dango", FoodCount: 2},
	},
	{
		id: "train_2", category: AchCatTrainGacha, name: "Pelatih Tekun II",
		desc:     fixedDesc("Kumpulkan 100 poin stat dari latihan"),
		target:   fixedTarget(100),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchTrainedTotal] },
		reward:   AchievementReward{Coins: 120, Food: "food_fish_cake", FoodCount: 2},
	},
	{
		id: "train_3", category: AchCatTrainGacha, name: "Pelatih Tekun III",
		desc:     fixedDesc("Kumpulkan 250 poin stat dari latihan"),
		target:   fixedTarget(250),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchTrainedTotal] },
		reward:   AchievementReward{Coins: 200, Fragments: 5, Food: "food_bamboo", FoodCount: 2},
	},
	{
		id: "train_4", category: AchCatTrainGacha, name: "Pelatih Tekun IV",
		desc:     fixedDesc("Kumpulkan 500 poin stat dari latihan"),
		target:   fixedTarget(500),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchTrainedTotal] },
		reward:   AchievementReward{Coins: 300, Tickets: 1, Food: "food_bamboo", FoodCount: 3},
	},
	{
		id: "train_5", category: AchCatTrainGacha, name: "Pelatih Tekun V",
		desc:     fixedDesc("Kumpulkan 1.000 poin stat dari latihan"),
		target:   fixedTarget(1000),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchTrainedTotal] },
		reward:   AchievementReward{Coins: 500, Tickets: 3, Food: "food_bamboo", FoodCount: 5},
	},
	{
		id: "gacha_1", category: AchCatTrainGacha, name: "Penggemar Gacha I",
		desc:     fixedDesc("Lakukan 10 pull gacha"),
		target:   fixedTarget(10),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchPulls] },
		reward:   AchievementReward{Coins: 50, Fragments: 3},
	},
	{
		id: "gacha_2", category: AchCatTrainGacha, name: "Penggemar Gacha II",
		desc:     fixedDesc("Lakukan 30 pull gacha"),
		target:   fixedTarget(30),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchPulls] },
		reward:   AchievementReward{Coins: 100, Fragments: 5},
	},
	{
		id: "gacha_3", category: AchCatTrainGacha, name: "Penggemar Gacha III",
		desc:     fixedDesc("Lakukan 75 pull gacha"),
		target:   fixedTarget(75),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchPulls] },
		reward:   AchievementReward{Coins: 150, Tickets: 1},
	},
	{
		id: "gacha_4", category: AchCatTrainGacha, name: "Penggemar Gacha IV",
		desc:     fixedDesc("Lakukan 150 pull gacha"),
		target:   fixedTarget(150),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchPulls] },
		reward:   AchievementReward{Coins: 250, Tickets: 2},
	},
	{
		id: "gacha_5", category: AchCatTrainGacha, name: "Penggemar Gacha V",
		desc:     fixedDesc("Lakukan 300 pull gacha"),
		target:   fixedTarget(300),
		progress: func(_ *Service, p *player.Player) int { return p.Achievements[AchPulls] },
		reward:   AchievementReward{Coins: 400, Tickets: 3},
	},

	// ---- Category 3: Koleksi & Rumah (8; Item Sets added in 8B) ----
	{
		id: "galih_team", category: AchCatCollection, name: "Tim Penuh",
		desc:     func(t int) string { return fmt.Sprintf("Miliki %d Galih di tim", t) },
		target:   fixedTarget(player.MaxGalih),
		progress: func(_ *Service, p *player.Player) int { return len(p.Galih) },
		reward:   AchievementReward{Coins: 100, Food: "food_dango", FoodCount: 3},
	},
	{
		id: "galih_rare", category: AchCatCollection, name: "Kolektor Galih Langka",
		desc: func(t int) string { return fmt.Sprintf("Rekrut semua %d Galih Langka ke tim", t) },
		target: func(s *Service) int {
			n := 0
			for _, it := range s.cat.Live(catalog.Galih) {
				if it.Rarity == catalog.Rare {
					n++
				}
			}
			return n
		},
		progress: func(s *Service, p *player.Player) int {
			n := 0
			for _, it := range s.cat.Live(catalog.Galih) {
				if it.Rarity == catalog.Rare && p.Achievements[VariantAchievement(it.ID)] > 0 {
					n++
				}
			}
			return n
		},
		reward: AchievementReward{Coins: 400, Tickets: 3},
	},
	{
		id: "galih_all", category: AchCatCollection, name: "Semua Varian Galih",
		desc:   func(t int) string { return fmt.Sprintf("Rekrut semua %d varian Galih ke tim", t) },
		target: func(s *Service) int { return len(s.cat.Live(catalog.Galih)) },
		progress: func(s *Service, p *player.Player) int {
			n := 0
			for _, it := range s.cat.Live(catalog.Galih) {
				if p.Achievements[VariantAchievement(it.ID)] > 0 {
					n++
				}
			}
			return n
		},
		reward: AchievementReward{Coins: 600, Tickets: 5},
	},
	{
		id: "rooms_all", category: AchCatCollection, name: "Rumah Lengkap",
		desc:     func(t int) string { return fmt.Sprintf("Buka semua %d kamar", t) },
		target:   fixedTarget(player.MaxRooms),
		progress: func(_ *Service, p *player.Player) int { return len(p.Rooms) },
		reward:   AchievementReward{Coins: 350, Tickets: 2},
	},
	{
		id: "cat_floors", category: AchCatCollection, name: "Kolektor Lantai",
		desc:     func(t int) string { return fmt.Sprintf("Miliki semua %d gaya lantai", t) },
		target:   func(s *Service) int { return s.livePermanentCount(catalog.Floor) },
		progress: func(s *Service, p *player.Player) int { return s.countOwnedKind(p, catalog.Floor) },
		reward:   AchievementReward{Coins: 250, Tickets: 2},
	},
	{
		id: "cat_walls", category: AchCatCollection, name: "Kolektor Dinding",
		desc:     func(t int) string { return fmt.Sprintf("Miliki semua %d gaya dinding", t) },
		target:   func(s *Service) int { return s.livePermanentCount(catalog.Wall) },
		progress: func(s *Service, p *player.Player) int { return s.countOwnedKind(p, catalog.Wall) },
		reward:   AchievementReward{Coins: 250, Tickets: 2},
	},
	{
		id: "cat_furniture", category: AchCatCollection, name: "Kolektor Furnitur",
		desc:     func(t int) string { return fmt.Sprintf("Miliki semua %d furnitur", t) },
		target:   func(s *Service) int { return s.livePermanentCount(catalog.Furniture) },
		progress: func(s *Service, p *player.Player) int { return s.countOwnedKind(p, catalog.Furniture) },
		reward:   AchievementReward{Coins: 350, Tickets: 3},
	},
	{
		id: "cat_decor", category: AchCatCollection, name: "Kolektor Dekorasi",
		desc:     func(t int) string { return fmt.Sprintf("Miliki semua %d dekorasi dinding", t) },
		target:   func(s *Service) int { return s.livePermanentCount(catalog.WallDecor) },
		progress: func(s *Service, p *player.Player) int { return s.countOwnedKind(p, catalog.WallDecor) },
		reward:   AchievementReward{Coins: 300, Tickets: 2},
	},
}

func achStateKey(id string) string { return achStatePrefix + id }

func (s *Service) livePermanentCount(kind catalog.Kind) int {
	n := 0
	for _, it := range s.cat.Live(kind) {
		if it.Rarity != catalog.Special {
			n++
		}
	}
	return n
}

func (s *Service) countOwnedKind(p *player.Player, kind catalog.Kind) int {
	n := 0
	for _, it := range s.cat.Live(kind) {
		if it.Rarity == catalog.Special {
			continue
		}
		if s.owned(p, it) > 0 {
			n++
		}
	}
	return n
}

func (s *Service) resolveReward(r AchievementReward) AchievementReward {
	if r.Food != "" && r.FoodName == "" {
		r.FoodName = s.nameOf(r.Food)
	}
	return r
}

// syncAchievements ensures counters that were added later (max_streak, trained_total) and team variants
// reflect any progress already present in older saves. Returns true when p.Achievements was modified.
func (s *Service) syncAchievements(p *player.Player) bool {
	if p.Achievements == nil {
		p.Achievements = map[string]int{}
	}
	changed := false
	if p.Streak.Count > p.Achievements[AchMaxStreak] {
		p.Achievements[AchMaxStreak] = p.Streak.Count
		changed = true
	}
	trainedFloor := 0
	for _, g := range p.Galih {
		trainedFloor += g.Trained.Total()
		if g.Variant != "" && p.Achievements[VariantAchievement(g.Variant)] == 0 {
			p.Achievements[VariantAchievement(g.Variant)] = 1
			changed = true
		}
	}
	for _, ex := range p.Extracts {
		trainedFloor += ex.Total()
	}
	if trainedFloor > p.Achievements[AchTrainedTotal] {
		p.Achievements[AchTrainedTotal] = trainedFloor
		changed = true
	}
	return changed
}

// evalAchievements checks every achievement definition against p, marks newly completed ones as AchReady (1),
// and returns the newly unlocked entries (so the calling command can show a one-time unlock banner).
func (s *Service) evalAchievements(p *player.Player) ([]AchievementUnlocked, bool) {
	synced := s.syncAchievements(p)
	var unlocked []AchievementUnlocked
	for _, def := range achievementDefs {
		key := achStateKey(def.id)
		if p.Achievements[key] != int(AchLocked) {
			continue
		}
		target := def.target(s)
		if target <= 0 {
			continue
		}
		if def.progress(s, p) >= target {
			p.Achievements[key] = int(AchReady)
			unlocked = append(unlocked, AchievementUnlocked{
				ID:     def.id,
				Name:   def.name,
				Reward: s.resolveReward(def.reward),
			})
		}
	}
	setUnlocked, setChanged := s.evalSets(p)
	unlocked = append(unlocked, setUnlocked...)
	return unlocked, synced || setChanged || len(unlocked) > 0
}

// countUnclaimedAchievements returns how many achievements are currently in AchReady state.
func countUnclaimedAchievements(p player.Player) int {
	n := 0
	for _, def := range achievementDefs {
		if p.Achievements[achStateKey(def.id)] == int(AchReady) {
			n++
		}
	}
	return n
}

// recordVisit credits viewer with a daily-unique room/house visit to owner (at most once per target per WIB day).
// If viewer has not started the game, nothing is changed and no error is returned.
func (s *Service) recordVisit(viewer, owner string) []AchievementUnlocked {
	if viewer == "" || owner == "" || viewer == owner || !player.ValidUserID(owner) {
		return nil
	}
	var unlocked []AchievementUnlocked
	err := s.saves.Update(viewer, func(p *player.Player, exists bool) (bool, error) {
		if !exists {
			return false, nil
		}
		today := wib.Day(s.now())
		resetDay(p, today)
		changed := false
		if !slices.Contains(p.Today.Visited, owner) {
			p.Today.Visited = append(p.Today.Visited, owner)
			if p.Achievements == nil {
				p.Achievements = map[string]int{}
			}
			p.Achievements[AchVisitsTotal]++
			changed = true
		}
		var evalChanged bool
		unlocked, evalChanged = s.evalAchievements(p)
		return changed || evalChanged, nil
	})
	if err != nil {
		s.log.Warn("could not record room visit", "viewer", viewer, "owner", owner, "err", err)
		return nil
	}
	return unlocked
}

func (s *Service) achievementsOf(p *player.Player) AchievementsView {
	v := AchievementsView{
		Items: make([]AchievementView, 0, len(achievementDefs)),
		Total: len(achievementDefs),
	}
	for _, def := range achievementDefs {
		target := def.target(s)
		prog := def.progress(s, p)
		state := AchievementState(p.Achievements[achStateKey(def.id)])
		if state >= AchReady && prog < target {
			prog = target
		}
		if prog > target && target > 0 {
			prog = target
		}
		switch state {
		case AchReady:
			v.Ready++
			v.Completed++
		case AchClaimed:
			v.Claimed++
			v.Completed++
		}
		v.Items = append(v.Items, AchievementView{
			ID:       def.id,
			Category: def.category,
			Name:     def.name,
			Desc:     def.desc(target),
			Progress: prog,
			Target:   target,
			State:    state,
			Reward:   s.resolveReward(def.reward),
		})
	}
	return v
}

// Achievements returns all achievements and their progress/claim status for userID.
func (s *Service) Achievements(userID string) (AchievementsView, error) {
	var view AchievementsView
	settled, unlocked, p, err := s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		return false, nil
	})
	if err != nil {
		return AchievementsView{}, err
	}
	view = s.achievementsOf(&p)
	view.Settled = settled
	view.Unlocked = unlocked
	return view, nil
}

func findAchievementDef(id string) (achievementDef, bool) {
	for _, def := range achievementDefs {
		if def.id == id {
			return def, true
		}
	}
	return achievementDef{}, false
}

func (s *Service) grantAchievementReward(p *player.Player, r AchievementReward, foodMap map[string]int) {
	if r.Coins > 0 {
		p.Coins += r.Coins
	}
	if r.Fragments > 0 {
		p.Fragments += r.Fragments
	}
	if r.Tickets > 0 {
		p.Inventory[catalog.PullToken] += r.Tickets
	}
	if r.Food != "" && r.FoodCount > 0 {
		p.Inventory[r.Food] += r.FoodCount
		if foodMap != nil {
			foodMap[r.Food] += r.FoodCount
		}
	}
}

func (s *Service) buildFoodGrants(foodMap map[string]int) []AchievementFoodGrant {
	if len(foodMap) == 0 {
		return nil
	}
	out := make([]AchievementFoodGrant, 0, len(foodMap))
	// Preserve catalog order so food lists look tidy and deterministic.
	for _, it := range s.cat.OfKind(catalog.Food) {
		if cnt := foodMap[it.ID]; cnt > 0 {
			out = append(out, AchievementFoodGrant{ID: it.ID, Name: it.Title(), Count: cnt})
		}
	}
	return out
}

// ClaimAchievement grants the one-time reward for a single unlocked achievement.
func (s *Service) ClaimAchievement(userID, id string) (AchievementClaimResult, error) {
	def, ok := findAchievementDef(id)
	if !ok {
		return AchievementClaimResult{}, ErrUnknownAchievement
	}
	var (
		res         AchievementClaimResult
		preUnlocked []AchievementUnlocked
	)
	settled, unlocked, after, err := s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		// Ensure any pending unlock from settled training or legacy progress is evaluated before checking lock state.
		preUnlocked, _ = s.evalAchievements(p)
		key := achStateKey(def.id)
		switch AchievementState(p.Achievements[key]) {
		case AchLocked:
			return false, ErrAchievementLocked
		case AchClaimed:
			return false, ErrAchievementClaimed
		}
		p.Achievements[key] = int(AchClaimed)
		rew := s.resolveReward(def.reward)
		foods := map[string]int{}
		s.grantAchievementReward(p, rew, foods)
		res = AchievementClaimResult{
			Claimed:   []AchievementUnlocked{{ID: def.id, Name: def.name, Reward: rew}},
			Coins:     rew.Coins,
			Fragments: rew.Fragments,
			Tickets:   rew.Tickets,
			Foods:     s.buildFoodGrants(foods),
		}
		return true, nil
	})
	if err != nil {
		return AchievementClaimResult{}, err
	}
	res.ReadyLeft = countUnclaimedAchievements(after)
	res.Settled = settled
	for _, u := range preUnlocked {
		if u.ID != def.id {
			res.Unlocked = append(res.Unlocked, u)
		}
	}
	res.Unlocked = append(res.Unlocked, unlocked...)
	return res, nil
}

// ClaimAllAchievements grants the one-time rewards for every currently unlocked, unclaimed achievement in one save.
func (s *Service) ClaimAllAchievements(userID string) (AchievementClaimResult, error) {
	var res AchievementClaimResult
	settled, unlocked, after, err := s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		s.evalAchievements(p)
		foods := map[string]int{}
		for _, def := range achievementDefs {
			key := achStateKey(def.id)
			if p.Achievements[key] != int(AchReady) {
				continue
			}
			p.Achievements[key] = int(AchClaimed)
			rew := s.resolveReward(def.reward)
			s.grantAchievementReward(p, rew, foods)
			res.Claimed = append(res.Claimed, AchievementUnlocked{ID: def.id, Name: def.name, Reward: rew})
			res.Coins += rew.Coins
			res.Fragments += rew.Fragments
			res.Tickets += rew.Tickets
		}
		if len(res.Claimed) == 0 {
			return false, ErrNoClaimableAchievements
		}
		res.Foods = s.buildFoodGrants(foods)
		return true, nil
	})
	if err != nil {
		return AchievementClaimResult{}, err
	}
	res.ReadyLeft = countUnclaimedAchievements(after)
	res.Settled = settled
	res.Unlocked = unlocked
	return res, nil
}
