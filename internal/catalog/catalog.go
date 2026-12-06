// Package catalog is the list of every item in the game: Galih variants, floor styles, wall styles, furniture, wall decor, food and tokens.
//
// The list lives in a file (assets/catalog.json), never in code, so adding an item is adding a line there and a picture next to it.
// A player's save refers to items only by their ID, which is why an ID can never change once the game has launched.
//
// This package only reads and judges the file itself. Whether the pictures exist and fit is the job of the assetcheck package, which looks at both together.
package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

// FormatVersion is the version number written in catalog.json. A file with another number is refused rather than guessed at.
const FormatVersion = 1

// Kind says what sort of thing an item is.
type Kind string

const (
	Galih     Kind = "galih"
	Floor     Kind = "floor_style"
	Wall      Kind = "wall_style"
	Furniture Kind = "furniture"
	// WallDecor hangs on one of the two back walls (posters, shelves, banners).
	WallDecor Kind = "wall_decor"
	// Food is eaten by Galih to raise bond. It has no picture of its own yet (an icon or emoji is shown), so it has no folder in assets/.
	Food Kind = "food"
	// Token is something the game itself hands out and takes back, such as a gacha pull. Like food it has no folder in assets/.
	Token Kind = "token"
)

// Rarity has three tiers. Special items come only from events and the stream.
type Rarity string

const (
	Common  Rarity = "common"
	Rare    Rarity = "rare"
	Special Rarity = "special"
)

// Source is where an item can come from.
type Source string

const (
	// Starter: furniture with it can be the free item of a new player; a floor or wall style with it is what the starter room is made of.
	Starter Source = "starter"
	Shop    Source = "shop"
	Gacha   Source = "gacha"
	Event   Source = "event"
	Stream  Source = "stream"
	// Reward: given by the game itself (the daily and weekly rewards, achievements).
	Reward Source = "reward"
)

// Status is where an item is in its life.
type Status string

const (
	Draft   Status = "draft"   // being made: players never see it
	Live    Status = "live"    // players can get it
	Retired Status = "retired" // nobody can get it any more, but whoever has it keeps it
)

// Stats are the four numbers of a Galih. The names are working names.
type Stats struct {
	Health int `json:"health"`
	Power  int `json:"power"`
	Guard  int `json:"guard"`
	Speed  int `json:"speed"`
}

// Total is the sum of the four numbers.
func (s Stats) Total() int { return s.Health + s.Power + s.Guard + s.Speed }

// The four stat names, as they are written in saves and commands.
const (
	StatHealth = "health"
	StatPower  = "power"
	StatGuard  = "guard"
	StatSpeed  = "speed"
)

// StatNames lists the four stats in their usual order.
var StatNames = []string{StatHealth, StatPower, StatGuard, StatSpeed}

// Get returns the value of the named stat (ok is false for a name that is not a stat).
func (s Stats) Get(name string) (int, bool) {
	switch name {
	case StatHealth:
		return s.Health, true
	case StatPower:
		return s.Power, true
	case StatGuard:
		return s.Guard, true
	case StatSpeed:
		return s.Speed, true
	}
	return 0, false
}

// With returns a copy with the named stat set to v (ok is false for a name that is not a stat).
func (s Stats) With(name string, v int) (Stats, bool) {
	switch name {
	case StatHealth:
		s.Health = v
	case StatPower:
		s.Power = v
	case StatGuard:
		s.Guard = v
	case StatSpeed:
		s.Speed = v
	default:
		return s, false
	}
	return s, true
}

// Footprint is how much room an item takes up.
// Furniture covers floor tiles: W along x (toward the right wall), D along y (toward the left wall).
// Wall decor covers cells of the wall: W columns along the wall (counted from the back corner) and D rows (from the top).
type Footprint struct {
	W int `json:"w"`
	D int `json:"d"`
}

// Item is one line of the catalog.
type Item struct {
	ID        string     `json:"id"`
	Kind      Kind       `json:"kind"`
	Name      string     `json:"name,omitempty"`       // what players read; until it is filled in, the ID is shown
	Footprint *Footprint `json:"footprint,omitempty"`  // furniture and wall decor only
	BaseStats *Stats     `json:"base_stats,omitempty"` // Galih only
	Rarity    Rarity     `json:"rarity"`
	Set       string     `json:"set,omitempty"`
	Sources   []Source   `json:"sources,omitempty"`
	Credit    string     `json:"credit,omitempty"` // who drew it
	Status    Status     `json:"status"`
}

// Title is the name to show: the display name, or the ID until there is one.
func (it Item) Title() string {
	if it.Name != "" {
		return it.Name
	}
	return it.ID
}

