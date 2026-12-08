package room

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strconv"
	"strings"
)

// HouseRooms is the maximum number of rooms a house can hold (2 by 2 in isometric layout).
const HouseRooms = 4

// houseSlots maps each room slot (0..3) to its isometric grid coordinate:
// Room 1 sits at the back, Room 2 joins front-left (matching a two-room wing),
// Room 3 joins front-right, and Room 4 completes the 2x2 house in front.
var houseSlots = [HouseRooms]struct{ rx, ry int }{
	{0, 0}, // Room 1
	{0, 1}, // Room 2
	{1, 0}, // Room 3
	{1, 1}, // Room 4
}

// Single-room pixel bounds inside the 150x150 art canvas (from geometry.go) and outer padding for house renders.
const (
	roomMinX, roomMaxX = 11, 138
	roomMinY, roomMaxY = 4, 145
	houseMargin        = 10
)

// houseKey is the cache key of a joined house picture.
func houseKey(background string, rooms []Layout) string {
	var b strings.Builder
	b.WriteString("house2|" + background + "|" + strconv.Itoa(len(rooms)))
	for _, l := range rooms {
		l.Grid = false // the house never shows the coordinate grid
		b.WriteString("||" + l.key(background))
	}
	return b.String()
}

// RenderHouse draws the player's unlocked rooms joined seamlessly in isometric space with crisp "ROOM N" pixel bubbles.
// Only unlocked rooms (1..HouseRooms) are drawn; shared interior walls are omitted so front rooms never hide back rooms.
func (s *Studio) RenderHouse(rooms []Layout, background string) ([]byte, error) {
	bg, err := backgroundColor(background)
	if err != nil {
		return nil, err
	}
	if len(rooms) == 0 || len(rooms) > HouseRooms {
		return nil, fmt.Errorf("%w: %d rooms do not fit in a house of 1..%d", ErrUnknown, len(rooms), HouseRooms)
	}
	return s.cache.Get(houseKey(background, rooms), func() ([]byte, error) {
		img, err := s.artHouse(rooms, bg)
		if err != nil {
			return nil, err
		}
		return EncodePNG(Enlarge(img, Scale))
	})
}

type houseItem struct {
	sprite *image.NRGBA
	fp     Footprint // global tile coordinates across the joined house
	x, y   int       // top-left pixel on the house canvas
}

