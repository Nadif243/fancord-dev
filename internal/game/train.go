package game

import (
	"fmt"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/player"
	"github.com/Nadif243/fancord-bot/internal/wib"
)

// TrainOutcome says what happened to a training request.
type TrainOutcome int

const (
	Trained      TrainOutcome = iota // an instant training was done
	HeavyStarted                     // a heavy training was started; it finishes at Until
	Busy                             // that Galih already has a heavy training under way
	AtCap                            // the stat is at the most its bond level allows; nothing was used up
	LimitReached                     // no instant trainings left today
)

// TrainResult is the answer to a training request.
type TrainResult struct {
	Outcome   TrainOutcome
	Slot      int
	GalihName string
	Stat      string
	Gained    int       // points added now (Trained)
	Value     int       // the stat's trained points after
	Cap       int       // the most trained points this stat may have at the Galih's bond level
	Coins     int       // coins given now
	Until     time.Time // when a heavy training finishes (HeavyStarted, Busy)
	Left      int       // instant trainings left today
	Settled   []TrainDone
	Unlocked  []AchievementUnlocked
	Player    player.Player
}

// TrainDone is a heavy training that finished and was collected.
type TrainDone struct {
	Slot      int
	GalihName string
	Stat      string
	Gained    int // may be less than the training promised when the stat reached its cap meanwhile
	Coins     int
}

// settle collects every heavy training that has finished by `now`: the points are added (up to the cap), the coins paid, the training cleared.
// It changes p and returns what it did. The caller saves.
func (s *Service) settle(p *player.Player, now time.Time) []TrainDone {
	var done []TrainDone
	for i := range p.Galih {
		g := &p.Galih[i]
		if g.Training == nil || now.Before(g.Training.Until) {
			continue
		}
		gained := s.addTrained(g, g.Training.Stat, g.Training.Gain)
		if gained > 0 {
			if p.Achievements == nil {
				p.Achievements = map[string]int{}
			}
			p.Achievements[AchTrainedTotal] += gained
		}
		coins := s.tune.Train.Heavy.Coins
		p.Coins += coins
		done = append(done, TrainDone{Slot: i, GalihName: s.nameOf(g.Variant), Stat: g.Training.Stat, Gained: gained, Coins: coins})
		g.Training = nil
	}
	return done
}

// addTrained adds up to `gain` points to a stat of a Galih without passing the cap, and returns how many were added.
func (s *Service) addTrained(g *player.Galih, stat string, gain int) int {
	cur, _ := g.Trained.Get(stat)
	room := max(0, s.tune.StatCap(g.Bond.Level)-cur)
	add := min(gain, room)
	g.Trained, _ = g.Trained.With(stat, cur+add)
	return add
}

// Train trains one Galih (slot counts from 0) in one stat.
//
// Instant training is done at once, a few times a day. Heavy training is only started: it takes hours, the finish time is saved, and
// the result is collected the next time the player opens the game (see settle), so nothing has to run in the background.
func (s *Service) Train(userID string, slot int, stat string, heavy bool) (TrainResult, error) {
	var res TrainResult
	if _, ok := (catalog.Stats{}).Get(stat); !ok {
		return TrainResult{}, fmt.Errorf("%w: stat %q (use %v)", ErrBadInput, stat, catalog.StatNames)
	}
	settled, unlocked, p, err := s.act(userID, func(p *player.Player, now time.Time) (bool, error) {
		if slot < 0 || slot >= len(p.Galih) {
			return false, fmt.Errorf("%w: %w: slot %d (the player has %d)", ErrBadInput, ErrNoSuchGalih, slot+1, len(p.Galih))
		}
		resetDay(p, wib.Day(now))
		g := &p.Galih[slot]
		cur, _ := g.Trained.Get(stat)
		capNow := s.tune.StatCap(g.Bond.Level)
		res = TrainResult{Slot: slot, GalihName: s.nameOf(g.Variant), Stat: stat, Value: cur, Cap: capNow, Left: max(0, s.tune.Train.Instant.PerDay-p.Today.Train)}

		switch {
		case g.Training != nil:
			res.Outcome, res.Until = Busy, g.Training.Until
			return false, nil
		case cur >= capNow:
			res.Outcome = AtCap // nothing is used up: the player is told to raise the bond first
			return false, nil
		case heavy:
			h := s.tune.Train.Heavy
			until := now.Add(time.Duration(h.Hours) * time.Hour)
			g.Training = &player.Training{Stat: stat, Gain: h.Gain, Until: until.UTC()}
			res.Outcome, res.Until = HeavyStarted, until
			return true, nil
		case p.Today.Train >= s.tune.Train.Instant.PerDay:
			res.Outcome = LimitReached
			return false, nil
		}
		in := s.tune.Train.Instant
		res.Gained = s.addTrained(g, stat, in.Gain)
		if res.Gained > 0 {
			if p.Achievements == nil {
				p.Achievements = map[string]int{}
			}
			p.Achievements[AchTrainedTotal] += res.Gained
		}
		res.Value = cur + res.Gained
		res.Coins = in.Coins
		p.Coins += in.Coins
		p.Today.Train++
		res.Left = in.PerDay - p.Today.Train
		res.Outcome = Trained
		return true, nil
	})
	if err != nil {
		return TrainResult{}, err
	}
	res.Settled, res.Unlocked, res.Player = settled, unlocked, p
	return res, nil
}