// HasSource says whether the item can come from src.
func (it Item) HasSource(src Source) bool { return slices.Contains(it.Sources, src) }

// Catalog is the checked list. Build it with Parse.
type Catalog struct {
	items []Item
	byID  map[string]int
}

type fileData struct {
	Version int    `json:"version"`
	Items   []Item `json:"items"`
}

// kindInfo is what is fixed about each kind: the start of its IDs and its folder in assets/.
var kindInfo = map[Kind]struct{ Prefix, Folder string }{
	Galih:     {"galih_", "galih"},
	Floor:     {"floor_", "floor_styles"},
	Wall:      {"wall_", "wall_styles"},
	Furniture: {"furniture_", "furniture"},
	WallDecor: {"decor_", "wall_decor"},
	Food:      {"food_", ""},
	Token:     {"token_", ""},
}

// Folder is the assets folder that holds the pictures of a kind ("" for a kind with no pictures, or an unknown kind).
func Folder(k Kind) string { return kindInfo[k].Folder }

// KindOfFolder is the other way round.
func KindOfFolder(folder string) (Kind, bool) {
	for k, i := range kindInfo {
		if i.Folder != "" && i.Folder == folder {
			return k, true
		}
	}
	return "", false
}

// Footprints that exist at launch. There is no rotation, so 1x2 is not the same as 2x1 and is not offered for furniture.
var allowedFootprints = []Footprint{{1, 1}, {2, 1}, {2, 2}}

// Wall decor is W columns wide (the wall has 4) and D rows tall (the wall has 2). A tall one (1 column, 2 rows) is fine: a banner is not a rotated poster.
var allowedDecorFootprints = []Footprint{{1, 1}, {2, 1}, {1, 2}, {2, 2}}

var idPattern = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

// Words that must not appear in an ID: what an item costs or how rare it is changes, and an ID never can.
var bannedIDWords = []string{"common", "rare", "special", "epic", "legendary", "free", "cheap", "premium", "price"}

// Parse reads and checks the catalog. It reports every problem it finds, each starting with the item's ID or its position in the file, so one run shows all that must be fixed.
func Parse(r io.Reader) (*Catalog, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read catalog: %w", err)
	}
	var d fileData
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields() // a misspelled field would otherwise be ignored without a word
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("catalog is not valid: %w", err)
	}
	if dec.More() {
		return nil, errors.New("catalog is not valid: extra text after the closing brace")
	}
	if d.Version != FormatVersion {
		return nil, fmt.Errorf("catalog has format version %d, but this bot understands version %d", d.Version, FormatVersion)
	}

	c := &Catalog{items: d.Items, byID: map[string]int{}}
	var problems []string
	for n, it := range d.Items {
		label := fmt.Sprintf("item %d", n+1)
		if it.ID != "" {
			label = it.ID
		}
		add := func(format string, args ...any) { problems = append(problems, label+": "+fmt.Sprintf(format, args...)) }
		if first, dup := c.byID[it.ID]; dup && it.ID != "" {
			add("the ID is already used by item %d", first+1)
		} else if it.ID != "" {
			c.byID[it.ID] = n
		}
		checkItem(it, add)
	}
	problems = append(problems, c.checkGameCanStart()...)
	if len(problems) > 0 {
		return nil, errors.New("catalog: " + strings.Join(problems, "; "))
	}
	return c, nil
}

