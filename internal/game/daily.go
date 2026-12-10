package game

import (
	"fmt"
	"time"

	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/wib"
)

// DailyResult is the answer to claiming the daily reward.
type DailyResult struct {
	Claimed    bool   // false: it was already claimed today, and nothing changed
	Streak     int    // the streak after this claim (or the current one when not claimed)
	StreakLost bool   // the streak had run out and starts again from 1
	Coins      int    // coins given, streak bonus included
	Food       string // the item ID of the food given (empty: none)
	FoodName   string
	FoodCount  int
	Settled    []TrainDone
	Unlocked   []AchievementUnlocked
	Player     player.Player
}

// WeeklyResult is the answer to claiming the weekly reward.
type WeeklyResult struct {
	Claimed   bool // false: already claimed this week
	Coins     int
	Food      string
	FoodName  string
	FoodCount int
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
	Player    player.Player
}

// nextStreak says what the streak becomes when the player claims on `today`.
//
// The grace works like this: the streak survives as long as at most `grace` whole days went by with no claim in between.
// With a grace of 4, claiming on Monday and then on Saturday (Tue, Wed, Thu, Fri missed) keeps it; claiming on Sunday (five missed) does not.
func nextStreak(prev player.Streak, today string, grace int) (count int, lost bool, err error) {
	if prev.LastDay == "" {
		return 1, false, nil
	}
	gap, err := wib.DaysBetween(prev.LastDay, today)
	if err != nil {
		return 0, false, fmt.Errorf("streak: %w", err)
	}
	if missed := gap - 1; missed <= grace {
		return prev.Count + 1, false, nil
	}
	return 1, prev.Count > 0, nil
}

// StreakNow is the streak a player really has today: the stored count, unless so many days passed that it has already run out (then 0).
// It is what status shows, so nobody is told they have a streak that the next claim would reset.
func StreakNow(s player.Streak, today string, grace int) int {
	if s.LastDay == "" || s.Count <= 0 {
		return 0
	}
	gap, err := wib.DaysBetween(s.LastDay, today)
	if err != nil || gap-1 > grace {
		return 0
	}
	return s.Count
}

// Daily gives the daily reward once per WIB day, however often the button is pressed.
func (s *Service) Daily(userID string) (DailyResult, error) {
	var res DailyResult
	settled, unlocked, p, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		today := wib.Day(now)
		if p.Claims.Daily >= today { // equal: already today; later: the clock was set back, which only the staff clock can do
			res.Streak = StreakNow(p.Streak, today, s.tune.Streak.GraceDays)
			return false, nil
		}
		count, lost, err := nextStreak(p.Streak, today, s.tune.Streak.GraceDays)
		if err != nil {
			return false, err
		}
		d := s.tune.Daily
		bonus := min(d.StreakBonusMax, d.StreakBonusPerDay*(count-1))
		p.Streak = player.Streak{Count: count, LastDay: today}
		if count > p.Achievements[AchMaxStreak] {
			p.Achievements[AchMaxStreak] = count
		}
		p.Claims.Daily = today
		p.Coins += d.Coins + bonus
		if d.Food != "" {
			p.Inventory[d.Food] += d.FoodCount
		}
		res = DailyResult{Claimed: true, Streak: count, StreakLost: lost, Coins: d.Coins + bonus, Food: d.Food, FoodName: s.nameOf(d.Food), FoodCount: d.FoodCount}
		return true, nil
	})
	if err != nil {
		return DailyResult{}, err
	}
	res.Settled, res.Unlocked, res.Player = settled, unlocked, p
	return res, nil
}

// Weekly gives the weekly reward once per WIB week (a week starts on Monday at midnight WIB).
func (s *Service) Weekly(userID string) (WeeklyResult, error) {
	var res WeeklyResult
	settled, unlocked, p, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		week := wib.Week(now)
		if p.Claims.Weekly >= week {
			return false, nil
		}
		w := s.tune.Weekly
		p.Claims.Weekly = week
		p.Coins += w.Coins
		if w.Food != "" {
			p.Inventory[w.Food] += w.FoodCount
		}
		res = WeeklyResult{Claimed: true, Coins: w.Coins, Food: w.Food, FoodName: s.nameOf(w.Food), FoodCount: w.FoodCount}
		return true, nil
	})
	if err != nil {
		return WeeklyResult{}, err
	}
	res.Settled, res.Unlocked, res.Player = settled, unlocked, p
	return res, nil
}
