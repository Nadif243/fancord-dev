// Package tuning holds every number that decides how generous the game is: reward sizes, the streak's grace, how fast bond grows, how far training can go.
//
// The numbers live in one file (assets/tuning.json), never in code, so balancing the game is editing that file. The file is read strictly:
// a misspelled field or a number that makes no sense is an error at start, not a surprise for a player. All numbers in the shipped file are placeholders until they are tuned by simulation.
package tuning

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// FormatVersion is the version number written in tuning.json.
const FormatVersion = 1

// Reward is what a daily or weekly claim gives: coins, and some of one food.
type Reward struct {
	Coins int    `json:"coins"`
	Food  string `json:"food,omitempty"` // a food item ID; empty means no food
	// FoodCount is how many of Food are given.
	FoodCount int `json:"food_count,omitempty"`
}

// Daily is the daily reward. The streak adds a little each day of the streak, up to a limit.
type Daily struct {
	Reward
	StreakBonusPerDay int `json:"streak_bonus_per_day"`
	StreakBonusMax    int `json:"streak_bonus_max"`
}

// CareRound is one press of "care all" in a day. The first round of the day pays the most; the next ones pay less, so extra play gives only a small bonus.
type CareRound struct {
	Coins       int `json:"coins"`
	BondPercent int `json:"bond_percent"` // how much of the full bond points the round gives (100 = all)
}

// Care is feeding.
type Care struct {
	Rounds []CareRound `json:"rounds"`
	// WaterBond is the bond points free water gives (food gives what Foods says).
	WaterBond int `json:"water_bond"`
	// After this many days in a row on water only, each further such day costs WaterDecay bond progress. Food ends the run.
	WaterOnlyDaysBeforeDecay int `json:"water_only_days_before_decay"`
	WaterDecay               int `json:"water_decay"`
}

// Bond is how bond levels grow: reaching the next level takes NeedBase + NeedStep * level progress, so each level needs more than the last.
type Bond struct {
	NeedBase int `json:"need_base"`
	NeedStep int `json:"need_step"`
	MaxLevel int `json:"max_level"`
}

// Instant is the training that happens at once. PerDay is how many a player may do each day.
type Instant struct {
	Gain   int `json:"gain"`
	PerDay int `json:"per_day"`
	Coins  int `json:"coins"`
}

// Heavy is the training that takes hours and gives a bit more.
type Heavy struct {
	Gain  int `json:"gain"`
	Hours int `json:"hours"`
	Coins int `json:"coins"`
}

// Training: a trained stat can never pass the cap, which grows with bond level up to StatLimit.
type Training struct {
	StatLimit     int     `json:"stat_limit"`
	CapBase       int     `json:"cap_base"`
	CapPerBondLvl int     `json:"cap_per_bond_level"`
	Instant       Instant `json:"instant"`
	Heavy         Heavy   `json:"heavy"`
}

// Tuning is the whole file.
type Tuning struct {
	Version int `json:"version"`
	Streak  struct {
		// GraceDays is how many whole days a player may miss without losing the streak.
		GraceDays int `json:"grace_days"`
	} `json:"streak"`
	Daily  Daily          `json:"daily"`
	Weekly Reward         `json:"weekly"`
	Foods  map[string]int `json:"foods"` // food item ID -> bond points it gives
	Care   Care           `json:"care"`
	Bond   Bond           `json:"bond"`
	Train  Training       `json:"training"`
}

// Parse reads and checks the file. It reports every problem it finds, so one run shows everything to fix.
func Parse(r io.Reader) (*Tuning, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read tuning: %w", err)
	}
	var t Tuning
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields() // a misspelled number would otherwise be ignored and left at zero
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("tuning is not valid: %w", err)
	}
	if dec.More() {
		return nil, errors.New("tuning is not valid: extra text after the closing brace")
	}
	if t.Version != FormatVersion {
		return nil, fmt.Errorf("tuning has format version %d, but this bot understands version %d", t.Version, FormatVersion)
	}
	if problems := t.check(); len(problems) > 0 {
		return nil, errors.New("tuning: " + strings.Join(problems, "; "))
	}
	return &t, nil
}

