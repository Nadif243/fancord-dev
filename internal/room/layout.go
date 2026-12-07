package room

import (
	"fmt"
	"image"
	"image/color"
	"strings"
)

// GalihAt is a Galih standing on one tile (counted from 1).
type GalihAt struct {
	ID   string // the variant's ID, such as galih_red
	X, Y int
}

// ItemAt is a piece of furniture whose back corner is on tile (X, Y) and that covers W x D tiles.
// Right is true when the piece faces front-right (using <id>_right.png or a mirrored <id>_left.png).
type ItemAt struct {
	ID         string
	X, Y, W, D int
	Right      bool
}

// DecorAt is a decoration on a wall: Right says which wall, and it covers W x D cells with its top corner at column X, row Y (counted from 1, the column from the back corner).
type DecorAt struct {
	ID         string
	Right      bool
	X, Y, W, D int
}

// Layout is everything that decides how one room looks. Two equal layouts give the same picture, which is what lets the picture be cached.
type Layout struct {
	Floor, Wall string // style IDs
	Galih       []GalihAt
	Items       []ItemAt
	Decor       []DecorAt
	// Grid writes the "x,y" of every tile on top of the room, so a player can tell which tile is which.
	Grid bool
}

// key is a text that is the same for equal layouts and different for different ones.
func (l Layout) key(background string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%s|%s|grid=%t", background, l.Floor, l.Wall, l.Grid)
	for _, g := range l.Galih {
		fmt.Fprintf(&b, "|g:%s@%d,%d", g.ID, g.X, g.Y)
	}
	for _, it := range l.Items {
		fmt.Fprintf(&b, "|i:%s@%d,%d:%dx%d:r=%t", it.ID, it.X, it.Y, it.W, it.D, it.Right)
	}
	for _, d := range l.Decor {
		fmt.Fprintf(&b, "|d:%s@%t,%d,%d:%dx%d", d.ID, d.Right, d.X, d.Y, d.W, d.D)
	}
	return b.String()
}

// backgroundColor is the fill behind the room: nil means transparent.
func backgroundColor(background string) (color.Color, error) {
	switch background {
	case BackgroundSolid:
		return colNight, nil
	case BackgroundTransparent:
		return nil, nil
	}
	return nil, fmt.Errorf("%w: background %q", ErrUnknown, background)
}

// RenderRoom draws a player's room as PNG bytes. background is BackgroundSolid or BackgroundTransparent.
// A piece of furniture that has no picture yet is drawn as a plain box, so a missing picture never stops a room from being shown.
func (s *Studio) RenderRoom(l Layout, background string) ([]byte, error) {
	bg, err := backgroundColor(background)
	if err != nil {
		return nil, err
	}
	return s.cache.Get(l.key(background), func() ([]byte, error) {
		img, err := s.artRoom(l, bg)
		if err != nil {
			return nil, err
		}
		return EncodePNG(Enlarge(img, Scale))
	})
}

// artRoom draws a room on the small canvas, grid included. It is what RenderRoom and RenderHouse share.
func (s *Studio) artRoom(l Layout, bg color.Color) (*image.NRGBA, error) {
	floor, ok := s.lib.Floor(l.Floor)
	if !ok {
		return nil, fmt.Errorf("%w: floor %q", ErrUnknown, l.Floor)
	}
	wall, ok := s.lib.Wall(l.Wall)
	if !ok {
		return nil, fmt.Errorf("%w: wall %q", ErrUnknown, l.Wall)
	}
	var items []Item
	for _, it := range l.Items {
		sprite, ok := s.lib.FurnitureSprite(it.ID, it.Right)
		if !ok {
			sprite = placeholder(it.W, it.D)
		}
		items = append(items, Item{Sprite: sprite, Footprint: Footprint{X: it.X, Y: it.Y, W: it.W, D: it.D}})
	}
	var decor []WallItem
	for _, d := range l.Decor {
		sprite, preShaded, ok := s.lib.DecorSprite(d.ID, d.Right)
		if !ok {
			sprite, preShaded = decorPlaceholder(d.W, d.D), false
		}
		decor = append(decor, WallItem{Sprite: sprite, Right: d.Right, PreShaded: preShaded, DecorFootprint: DecorFootprint{X: d.X, Y: d.Y, W: d.W, D: d.D}})
	}
	for _, g := range l.Galih {
		sprite, ok := s.lib.Galih(g.ID)
		if !ok {
			return nil, fmt.Errorf("%w: galih %q", ErrUnknown, g.ID)
		}
		items = append(items, Item{Sprite: sprite, Footprint: Footprint{X: g.X, Y: g.Y, W: 1, D: 1}})
	}
	img, err := Render(Scene{Floor: floor, Wall: wall, Items: items, Decor: decor, Palette: s.lib.Palette(), Background: bg})
	if err != nil {
		return nil, err
	}
	if l.Grid {
		drawGrid(img)
	}
	return img, nil
}

// placeholder is the box drawn for furniture that has no picture yet.
func placeholder(w, d int) *image.NRGBA {
	return Box(w, d, 10+4*(w+d-2), woodBox)
}

// The placeholder is light on purpose: the walls are wood-colored, and a frame that blends in cannot be seen.
var (
	decorFill = rgb(0xe8d9b5)
	decorEdge = rgb(0x52331f)
)

// decorPlaceholder is the frame drawn for a decoration that has no picture yet: a slanted board with a darker edge, two pixels in from the borders of its cells.
func decorPlaceholder(w, d int) *image.NRGBA {
	width, height := DecorSize(w, d)
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for x := 2; x < width-2; x++ {
		top, bottom := decorColumn(x, w, d)
		for y := top + 2; y <= bottom-2; y++ {
			edge := x == 2 || x == width-3 || y == top+2 || y == bottom-2
			if edge {
				img.SetNRGBA(x, y, decorEdge)
			} else {
				img.SetNRGBA(x, y, decorFill)
			}
		}
	}
	return img
}
