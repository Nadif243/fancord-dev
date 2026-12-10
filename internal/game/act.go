package game

import (
	"errors"
	"time"

	"github.com/Nadif243/fancord-bot/internal/player"
)

// ErrNotStarted means the player has not started the game yet (they have no save).
var ErrNotStarted = errors.New("the player has not started yet")

// ErrNoSuchGalih means the player has no Galih in the slot they named. It always comes together with ErrBadInput.
var ErrNoSuchGalih = errors.New("the player has no Galih in that slot")

// nameOf is the display name of a catalog item, or its ID when the catalog does not know it.
func (s *Service) nameOf(id string) string {
	if it, ok := s.cat.Get(id); ok {
		return it.Title()
	}
	return id
}

// ErrBadInput means a command was given something that cannot be right (a Galih slot or stat that does not exist). The command's own menus never allow it.
var ErrBadInput = errors.New("not something the game understands")

// act runs one change for one existing player, under their lock, in one save.
//
// Before the change itself, any heavy training that has finished is collected: that is how "nothing runs in the background" works. The collected
// results and any newly unlocked achievements are handed back so the command can tell the player. If fn fails, nothing is saved at all (including the collecting), and the training is simply collected the next time.
func (s *Service) act(userID string, fn func(p *player.Player, now time.Time) (changed bool, err error)) (collected []TrainDone, unlocked []AchievementUnlocked, after player.Player, err error) {
	err = s.saves.Update(userID, func(p *player.Player, exists bool) (bool, error) {
		if !exists {
			return false, ErrNotStarted
		}
		now := s.now()
		collected = s.settle(p, now)
		changed, err := fn(p, now)
		if err != nil {
			return false, err
		}
		var evalChanged bool
		unlocked, evalChanged = s.evalAchievements(p)
		after = p.Clone()
		return changed || len(collected) > 0 || evalChanged, nil
	})
	if err != nil {
		return nil, nil, player.Player{}, err
	}
	return collected, unlocked, after, nil
}
