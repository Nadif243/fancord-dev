// Package player is the record the game keeps for each player, and how it is turned into a file and back.
//
// The record has a version number. When the shape of the record ever has to change, the version goes up and a migration (a small function in the table below)
// turns an old file into the new shape on load, so nobody's progress is lost. A file with a NEWER version than the bot knows is refused, never guessed at.
package player

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Nadif243/fancord-bot/internal/catalog"
)

// CurrentVersion is the version of the record this bot writes.
const CurrentVersion = 1

// The limits of the game's design.
const (
	MaxExtracts = 20 // how many extracted-stat items a player may hold at once
	MaxGalih    = 3  // every player holds exactly three Galih when fully set up; a new player starts with one
	MaxRooms    = 4
	Grid        = 4 // the floor is 4x4 tiles
	WallRows    = 2 // each wall has 4 columns (the same as the floor is wide) by 2 rows of decoration cells
)

// The two back walls, as they are written in saves.
const (
	WallLeft  = "left"
	WallRight = "right"
)

// The two furniture orientations, as they are written in saves. Empty ("") means FacingLeft (the default W x D footprint).
const (
	FacingLeft  = "left"
	FacingRight = "right"
)

// ErrCorrupt means the file cannot be trusted: it is not valid JSON, or breaks a rule of the record. It is never repaired automatically.
var ErrCorrupt = errors.New("save is damaged")

// ErrTooNew means the file was written by a newer bot than this one.
var ErrTooNew = errors.New("save was written by a newer version of the bot")

// Bond is how close a Galih is to its player. It rises with feeding (Phase 3).
type Bond struct {
	Level    int `json:"level"`
	Progress int `json:"progress"`
	// WaterDays is how many care days in a row this Galih had water and no food. A long run slowly costs bond progress; food ends it.
	WaterDays int `json:"water_days,omitempty"`
}

// Training is a heavy training that is under way. It finishes by itself at Until: nothing runs in the background, the result is collected
// the next time the player opens the game.
type Training struct {
	Stat  string    `json:"stat"` // one of catalog.StatNames
	Gain  int       `json:"gain"` // the most points it will add (the stat's cap may allow fewer)
	Until time.Time `json:"until"`
}

// GalihSpot is where one Galih stands in the player's house: Room is 0-based (index into Rooms),
// and X, Y are 1-based floor tile coordinates (1..Grid). Nil means the Galih is not placed in any room.
type GalihSpot struct {
	Room int `json:"room"`
	X    int `json:"x"`
	Y    int `json:"y"`
}

// Galih is one of the player's Galih. Its base stats come from the catalog by variant; only what training added is stored here.
type Galih struct {
	Variant   string            `json:"variant"`
	Trained   catalog.Stats     `json:"trained"`
	Bond      Bond              `json:"bond"`
	Training  *Training         `json:"training,omitempty"`  // a heavy training in progress, if any
	Spot      *GalihSpot        `json:"spot,omitempty"`      // where this Galih stands in the house, if placed
	Equipment map[string]string `json:"equipment,omitempty"` // stage 2
}