func (t *Tuning) check() []string {
	var bad []string
	add := func(format string, args ...any) { bad = append(bad, fmt.Sprintf(format, args...)) }
	inRange := func(name string, v, lo, hi int) {
		if v < lo || v > hi {
			add("%s is %d; it must be between %d and %d", name, v, lo, hi)
		}
	}

	inRange("streak.grace_days", t.Streak.GraceDays, 0, 14)

	for _, rw := range []struct {
		name string
		r    Reward
	}{{"daily", t.Daily.Reward}, {"weekly", t.Weekly}} {
		inRange(rw.name+".coins", rw.r.Coins, 0, 100000)
		switch {
		case rw.r.Food == "" && rw.r.FoodCount != 0:
			add("%s.food_count is %d but there is no %s.food", rw.name, rw.r.FoodCount, rw.name)
		case rw.r.Food != "":
			if _, ok := t.Foods[rw.r.Food]; !ok {
				add("%s.food %q is not listed under foods", rw.name, rw.r.Food)
			}
			inRange(rw.name+".food_count", rw.r.FoodCount, 1, 99)
		}
	}
	inRange("daily.streak_bonus_per_day", t.Daily.StreakBonusPerDay, 0, 10000)
	inRange("daily.streak_bonus_max", t.Daily.StreakBonusMax, 0, 100000)

	if len(t.Foods) == 0 {
		add("foods is empty: care would have nothing better than water")
	}
	for id, bond := range t.Foods {
		if !strings.HasPrefix(id, "food_") {
			add("foods: %q is not a food ID (food_...)", id)
		}
		inRange("foods."+id, bond, 1, 10000)
	}

	if n := len(t.Care.Rounds); n < 1 || n > 5 {
		add("care.rounds has %d entries; use 1 to 5 presses per day", n)
	}
	for i, r := range t.Care.Rounds {
		inRange(fmt.Sprintf("care.rounds[%d].coins", i), r.Coins, 0, 100000)
		inRange(fmt.Sprintf("care.rounds[%d].bond_percent", i), r.BondPercent, 0, 100)
	}
	if len(t.Care.Rounds) > 0 && t.Care.Rounds[0].BondPercent != 100 {
		add("care.rounds[0].bond_percent must be 100: the first press of the day gives the full amount")
	}
	inRange("care.water_bond", t.Care.WaterBond, 0, 10000)
	inRange("care.water_only_days_before_decay", t.Care.WaterOnlyDaysBeforeDecay, 1, 365)
	inRange("care.water_decay", t.Care.WaterDecay, 0, 10000)

	inRange("bond.need_base", t.Bond.NeedBase, 1, 100000)
	inRange("bond.need_step", t.Bond.NeedStep, 0, 100000)
	inRange("bond.max_level", t.Bond.MaxLevel, 1, 500)

	tr := t.Train
	inRange("training.stat_limit", tr.StatLimit, 1, 10000)
	inRange("training.cap_base", tr.CapBase, 1, 10000)
	inRange("training.cap_per_bond_level", tr.CapPerBondLvl, 0, 10000)
	if tr.CapBase > tr.StatLimit {
		add("training.cap_base %d is above training.stat_limit %d", tr.CapBase, tr.StatLimit)
	}
	inRange("training.instant.gain", tr.Instant.Gain, 1, 1000)
	inRange("training.instant.per_day", tr.Instant.PerDay, 1, 100)
	inRange("training.instant.coins", tr.Instant.Coins, 0, 100000)
	inRange("training.heavy.gain", tr.Heavy.Gain, 1, 1000)
	inRange("training.heavy.hours", tr.Heavy.Hours, 1, 72)
	inRange("training.heavy.coins", tr.Heavy.Coins, 0, 100000)
	if tr.Heavy.Gain < tr.Instant.Gain {
		add("training.heavy.gain %d is below training.instant.gain %d; heavy training must give a bit more", tr.Heavy.Gain, tr.Instant.Gain)
	}
	slices.Sort(bad)
	return bad
}

// BondNeed is the progress needed to go from bond level `level` to the next one.
func (t *Tuning) BondNeed(level int) int { return t.Bond.NeedBase + t.Bond.NeedStep*level }

// StatCap is how many trained points one stat may have at a bond level.
func (t *Tuning) StatCap(bondLevel int) int {
	return min(t.Train.StatLimit, t.Train.CapBase+t.Train.CapPerBondLvl*bondLevel)
}

// BestFood picks the food in an inventory that gives the most bond (the lower ID on a tie, so the choice never changes between two looks).
func (t *Tuning) BestFood(inventory map[string]int) (id string, ok bool) {
	for food, bond := range t.Foods {
		if inventory[food] <= 0 {
			continue
		}
		if !ok || bond > t.Foods[id] || (bond == t.Foods[id] && food < id) {
			id, ok = food, true
		}
	}
	return id, ok
}