// artHouse renders all unlocked rooms onto one tight isometric canvas at native art-pixel scale.
func (s *Studio) artHouse(rooms []Layout, bg color.Color) (*image.NRGBA, error) {
	// 1. Validate and resolve assets for every room first.
	type prepared struct {
		floor *image.NRGBA
		wall  *image.NRGBA
		right *image.NRGBA
		decor []WallItem
		items []Item
		rx    int
		ry    int
		ox    int
		oy    int
	}
	prep := make([]prepared, len(rooms))
	minX, maxX := 1<<30, -(1 << 30)
	minY, maxY := 1<<30, -(1 << 30)

	for idx, l := range rooms {
		floor, ok := s.lib.Floor(l.Floor)
		if !ok {
			return nil, fmt.Errorf("room %d: %w: floor %q", idx+1, ErrUnknown, l.Floor)
		}
		wall, ok := s.lib.Wall(l.Wall)
		if !ok {
			return nil, fmt.Errorf("room %d: %w: wall %q", idx+1, ErrUnknown, l.Wall)
		}
		var items []Item
		for _, it := range l.Items {
			sprite, ok := s.lib.FurnitureSprite(it.ID, it.Right)
			if !ok {
				sprite = placeholder(it.W, it.D)
			}
			fp := Footprint{X: it.X, Y: it.Y, W: it.W, D: it.D}
			if !fp.Valid() {
				return nil, fmt.Errorf("room %d: invalid furniture footprint %+v", idx+1, fp)
			}
			items = append(items, Item{Sprite: sprite, Footprint: fp})
		}
		for _, g := range l.Galih {
			sprite, ok := s.lib.Galih(g.ID)
			if !ok {
				return nil, fmt.Errorf("room %d: %w: galih %q", idx+1, ErrUnknown, g.ID)
			}
			fp := Footprint{X: g.X, Y: g.Y, W: 1, D: 1}
			if !fp.Valid() {
				return nil, fmt.Errorf("room %d: invalid galih footprint %+v", idx+1, fp)
			}
			items = append(items, Item{Sprite: sprite, Footprint: fp})
		}
		var decor []WallItem
		for _, d := range l.Decor {
			sprite, preShaded, ok := s.lib.DecorSprite(d.ID, d.Right)
			if !ok {
				sprite, preShaded = decorPlaceholder(d.W, d.D), false
			}
			dfp := DecorFootprint{X: d.X, Y: d.Y, W: d.W, D: d.D}
			if !dfp.Valid() {
				return nil, fmt.Errorf("room %d: invalid decor footprint %+v", idx+1, dfp)
			}
			decor = append(decor, WallItem{Sprite: sprite, Right: d.Right, PreShaded: preShaded, DecorFootprint: dfp})
		}

		slot := houseSlots[idx]
		relX := 64 * (slot.rx - slot.ry)
		relY := 32 * (slot.rx + slot.ry)
		minX = min(minX, relX+roomMinX)
		maxX = max(maxX, relX+roomMaxX)
		minY = min(minY, relY+roomMinY)
		maxY = max(maxY, relY+roomMaxY)
		prep[idx] = prepared{
			floor: floor, wall: wall, right: shadeMirror(wall, s.lib.Palette()),
			decor: decor, items: items, rx: slot.rx, ry: slot.ry,
		}
	}

	w := (maxX - minX + 1) + 2*houseMargin
	h := (maxY - minY + 1) + 2*houseMargin
	baseX := houseMargin - minX
	baseY := houseMargin - minY
	for i := range prep {
		prep[i].ox = baseX + 64*(prep[i].rx-prep[i].ry)
		prep[i].oy = baseY + 32*(prep[i].rx+prep[i].ry)
	}

	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if bg != nil {
		draw.Draw(dst, dst.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	}

	floorOwner := make([]uint8, w*h)
	wallOwner := make([]uint8, w*h)
	slabSide := make([]uint8, w*h) // 1 = left wood, 2 = right oxblood
	at := func(grid []uint8, x, y int) uint8 {
		if x < 0 || y < 0 || x >= w || y >= h {
			return 0
		}
		return grid[y*w+x]
	}

	// 2. Draw outer walls and their wall decor (back to front). Shared interior walls are omitted so back rooms stay visible.
	for idx, p := range prep {
		owner := uint8(idx + 1)
		leftWall := p.rx == 0
		rightWall := p.ry == 0
		for i := 0; i < Grid; i++ {
			wy := p.oy + wallTopY + 8*i
			if leftWall {
				wx := p.ox + backX - 16*i
				stamp(dst, p.wall, wx, wy)
				for c := 0; c < WallW; c++ {
					top, bottom := wallColumn(c)
					for y := top; y <= bottom; y++ {
						px, py := wx+c, wy+y
						if px >= 0 && py >= 0 && px < w && py < h {
							wallOwner[py*w+px] = owner
						}
					}
				}
			}
			if rightWall {
				wx := p.ox + cornerX + 16*i
				stamp(dst, p.right, wx, wy)
				for c := 0; c < WallW; c++ {
					top, bottom := wallColumn(c)
					for y := top; y <= bottom; y++ {
						px, py := wx+(WallW-1-c), wy+y
						if px >= 0 && py >= 0 && px < w && py < h {
							wallOwner[py*w+px] = owner
						}
					}
				}
			}
		}
		for _, d := range p.decor {
			if (!d.Right && !leftWall) || (d.Right && !rightWall) {
				continue
			}
			sprite := d.Sprite
			if d.Right && !d.PreShaded {
				sprite = shadeMirror(sprite, s.lib.Palette())
			}
			dx, dy := decorSpot(d.DecorFootprint, d.Right)
			stamp(dst, sprite, p.ox+dx, p.oy+dy)
		}
	}

	// 3. Draw all floors back to front and track which room owns each floor pixel.
	for idx, p := range prep {
		owner := uint8(idx + 1)
		for sum := 0; sum <= 2*(Grid-1); sum++ {
			for tx := 0; tx < Grid; tx++ {
				ty := sum - tx
				if ty < 0 || ty >= Grid {
					continue
				}
				tx0, ty0 := tileOrigin(tx, ty)
				fx, fy := p.ox+tx0, p.oy+ty0
				stamp(dst, p.floor, fx, fy)
				for r := 0; r < TileH; r++ {
					lo, hi := tileSpan(r)
					py := fy + r
					if py < 0 || py >= h {
						continue
					}
					for c := lo; c <= hi; c++ {
						px := fx + c
						if px >= 0 && px < w {
							floorOwner[py*w+px] = owner
						}
					}
				}
			}
		}
	}

	// 4. Unified floor slab and crisp ink shell (outer outline, wall seams, room dividers).
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if at(floorOwner, x, y) != 0 {
				continue
			}
			for k := 1; k <= SlabThick; k++ {
				if ow := at(floorOwner, x, y-k); ow != 0 {
					if x < prep[ow-1].ox+cornerX {
						slabSide[y*w+x] = 1
						dst.SetNRGBA(x, y, colSlabLeft)
					} else {
						slabSide[y*w+x] = 2
						dst.SetNRGBA(x, y, colSlabRight)
					}
					break
				}
			}
		}
	}

	inShell := func(x, y int) bool {
		return at(floorOwner, x, y) != 0 || at(wallOwner, x, y) != 0 || at(slabSide, x, y) != 0
	}
	backCornerX := prep[0].ox + cornerX
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !inShell(x, y) {
				continue
			}
			fl := at(floorOwner, x, y)
			wl := at(wallOwner, x, y)
			sl := at(slabSide, x, y)

			edge := !inShell(x-1, y) || !inShell(x+1, y) || !inShell(x, y-1) || !inShell(x, y+1)
			seam := fl != 0 && at(wallOwner, x, y-1) != 0
			front := fl != 0 && at(slabSide, x, y+1) != 0
			corner := wl != 0 && x == backCornerX
			wallJoin := wl != 0 && at(wallOwner, x-1, y) != 0 && at(wallOwner, x-1, y) != wl
			floorJoin := fl != 0 && at(floorOwner, x, y-1) != 0 && at(floorOwner, x, y-1) != fl
			slabMid := sl != 0 && at(slabSide, x-1, y) != 0 && at(slabSide, x-1, y) != sl
			if edge || seam || front || corner || wallJoin || floorJoin || slabMid {
				dst.SetNRGBA(x, y, colInk)
			}
		}
	}

	// 5. Draw all furniture and Galih across all rooms in global isometric back-to-front order.
	var all []houseItem
	var fps []Footprint
	for _, p := range prep {
		for _, it := range p.items {
			lb := it.box()
			gfp := Footprint{
				X: p.rx*Grid + it.X,
				Y: p.ry*Grid + it.Y,
				W: it.W,
				D: it.D,
			}
			all = append(all, houseItem{
				sprite: it.Sprite,
				fp:     gfp,
				x:      p.ox + lb.Min.X,
				y:      p.oy + lb.Max.Y - it.Sprite.Bounds().Dy(),
			})
			fps = append(fps, gfp)
		}
	}
	for _, i := range drawOrder(fps) {
		it := all[i]
		stamp(dst, it.sprite, it.x, it.y)
	}

	// 6. Stamp crisp "KAMAR N" pixel speech bubbles above each unlocked room's center.
	for idx, p := range prep {
		drawRoomBubble(dst, "KAMAR "+strconv.Itoa(idx+1), p.ox+cornerX, p.oy+bubbleTipY)
	}
	return dst, nil
}