func checkItem(it Item, add func(string, ...any)) {
	info, kindOK := kindInfo[it.Kind]
	if !kindOK {
		add("unknown kind %q", it.Kind)
	}
	switch {
	case it.ID == "":
		add("the ID is empty")
	case !idPattern.MatchString(it.ID):
		add("the ID must be lowercase letters, digits and _, at most 40 characters")
	case kindOK && !strings.HasPrefix(it.ID, info.Prefix):
		add("a %s ID must start with %q", it.Kind, info.Prefix)
	default:
		for _, tok := range strings.Split(it.ID, "_") {
			if slices.Contains(bannedIDWords, tok) {
				add("the ID contains %q; rarity and price words do not belong in an ID", tok)
			}
		}
	}

	switch it.Rarity {
	case Common, Rare, Special:
	default:
		add("unknown rarity %q (use common, rare or special)", it.Rarity)
	}
	switch it.Status {
	case Draft, Live, Retired:
	default:
		add("unknown status %q (use draft, live or retired)", it.Status)
	}

	switch it.Kind {
	case Furniture:
		if it.Footprint == nil || !slices.Contains(allowedFootprints, *it.Footprint) {
			add("furniture needs a footprint of 1x1, 2x1 or 2x2 (w x d)")
		}
	case WallDecor:
		if it.Footprint == nil || !slices.Contains(allowedDecorFootprints, *it.Footprint) {
			add("wall decor needs a footprint of 1x1, 2x1, 1x2 or 2x2 (columns x rows)")
		}
	default:
		if it.Footprint != nil {
			add("only furniture and wall decor have a footprint")
		}
	}
	if it.Kind == Galih {
		if it.BaseStats == nil {
			add("a Galih needs base_stats")
		} else if s := *it.BaseStats; s.Health < 0 || s.Power < 0 || s.Guard < 0 || s.Speed < 0 || s.Total() == 0 {
			add("base_stats cannot be negative, and cannot all be zero")
		}
	} else if it.BaseStats != nil {
		add("only a Galih has base_stats")
	}

	if it.Set != "" && !idPattern.MatchString(it.Set) {
		add("the set name must be lowercase letters, digits and _")
	}
	for _, src := range it.Sources {
		switch src {
		case Shop, Gacha, Event, Stream, Reward:
		case Starter:
			if it.Kind == Galih {
				add("a Galih is never a starter item (the first Galih is a free choice among the live ones)")
			}
		default:
			add("unknown source %q", src)
		}
	}
	if it.Rarity == Special && (it.HasSource(Shop) || it.HasSource(Gacha) || it.HasSource(Starter)) {
		add("a special item comes only from events and the stream")
	}
	if it.Status != Retired && len(it.Sources) == 0 {
		add("no source: say where players get it (starter, shop, gacha, event, stream, reward)")
	}
	if it.Status == Retired && (it.HasSource(Shop) || it.HasSource(Gacha)) {
		add("a retired item cannot be in the shop or gacha")
	}
}

// checkGameCanStart makes sure a new player can be given a first Galih, a starter room and a free item.
func (c *Catalog) checkGameCanStart() []string {
	var problems []string
	if len(c.Live(Galih)) == 0 {
		problems = append(problems, "no live Galih: a new player has nothing to choose")
	}
	for _, kind := range []Kind{Floor, Wall, Furniture} {
		found := false
		for _, it := range c.Live(kind) {
			if it.HasSource(Starter) {
				found = true
			}
		}
		if !found {
			problems = append(problems, fmt.Sprintf("no live %s with source \"starter\": a new player's room or free item cannot be made", kind))
		}
	}
	return problems
}

// Items lists every item in file order. The slice is a copy.
func (c *Catalog) Items() []Item { return slices.Clone(c.items) }

// Get finds an item by ID.
func (c *Catalog) Get(id string) (Item, bool) {
	n, ok := c.byID[id]
	if !ok {
		return Item{}, false
	}
	return c.items[n], true
}

// OfKind lists the items of a kind, in file order, whatever their status.
func (c *Catalog) OfKind(k Kind) []Item {
	var out []Item
	for _, it := range c.items {
		if it.Kind == k {
			out = append(out, it)
		}
	}
	return out
}

// Live lists the live items of a kind, in file order.
func (c *Catalog) Live(k Kind) []Item {
	var out []Item
	for _, it := range c.items {
		if it.Kind == k && it.Status == Live {
			out = append(out, it)
		}
	}
	return out
}

// Starters lists the live items of a kind that can be starters (the free item pool, or the starter room's floor and wall).
func (c *Catalog) Starters(k Kind) []Item {
	var out []Item
	for _, it := range c.Live(k) {
		if it.HasSource(Starter) {
			out = append(out, it)
		}
	}
	return out
}

// PullToken is the item that pays for one gacha pull. It is made by crafting fragments and can come from rewards.
const PullToken = "token_pull"

// GachaPool lists what the gacha can give: live floor styles, wall styles, furniture, wall decor and Galih that name "gacha" as a source, in file order.
// (Food and tokens are never pulled, and a special item is never in the gacha.)
func (c *Catalog) GachaPool() []Item {
	var out []Item
	for _, it := range c.items {
		if it.Status != Live || !it.HasSource(Gacha) || it.Rarity == Special {
			continue
		}
		switch it.Kind {
		case Galih, Floor, Wall, Furniture, WallDecor:
			out = append(out, it)
		}
	}
	return out
}

// Rotating lists the live items the shop can put in its daily stock: floor styles, wall styles, furniture and wall decor that name "shop" as a source, in file order.
// (Food is sold every day without limit, so it is not here, and a Galih or a token is never sold.)
func (c *Catalog) Rotating() []Item {
	var out []Item
	for _, it := range c.items {
		if it.Status != Live || !it.HasSource(Shop) {
			continue
		}
		switch it.Kind {
		case Floor, Wall, Furniture, WallDecor:
			out = append(out, it)
		}
	}
	return out
}
