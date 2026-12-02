package room

import "image/color"

// The colors the renderer draws by itself (everything else comes from the artists' pictures).
// The names and numbers are the ones in the palette guide ("Galih Game: Phase 0 Style and ID Guide").
var (
	colInk       = rgb(0x1a1328) // the outline around the room
	colNight     = rgb(0x2b2147) // the solid background behind the room
	colSlabLeft  = rgb(0x6b4328) // wood: the floor's thick edge, left side
	colSlabRight = rgb(0x6e0c06) // oxblood: the floor's thick edge, right side
)

// palette is every color of the guide, used to find the nearest color when something must be made darker.
var palette = []color.NRGBA{
	rgb(0x1a1328), rgb(0x2b2147), rgb(0x4a3d73), rgb(0x7466a3), // night
	rgb(0x2b1910), rgb(0x3a2418), rgb(0x52331f), rgb(0x6b4328), rgb(0xa06a3c), rgb(0xb98350), rgb(0x6e0c06), // browns
	rgb(0xffd98a), rgb(0xe8a94d), rgb(0xf3d836), rgb(0xf2e8cf), rgb(0xe5d396), rgb(0xb88a2e), rgb(0xb4b274), // light and metal
	rgb(0xf7c6d3), rgb(0xf299bc), rgb(0xbd5683), // pinks
	rgb(0xfe682b), rgb(0xda623d), rgb(0xb5390f), // oranges
	rgb(0x332c30), rgb(0x51484a), // iron
	rgb(0x2f0267), rgb(0x8fe0ff), rgb(0xe0399a), // gem
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}

// darker is the color of the right wall: the left wall's color made darker, then moved to the nearest palette color,
// so the room never contains a color that is not in the palette.
func darker(c color.NRGBA) color.NRGBA {
	const keep = 0.70 // how much of the brightness stays
	want := [3]float64{float64(c.R) * keep, float64(c.G) * keep, float64(c.B) * keep}
	best, bestDist := palette[0], 1e18
	for _, p := range palette {
		d := sq(want[0]-float64(p.R)) + sq(want[1]-float64(p.G)) + sq(want[2]-float64(p.B))
		if d < bestDist {
			best, bestDist = p, d
		}
	}
	best.A = c.A
	return best
}

func sq(v float64) float64 { return v * v }