// bubbleTipY is where the downward pointer of a room's speech bubble lands inside its 150x150 frame:
// centered over the room's own back-middle floor area so each bubble clearly belongs to its room even in a 4-room house.
const bubbleTipY = 82

// bubbleGlyphs is a bold 5x7 pixel font for the "KAMAR N" house labels.
var bubbleGlyphs = map[byte][7]string{
	'K': {
		"10001",
		"10010",
		"10100",
		"11000",
		"10100",
		"10010",
		"10001",
	},
	'A': {
		"01110",
		"10001",
		"10001",
		"11111",
		"10001",
		"10001",
		"10001",
	},
	'R': {
		"11110",
		"10001",
		"10001",
		"11110",
		"10100",
		"10010",
		"10001",
	},
	'O': {
		"01110",
		"10001",
		"10001",
		"10001",
		"10001",
		"10001",
		"01110",
	},
	'M': {
		"10001",
		"11011",
		"10101",
		"10101",
		"10001",
		"10001",
		"10001",
	},
	' ': {
		"000",
		"000",
		"000",
		"000",
		"000",
		"000",
		"000",
	},
	'1': {
		"0010",
		"0110",
		"1010",
		"0010",
		"0010",
		"0010",
		"1111",
	},
	'2': {
		"01110",
		"10001",
		"00001",
		"00110",
		"01000",
		"10000",
		"11111",
	},
	'3': {
		"11110",
		"00001",
		"00001",
		"01110",
		"00001",
		"00001",
		"11110",
	},
	'4': {
		"00010",
		"00110",
		"01010",
		"10010",
		"11111",
		"00010",
		"00010",
	},
}

