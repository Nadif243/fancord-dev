// Package room draws a Galih room as a picture.
//
// Everything here is plain pixel arithmetic: it takes sprites that were already loaded, and gives back an image.
// Nothing in this package talks to Discord or the disk, which is what makes it easy to test.
//
// The room is drawn small, on a 150x150 "art pixel" canvas, and enlarged 2x at the very end (300x300).
// The tile numbers below come from the template the artist drew on (base.png), so they must not be changed on their own.
package room

import "image"

const (
	// Grid is how many tiles the room is wide and deep (4x4).
	Grid = 4

	// ArtW and ArtH are the size of the small canvas; Scale is how much it is enlarged at the end.
	ArtW, ArtH = 150, 150
	Scale      = 2

	// A floor tile is a 32x16 diamond; a wall strip is 16 wide and 80 tall.
	TileW, TileH = 32, 16
	WallW, WallH = 16, 80

	// SlabThick is how many pixels thick the floor's edge looks, below its two front sides.
	SlabThick = 6

	// Screen position of tile (0,0): its top-left corner. From here every other tile is a fixed step away.
	backX, backY = 59, 76

	// The top of the walls: the row where the two walls meet at the back corner.
	wallTopY = 4

	// cornerX is the one pixel column where the two walls meet.
	cornerX = 75
)

// tileOrigin is the top-left corner of floor tile (tx, ty), both counted from 0.
// x grows toward the right wall (down-right on screen), y toward the left wall (down-left).
func tileOrigin(tx, ty int) (int, int) {
	return backX + 16*(tx-ty), backY + 8*(tx+ty)
}

// tileSpan says which columns of a floor tile's row r (0..15) are inside the diamond: lo..hi, both included.
// The shape is the one in the template: it is not perfectly symmetric (row 7 is 32 wide and row 8 is 31 wide).
func tileSpan(r int) (lo, hi int) {
	switch {
	case r < 7:
		return 14 - 2*r, 18 + 2*r
	case r == 7:
		return 0, 31
	default:
		return 1 + 2*(r-8), 31 - 2*(r-8)
	}
}

// wallColumn says which rows of a wall strip's column c (0..15) are inside the strip: top..bottom, both included.
// The strip's top and bottom edges both climb one pixel every two columns.
func wallColumn(c int) (top, bottom int) {
	return 7 - c/2, 79 - c/2
}

// Footprint is the part of the floor an item stands on: tiles X..X+W-1 by Y..Y+D-1, counted from 1.
// X grows toward the right wall and Y toward the left wall, both from the back corner.
type Footprint struct{ X, Y, W, D int }

// Valid says whether the footprint is a real rectangle inside the room.
func (f Footprint) Valid() bool {
	return f.W >= 1 && f.D >= 1 && f.X >= 1 && f.Y >= 1 && f.X+f.W-1 <= Grid && f.Y+f.D-1 <= Grid
}

// SpriteWidth is the width an item's picture must have for this footprint: the width of its box on screen.
func SpriteWidth(w, d int) int { return TileW + 16*(w+d-2) }

// footprintBox is the rectangle on screen that surrounds the footprint's tiles.
// A sprite's bottom edge sits on the bottom of this box, and its width is the box's width.
func (f Footprint) box() image.Rectangle {
	x0, y0 := f.X-1, f.Y-1
	left, _ := tileOrigin(x0, y0+f.D-1)
	_, top := tileOrigin(x0, y0)
	_, lastTop := tileOrigin(x0+f.W-1, y0+f.D-1)
	return image.Rect(left, top, left+SpriteWidth(f.W, f.D), lastTop+TileH)
}

// frontSum is the "how far to the front" number of the footprint's front tile. Bigger is closer to the viewer.
func (f Footprint) frontSum() int { return (f.X + f.W - 1) + (f.Y + f.D - 1) }

// Wall decor hangs on a grid of cells on each wall: DecorCols columns (counted from the back corner) by DecorRows rows (counted from the top).
// A cell is 16 pixels wide (one wall strip) and DecorRowH tall. The wall strip is 73 tall, so two rows leave one spare pixel row at the bottom.
const (
	DecorCols, DecorRows = Grid, 2
	DecorRowH            = 36
)

// DecorFootprint is the part of a wall a decoration covers: columns X..X+W-1 by rows Y..Y+D-1, counted from 1.
type DecorFootprint struct{ X, Y, W, D int }

// Valid says whether the footprint is a real rectangle inside the wall.
func (f DecorFootprint) Valid() bool {
	return f.W >= 1 && f.D >= 1 && f.X >= 1 && f.Y >= 1 && f.X+f.W-1 <= DecorCols && f.Y+f.D-1 <= DecorRows
}

// DecorSize is the size a decoration's picture must have: w columns by d rows. It is as wide as its columns, and as tall as its rows plus the slope of the wall.
func DecorSize(w, d int) (width, height int) { return WallW * w, DecorRowH*d + 8*w - 1 }

// decorColumn says which rows of column x (counted from 0) of a left-wall w x d decoration's picture are inside the band that follows the wall: top..bottom, both included.
// It is the wall strip's own slope (see wallColumn), carried across all the columns the decoration covers.
func decorColumn(x, w, d int) (top, bottom int) {
	top = 8*w - 1 - x/2
	return top, top + DecorRowH*d - 1
}

// decorColumnRight is the horizontal mirror of decorColumn for a custom right-wall (_right.png) decoration, whose top and bottom edges slope down toward the right.
func decorColumnRight(x, w, d int) (top, bottom int) {
	top = x / 2
	return top, top + DecorRowH*d - 1
}

// decorSpot is where the picture of a decoration goes on the canvas (its top left corner). The right wall's picture is the flipped one.
// Derivation: strip i of the left wall is at x = backX-16i and y = wallTopY+8i, and the strip's top edge is wallColumn(0) = 7 rows lower than that,
// while the picture's own top edge at its left end is 8w-1 rows below its top, so the picture starts 8*(first column - 1) + 36*(row - 1) below wallTopY.
func decorSpot(f DecorFootprint, right bool) (x, y int) {
	y = wallTopY + 8*(f.X-1) + DecorRowH*(f.Y-1)
	if right {
		return cornerX + 16*(f.X-1), y
	}
	return backX - 16*(f.X-1+f.W-1), y
}