// Placed is one item standing in a room: its ID, the tile of its back corner (counted from 1), and optional facing.
type Placed struct {
	Item   string `json:"item"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Facing string `json:"facing,omitempty"` // "" or FacingLeft = default (W x D); FacingRight = rotated (D x W)
}

// Hung is one decoration on a wall of a room: its ID, which wall, and the cell of its top corner. The column is counted from the back corner and the row from the top, both from 1.
type Hung struct {
	Item string `json:"item"`
	Wall string `json:"wall"` // WallLeft or WallRight
	X    int    `json:"x"`
	Y    int    `json:"y"`
}

// Room is one of the player's rooms.
type Room struct {
	Floor  string   `json:"floor"`
	Wall   string   `json:"wall"`
	Placed []Placed `json:"placed"`
	Decor  []Hung   `json:"decor,omitempty"` // added after the first release of the format: a save without it simply has no decoration, so the version number does not change
}

// Streak is the combined daily streak. LastDay is a WIB day such as 2026-12-01.
type Streak struct {
	Count   int    `json:"count"`
	LastDay string `json:"last_day,omitempty"`
}

// Today is what the player has already done on one WIB day, so the daily limits hold. When Day is not today, the counts are from an earlier day and mean nothing.
type Today struct {
	Day   string `json:"day,omitempty"`
	Care  int    `json:"care,omitempty"`  // how many times "care all" was pressed
	Train int    `json:"train,omitempty"` // how many instant trainings were done
	// Bought is how many copies of each rotating shop item were bought today (item ID -> copies), which is what keeps a day's stock limited.
	Bought map[string]int `json:"bought,omitempty"`
	// Visited lists the Discord user IDs of other players whose room or house was visited today (WIB), so each friend counts at most once per day.
	Visited []string `json:"visited,omitempty"`
}

// Claims are the last day or week each reward was taken, claimed stream reward keys ("normal:<videoID>" / "collab:<videoID>"), seasonal event set claims, and per-event shop purchase counts.
type Claims struct {
	Daily       string                    `json:"daily,omitempty"`
	Weekly      string                    `json:"weekly,omitempty"`
	Streams     []string                  `json:"streams,omitempty"`
	Events      map[string]string         `json:"events,omitempty"`
	EventBought map[string]map[string]int `json:"event_bought,omitempty"`
}

// Player is everything the game knows about one person.
type Player struct {
	Version      int            `json:"version"`
	UserID       string         `json:"user_id"`
	Created      time.Time      `json:"created"`
	Galih        []Galih        `json:"galih"`
	Coins        int            `json:"coins"` // the main currency (working name)
	Fragments    int            `json:"fragments"`
	Inventory    map[string]int `json:"inventory"` // item ID -> how many are owned
	Rooms        []Room         `json:"rooms"`     // the rooms that are unlocked; the first is the starter room
	Streak       Streak         `json:"streak"`
	Claims       Claims         `json:"claims"`
	Today        Today          `json:"today"`
	Achievements map[string]int `json:"achievements"`
	Pity         map[string]int `json:"pity"` // gacha pity counters
	// Offer is a Galih variant won from the gacha while the team was full. It waits here until the player swaps it into the team or turns it into fragments.
	Offer string `json:"offer,omitempty"`
	// Extracts are items made by extracting a Galih's trained stats. Each holds the points that are left in it; it can be used on any Galih.
	Extracts []catalog.Stats `json:"extracts,omitempty"`
}

var userIDPattern = regexp.MustCompile(`^[0-9]{1,20}$`)

// ValidUserID says whether s can be a Discord user ID. It is also what keeps a file name safe: digits only.
func ValidUserID(s string) bool { return userIDPattern.MatchString(s) }

// New makes the empty record of a new player.
func New(userID string, now time.Time) Player {
	return Player{
		Version:      CurrentVersion,
		UserID:       userID,
		Created:      now.UTC(),
		Inventory:    map[string]int{},
		Achievements: map[string]int{},
		Pity:         map[string]int{},
	}
}

// Validate checks the rules of the record itself (it does not look anything up in the catalog, so a retired or renamed item never locks a player out).
func (p Player) Validate() error {
	var bad []string
	add := func(format string, args ...any) { bad = append(bad, fmt.Sprintf(format, args...)) }
	if p.Version != CurrentVersion {
		add("version %d, want %d", p.Version, CurrentVersion)
	}
	if !ValidUserID(p.UserID) {
		add("user_id %q is not a Discord ID", p.UserID)
	}
	if len(p.Galih) > MaxGalih {
		add("%d Galih, at most %d", len(p.Galih), MaxGalih)
	}
	seenSpots := map[GalihSpot]int{}
	for n, g := range p.Galih {
		if g.Variant == "" {
			add("galih %d has no variant", n+1)
		}
		if s := g.Trained; s.Health < 0 || s.Power < 0 || s.Guard < 0 || s.Speed < 0 {
			add("galih %d has negative trained points", n+1)
		}
		if g.Bond.Level < 0 || g.Bond.Progress < 0 || g.Bond.WaterDays < 0 {
			add("galih %d has a negative bond", n+1)
		}
		if t := g.Training; t != nil {
			if _, ok := (catalog.Stats{}).Get(t.Stat); !ok || t.Gain < 1 || t.Until.IsZero() {
				add("galih %d has a training that makes no sense (stat %q, gain %d)", n+1, t.Stat, t.Gain)
			}
		}
		if sp := g.Spot; sp != nil {
			if sp.Room < 0 || sp.Room >= len(p.Rooms) || sp.X < 1 || sp.X > Grid || sp.Y < 1 || sp.Y > Grid {
				add("galih %d stands in room %d at (%d,%d), outside the house", n+1, sp.Room+1, sp.X, sp.Y)
			} else if prev, dup := seenSpots[*sp]; dup {
				add("galih %d and galih %d both stand in room %d at (%d,%d)", prev, n+1, sp.Room+1, sp.X, sp.Y)
			} else {
				seenSpots[*sp] = n + 1
			}
		}
	}
	if p.Coins < 0 || p.Fragments < 0 {
		add("negative coins or fragments")
	}
	for id, n := range p.Inventory {
		if id == "" || n <= 0 {
			add("inventory has %q x %d", id, n)
		}
	}
	if len(p.Rooms) > MaxRooms {
		add("%d rooms, at most %d", len(p.Rooms), MaxRooms)
	}
	for n, r := range p.Rooms {
		if r.Floor == "" || r.Wall == "" {
			add("room %d has no floor or wall", n+1)
		}
		for _, it := range r.Placed {
			if it.Item == "" || it.X < 1 || it.X > Grid || it.Y < 1 || it.Y > Grid {
				add("room %d has an item %q at (%d,%d), outside the %dx%d floor", n+1, it.Item, it.X, it.Y, Grid, Grid)
			}
			if it.Facing != "" && it.Facing != FacingLeft && it.Facing != FacingRight {
				add("room %d has an item %q with unknown facing %q", n+1, it.Item, it.Facing)
			}
		}
		for _, d := range r.Decor {
			if d.Item == "" || (d.Wall != WallLeft && d.Wall != WallRight) || d.X < 1 || d.X > Grid || d.Y < 1 || d.Y > WallRows {
				add("room %d has a decoration %q on wall %q at column %d, row %d, outside the %dx%d wall", n+1, d.Item, d.Wall, d.X, d.Y, Grid, WallRows)
			}
		}
	}
	if p.Streak.Count < 0 {
		add("negative streak")
	}
	if p.Today.Care < 0 || p.Today.Train < 0 {
		add("negative daily counts")
	}
	for id, n := range p.Today.Bought {
		if id == "" || n <= 0 {
			add("today's purchases have %q x %d", id, n)
		}
	}
	for _, id := range p.Today.Visited {
		if !ValidUserID(id) {
			add("today's visits have invalid user_id %q", id)
		}
	}
	if len(p.Extracts) > MaxExtracts {
		add("%d extracted-stat items, at most %d", len(p.Extracts), MaxExtracts)
	}
	for n, e := range p.Extracts {
		if e.Health < 0 || e.Power < 0 || e.Guard < 0 || e.Speed < 0 || e.Total() == 0 {
			add("extracted-stat item %d is empty or has negative points", n+1)
		}
	}
	for k, n := range p.Achievements {
		if n < 0 {
			add("achievement %q is negative", k)
		}
	}
	for k, n := range p.Pity {
		if n < 0 {
			add("pity %q is negative", k)
		}
	}
	for ev, setID := range p.Claims.Events {
		if ev == "" || setID == "" {
			add("event claim has empty id (%q -> %q)", ev, setID)
		}
	}
	for ev, bought := range p.Claims.EventBought {
		if ev == "" {
			add("event purchase map has empty event id")
			continue
		}
		for item, n := range bought {
			if item == "" || n <= 0 {
				add("event %q purchases have %q x %d", ev, item, n)
			}
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("%w: %s", ErrCorrupt, strings.Join(bad, "; "))
	}
	return nil
}

// Encode turns a record into the text of its file. A record that breaks the rules is refused: a bad value is better caught before it is written than found later.
func Encode(p Player) ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("refusing to save player %s: %w", p.UserID, err)
	}
	out, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode player %s: %w", p.UserID, err)
	}
	return append(out, '\n'), nil
}

// migrations turns a record of version N into version N+1. It is empty because there is only one version so far;
// the day the record changes, add the function for the old version here and raise CurrentVersion.
var migrations = map[int]func(map[string]any) error{}

// Decode reads a file's text into a record, migrating an old version first.
func Decode(data []byte) (Player, error) {
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Player{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	switch {
	case head.Version < 1:
		return Player{}, fmt.Errorf("%w: no version number", ErrCorrupt)
	case head.Version > CurrentVersion:
		return Player{}, fmt.Errorf("%w (file version %d, this bot understands up to %d)", ErrTooNew, head.Version, CurrentVersion)
	case head.Version < CurrentVersion:
		var err error
		if data, err = migrate(data, head.Version); err != nil {
			return Player{}, err
		}
	}

	var p Player
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields() // a field this bot does not know about means the shape changed without a version bump: stop rather than lose it on the next save
	if err := dec.Decode(&p); err != nil {
		return Player{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if p.Inventory == nil { // JSON null becomes an empty map, so code can always write to it
		p.Inventory = map[string]int{}
	}
	if p.Achievements == nil {
		p.Achievements = map[string]int{}
	}
	if p.Pity == nil {
		p.Pity = map[string]int{}
	}
	if err := p.Validate(); err != nil {
		return Player{}, err
	}
	return p, nil
}

// migrate runs the migrations from version `from` up to CurrentVersion.
func migrate(data []byte, from int) ([]byte, error) {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	for v := from; v < CurrentVersion; v++ {
		step, ok := migrations[v]
		if !ok {
			return nil, fmt.Errorf("no migration from version %d to %d", v, v+1)
		}
		if err := step(raw); err != nil {
			return nil, fmt.Errorf("migrate version %d to %d: %w", v, v+1, err)
		}
		raw["version"] = v + 1
	}
	out, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return out, nil
}

// Clone makes a copy that shares nothing with p, so a function may change the copy and the original stays as it was if the change is thrown away.
func (p Player) Clone() Player {
	c := p
	c.Galih = make([]Galih, len(p.Galih))
	for i, g := range p.Galih {
		c.Galih[i] = g
		if g.Training != nil {
			t := *g.Training
			c.Galih[i].Training = &t
		}
		if g.Spot != nil {
			sp := *g.Spot
			c.Galih[i].Spot = &sp
		}
		if g.Equipment != nil {
			c.Galih[i].Equipment = make(map[string]string, len(g.Equipment))
			for k, v := range g.Equipment {
				c.Galih[i].Equipment[k] = v
			}
		}
	}
	if p.Extracts != nil {
		c.Extracts = append([]catalog.Stats{}, p.Extracts...)
	}
	c.Inventory = cloneMap(p.Inventory)
	c.Achievements = cloneMap(p.Achievements)
	c.Pity = cloneMap(p.Pity)
	if p.Claims.Streams != nil {
		c.Claims.Streams = append([]string{}, p.Claims.Streams...)
	}
	if p.Claims.Events != nil {
		c.Claims.Events = make(map[string]string, len(p.Claims.Events))
		for k, v := range p.Claims.Events {
			c.Claims.Events[k] = v
		}
	}
	if p.Claims.EventBought != nil {
		c.Claims.EventBought = make(map[string]map[string]int, len(p.Claims.EventBought))
		for ev, m := range p.Claims.EventBought {
			c.Claims.EventBought[ev] = cloneMap(m)
		}
	}
	if p.Today.Bought != nil {
		c.Today.Bought = cloneMap(p.Today.Bought)
	}
	if p.Today.Visited != nil {
		c.Today.Visited = append([]string{}, p.Today.Visited...)
	}
	c.Rooms = make([]Room, len(p.Rooms))
	for i, r := range p.Rooms {
		c.Rooms[i] = r
		c.Rooms[i].Placed = append([]Placed{}, r.Placed...)
		if r.Decor != nil {
			c.Rooms[i].Decor = append([]Hung{}, r.Decor...)
		}
	}
	return c
}

func cloneMap(m map[string]int) map[string]int {
	out := make(map[string]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
