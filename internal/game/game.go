// Package game holds the rules of the Galih game. It knows nothing about Discord: a command hands it a user ID and gets values back,
// which keeps the rules easy to test and the command handlers thin.
//
// Starting to play is in this file; the daily loop is in daily.go, care.go and train.go, and the rest of what a player sees in status.go.
package game

import (
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/room"
	"github.com/Nadif243/fancord-bot/internal/tuning"
)

// Saver is what the game needs from the save files. *saves.Store satisfies it.
type Saver interface {
	Get(userID string) (player.Player, bool, error)
	Update(userID string, fn func(p *player.Player, exists bool) (bool, error)) error
}

// Painter is what the game needs to draw rooms, item previews and shop shelves. *room.Studio satisfies it.
type Painter interface {
	RenderRoom(l room.Layout, background string) ([]byte, error)
	RenderHouse(rooms []room.Layout, background string) ([]byte, error)
	RenderPreview(spec room.PreviewSpec) ([]byte, error)
	RenderShelf(specs []room.PreviewSpec) ([]byte, error)
}

// ErrUnknownVariant means the chosen Galih is not one a new player may choose.
var ErrUnknownVariant = errors.New("not a Galih that can be chosen")

// Service is the game.
type Service struct {
	cat     *catalog.Catalog
	tune    *tuning.Tuning
	saves   Saver
	paint   Painter
	log     *slog.Logger
	now     func() time.Time
	pick    func(n int) int // a random number in 0..n-1; a test replaces it
	streams *StreamStore

	stockMu  sync.RWMutex
	stockDay string
	stock    []catalog.Item // cached rotating shop stock for stockDay
}

// New makes the service. tune holds the numbers of the game. now is the clock (tests pass their own); a nil log is allowed and logs nothing.
func New(cat *catalog.Catalog, tune *tuning.Tuning, saves Saver, paint Painter, log *slog.Logger, now func() time.Time) *Service {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	st, _ := OpenStreamStore("")
	return &Service{cat: cat, tune: tune, saves: saves, paint: paint, log: log, now: now, pick: rand.IntN, streams: st}
}

// WithStreamStore attaches a disk-backed StreamStore so stream reward claim buttons survive bot restarts.
func (s *Service) WithStreamStore(st *StreamStore) *Service {
	if st != nil {
		s.streams = st
	}
	return s
}

// Choice is one Galih a new player can choose.
type Choice struct {
	ID    string
	Title string
}

// FirstGalihChoices lists the Galih a new player may pick, in catalog order.
func (s *Service) FirstGalihChoices() []Choice {
	var out []Choice
	for _, it := range s.cat.Live(catalog.Galih) {
		out = append(out, Choice{ID: it.ID, Title: it.Title()})
	}
	return out
}

// Started is the answer to Start.
type Started struct {
	Player    player.Player
	Created   bool   // false: the player had already started, and nothing was changed
	FreeItem  string // the free item's ID (only when Created)
	GalihName string // display name of the player's first Galih
	ItemName  string // display name of the free item (only when Created)
	Picture   []byte // the room as a PNG, or nil when it could not be drawn: the start still counts
}

// Start gives a new player their first Galih, a starter room and one random free item. All three are saved together or not at all.
// Starting again changes nothing and gives nothing: the player's own record is returned with Created false.
func (s *Service) Start(userID, variant string) (Started, error) {
	chosen, ok := s.cat.Get(variant)
	if !ok || chosen.Kind != catalog.Galih || chosen.Status != catalog.Live {
		// Only a player who has not started needs a valid choice, but a wrong one is wrong for everybody, and it is cheap to say so first.
		return Started{}, fmt.Errorf("%w: %q", ErrUnknownVariant, variant)
	}
	floors, walls, free := s.cat.Starters(catalog.Floor), s.cat.Starters(catalog.Wall), s.cat.Starters(catalog.Furniture)
	if len(floors) == 0 || len(walls) == 0 || len(free) == 0 {
		return Started{}, errors.New("the catalog has no starter floor, wall or free item") // the catalog check should make this impossible
	}

	var res Started
	err := s.saves.Update(userID, func(p *player.Player, exists bool) (bool, error) {
		if exists {
			res.Player = p.Clone()
			return false, nil // already started: nothing to change
		}
		gift := free[s.pick(len(free))]
		*p = player.New(userID, s.now())
		startSpot := defaultStartSpot
		p.Galih = []player.Galih{{Variant: chosen.ID, Spot: &startSpot}}
		p.Achievements[VariantAchievement(chosen.ID)] = 1 // the first Galih has been in the team from the start
		p.Inventory[gift.ID] = 1
		p.Rooms = []player.Room{{
			Floor:  floors[0].ID,
			Wall:   walls[0].ID,
			Placed: []player.Placed{{Item: gift.ID, X: 1, Y: 1}}, // the back corner always fits any footprint, and no Galih stands there
		}}
		res.Created, res.FreeItem, res.ItemName = true, gift.ID, gift.Title()
		res.Player = p.Clone()
		return true, nil
	})
	if err != nil {
		return Started{}, err
	}

	if first := res.Player.Galih; len(first) > 0 {
		if it, ok := s.cat.Get(first[0].Variant); ok {
			res.GalihName = it.Title()
		} else {
			res.GalihName = first[0].Variant
		}
	}
	res.Picture = s.picture(res.Player, 0)
	return res, nil
}

// Picture draws room number `index` (from 0) of a player. It returns nil when the room cannot be drawn, and says why in the log:
// a missing picture must never stop the game from answering in text.
func (s *Service) picture(p player.Player, index int) []byte { return s.pictureWith(p, index, false) }

// pictureWith is picture, with the coordinate grid written on it when grid is true.
func (s *Service) pictureWith(p player.Player, index int, grid bool) []byte {
	l, err := s.Layout(p, index)
	if err == nil {
		l.Grid = grid
		var png []byte
		if png, err = s.paint.RenderRoom(l, room.BackgroundSolid); err == nil {
			return png
		}
	}
	s.log.Error("could not draw a room", "player", p.UserID, "room", index+1, "err", err)
	return nil
}

// houseImage draws every room of a player side by side. It returns nil when it cannot be drawn, and says why in the log, like picture.
func (s *Service) houseImage(p player.Player) []byte {
	layouts := make([]room.Layout, 0, len(p.Rooms))
	for i := range p.Rooms {
		l, err := s.Layout(p, i)
		if err != nil {
			s.log.Error("could not draw the house", "player", p.UserID, "room", i+1, "err", err)
			return nil
		}
		layouts = append(layouts, l)
	}
	png, err := s.paint.RenderHouse(layouts, room.BackgroundSolid)
	if err != nil {
		s.log.Error("could not draw the house", "player", p.UserID, "err", err)
		return nil
	}
	return png
}
