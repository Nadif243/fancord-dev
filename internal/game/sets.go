package game

import (
	"fmt"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
)

const setStatePrefix = "set:"

// Item set errors (all bad input / player-facing refusals).
var (
	ErrUnknownSet        = fmt.Errorf("%w: unknown item set", ErrBadInput)
	ErrSetIncomplete     = fmt.Errorf("%w: item set is not complete yet", ErrBadInput)
	ErrSetAlreadyClaimed = fmt.Errorf("%w: item set reward already claimed", ErrBadInput)
	ErrNoClaimableSets   = fmt.Errorf("%w: no completed item sets ready to claim", ErrBadInput)
	ErrSetItemInUse      = fmt.Errorf("%w: a set item is placed in another room", ErrBadInput)
)

// SetItemView is one catalog item belonging to an item set, with whether the player owns it.
type SetItemView struct {
	ID    string
	Name  string
	Kind  catalog.Kind
	Owned bool
}

// SetView is one thematic item set as shown in /room sets.
type SetView struct {
	ID     string
	Name   string
	Items  []SetItemView
	Owned  int
	Total  int
	State  AchievementState // AchLocked (incomplete), AchReady (completed & unclaimed), AchClaimed
	Reward AchievementReward
}

// SetsView is the player's overview across all item sets.
type SetsView struct {
	Sets      []SetView
	Completed int // ready + claimed
	Total     int
	Claimed   int
	Ready     int
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
}

// ApplySetResult is the answer to ApplySet.
type ApplySetResult struct {
	Room        int // 0-based room index
	SetID       string
	SetName     string
	PickedUp    int // old furniture + wall decor returned to bag from this room
	PlacedCount int // furniture pieces placed by the preset
	DecorCount  int // wall decor pieces hung by the preset
	MovedGalih  int // Galih inside this room shifted to a nearby free tile to avoid overlap
	Picture     []byte
	Settled     []TrainDone
	Unlocked    []AchievementUnlocked
}

type itemSetDef struct {
	id     string
	name   string
	reward AchievementReward
	floor  string
	wall   string
	placed []player.Placed
	decor  []player.Hung
}

