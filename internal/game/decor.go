package game

import (
	"fmt"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// Why a decoration can be refused. Like the errors of rooms.go, each is a plain mistake of the player.
var (
	ErrNotDecor    = fmt.Errorf("%w: not a wall decoration", ErrBadInput)
	ErrNoSuchWall  = fmt.Errorf("%w: a room has a left and a right wall, nothing else", ErrBadInput)
	ErrOffWall     = fmt.Errorf("%w: it does not fit on the wall there", ErrBadInput)
	ErrWallBlocked = fmt.Errorf("%w: another decoration hangs there", ErrBadInput)
	ErrNothingHung = fmt.Errorf("%w: nothing hangs in that cell", ErrBadInput)
)

// The cells of both walls: [0] is the left wall, [1] the right. Counted from 1 like the floor; index 0 of the columns and rows is not used.
type wallGrid [2][player.Grid + 1][player.WallRows + 1]int

func wallIndex(wall string) (int, error) {
	switch wall {
	case player.WallLeft:
		return 0, nil
	case player.WallRight:
		return 1, nil
	}
	return 0, ErrNoSuchWall
}

// cells says which decoration covers each cell of the walls: the number of the decoration in r.Decor plus one, or 0 for a free cell. The decoration with the index `skip` is left out (-1: none).
func (s *Service) cells(r player.Room, skip int) (g wallGrid, err error) {
	for n, d := range r.Decor {
		if n == skip {
			continue
		}
		it, ok := s.cat.Get(d.Item)
		if !ok || it.Kind != catalog.WallDecor || it.Footprint == nil {
			return g, fmt.Errorf("hung item %q is not wall decor in the catalog", d.Item)
		}
		side, err := wallIndex(d.Wall)
		if err != nil {
			return g, fmt.Errorf("hung item %q: %w", d.Item, err)
		}
		for x := d.X; x < d.X+it.Footprint.W && x <= player.Grid; x++ {
			for y := d.Y; y < d.Y+it.Footprint.D && y <= player.WallRows; y++ {
				g[side][x][y] = n + 1
			}
		}
	}
	return g, nil
}

// checkSpot says whether a w x d decoration with its top corner on column x, row y of a wall fits without touching another.
func (g *wallGrid) checkSpot(side, w, d, x, y int) error {
	if x < 1 || y < 1 || x+w-1 > player.Grid || y+d-1 > player.WallRows {
		return ErrOffWall
	}
	for cx := x; cx < x+w; cx++ {
		for cy := y; cy < y+d; cy++ {
			if g[side][cx][cy] != 0 {
				return ErrWallBlocked
			}
		}
	}
	return nil
}

// Hang puts a wall decoration the player owns, and that hangs in no room yet, on a wall of room `index` (from 0): wall is player.WallLeft or WallRight,
// and the decoration's top corner goes in column x (from the back corner) and row y (from the top). It must fit on the wall and touch no other decoration.
func (s *Service) Hang(userID string, index int, item, wall string, x, y int) (RoomResult, error) {
	return s.roomChange(userID, index, func(p *player.Player, r *player.Room) (RoomResult, error) {
		it, ok := s.cat.Get(item)
		if !ok || it.Kind != catalog.WallDecor || it.Footprint == nil {
			return RoomResult{}, ErrNotDecor
		}
		side, err := wallIndex(wall)
		if err != nil {
			return RoomResult{}, err
		}
		if freeCopies(p, item) < 1 {
			return RoomResult{}, ErrNotOwned
		}
		g, err := s.cells(*r, -1)
		if err != nil {
			return RoomResult{}, err
		}
		if err := g.checkSpot(side, it.Footprint.W, it.Footprint.D, x, y); err != nil {
			return RoomResult{}, err
		}
		r.Decor = append(r.Decor, player.Hung{Item: item, Wall: wall, X: x, Y: y})
		return RoomResult{Item: item, ItemName: it.Title(), Wall: wall, X: x, Y: y, Changed: true}, nil
	})
}

// Unhang takes down the decoration that covers column x, row y of a wall. The player keeps it, and it can be hung again.
func (s *Service) Unhang(userID string, index int, wall string, x, y int) (RoomResult, error) {
	return s.roomChange(userID, index, func(p *player.Player, r *player.Room) (RoomResult, error) {
		side, err := wallIndex(wall)
		if err != nil {
			return RoomResult{}, err
		}
		if x < 1 || y < 1 || x > player.Grid || y > player.WallRows {
			return RoomResult{}, ErrNothingHung
		}
		g, err := s.cells(*r, -1)
		if err != nil {
			return RoomResult{}, err
		}
		if g[side][x][y] == 0 {
			return RoomResult{}, ErrNothingHung
		}
		n := g[side][x][y] - 1
		d := r.Decor[n]
		it, _ := s.cat.Get(d.Item) // cells has already checked every decoration
		r.Decor = append(r.Decor[:n:n], r.Decor[n+1:]...)
		return RoomResult{Item: d.Item, ItemName: it.Title(), Wall: d.Wall, X: d.X, Y: d.Y, Changed: true}, nil
	})
}

// DecorView is one decoration hanging in a room, with its name and size, for a list.
type DecorView struct {
	Item, Name string
	Wall       string
	X, Y, W, D int
}
