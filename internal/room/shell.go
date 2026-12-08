package room

import (
	"image"
	"image/color"
	"sync"
)

type shellPixel struct {
	x, y int
	c    color.NRGBA
}

var (
	staticShellOnce   sync.Once
	staticShellPixels []shellPixel
)

// drawRoomShell paints the precomputed static outline and thick floor edge onto a 150x150 room canvas.
// Because room geometry never changes, precomputing the shell once avoids rebuilding three 150x150 masks per render.
func drawRoomShell(dst *image.NRGBA) {
	staticShellOnce.Do(func() {
		floor := floorMask()
		wall := wallMask()
		slab := slabMask(floor)
		inShell := func(x, y int) bool { return floor.at(x, y) || wall.at(x, y) || slab.at(x, y) }

		for y := 0; y < ArtH; y++ {
			for x := 0; x < ArtW; x++ {
				var c color.NRGBA
				hasColor := false
				if slab[y][x] {
					if x < cornerX {
						c = colSlabLeft
					} else {
						c = colSlabRight
					}
					hasColor = true
				}
				if inShell(x, y) {
					edge := !inShell(x-1, y) || !inShell(x+1, y) || !inShell(x, y-1) || !inShell(x, y+1)
					seam := floor[y][x] && wall.at(x, y-1)
					front := floor[y][x] && slab.at(x, y+1)
					corner := wall.at(x, y) && x == cornerX
					middle := slab.at(x, y) && x == cornerX
					if edge || seam || front || corner || middle {
						c = colInk
						hasColor = true
					}
				}
				if hasColor {
					staticShellPixels = append(staticShellPixels, shellPixel{x: x, y: y, c: c})
				}
			}
		}
	})
	for _, px := range staticShellPixels {
		off := dst.PixOffset(px.x, px.y)
		dst.Pix[off] = px.c.R
		dst.Pix[off+1] = px.c.G
		dst.Pix[off+2] = px.c.B
		dst.Pix[off+3] = px.c.A
	}
}

// mask is a yes/no for every pixel of the small canvas.
type mask [ArtH][ArtW]bool

func (m *mask) at(x, y int) bool {
	return x >= 0 && y >= 0 && x < ArtW && y < ArtH && m[y][x]
}

// floorMask is every pixel the floor covers: the 16 tile diamonds together.
func floorMask() *mask {
	var m mask
	for ty := 0; ty < Grid; ty++ {
		for tx := 0; tx < Grid; tx++ {
			ox, oy := tileOrigin(tx, ty)
			for r := 0; r < TileH; r++ {
				lo, hi := tileSpan(r)
				for c := lo; c <= hi; c++ {
					m[oy+r][ox+c] = true
				}
			}
		}
	}
	return &m
}

// wallMask is every pixel the two walls cover. The right wall is the left wall's mirror image, so it has the same shape flipped.
func wallMask() *mask {
	var m mask
	for i := 0; i < Grid; i++ {
		for c := 0; c < WallW; c++ {
			top, bottom := wallColumn(c)
			for y := top; y <= bottom; y++ {
				m[wallTopY+8*i+y][backX-16*i+c] = true             // left wall, strip i
				m[wallTopY+8*i+y][cornerX+16*i+(WallW-1-c)] = true // right wall, mirrored
			}
		}
	}
	return &m
}

// slabMask is the thick edge under the floor's two front sides: the floor moved down 1..SlabThick pixels, without the floor itself.
func slabMask(floor *mask) *mask {
	var m mask
	for y := 0; y < ArtH; y++ {
		for x := 0; x < ArtW; x++ {
			if floor[y][x] {
				continue
			}
			for k := 1; k <= SlabThick; k++ {
				if floor.at(x, y-k) {
					m[y][x] = true
					break
				}
			}
		}
	}
	return &m
}

// drawShell paints the walls' outline, the floor's thick edge and the ink lines.
// It must run after the walls and the floor are drawn and before the furniture.
// The artists never draw any of this: it is added by the bot, so every room has the same outline.
func drawShell(dst *image.NRGBA, floor, wall *mask) {
	slab := slabMask(floor)
	ink := colInk

	set := func(x, y int, c color.NRGBA) { dst.SetNRGBA(x, y, c) }

	// 1. The thick edge: wood on the left half, oxblood on the right half.
	for y := 0; y < ArtH; y++ {
		for x := 0; x < ArtW; x++ {
			if !slab[y][x] {
				continue
			}
			if x < cornerX {
				set(x, y, colSlabLeft)
			} else {
				set(x, y, colSlabRight)
			}
		}
	}

	inShell := func(x, y int) bool { return floor.at(x, y) || wall.at(x, y) || slab.at(x, y) }

	// 2. Ink. A pixel gets ink when:
	for y := 0; y < ArtH; y++ {
		for x := 0; x < ArtW; x++ {
			if !inShell(x, y) {
				continue
			}
			edge := !inShell(x-1, y) || !inShell(x+1, y) || !inShell(x, y-1) || !inShell(x, y+1) // it touches the outside of the room,
			seam := floor[y][x] && wall.at(x, y-1)                                               // or it is floor with wall right above it,
			front := floor[y][x] && slab.at(x, y+1)                                              // or it is floor with the thick edge right below it,
			corner := wall.at(x, y) && x == cornerX                                              // or it is on the line where the two walls meet,
			middle := slab.at(x, y) && x == cornerX                                              // or on the line in the middle of the thick edge.
			if edge || seam || front || corner || middle {
				set(x, y, ink)
			}
		}
	}
}