// itemSetDefs defines all thematic item sets, their one-time completion rewards, and their curated room preset layouts.
// Every layout keeps tile (3,3) free so the default Main Galih position never collides with preset furniture.
var itemSetDefs = []itemSetDef{
	{
		id:     "cozy_den",
		name:   "Kamar Santai",
		reward: AchievementReward{Coins: 100, Fragments: 3, Food: "food_dango", FoodCount: 2},
		floor:  "floor_hinoki_engawa",
		wall:   "wall_amber_panel",
		placed: []player.Placed{
			{Item: "furniture_crate_bed", X: 1, Y: 1},
			{Item: "furniture_scratch_post", X: 4, Y: 1},
			{Item: "furniture_low_table", X: 1, Y: 3, Facing: player.FacingRight},
		},
		decor: []player.Hung{
			{Item: "decor_hanging_planter", Wall: player.WallLeft, X: 2, Y: 1},
			{Item: "decor_wall_lantern", Wall: player.WallRight, X: 3, Y: 1},
		},
	},
	{
		id:     "sakura",
		name:   "Sakura",
		reward: AchievementReward{Coins: 200, Tickets: 1, Food: "food_bamboo", FoodCount: 2},
		floor:  "floor_hinoki_pale_engawa",
		wall:   "wall_sakura_fusuma",
		placed: []player.Placed{
			{Item: "furniture_katana_stand_sakura", X: 1, Y: 1},
			{Item: "furniture_zabuton_sakura", X: 2, Y: 3},
		},
		decor: []player.Hung{
			{Item: "decor_sakura_art", Wall: player.WallRight, X: 2, Y: 1},
		},
	},
	{
		id:     "ryokan",
		name:   "Ryokan",
		reward: AchievementReward{Coins: 200, Tickets: 2},
		floor:  "floor_tatami_square",
		wall:   "wall_shoji_lattice",
		placed: []player.Placed{
			{Item: "furniture_cat_tower_ryokan", X: 1, Y: 1},
			{Item: "furniture_andon_warmer", X: 4, Y: 1},
			{Item: "furniture_pet_kotatsu", X: 1, Y: 3, Facing: player.FacingRight},
		},
		decor: []player.Hung{
			{Item: "decor_round_window", Wall: player.WallRight, X: 2, Y: 1},
		},
	},
	{
		id:     "dojo",
		name:   "Dojo Samurai",
		reward: AchievementReward{Coins: 200, Tickets: 2},
		floor:  "floor_lacquer_brass_inlay",
		wall:   "wall_dark_wood",
		placed: []player.Placed{
			{Item: "furniture_armor_stand_cuirass", X: 1, Y: 1},
			{Item: "furniture_katana_stand_simple", X: 2, Y: 1},
			{Item: "furniture_katana_stand_vertical", X: 1, Y: 3},
		},
		decor: []player.Hung{
			{Item: "decor_banner_tall", Wall: player.WallLeft, X: 2, Y: 1},
		},
	},
	{
		id:     "steam_brass",
		name:   "Bengkel Kuningan",
		reward: AchievementReward{Coins: 150, Tickets: 1},
		floor:  "floor_brass_boiler_grate",
		wall:   "wall_copper_pipe_wall",
		placed: []player.Placed{
			{Item: "furniture_steam_bed", X: 1, Y: 1},
			{Item: "furniture_bowl_brass", X: 1, Y: 3},
		},
		decor: []player.Hung{
			{Item: "decor_brass_barometer", Wall: player.WallLeft, X: 2, Y: 1},
			{Item: "decor_brass_clock", Wall: player.WallRight, X: 3, Y: 1},
		},
	},
	{
		id:     "steam_iron",
		name:   "Mesin Uap",
		reward: AchievementReward{Coins: 150, Tickets: 1},
		floor:  "floor_iron_boiler_grate",
		wall:   "wall_pewter_vent_wall",
		placed: nil,
		decor: []player.Hung{
			{Item: "decor_steampunk_pipes", Wall: player.WallRight, X: 1, Y: 1},
			{Item: "decor_steam_radiator", Wall: player.WallRight, X: 3, Y: 2},
			{Item: "decor_gear_blueprint", Wall: player.WallLeft, X: 2, Y: 1},
		},
	},
	{
		id:     "christmas_2026",
		name:   "Natal 2026",
		reward: AchievementReward{Coins: 200, Tickets: 2},
		floor:  "floor_xmas_tartan_carpet",
		wall:   "wall_xmas_garland_wall",
		placed: []player.Placed{
			{Item: "furniture_xmas_fireplace", X: 1, Y: 1, Facing: player.FacingLeft},
			{Item: "furniture_xmas_tree", X: 4, Y: 1},
		},
		decor: []player.Hung{
			{Item: "decor_xmas_stockings", Wall: player.WallLeft, X: 2, Y: 1},
			{Item: "decor_xmas_wreath", Wall: player.WallRight, X: 3, Y: 1},
		},
	},
}

func setStateKey(id string) string { return setStatePrefix + id }

func findSetDef(id string) (itemSetDef, bool) {
	for _, def := range itemSetDefs {
		if def.id == id {
			return def, true
		}
	}
	return itemSetDef{}, false
}

// SetName returns the display name of an item set ID, or "" if unknown.
func SetName(id string) string {
	if def, ok := findSetDef(id); ok {
		return def.name
	}
	return ""
}

// SetChoices lists all item sets in display order for /room applyset slash command choices.
func (s *Service) SetChoices() []Choice {
	out := make([]Choice, 0, len(itemSetDefs))
	for _, def := range itemSetDefs {
		out = append(out, Choice{ID: def.id, Title: def.name})
	}
	return out
}

func (s *Service) setItems(setID string) []catalog.Item {
	var out []catalog.Item
	for _, it := range s.cat.Items() {
		if it.Status == catalog.Live && it.Set == setID {
			out = append(out, it)
		}
	}
	return out
}

func (s *Service) setComplete(p *player.Player, setID string) bool {
	items := s.setItems(setID)
	if len(items) == 0 {
		return false
	}
	for _, it := range items {
		if s.owned(p, it) < 1 {
			return false
		}
	}
	return true
}

// evalSets checks every item set against p, marks newly completed sets as AchReady (1),
// and returns them with IsSet=true so any command embed can show a "Set Item Lengkap!" field once.
func (s *Service) evalSets(p *player.Player) ([]AchievementUnlocked, bool) {
	if p.Achievements == nil {
		p.Achievements = map[string]int{}
	}
	var unlocked []AchievementUnlocked
	for _, def := range itemSetDefs {
		key := setStateKey(def.id)
		if p.Achievements[key] != int(AchLocked) {
			continue
		}
		if s.setComplete(p, def.id) {
			p.Achievements[key] = int(AchReady)
			unlocked = append(unlocked, AchievementUnlocked{
				ID:     def.id,
				Name:   def.name,
				Reward: s.resolveReward(def.reward),
				IsSet:  true,
			})
		}
	}
	return unlocked, len(unlocked) > 0
}