func bubbleTextWidth(s string) int {
	w := 0
	for i := 0; i < len(s); i++ {
		if i > 0 {
			w++
		}
		w += len(bubbleGlyphs[s[i]][0])
	}
	return w
}

// drawRoomBubble paints a crisp white pixel speech bubble with a 1 px ink outline and centered downward tail pointing to (tipX, tipY).
func drawRoomBubble(dst *image.NRGBA, label string, tipX, tipY int) {
	const (
		padX  = 4
		padY  = 3
		tailH = 3
		textH = 7
	)
	tw := bubbleTextWidth(label)
	bw := tw + 2*padX + 2 // +2 for 1 px left/right outline
	bh := textH + 2*padY + 2
	x0 := tipX - bw/2
	y0 := tipY - tailH - bh + 1

	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	put := func(x, y int, c color.NRGBA) {
		if image.Pt(x, y).In(dst.Bounds()) {
			dst.SetNRGBA(x, y, c)
		}
	}

	// Fill rounded bubble body (drop the 4 outer corner pixels for a pixel-art rounded look).
	for y := 0; y < bh; y++ {
		for x := 0; x < bw; x++ {
			corner := (x == 0 || x == bw-1) && (y == 0 || y == bh-1)
			if corner {
				continue
			}
			border := x == 0 || x == bw-1 || y == 0 || y == bh-1 ||
				((x == 1 || x == bw-2) && (y == 1 || y == bh-2))
			if border {
				put(x0+x, y0+y, colInk)
			} else {
				put(x0+x, y0+y, white)
			}
		}
	}

	// Open the bottom border above the pointer and draw a 3-row centered pointer triangle.
	baseY := y0 + bh - 1
	for dx := -2; dx <= 2; dx++ {
		put(tipX+dx, baseY, white)
	}
	put(tipX-3, baseY, colInk)
	put(tipX+3, baseY, colInk)

	// Row +1: width 5 (3 white + 2 ink edges)
	put(tipX-2, baseY+1, colInk)
	for dx := -1; dx <= 1; dx++ {
		put(tipX+dx, baseY+1, white)
	}
	put(tipX+2, baseY+1, colInk)

	// Row +2: width 3 (1 white + 2 ink edges)
	put(tipX-1, baseY+2, colInk)
	put(tipX, baseY+2, white)
	put(tipX+1, baseY+2, colInk)

	// Row +3: single ink tip pixel
	put(tipX, baseY+3, colInk)

	// Draw bold ink letters inside the bubble.
	cx := x0 + 1 + padX
	cy := y0 + 1 + padY
	for i := 0; i < len(label); i++ {
		g, ok := bubbleGlyphs[label[i]]
		if !ok {
			continue
		}
		for row, line := range g {
			for col := 0; col < len(line); col++ {
				if line[col] == '1' {
					put(cx+col, cy+row, colInk)
				}
			}
		}
		cx += len(g[0]) + 1
	}
}
