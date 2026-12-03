package game

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// The staff clock lets the team test the daily loop without waiting a real day: it can only be moved forward, and reset.
// It is meant for the test bot. After a reset the real date is behind whatever the players claimed on fake days, so they cannot claim again until real time catches up.
const (
	MinForward = time.Minute
	MaxForward = 400 * 24 * time.Hour // one move
	MaxOffset  = 400 * 24 * time.Hour // all moves together
)

// ErrBadForward means the amount to move the clock by is not allowed.
var ErrBadForward = errors.New("cannot move the clock by that much")

// Clock is the game's clock: the real time, plus whatever the staff moved it forward by.
type Clock struct {
	mu     sync.Mutex
	real   func() time.Time
	offset time.Duration
}

// NewClock makes a clock that starts equal to `real` (time.Now in the bot; a test passes its own).
func NewClock(real func() time.Time) *Clock { return &Clock{real: real} }

// Now is the game's time. Its method value, c.Now, is what game.New takes.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.real().Add(c.offset)
}

// Offset is how far the clock is ahead of the real time.
func (c *Clock) Offset() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.offset
}

// Forward moves the clock ahead and returns the new time. Too little, too much, or a total over MaxOffset is refused and changes nothing.
func (c *Clock) Forward(d time.Duration) (time.Time, error) {
	if d < MinForward || d > MaxForward {
		return time.Time{}, fmt.Errorf("%w: %v (from %v to %v)", ErrBadForward, d, MinForward, MaxForward)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.offset+d > MaxOffset {
		return time.Time{}, fmt.Errorf("%w: the clock is already %v ahead, and the most is %v", ErrBadForward, c.offset, MaxOffset)
	}
	c.offset += d
	return c.real().Add(c.offset), nil
}

// Reset puts the clock back to the real time.
func (c *Clock) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offset = 0
}
