package room

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
)

// The test scenes /devroom can show.
const (
	SceneFurnished = "furnished" // a few boxes and Galih, like a small real room
	SceneEmpty     = "empty"     // only walls and floor
	SceneDepth     = "depth"     // the depth test: a 2x2 box beside 1x1 boxes that overlap it, with Galih in front and behind
)

// The background choices: what is behind the room in the picture.
const (
	BackgroundSolid       = "solid"       // the night color, the same on every Discord theme
	BackgroundTransparent = "transparent" // see-through: the room sits on the theme's own color
	BackgroundBoth        = "both"        // two pictures, so the two can be compared
)

// ErrUnknown is returned when a request names something that does not exist. Use errors.Is to check for it.
var ErrUnknown = errors.New("unknown choice")

// ShowRequest says which test room to draw. An empty field means "the first one" (or the default).
type ShowRequest struct {
	Scene, Floor, Wall, Galih, Background string
}

// Shown is the answer to a ShowRequest: what was really drawn (with every empty field filled in) and the pictures.
type Shown struct {
	Request  ShowRequest
	Pictures []Picture
}

// Picture is a finished image, ready to send as a file.
type Picture struct {
	Name string // the file name, such as "room_solid.png"
	PNG  []byte
}

// Studio draws the test rooms of /devroom from the loaded library. Finished pictures are kept in a cache.
type Studio struct {
	lib   *Library
	cache *Cache
}

// NewStudio makes a studio. 256 pictures are kept (LRU) so rooms, houses, item previews and shop shelves stay cached.
func NewStudio(lib *Library) *Studio {
	return &Studio{lib: lib, cache: NewCache(256)}
}

// Scenes, FloorIDs, WallIDs, GalihIDs and Backgrounds are what the command offers as choices.
func (s *Studio) Scenes() []string   { return []string{SceneFurnished, SceneEmpty, SceneDepth} }
func (s *Studio) FloorIDs() []string { return s.lib.FloorIDs() }
func (s *Studio) WallIDs() []string  { return s.lib.WallIDs() }
func (s *Studio) GalihIDs() []string { return s.lib.GalihIDs() }
func (s *Studio) Backgrounds() []string {
	return []string{BackgroundBoth, BackgroundSolid, BackgroundTransparent}
}

// Show draws the requested room: one picture, or two when the background is "both".
func (s *Studio) Show(req ShowRequest) (Shown, error) {
	req.Scene = pick(req.Scene, SceneFurnished)
	req.Background = pick(req.Background, BackgroundBoth)
	req.Floor = pick(req.Floor, first(s.FloorIDs()))
	req.Wall = pick(req.Wall, first(s.WallIDs()))
	req.Galih = pick(req.Galih, first(s.GalihIDs()))

	if !slices.Contains(s.Scenes(), req.Scene) {
		return Shown{}, fmt.Errorf("%w: scene %q", ErrUnknown, req.Scene)
	}
	if !slices.Contains(s.Backgrounds(), req.Background) {
		return Shown{}, fmt.Errorf("%w: background %q", ErrUnknown, req.Background)
	}
	floor, ok := s.lib.Floor(req.Floor)
	if !ok {
		return Shown{}, fmt.Errorf("%w: floor %q", ErrUnknown, req.Floor)
	}
	wall, ok := s.lib.Wall(req.Wall)
	if !ok {
		return Shown{}, fmt.Errorf("%w: wall %q", ErrUnknown, req.Wall)
	}
	galih, ok := s.lib.Galih(req.Galih)
	if !ok {
		return Shown{}, fmt.Errorf("%w: galih %q", ErrUnknown, req.Galih)
	}

	kinds := []string{req.Background}
	if req.Background == BackgroundBoth {
		kinds = []string{BackgroundSolid, BackgroundTransparent}
	}
	var out []Picture
	for _, kind := range kinds {
		var bg color.Color // nil: transparent
		if kind == BackgroundSolid {
			bg = colNight
		}
		key := strings.Join([]string{req.Scene, req.Floor, req.Wall, req.Galih, kind}, "|")
		data, err := s.cache.Get(key, func() ([]byte, error) {
			img, err := Render(Scene{Floor: floor, Wall: wall, Items: sceneItems(req.Scene, galih), Palette: s.lib.Palette(), Background: bg})
			if err != nil {
				return nil, err
			}
			return EncodePNG(Enlarge(img, Scale))
		})
		if err != nil {
			return Shown{}, err
		}
		out = append(out, Picture{Name: "room_" + kind + ".png", PNG: data})
	}
	return Shown{Request: req, Pictures: out}, nil
}

func pick(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func first(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// The stand-in furniture is brown, in the three shades of the wood in the palette.
var woodBox = BoxColors{Top: rgb(0xb98350), Left: rgb(0x6b4328), Right: rgb(0x52331f)}

// sceneItems builds the items of a test scene. Footprints are (x, y, width, depth) counted from the back corner.
func sceneItems(scene string, galih *image.NRGBA) []Item {
	one := func(h int) *image.NRGBA { return Box(1, 1, h, woodBox) }
	switch scene {
	case SceneEmpty:
		return nil
	case SceneDepth:
		return []Item{
			{Box(2, 2, 14, woodBox), Footprint{2, 2, 2, 2}}, // the big one
			{one(30), Footprint{2, 1, 1, 1}},                // behind it, taller than it
			{one(20), Footprint{4, 2, 1, 1}},                // beside it, in front
			{galih, Footprint{1, 1, 1, 1}},                  // far back, half hidden by the tall box
			{galih, Footprint{4, 4, 1, 1}},                  // in front of everything
		}
	default: // furnished
		return []Item{
			{Box(1, 2, 34, woodBox), Footprint{1, 2, 1, 2}}, // a shelf against the left wall
			{Box(2, 1, 14, woodBox), Footprint{3, 1, 2, 1}}, // a low table against the right wall
			{one(8), Footprint{3, 3, 1, 1}},                 // a cushion
			{galih, Footprint{2, 3, 1, 1}},
		}
	}
}
