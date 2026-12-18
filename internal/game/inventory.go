package game

import (
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// InventoryItem is one housing item (furniture, wall decor, floor style, or wall style) owned by the player.
type InventoryItem struct {
	ID        string
	Name      string
	Kind      catalog.Kind
	Rarity    catalog.Rarity
	Set       string // display name of the item set, or "" when standalone
	Starter   bool
	W, D      int   // footprint for furniture and wall decor (0 for styles)
	Owned     int   // total copies owned (1 for starter floor/wall styles)
	Placed    int   // copies currently standing/hanging in rooms (furniture/decor only)
	Free      int   // unplaced copies available in bag (furniture/decor only)
	UsedRooms []int // 1-based room numbers currently using this style (floor/wall only)
}

// InventoryView is the player's complete housing inventory grouped by item kind.
type InventoryView struct {
	Furniture      []InventoryItem
	FurnitureTotal int
	Decor          []InventoryItem
	DecorTotal     int
	Floors         []InventoryItem
	FloorsTotal    int
	Walls          []InventoryItem
	WallsTotal     int
	OwnedKinds     int
	TotalKinds     int
	Settled        []TrainDone
	Unlocked       []AchievementUnlocked
}

// Inventory lists every floor style, wall style, furniture piece, and wall decoration owned by userID,
// along with placement/usage status across all rooms.
func (s *Service) Inventory(userID string) (InventoryView, error) {
	settled, unlocked, p, err := s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		return false, nil
	})
	if err != nil {
		return InventoryView{}, err
	}
	v := s.inventoryOf(&p)
	v.Settled = settled
	v.Unlocked = unlocked
	return v, nil
}

func (s *Service) inventoryOf(p *player.Player) InventoryView {
	placedCount := map[string]int{}
	floorRooms := map[string][]int{}
	wallRooms := map[string][]int{}

	for i, r := range p.Rooms {
		roomNum := i + 1
		if r.Floor != "" {
			floorRooms[r.Floor] = append(floorRooms[r.Floor], roomNum)
		}
		if r.Wall != "" {
			wallRooms[r.Wall] = append(wallRooms[r.Wall], roomNum)
		}
		for _, pl := range r.Placed {
			placedCount[pl.Item]++
		}
		for _, d := range r.Decor {
			placedCount[d.Item]++
		}
	}

	build := func(kind catalog.Kind) (items []InventoryItem, liveTotal int) {
		for _, it := range s.cat.OfKind(kind) {
			owned := s.owned(p, it)
			if it.Status == catalog.Live && (it.Rarity != catalog.Special || owned > 0) {
				liveTotal++
			}
			if owned <= 0 {
				continue
			}
			entry := InventoryItem{
				ID:      it.ID,
				Name:    it.Title(),
				Kind:    it.Kind,
				Rarity:  it.Rarity,
				Set:     SetName(it.Set),
				Starter: it.HasSource(catalog.Starter),
				Owned:   owned,
			}
			if it.Footprint != nil {
				entry.W, entry.D = it.Footprint.W, it.Footprint.D
			}
			switch kind {
			case catalog.Furniture, catalog.WallDecor:
				entry.Placed = placedCount[it.ID]
				entry.Free = max(0, owned-entry.Placed)
			case catalog.Floor:
				entry.UsedRooms = floorRooms[it.ID]
			case catalog.Wall:
				entry.UsedRooms = wallRooms[it.ID]
			}
			items = append(items, entry)
		}
		return items, liveTotal
	}

	furn, furnTot := build(catalog.Furniture)
	decor, decorTot := build(catalog.WallDecor)
	floors, floorsTot := build(catalog.Floor)
	walls, wallsTot := build(catalog.Wall)

	return InventoryView{
		Furniture:      furn,
		FurnitureTotal: furnTot,
		Decor:          decor,
		DecorTotal:     decorTot,
		Floors:         floors,
		FloorsTotal:    floorsTot,
		Walls:          walls,
		WallsTotal:     wallsTot,
		OwnedKinds:     len(furn) + len(decor) + len(floors) + len(walls),
		TotalKinds:     furnTot + decorTot + floorsTot + wallsTot,
	}
}
