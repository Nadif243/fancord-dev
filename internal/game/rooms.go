package game

import (
	"fmt"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// Why a change to a room can be refused. Every one of them is a plain mistake of the player (ErrBadInput), never a fault of the bot,
// so the command answers each with its own short sentence.
var (
	ErrNoSuchRoom    = fmt.Errorf("%w: the player has no such room", ErrBadInput)
	ErrNotFurniture  = fmt.Errorf("%w: not a piece of furniture", ErrBadInput)
	ErrNotOwned      = fmt.Errorf("%w: no free copy of that item", ErrBadInput)
	ErrOutOfRoom     = fmt.Errorf("%w: it does not fit on the floor there", ErrBadInput)
	ErrBlocked       = fmt.Errorf("%w: another piece stands there", ErrBadInput)
	ErrNoStanding    = fmt.Errorf("%w: too few free tiles would be left for the Galih", ErrBadInput)
	ErrNothingThere  = fmt.Errorf("%w: nothing stands on that tile", ErrBadInput)
	ErrNotAStyle     = fmt.Errorf("%w: not a floor or wall style", ErrBadInput)
	ErrStyleNotOwned = fmt.Errorf("%w: the player does not have that style", ErrBadInput)
	// ErrNoSuchPlayer is for looking at the room of somebody who has not started the game.
	ErrNoSuchPlayer = fmt.Errorf("%w: that person has not started the game", ErrBadInput)
)

// A grid of tiles, counted from 1 like everywhere else; index 0 is not used.
type tileGrid [player.Grid + 1][player.Grid + 1]int

// tiles says which piece covers each tile of the room: the number of the piece in r.Placed plus one, or 0 for a free tile. The piece with the index `skip` is left out (-1: none).
func (s *Service) tiles(r player.Room, skip int) (grid tileGrid, err error) {
	for n, pl := range r.Placed {
		if n == skip {
			continue
		}
		it, ok := s.cat.Get(pl.Item)
		if !ok || it.Kind != catalog.Furniture || it.Footprint == nil {
			return grid, fmt.Errorf("placed item %q is not furniture in the catalog", pl.Item)
		}
		for x := pl.X; x < pl.X+it.Footprint.W && x <= player.Grid; x++ {
			for y := pl.Y; y < pl.Y+it.Footprint.D && y <= player.Grid; y++ {
				grid[x][y] = n + 1
			}
		}
	}
	return grid, nil
}

// freeTiles is how many tiles of the grid no piece covers.
func (g *tileGrid) freeTiles() int {
	free := 0
	for x := 1; x <= player.Grid; x++ {
		for y := 1; y <= player.Grid; y++ {
			if g[x][y] == 0 {
				free++
			}
		}
	}
	return free
}

// checkSpot says whether a w x d piece with its back corner on (x, y) fits on the floor without touching another piece.
func (g *tileGrid) checkSpot(w, d, x, y int) error {
	if x < 1 || y < 1 || x+w-1 > player.Grid || y+d-1 > player.Grid {
		return ErrOutOfRoom
	}
	for tx := x; tx < x+w; tx++ {
		for ty := y; ty < y+d; ty++ {
			if g[tx][ty] != 0 {
				return ErrBlocked
			}
		}
	}
	return nil
}

// cover marks the tiles of a w x d piece as taken (by piece number n+1).
func (g *tileGrid) cover(w, d, x, y, n int) {
	for tx := x; tx < x+w; tx++ {
		for ty := y; ty < y+d; ty++ {
			g[tx][ty] = n + 1
		}
	}
}

// pieceAt is the index of the piece that covers tile (x, y) of the room, or -1.
func (s *Service) pieceAt(r player.Room, x, y int) (int, error) {
	if x < 1 || y < 1 || x > player.Grid || y > player.Grid {
		return -1, ErrNothingThere
	}
	grid, err := s.tiles(r, -1)
	if err != nil {
		return -1, err
	}
	if grid[x][y] == 0 {
		return -1, ErrNothingThere
	}
	return grid[x][y] - 1, nil
}

// freeCopies is how many of an item the player owns that stand or hang in no room.
func freeCopies(p *player.Player, id string) int {
	n := p.Inventory[id]
	for _, r := range p.Rooms {
		for _, pl := range r.Placed {
			if pl.Item == id {
				n--
			}
		}
		for _, d := range r.Decor {
			if d.Item == id {
				n--
			}
		}
	}
	return n
}

func roomAt(p *player.Player, index int) (*player.Room, error) {
	if index < 0 || index >= len(p.Rooms) {
		return nil, ErrNoSuchRoom
	}
	return &p.Rooms[index], nil
}

// RoomResult is the answer to a change of a room.
type RoomResult struct {
	Room     int // the room, counted from 0
	Item     string
	ItemName string
	Wall     string // for a decoration: which wall it hangs on (player.WallLeft or WallRight); for furniture, X and Y are floor tiles, for a decoration they are its column and row
	X, Y     int    // where the piece stands now (not for a style)
	Changed  bool   // false when the room was already like that
	Picture  []byte
	Settled  []TrainDone
}

// roomChange runs one change of one room, saves it, and draws the room afterwards.
func (s *Service) roomChange(userID string, index int, fn func(p *player.Player, r *player.Room) (RoomResult, error)) (RoomResult, error) {
	var res RoomResult
	settled, after, err := s.act(userID, func(p *player.Player, _ time.Time) (bool, error) {
		r, err := roomAt(p, index)
		if err != nil {
			return false, err
		}
		res, err = fn(p, r)
		return res.Changed, err
	})
	if err != nil {
		return RoomResult{}, err
	}
	res.Room, res.Settled = index, settled
	res.Picture = s.picture(after, index)
	return res, nil
}

// Place puts a piece of furniture the player owns, and that stands in no room yet, into room `index` (from 0) with its back corner on tile (x, y).
// It must fit on the floor, touch no other piece, and leave at least as many free tiles as a player can have Galih, so that the Galih always have somewhere to stand.
func (s *Service) Place(userID string, index int, item string, x, y int) (RoomResult, error) {
	return s.roomChange(userID, index, func(p *player.Player, r *player.Room) (RoomResult, error) {
		it, ok := s.cat.Get(item)
		if !ok || it.Kind != catalog.Furniture || it.Footprint == nil {
			return RoomResult{}, ErrNotFurniture
		}
		if freeCopies(p, item) < 1 {
			return RoomResult{}, ErrNotOwned
		}
		w, d := it.Footprint.W, it.Footprint.D
		grid, err := s.tiles(*r, -1)
		if err != nil {
			return RoomResult{}, err
		}
		if err := grid.checkSpot(w, d, x, y); err != nil {
			return RoomResult{}, err
		}
		grid.cover(w, d, x, y, len(r.Placed))
		if grid.freeTiles() < player.MaxGalih {
			return RoomResult{}, ErrNoStanding
		}
		r.Placed = append(r.Placed, player.Placed{Item: item, X: x, Y: y})
		return RoomResult{Item: item, ItemName: it.Title(), X: x, Y: y, Changed: true}, nil
	})
}

// Move moves the piece that covers tile (fromX, fromY) so that its back corner is on (toX, toY), in the same room.
// A move to where the piece already stands changes nothing. Any part of the piece's old tiles counts as free for the move.
func (s *Service) Move(userID string, index int, fromX, fromY, toX, toY int) (RoomResult, error) {
	return s.roomChange(userID, index, func(p *player.Player, r *player.Room) (RoomResult, error) {
		n, err := s.pieceAt(*r, fromX, fromY)
		if err != nil {
			return RoomResult{}, err
		}
		pl := r.Placed[n]
		it, _ := s.cat.Get(pl.Item) // pieceAt has already checked that it is furniture in the catalog
		grid, err := s.tiles(*r, n)
		if err != nil {
			return RoomResult{}, err
		}
		if err := grid.checkSpot(it.Footprint.W, it.Footprint.D, toX, toY); err != nil {
			return RoomResult{}, err
		}
		changed := pl.X != toX || pl.Y != toY
		r.Placed[n].X, r.Placed[n].Y = toX, toY
		return RoomResult{Item: pl.Item, ItemName: it.Title(), X: toX, Y: toY, Changed: changed}, nil
	})
}

// PickUp takes the piece that covers tile (x, y) out of the room. The player keeps it, and it can be placed again.
func (s *Service) PickUp(userID string, index int, x, y int) (RoomResult, error) {
	return s.roomChange(userID, index, func(p *player.Player, r *player.Room) (RoomResult, error) {
		n, err := s.pieceAt(*r, x, y)
		if err != nil {
			return RoomResult{}, err
		}
		pl := r.Placed[n]
		it, _ := s.cat.Get(pl.Item)
		r.Placed = append(r.Placed[:n:n], r.Placed[n+1:]...)
		return RoomResult{Item: pl.Item, ItemName: it.Title(), X: pl.X, Y: pl.Y, Changed: true}, nil
	})
}

// SetStyle changes the floor (kind Floor) or the wall (kind Wall) of room `index` to the style `id`. The style must be of that kind.
// Starter styles are free for everybody; any other style must be owned. A style is not used up: the same one can be in every room.
func (s *Service) SetStyle(userID string, index int, kind catalog.Kind, id string) (RoomResult, error) {
	return s.roomChange(userID, index, func(p *player.Player, r *player.Room) (RoomResult, error) {
		it, ok := s.cat.Get(id)
		if !ok || it.Kind != kind || (kind != catalog.Floor && kind != catalog.Wall) {
			return RoomResult{}, ErrNotAStyle
		}
		if !it.HasSource(catalog.Starter) && p.Inventory[id] < 1 {
			return RoomResult{}, ErrStyleNotOwned
		}
		cur := &r.Floor
		if kind == catalog.Wall {
			cur = &r.Wall
		}
		changed := *cur != id
		*cur = id
		return RoomResult{Item: id, ItemName: it.Title(), Changed: changed}, nil
	})
}

// PlacedView is one piece standing in a room, with its name and size, for a list.
type PlacedView struct {
	Item, Name string
	X, Y, W, D int
}

// RoomLook is a room as somebody looks at it.
type RoomLook struct {
	Owner     string // the user ID of whose room it is
	Mine      bool
	Room      int // counted from 0
	Rooms     int // how many rooms the owner has
	FloorName string
	WallName  string
	Items     []PlacedView
	Decor     []DecorView
	FreeTiles int
	Picture   []byte // nil when it could not be drawn
	Settled   []TrainDone
}

// Look shows room `index` (from 0) of `owner` to `viewer`. Anybody may look at anybody's room, even a viewer who has not started.
// With withGrid the picture has the number of every tile written on it. Looking at your own room also collects finished heavy training, like every other command; looking at somebody else's changes nothing at all.
func (s *Service) Look(viewer, owner string, index int, withGrid bool) (RoomLook, error) {
	var (
		p       player.Player
		settled []TrainDone
	)
	if viewer == owner {
		var err error
		settled, p, err = s.act(owner, func(*player.Player, time.Time) (bool, error) { return false, nil })
		if err != nil {
			return RoomLook{}, err
		}
	} else {
		got, ok, err := s.saves.Get(owner)
		if err != nil {
			return RoomLook{}, err
		}
		if !ok {
			return RoomLook{}, ErrNoSuchPlayer
		}
		p = got
	}
	r, err := roomAt(&p, index)
	if err != nil {
		return RoomLook{}, err
	}
	grid, err := s.tiles(*r, -1)
	if err != nil {
		return RoomLook{}, err
	}
	look := RoomLook{
		Owner: owner, Mine: viewer == owner, Room: index, Rooms: len(p.Rooms),
		FloorName: s.nameOf(r.Floor), WallName: s.nameOf(r.Wall),
		FreeTiles: grid.freeTiles(), Settled: settled,
	}
	for _, pl := range r.Placed {
		it, _ := s.cat.Get(pl.Item) // tiles has already checked every piece
		look.Items = append(look.Items, PlacedView{Item: pl.Item, Name: it.Title(), X: pl.X, Y: pl.Y, W: it.Footprint.W, D: it.Footprint.D})
	}
	if _, err := s.cells(*r, -1); err != nil {
		return RoomLook{}, err
	}
	for _, d := range r.Decor {
		it, _ := s.cat.Get(d.Item) // cells has already checked every decoration
		look.Decor = append(look.Decor, DecorView{Item: d.Item, Name: it.Title(), Wall: d.Wall, X: d.X, Y: d.Y, W: it.Footprint.W, D: it.Footprint.D})
	}
	look.Picture = s.pictureWith(p, index, withGrid)
	return look, nil
}

// HouseLook is what a player sees of somebody's whole house.
type HouseLook struct {
	Owner   string
	Mine    bool
	Rooms   int    // how many rooms the owner has; the other slots of the picture are locked
	Picture []byte // nil when it could not be drawn
	Settled []TrainDone
}

// House shows all rooms of `owner` in one picture to `viewer`. Like Look, anybody may look, and only looking at your own house collects finished heavy training.
func (s *Service) House(viewer, owner string) (HouseLook, error) {
	var (
		p       player.Player
		settled []TrainDone
	)
	if viewer == owner {
		var err error
		settled, p, err = s.act(owner, func(*player.Player, time.Time) (bool, error) { return false, nil })
		if err != nil {
			return HouseLook{}, err
		}
	} else {
		got, ok, err := s.saves.Get(owner)
		if err != nil {
			return HouseLook{}, err
		}
		if !ok {
			return HouseLook{}, ErrNoSuchPlayer
		}
		p = got
	}
	return HouseLook{Owner: owner, Mine: viewer == owner, Rooms: len(p.Rooms), Picture: s.houseImage(p), Settled: settled}, nil
}

// OwnedItem is an item the player owns, with how many copies.
type OwnedItem struct {
	ID    string
	Name  string
	Count int
}

// Styles lists the floor styles (kind Floor) or wall styles (kind Wall) a player can put in a room: the starter styles, which are free, and the ones they own. In catalog order.
func (s *Service) Styles(userID string, kind catalog.Kind) ([]OwnedItem, error) {
	p, ok, err := s.saves.Get(userID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotStarted
	}
	var out []OwnedItem
	for _, it := range s.cat.OfKind(kind) {
		if it.HasSource(catalog.Starter) || p.Inventory[it.ID] > 0 {
			out = append(out, OwnedItem{ID: it.ID, Name: it.Title(), Count: max(p.Inventory[it.ID], 1)})
		}
	}
	return out, nil
}

// Unplaced lists the items of a kind (Furniture or WallDecor) a player owns that stand or hang in no room, with how many copies are free, in catalog order.
// It is what a menu of "what can I place" shows.
func (s *Service) Unplaced(userID string, kind catalog.Kind) ([]OwnedItem, error) {
	p, ok, err := s.saves.Get(userID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotStarted
	}
	var out []OwnedItem
	for _, it := range s.cat.Items() {
		if it.Kind != kind {
			continue
		}
		if n := freeCopies(&p, it.ID); n > 0 {
			out = append(out, OwnedItem{ID: it.ID, Name: it.Title(), Count: n})
		}
	}
	return out, nil
}
