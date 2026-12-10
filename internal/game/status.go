package game

import (
	"cmp"
	"slices"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/wib"
)

// GalihView is one Galih as the player sees it.
type GalihView struct {
	Slot      int
	Main      bool // true for slot 0 (Main Galih, always placed in the house)
	Variant   string
	Name      string
	Room      int           // 1-based room number where this Galih stands, or 0 when not placed in any room
	X, Y      int           // 1-based floor tile coordinates (0 when unplaced)
	Base      catalog.Stats // from the catalog
	Trained   catalog.Stats // added by training
	Cap       int           // the most trained points one stat may have now
	Level     int           // bond level
	Progress  int
	Need      int // progress needed for the next level; 0 at the top level
	Training  *player.Training
	Remaining time.Duration // until a heavy training finishes (0 when none)
}

// FoodView is a food the player owns.
type FoodView struct {
	ID    string
	Name  string
	Count int
	Bond  int // bond points one gives
}

// StatusView is everything the status screen shows.
type StatusView struct {
	Galih                 []GalihView
	Coins                 int
	Fragments             int
	Streak                int  // the streak the player has today (0 when it has run out)
	DailyReady            bool // the daily reward can be claimed now
	WeeklyReady           bool
	CareLeft              int // presses of "care all" left today
	TrainLeft             int // instant trainings left today
	Foods                 []FoodView
	Offer                 string          // the display name of a Galih waiting for a decision ("" when none)
	Extracts              []catalog.Stats // the points left in each extracted-stat item
	UnclaimedAchievements int             // how many unlocked achievements are ready to claim
	UnclaimedSets         int             // how many completed item sets have unclaimed rewards
	Settled               []TrainDone
	Unlocked              []AchievementUnlocked
}

// Status shows where a player stands. Opening it also collects any heavy training that has finished.
func (s *Service) Status(userID string) (StatusView, error) {
	var now time.Time
	settled, unlocked, p, err := s.act(userID, func(p *player.Player, t time.Time) (bool, error) {
		now = t
		return false, nil
	})
	if err != nil {
		return StatusView{}, err
	}
	v := s.statusOf(p, now, settled)
	v.Unlocked = unlocked
	return v, nil
}

// statusOf builds the view from a record. It changes nothing.
func (s *Service) statusOf(p player.Player, now time.Time, settled []TrainDone) StatusView {
	today := wib.Day(now)
	v := StatusView{
		Coins: p.Coins, Fragments: p.Fragments, Settled: settled,
		UnclaimedAchievements: countUnclaimedAchievements(p),
		UnclaimedSets:         countUnclaimedSets(p),
		Streak:                StreakNow(p.Streak, today, s.tune.Streak.GraceDays),
		DailyReady:            p.Claims.Daily < today,
		WeeklyReady:           p.Claims.Weekly < wib.Week(now),
		CareLeft:              len(s.tune.Care.Rounds),
		TrainLeft:             s.tune.Train.Instant.PerDay,
	}
	if p.Offer != "" {
		v.Offer = s.nameOf(p.Offer)
	}
	v.Extracts = slices.Clone(p.Extracts)
	if p.Today.Day == today {
		v.CareLeft = max(0, v.CareLeft-p.Today.Care)
		v.TrainLeft = max(0, v.TrainLeft-p.Today.Train)
	}
	for i, g := range p.Galih {
		gv := GalihView{Slot: i, Main: i == 0, Variant: g.Variant, Name: g.Variant, Trained: g.Trained, Cap: s.tune.StatCap(g.Bond.Level),
			Level: g.Bond.Level, Progress: g.Bond.Progress, Training: g.Training}
		if sp := s.effectiveSpot(p, i); sp != nil {
			gv.Room, gv.X, gv.Y = sp.Room+1, sp.X, sp.Y
		}
		if it, ok := s.cat.Get(g.Variant); ok {
			gv.Name = it.Title()
			if it.BaseStats != nil {
				gv.Base = *it.BaseStats
			}
		}
		if g.Bond.Level < s.tune.Bond.MaxLevel {
			gv.Need = s.tune.BondNeed(g.Bond.Level)
		}
		if g.Training != nil {
			gv.Remaining = max(0, g.Training.Until.Sub(now))
		}
		v.Galih = append(v.Galih, gv)
	}
	for id, n := range p.Inventory {
		it, ok := s.cat.Get(id)
		if !ok || it.Kind != catalog.Food {
			continue
		}
		v.Foods = append(v.Foods, FoodView{ID: id, Name: it.Title(), Count: n, Bond: s.tune.Foods[id]})
	}
	slices.SortFunc(v.Foods, func(a, b FoodView) int { return cmp.Compare(a.ID, b.ID) })
	return v
}
