package room

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
)

// WallItem is one decoration on a wall. Its picture must have the size DecorSize(W, D) says.
// When Right is true and PreShaded is false, the bot flips it and makes it darker for the right wall;
// when PreShaded is true (a custom <id>_right.png), the picture is drawn on the right wall as-is.
type WallItem struct {
	Sprite    *image.NRGBA
	Right     bool
	PreShaded bool
	DecorFootprint
}

// Item is one thing standing in the room: a piece of furniture or Galih herself.
type Item struct {
	Sprite *image.NRGBA // the picture; its width must be SpriteWidth(W, D)
	Footprint
}

// Scene is everything Render needs to draw one room.
type Scene struct {
	Floor *image.NRGBA // one floor tile, 32x16, repeated 16 times
	Wall  *image.NRGBA // one wall strip, 16x80, repeated 4 times on each wall (the right wall mirrored and darker)
	Items []Item
	// Decor hangs on the walls, behind everything else in the room.
	Decor []WallItem
	// Palette is used to make the right wall darker without leaving the palette.
	Palette *Palette
	// Background fills the canvas first. Nil means transparent, so the room sits on whatever Discord's theme is.
	Background color.Color
}

// Render draws the room on the small 150x150 canvas. Use Enlarge before sending it.
//
// The order is: background, walls, wall decor, floor, the bot's outline and floor edge, then the items from back to front.
func Render(sc Scene) (*image.NRGBA, error) {
	if err := sc.check(); err != nil {
		return nil, err
	}

	dst := image.NewNRGBA(image.Rect(0, 0, ArtW, ArtH))
	if sc.Background != nil {
		draw.Draw(dst, dst.Bounds(), image.NewUniform(sc.Background), image.Point{}, draw.Src)
	}

	// Walls. Strip i of the left wall sits at x = 59-16i, and the right wall's strips are mirrored copies of the same picture.
	right := shadeMirror(sc.Wall, sc.Palette)
	for i := 0; i < Grid; i++ {
		y := wallTopY + 8*i
		stamp(dst, sc.Wall, backX-16*i, y)
		stamp(dst, right, cornerX+16*i, y)
	}

	// Wall decor sits on the walls, before the floor, so that the floor and the outline cover whatever reaches over their edge.
	for _, it := range sc.Decor {
		sprite := it.Sprite
		if it.Right && !it.PreShaded {
			sprite = shadeMirror(sprite, sc.Palette)
		}
		x, y := decorSpot(it.DecorFootprint, it.Right)
		stamp(dst, sprite, x, y)
	}

	// Floor. Neighbouring tiles share their edge pixels, so they are drawn back to front: the nearer tile wins.
	for sum := 0; sum <= 2*(Grid-1); sum++ {
		for tx := 0; tx < Grid; tx++ {
			ty := sum - tx
			if ty < 0 || ty >= Grid {
				continue
			}
			ox, oy := tileOrigin(tx, ty)
			stamp(dst, sc.Floor, ox, oy)
		}
	}

	drawRoomShell(dst)

	// Items, back to front.
	fps := make([]Footprint, len(sc.Items))
	for i, it := range sc.Items {
		fps[i] = it.Footprint
	}
	for _, i := range drawOrder(fps) {
		it := sc.Items[i]
		b := it.box()
		stamp(dst, it.Sprite, b.Min.X, b.Max.Y-it.Sprite.Bounds().Dy())
	}
	return dst, nil
}