func countUnclaimedSets(p player.Player) int {
	n := 0
	for _, def := range itemSetDefs {
		if p.Achievements[setStateKey(def.id)] == int(AchReady) {
			n++
		}
	}
	return n
}

func (s *Service) setsOf(p *player.Player) SetsView {
	v := SetsView{
		Sets:  make([]SetView, 0, len(itemSetDefs)),
		Total: len(itemSetDefs),
	}
	for _, def := range itemSetDefs {
		catItems := s.setItems(def.id)
		sv := SetView{
			ID:     def.id,
			Name:   def.name,
			Items:  make([]SetItemView, 0, len(catItems)),
			Total:  len(catItems),
			State:  AchievementState(p.Achievements[setStateKey(def.id)]),
			Reward: s.resolveReward(def.reward),
		}
		for _, it := range catItems {
			owned := s.owned(p, it) > 0
			if owned {
				sv.Owned++
			}
			sv.Items = append(sv.Items, SetItemView{
				ID:    it.ID,
				Name:  it.Title(),
				Kind:  it.Kind,
				Owned: owned,
			})
		}
		switch sv.State {
		case AchReady:
			v.Ready++
			v.Completed++
		case AchClaimed:
			v.Claimed++
			v.Completed++
		}
		v.Sets = append(v.Sets, sv)
	}
	return v
}

// Sets returns the player's progress and claim status across all item sets.
func (s *Service) Sets(userID string) (SetsView, error) {
	settled, unlocked, p, err := s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		return false, nil
	})
	if err != nil {
		return SetsView{}, err
	}
	v := s.setsOf(&p)
	v.Settled = settled
	v.Unlocked = unlocked
	return v, nil
}

// ClaimSet grants the one-time completion reward for a single completed item set.
func (s *Service) ClaimSet(userID, setID string) (AchievementClaimResult, error) {
	def, ok := findSetDef(setID)
	if !ok {
		return AchievementClaimResult{}, ErrUnknownSet
	}
	var (
		res         AchievementClaimResult
		preUnlocked []AchievementUnlocked
	)
	settled, unlocked, after, err := s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		preUnlocked, _ = s.evalAchievements(p)
		key := setStateKey(def.id)
		switch AchievementState(p.Achievements[key]) {
		case AchLocked:
			return false, ErrSetIncomplete
		case AchClaimed:
			return false, ErrSetAlreadyClaimed
		}
		p.Achievements[key] = int(AchClaimed)
		rew := s.resolveReward(def.reward)
		foods := map[string]int{}
		s.grantAchievementReward(p, rew, foods)
		res = AchievementClaimResult{
			Claimed:   []AchievementUnlocked{{ID: def.id, Name: def.name, Reward: rew, IsSet: true}},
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
	res.ReadyLeft = countUnclaimedSets(after)
	res.Settled = settled
	for _, u := range preUnlocked {
		if !u.IsSet || u.ID != def.id {
			res.Unlocked = append(res.Unlocked, u)
		}
	}
	res.Unlocked = append(res.Unlocked, unlocked...)
	return res, nil
}

// ClaimAllSets grants the one-time completion rewards for every completed, unclaimed item set in one save.
func (s *Service) ClaimAllSets(userID string) (AchievementClaimResult, error) {
	var (
		res         AchievementClaimResult
		preUnlocked []AchievementUnlocked
	)
	settled, unlocked, after, err := s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		preUnlocked, _ = s.evalAchievements(p)
		foods := map[string]int{}
		for _, def := range itemSetDefs {
			key := setStateKey(def.id)
			if p.Achievements[key] != int(AchReady) {
				continue
			}
			p.Achievements[key] = int(AchClaimed)
			rew := s.resolveReward(def.reward)
			s.grantAchievementReward(p, rew, foods)
			res.Claimed = append(res.Claimed, AchievementUnlocked{ID: def.id, Name: def.name, Reward: rew, IsSet: true})
			res.Coins += rew.Coins
			res.Fragments += rew.Fragments
			res.Tickets += rew.Tickets
		}
		if len(res.Claimed) == 0 {
			return false, ErrNoClaimableSets
		}
		res.Foods = s.buildFoodGrants(foods)
		return true, nil
	})
	if err != nil {
		return AchievementClaimResult{}, err
	}
	res.ReadyLeft = countUnclaimedSets(after)
	res.Settled = settled
	for _, u := range preUnlocked {
		if !u.IsSet {
			res.Unlocked = append(res.Unlocked, u)
		}
	}
	res.Unlocked = append(res.Unlocked, unlocked...)
	return res, nil
}

