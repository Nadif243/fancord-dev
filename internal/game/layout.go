package game

import (
	"fmt"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/room"
)

// standingOrder is the default tile order when placing a starter or unmigrated Main Galih: center of the floor first, then outward.
var standingOrder = [][2]int{{3, 3}, {2, 3}, {3, 2}, {4, 3}, {3, 4}, {2, 2}, {4, 4}, {4, 2}, {2, 4}, {1, 3}, {3, 1}, {1, 2}, {2, 1}, {4, 1}, {1, 4}, {1, 1}}

// defaultStartSpot is where a brand-new player's first Galih stands in Room 1.
var defaultStartSpot = player.GalihSpot{Room: 0, X: 3, Y: 3}

// firstFreeSpot finds the first unoccupied tile in the house, checking preferredRoom first (following standingOrder),
// then any remaining unlocked room. Returns nil only if every tile in every room is occupied.
func (s *Service) firstFreeSpot(p player.Player, preferredRoom int) *player.GalihSpot {
	if len(p.Rooms) == 0 {
		return nil
	}
	order := make([]int, 0, len(p.Rooms))
	if preferredRoom >= 0 && preferredRoom < len(p.Rooms) {
		order = append(order, preferredRoom)
	}
	for i := range p.Rooms {
		if i != preferredRoom {
			order = append(order, i)
		}
	}
	for _, roomIdx := range order {
		grid, err := s.tiles(p.Rooms[roomIdx], -1)
		if err != nil {
			continue
		}
		for _, g := range p.Galih {
			if g.Spot != nil && g.Spot.Room == roomIdx {
				grid[g.Spot.X][g.Spot.Y] = -1
			}
		}
		for _, pt := range standingOrder {
			if grid[pt[0]][pt[1]] == 0 {
				return &player.GalihSpot{Room: roomIdx, X: pt[0], Y: pt[1]}
			}
		}
	}
	return nil
}

// effectiveSpot returns where Galih at slot (0-based) stands in the house, or nil if it is not placed in any room.
// For backwards compatibility with saves written before explicit Galih placement existed, slot 0 (Main Galih) with no saved Spot
// falls back to the first free tile in Room 1 while slots 1..2 remain unplaced.
func (s *Service) effectiveSpot(p player.Player, slot int) *player.GalihSpot {
	if slot < 0 || slot >= len(p.Galih) {
		return nil
	}
	if sp := p.Galih[slot].Spot; sp != nil {
		cp := *sp
		return &cp
	}
	if slot == 0 {
		return s.firstFreeSpot(p, 0)
	}
	return nil
}

// ensureMainSpot materializes a saved Spot on slot 0 (Main Galih) if an older save did not record one yet,
// ensuring Main Galih always has a fixed tile in the house before any room or Galih mutation checks collisions.
func (s *Service) ensureMainSpot(p *player.Player) {
	if len(p.Galih) == 0 || p.Galih[0].Spot != nil {
		return
	}
	if sp := s.firstFreeSpot(*p, 0); sp != nil {
		p.Galih[0].Spot = sp
	}
}

// Layout turns room number `index` (from 0) of a player into what the renderer draws.
// Only Galih explicitly placed in this room (plus unmigrated Main Galih in Room 1) are drawn here.
func (s *Service) Layout(p player.Player, index int) (room.Layout, error) {
	if index < 0 || index >= len(p.Rooms) {
		return room.Layout{}, fmt.Errorf("the player has no room %d", index+1)
	}
	r := p.Rooms[index]
	l := room.Layout{Floor: r.Floor, Wall: r.Wall}
	var taken [player.Grid + 1][player.Grid + 1]bool
	for _, pl := range r.Placed {
		it, ok := s.cat.Get(pl.Item)
		if !ok || it.Kind != catalog.Furniture || it.Footprint == nil {
			return room.Layout{}, fmt.Errorf("placed item %q is not furniture in the catalog", pl.Item)
		}
		w, d := placedFootprint(it, pl.Facing)
		if pl.X+w-1 > player.Grid || pl.Y+d-1 > player.Grid {
			return room.Layout{}, fmt.Errorf("placed item %q does not fit at (%d,%d)", pl.Item, pl.X, pl.Y)
		}
		for x := pl.X; x < pl.X+w; x++ {
			for y := pl.Y; y < pl.Y+d; y++ {
				taken[x][y] = true
			}
		}
		l.Items = append(l.Items, room.ItemAt{ID: pl.Item, X: pl.X, Y: pl.Y, W: w, D: d, Right: pl.Facing == player.FacingRight})
	}

	if _, err := s.cells(r, -1); err != nil { // refuses a decoration that is not wall decor, or on a wall that does not exist
		return room.Layout{}, err
	}
	for _, d := range r.Decor {
		it, _ := s.cat.Get(d.Item)
		w, h := it.Footprint.W, it.Footprint.D
		if d.X+w-1 > player.Grid || d.Y+h-1 > player.WallRows {
			return room.Layout{}, fmt.Errorf("hung item %q does not fit at column %d, row %d", d.Item, d.X, d.Y)
		}
		l.Decor = append(l.Decor, room.DecorAt{ID: d.Item, Right: d.Wall == player.WallRight, X: d.X, Y: d.Y, W: w, D: h})
	}

	for i, g := range p.Galih {
		sp := s.effectiveSpot(p, i)
		if sp == nil || sp.Room != index {
			continue
		}
		if taken[sp.X][sp.Y] {
			continue
		}
		taken[sp.X][sp.Y] = true
		l.Galih = append(l.Galih, room.GalihAt{ID: g.Variant, X: sp.X, Y: sp.Y})
	}
	return l, nil
}
