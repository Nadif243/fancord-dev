package game

import (
	"fmt"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/room"
)

// standingOrder is where Galih like to stand: the middle of the floor first, then outward. A Galih takes the first tile no furniture covers.
// (the rule it follows is the one decided before when setting the Galih to stand on free tiles.)
var standingOrder = [][2]int{{3, 3}, {2, 3}, {3, 2}, {4, 3}, {3, 4}, {2, 2}, {4, 4}, {4, 2}, {2, 4}, {1, 3}, {3, 1}, {1, 2}, {2, 1}, {4, 1}, {1, 4}, {1, 1}}

// Layout turns room number `index` (from 0) of a player into what the renderer draws.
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

	spots := standingOrder
	for _, g := range p.Galih {
		for len(spots) > 0 && taken[spots[0][0]][spots[0][1]] {
			spots = spots[1:]
		}
		if len(spots) == 0 {
			break // no free tile left; the Galih that does not fit is simply not drawn
		}
		l.Galih = append(l.Galih, room.GalihAt{ID: g.Variant, X: spots[0][0], Y: spots[0][1]})
		spots = spots[1:]
	}
	return l, nil
}
