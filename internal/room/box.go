package room

import (
	"image"
	"image/color"
)

// BoxColors are the three shades of a placeholder box: its top, its left side and its right side.
type BoxColors struct{ Top, Left, Right color.NRGBA }

// Box draws a plain stand-in for a piece of furniture: a block w tiles wide, d tiles deep and h pixels tall, with a dark outline.
// The real furniture pictures come later; until then boxes are enough to check that the depth order and the footprints are right.
//
// The picture follows the sprite rule: it is SpriteWidth(w, d) wide, and its bottom edge is the bottom of the footprint.
func Box(w, d, h int, c BoxColors) *image.NRGBA {
	width := SpriteWidth(w, d)
	ground := TileH + 8*(w+d-2) // height of the footprint on screen
	img := image.NewNRGBA(image.Rect(0, 0, width, ground+h))

	// Work in "ground" coordinates: u runs along x and v along y, both in tiles, measured from the footprint's back corner.
	// On screen the back corner is at (16*d, h): the footprint's top corner, lifted by the box height.
	bx, by := float64(16*d), float64(h)
	fw, fd, fh := float64(w), float64(d), float64(h)

	for py := 0; py < img.Bounds().Dy(); py++ {
		for px := 0; px < width; px++ {
			x, y := float64(px)+0.5-bx, float64(py)+0.5
			// Lid: the pixel looks at the floor shifted down by the box height.
			u, v := uv(x, y-by+fh)
			switch {
			case u >= 0 && u <= fw && v >= 0 && v <= fd:
				img.SetNRGBA(px, py, c.Top)
			case onSide(x, y-by, fw, fd, fh, true):
				img.SetNRGBA(px, py, c.Left)
			case onSide(x, y-by, fw, fd, fh, false):
				img.SetNRGBA(px, py, c.Right)
			}
		}
	}
	outline(img)
	return img
}

// uv turns a screen offset from the back corner into tile units: one tile along x moves (+16, +8) and one along y moves (-16, +8).
func uv(x, y float64) (u, v float64) {
	return (y/8 + x/16) / 2, (y/8 - x/16) / 2
}

// onSide says whether the pixel at screen offset (x, y) shows the left side (the face at v = d) or the right side (the face at u = w) of a block that is h tall. y is measured from the footprint's back corner on the ground.
func onSide(x, y, w, d, h float64, left bool) bool {
	if left {
		u := x/16 + d // on the face v = d: u - v = x/16
		if u < 0 || u > w {
			return false
		}
		z := 8*(u+d) - y // how far above the ground this screen point lies, on that face
		return z >= 0 && z <= h
	}
	v := w - x/16 // on the face u = w
	if v < 0 || v > d {
		return false
	}
	z := 8*(w+v) - y
	return z >= 0 && z <= h
}

// outline gives every filled pixel that touches an empty one the ink color.
func outline(img *image.NRGBA) {
	b := img.Bounds()
	edge := image.NewNRGBA(b)
	empty := func(x, y int) bool { return !image.Pt(x, y).In(b) || img.NRGBAAt(x, y).A == 0 }
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A != 0 && (empty(x-1, y) || empty(x+1, y) || empty(x, y-1) || empty(x, y+1)) {
				edge.SetNRGBA(x, y, colInk)
			}
		}
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if edge.NRGBAAt(x, y).A != 0 {
				img.SetNRGBA(x, y, colInk)
			}
		}
	}
}
