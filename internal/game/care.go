package game

import (
	"time"

	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/wib"
)

// CareOne is what happened to one Galih in a round of care.
type CareOne struct {
	Slot         int    // 0 for the first Galih
	Variant      string // the Galih's catalog ID
	GalihName    string
	Food         string // the food it ate (item ID); empty means it only had water
	FoodName     string
	Points       int // bond progress it gained
	LevelsGained int
	Decayed      int // bond progress lost to a long run of water only
	Level        int // bond level after
	Progress     int
	Need         int // progress needed for the next level (0 at the top level)
}

// CareResult is the answer to "care all".
type CareResult struct {
	Done       bool // false: every round of today was already used, and nothing changed
	FreeRound  bool // true when this round did not consume food (no_food round)
	Round      int  // which press of the day this was, from 1
	RoundsLeft int  // presses still possible today
	Coins      int
	Galih      []CareOne
	Settled    []TrainDone
	Unlocked   []AchievementUnlocked
	Player     player.Player
}

// resetDay makes the daily counts mean today: counts from an earlier day are dropped.
func resetDay(p *player.Player, today string) {
	if p.Today.Day != today {
		p.Today = player.Today{Day: today}
	}
}

// addBond adds progress to a bond, going up as many levels as it pays for, and returns how many levels that was.
// At the top level the progress stays 0: there is nothing more to earn.
func (s *Service) addBond(b *player.Bond, points int) (levels int) {
	b.Progress += points
	for b.Level < s.tune.Bond.MaxLevel && b.Progress >= s.tune.BondNeed(b.Level) {
		b.Progress -= s.tune.BondNeed(b.Level)
		b.Level++
		levels++
	}
	if b.Level >= s.tune.Bond.MaxLevel {
		b.Progress = 0
	}
	return levels
}

// Care feeds every Galih in one press: each eats the best food the player has, or has free water when the food runs out.
// A day allows a few presses (see tuning care.rounds); the first pays the most.
func (s *Service) Care(userID string) (CareResult, error) {
	var res CareResult
	settled, unlocked, p, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		resetDay(p, wib.Day(now))
		rounds := s.tune.Care.Rounds
		if p.Today.Care >= len(rounds) {
			return false, nil
		}
		round := rounds[p.Today.Care]
		first := p.Today.Care == 0
		res = CareResult{Done: true, FreeRound: round.NoFood, Round: p.Today.Care + 1, RoundsLeft: len(rounds) - p.Today.Care - 1, Coins: round.Coins}

		for i := range p.Galih {
			g := &p.Galih[i]
			one := CareOne{Slot: i, Variant: g.Variant, GalihName: s.nameOf(g.Variant)}
			points := s.tune.Care.WaterBond
			if !round.NoFood {
				if food, ok := s.tune.BestFood(p.Inventory); ok {
					points = s.tune.Foods[food]
					one.Food, one.FoodName = food, s.nameOf(food)
					if p.Inventory[food]--; p.Inventory[food] == 0 {
						delete(p.Inventory, food) // the record never holds an item with a count of 0
					}
					g.Bond.WaterDays = 0
				} else if first {
					g.Bond.WaterDays++
				}
			}
			one.Points = points * round.BondPercent / 100
			one.LevelsGained = s.addBond(&g.Bond, one.Points)

			// A long run of water only slowly costs progress (never a level, never below 0), and only on a food-consuming first press of a day.
			if first && !round.NoFood && one.Food == "" && g.Bond.WaterDays > s.tune.Care.WaterOnlyDaysBeforeDecay {
				one.Decayed = min(g.Bond.Progress, s.tune.Care.WaterDecay)
				g.Bond.Progress -= one.Decayed
			}
			one.Level, one.Progress = g.Bond.Level, g.Bond.Progress
			if g.Bond.Level < s.tune.Bond.MaxLevel {
				one.Need = s.tune.BondNeed(g.Bond.Level)
			}
			res.Galih = append(res.Galih, one)
		}
		p.Coins += round.Coins
		p.Today.Care++
		return true, nil
	})
	if err != nil {
		return CareResult{}, err
	}
	res.Settled, res.Unlocked, res.Player = settled, unlocked, p
	return res, nil
}
