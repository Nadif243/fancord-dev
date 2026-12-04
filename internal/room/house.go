package room

import (
	"fmt"
	"image"
	"image/draw"
	"strconv"
	"strings"
)

// HouseRooms is how many room slots the house view shows: 2 by 2. A player never has more rooms than this.
const HouseRooms = 4

// lockedArt is the picture of a room the player has not bought yet: the room's outline filled with dull colors, made by the bot from the same shape every room has.
// It uses only colors the renderer already owns, so it is always inside the palette. (The plan lists a drawn locked-room picture as optional art; when it exists, it can replace this.)
func lockedArt() *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, ArtW, ArtH))
	floor, wall := floorMask(), wallMask()
	for y := 0; y < ArtH; y++ {
		for x := 0; x < ArtW; x++ {
			if floor[y][x] || wall[y][x] {
				dst.SetNRGBA(x, y, colSlabRight)
			}
		}
	}
	drawShell(dst, floor, wall)
	return dst
}

// houseKey is the cache key of a house picture: the rooms it shows, in order, and the background.
func houseKey(background string, rooms []Layout) string {
	var b strings.Builder
	b.WriteString("house|" + background + "|" + strconv.Itoa(len(rooms)))
	for _, l := range rooms {
		l.Grid = false // the house never has the grid, so it must not matter
		b.WriteString("||" + l.key(background))
	}
	return b.String()
}

// RenderHouse draws every room of a player side by side, 2 by 2, as PNG bytes: room 1 top left, room 2 top right, room 3 bottom left, room 4 bottom right.
// Slots after the rooms given are drawn as locked rooms. Every slot has its number written in its top left corner, so a player knows what to ask for.
// It is twice as wide and as tall as a single room (600x600).
func (s *Studio) RenderHouse(rooms []Layout, background string) ([]byte, error) {
	bg, err := backgroundColor(background)
	if err != nil {
		return nil, err
	}
	if len(rooms) > HouseRooms {
		return nil, fmt.Errorf("%w: %d rooms do not fit in a house of %d", ErrUnknown, len(rooms), HouseRooms)
	}
	return s.cache.Get(houseKey(background, rooms), func() ([]byte, error) {
		canvas := image.NewNRGBA(image.Rect(0, 0, 2*ArtW, 2*ArtH))
		if bg != nil {
			draw.Draw(canvas, canvas.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
		}
		locked := lockedArt()
		for slot := 0; slot < HouseRooms; slot++ {
			art := locked
			if slot < len(rooms) {
				l := rooms[slot]
				l.Grid = false
				var err error
				if art, err = s.artRoom(l, bg); err != nil {
					return nil, fmt.Errorf("room %d: %w", slot+1, err)
				}
			}
			ox, oy := (slot%2)*ArtW, (slot/2)*ArtH
			stamp(canvas, art, ox, oy)
			drawText(canvas, strconv.Itoa(slot+1), ox+houseLabelX, oy+houseLabelY)
		}
		return EncodePNG(Enlarge(canvas, Scale))
	})
}

// Where a slot's number goes, counted from the slot's top left corner, and how big the number is.
const (
	houseLabelX, houseLabelY = 3, 3
	houseLabelW, houseLabelH = 4, 6 // the digit is 3x5 and its shadow adds one pixel to the right and down
)