// check refuses a scene that cannot be drawn correctly, and says which part is wrong.
func (sc Scene) check() error {
	if sc.Palette == nil || sc.Palette.Len() == 0 {
		return errors.New("no palette")
	}
	if sc.Floor == nil || sc.Floor.Bounds().Dx() != TileW || sc.Floor.Bounds().Dy() != TileH {
		return fmt.Errorf("floor tile must be %dx%d", TileW, TileH)
	}
	if sc.Wall == nil || sc.Wall.Bounds().Dx() != WallW || sc.Wall.Bounds().Dy() != WallH {
		return fmt.Errorf("wall strip must be %dx%d", WallW, WallH)
	}
	for n, it := range sc.Items {
		if !it.Footprint.Valid() {
			return fmt.Errorf("item %d: footprint %+v does not fit in the %dx%d room", n, it.Footprint, Grid, Grid)
		}
		if it.Sprite == nil {
			return fmt.Errorf("item %d: no picture", n)
		}
		if want := SpriteWidth(it.W, it.D); it.Sprite.Bounds().Dx() != want {
			return fmt.Errorf("item %d: a %dx%d item needs a picture %d pixels wide, got %d", n, it.W, it.D, want, it.Sprite.Bounds().Dx())
		}
	}
	for n, it := range sc.Decor {
		if !it.DecorFootprint.Valid() {
			return fmt.Errorf("decor %d: footprint %+v does not fit on a wall of %d columns and %d rows", n, it.DecorFootprint, DecorCols, DecorRows)
		}
		if it.Sprite == nil {
			return fmt.Errorf("decor %d: no picture", n)
		}
		if w, h := DecorSize(it.W, it.D); it.Sprite.Bounds().Dx() != w || it.Sprite.Bounds().Dy() != h {
			return fmt.Errorf("decor %d: a %dx%d decoration needs a picture %dx%d, got %dx%d", n, it.W, it.D, w, h, it.Sprite.Bounds().Dx(), it.Sprite.Bounds().Dy())
		}
	}
	return nil
}

// stamp copies src onto dst with its top-left corner at (x, y). Pixels that are fully transparent are skipped; the others are drawn as they are.
// Pictures here are pixel art with no half-transparent pixels, so "copy or skip" is exact, and anything outside the canvas is simply cut off.
func stamp(dst, src *image.NRGBA, x, y int) {
	sb := src.Bounds()
	db := dst.Bounds()
	w, h := sb.Dx(), sb.Dy()
	// Clip source sub-rectangle to dst bounds once up front.
	sx0, sy0 := 0, 0
	sx1, sy1 := w, h
	if x < db.Min.X {
		sx0 = db.Min.X - x
	}
	if y < db.Min.Y {
		sy0 = db.Min.Y - y
	}
	if x+sx1 > db.Max.X {
		sx1 = db.Max.X - x
	}
	if y+sy1 > db.Max.Y {
		sy1 = db.Max.Y - y
	}
	if sx0 >= sx1 || sy0 >= sy1 {
		return
	}
	for sy := sy0; sy < sy1; sy++ {
		sOff := src.PixOffset(sb.Min.X+sx0, sb.Min.Y+sy)
		dOff := dst.PixOffset(x+sx0, y+sy)
		for sx := sx0; sx < sx1; sx++ {
			if src.Pix[sOff+3] != 0 {
				dst.Pix[dOff] = src.Pix[sOff]
				dst.Pix[dOff+1] = src.Pix[sOff+1]
				dst.Pix[dOff+2] = src.Pix[sOff+2]
				dst.Pix[dOff+3] = src.Pix[sOff+3]
			}
			sOff += 4
			dOff += 4
		}
	}
}

// flipH mirrors src left-to-right without changing its colors (used when rotating single-sprite furniture to face right).
func flipH(src *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sRow := src.PixOffset(b.Max.X-1, b.Min.Y+y)
		dRow := y * out.Stride
		for x := 0; x < w; x++ {
			out.Pix[dRow] = src.Pix[sRow]
			out.Pix[dRow+1] = src.Pix[sRow+1]
			out.Pix[dRow+2] = src.Pix[sRow+2]
			out.Pix[dRow+3] = src.Pix[sRow+3]
			sRow -= 4
			dRow += 4
		}
	}
	return out
}

// shadeMirror is the picture of the right wall: the wall strip flipped left to right, with every color made darker.
func shadeMirror(src *image.NRGBA, pal *Palette) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(b)
	for y := 0; y < h; y++ {
		sOff := src.PixOffset(b.Max.X-1, b.Min.Y+y)
		dOff := out.PixOffset(b.Min.X, b.Min.Y+y)
		for x := 0; x < w; x++ {
			a := src.Pix[sOff+3]
			if a != 0 {
				c := pal.darker(color.NRGBA{R: src.Pix[sOff], G: src.Pix[sOff+1], B: src.Pix[sOff+2], A: a})
				out.Pix[dOff] = c.R
				out.Pix[dOff+1] = c.G
				out.Pix[dOff+2] = c.B
				out.Pix[dOff+3] = c.A
			}
			sOff -= 4
			dOff += 4
		}
	}
	return out
}