// preferredGalihTiles lists fallback floor tiles when relocating a Galih off a preset furniture tile,
// preferring the cozy front-center area first before scanning the rest of the 4x4 grid.
var preferredGalihTiles = [][2]int{
	{3, 3}, {3, 4}, {4, 3}, {4, 4},
	{2, 3}, {3, 2}, {2, 4}, {4, 2},
	{1, 4}, {4, 1}, {2, 2}, {1, 3}, {3, 1}, {1, 2}, {2, 1}, {1, 1},
}

// ApplySet picks up every furniture and wall decor item currently in room `roomIdx` (0-based)
// and applies the completed set's floor, wall, furniture layout, and wall decor layout in one save.
// Any Galih standing on a tile needed by the set's furniture is moved to the nearest free tile in that room.
func (s *Service) ApplySet(userID, setID string, roomIdx int) (ApplySetResult, error) {
	def, ok := findSetDef(setID)
	if !ok {
		return ApplySetResult{}, ErrUnknownSet
	}
	var res ApplySetResult
	settled, unlocked, after, err := s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		r, err := roomAt(p, roomIdx)
		if err != nil {
			return false, err
		}
		if !s.setComplete(p, def.id) {
			return false, ErrSetIncomplete
		}

		// Count copies used in OTHER rooms so we can verify every preset piece has a free copy once roomIdx is cleared.
		usedElsewhere := map[string]int{}
		for i, other := range p.Rooms {
			if i == roomIdx {
				continue
			}
			for _, pl := range other.Placed {
				usedElsewhere[pl.Item]++
			}
			for _, d := range other.Decor {
				usedElsewhere[d.Item]++
			}
		}
		needed := map[string]int{}
		for _, pl := range def.placed {
			needed[pl.Item]++
		}
		for _, d := range def.decor {
			needed[d.Item]++
		}
		for itemID, want := range needed {
			if p.Inventory[itemID]-usedElsewhere[itemID] < want {
				return false, fmt.Errorf("%w: %s", ErrSetItemInUse, s.nameOf(itemID))
			}
		}

		pickedUp := len(r.Placed) + len(r.Decor)
		r.Floor = def.floor
		r.Wall = def.wall
		r.Placed = append([]player.Placed{}, def.placed...)
		r.Decor = append([]player.Hung{}, def.decor...)

		// Verify the preset layout itself is valid on the floor and walls.
		grid, err := s.tiles(*r, -1)
		if err != nil {
			return false, err
		}
		if _, err := s.cells(*r, -1); err != nil {
			return false, err
		}

		// Keep Galih in this room on free tiles; relocate only if a preset piece landed on them.
		s.ensureMainSpot(p)
		movedGalih := 0
		for slot := range p.Galih {
			sp := p.Galih[slot].Spot
			if sp == nil || sp.Room != roomIdx {
				continue
			}
			if grid[sp.X][sp.Y] == 0 {
				grid[sp.X][sp.Y] = -(slot + 1)
			}
		}
		for slot := range p.Galih {
			sp := p.Galih[slot].Spot
			if sp == nil || sp.Room != roomIdx || grid[sp.X][sp.Y] == -(slot+1) {
				continue
			}
			for _, xy := range preferredGalihTiles {
				if grid[xy[0]][xy[1]] == 0 {
					p.Galih[slot].Spot = &player.GalihSpot{Room: roomIdx, X: xy[0], Y: xy[1]}
					grid[xy[0]][xy[1]] = -(slot + 1)
					movedGalih++
					break
				}
			}
		}

		res = ApplySetResult{
			Room:        roomIdx,
			SetID:       def.id,
			SetName:     def.name,
			PickedUp:    pickedUp,
			PlacedCount: len(r.Placed),
			DecorCount:  len(r.Decor),
			MovedGalih:  movedGalih,
		}
		return true, nil
	})
	if err != nil {
		return ApplySetResult{}, err
	}
	res.Settled = settled
	res.Unlocked = unlocked
	res.Picture = s.picture(after, roomIdx)
	return res, nil
}
