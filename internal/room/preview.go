package room

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strconv"
	"strings"
)

// PreviewKind says which asset family a preview is for. It mirrors catalog.Kind as plain strings so room stays independent of catalog.
type PreviewKind string

const (
	PreviewGalih     PreviewKind = "galih"
	PreviewFloor     PreviewKind = "floor_style"
	PreviewWall      PreviewKind = "wall_style"
	PreviewFurniture PreviewKind = "furniture"
	PreviewWallDecor PreviewKind = "wall_decor"
	PreviewFood      PreviewKind = "food"
	PreviewToken     PreviewKind = "token"
)

// PreviewSpec describes one item to draw as a single embed preview or as one tile on a shop shelf.
type PreviewSpec struct {
	Kind    PreviewKind
	ID      string
	W, D    int  // footprint for furniture and wall decor (ignored for other kinds)
	Rare    bool // uses the gold rare border and R badge
	Special bool // uses the gold border and S badge
	Number  int  // optional 1-based slot number drawn in the top-left corner (0 omits it)
	Sold    bool // dims the item when sold out or already owned
}

func (p PreviewSpec) key() string {
	return fmt.Sprintf("%s:%s:%dx%d:r=%t:sp=%t:n=%d:s=%t", p.Kind, p.ID, p.W, p.D, p.Rare, p.Special, p.Number, p.Sold)
}

// Card layout constants in art pixels, before integer enlargement.
const (
	cardBorder   = 2
	cardInner    = 96
	cardSize     = cardInner + 2*cardBorder // 100x100 art pixels
	previewScale = 3                        // 300x300 PNG for single-item previews
	shelfGap     = 4
	shelfPad     = 6
)

// Additional palette colors used by preview frames, rarity badges, and food/token placeholders.
var (
	colDusk       = rgb(0x4a3d73)
	colTwilight   = rgb(0x7466a3)
	colLantern    = rgb(0xe8a94d)
	colLamplight  = rgb(0xffd98a)
	colGlow       = rgb(0xf3d836)
	colPaper      = rgb(0xf2e8cf)
	colSakura     = rgb(0xf299bc)
	colEmber      = rgb(0xfe682b)
	colGemMagenta = rgb(0xe0399a)
)

// RenderPreview draws one framed item preview card as PNG bytes, enlarged cleanly without blurring.
func (s *Studio) RenderPreview(spec PreviewSpec) ([]byte, error) {
	key := "preview|" + spec.key()
	return s.cache.Get(key, func() ([]byte, error) {
		card, err := s.artCard(spec)
		if err != nil {
			return nil, err
		}
		return EncodePNG(Enlarge(card, previewScale))
	})
}

// RenderShelf draws several items together as one framed shop shelf PNG.
func (s *Studio) RenderShelf(specs []PreviewSpec) ([]byte, error) {
	if len(specs) == 0 {
		return nil, fmt.Errorf("%w: empty shelf", ErrUnknown)
	}
	var kb strings.Builder
	kb.WriteString("shelf")
	for _, sp := range specs {
		kb.WriteByte('|')
		kb.WriteString(sp.key())
	}
	return s.cache.Get(kb.String(), func() ([]byte, error) {
		cols := shelfColumns(len(specs))
		rows := (len(specs) + cols - 1) / cols
		w := 2*shelfPad + cols*cardSize + (cols-1)*shelfGap
		h := 2*shelfPad + rows*cardSize + (rows-1)*shelfGap
		canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(canvas, canvas.Bounds(), image.NewUniform(colInk), image.Point{}, draw.Src)
		for i, sp := range specs {
			card, err := s.artCard(sp)
			if err != nil {
				return nil, fmt.Errorf("shelf slot %d (%s): %w", i+1, sp.ID, err)
			}
			col, row := i%cols, i/cols
			ox := shelfPad + col*(cardSize+shelfGap)
			oy := shelfPad + row*(cardSize+shelfGap)
			stamp(canvas, card, ox, oy)
		}
		return EncodePNG(Enlarge(canvas, Scale))
	})
}

// shelfColumns picks a balanced grid width: 1..4 in one row, 5..6 or 9 as 3 columns (e.g. 3x3 for 5 rotating + 4 foods), and 7..8 or 10+ as 4 columns.
func shelfColumns(n int) int {
	switch {
	case n <= 4:
		return max(1, n)
	case n <= 6 || n == 9:
		return 3
	default:
		return 4
	}
}

// artCard draws a single 92x92 art-pixel card with frame, centered sprite, optional badges, and sold dimming.
func (s *Studio) artCard(spec PreviewSpec) (*image.NRGBA, error) {
	sprite, err := s.previewSprite(spec)
	if err != nil {
		return nil, err
	}
	if b := sprite.Bounds(); b.Dx()*2 <= cardInner-8 && b.Dy()*2 <= cardInner-8 {
		sprite = Enlarge(sprite, 2)
	}

	card := image.NewNRGBA(image.Rect(0, 0, cardSize, cardSize))
	draw.Draw(card, card.Bounds(), image.NewUniform(colNight), image.Point{}, draw.Src)

	// Center the sprite inside the inner 88x88 area.
	sb := sprite.Bounds()
	sx := cardBorder + (cardInner-sb.Dx())/2
	sy := cardBorder + (cardInner-sb.Dy())/2
	stampClipped(card, sprite, sx, sy, image.Rect(cardBorder, cardBorder, cardSize-cardBorder, cardSize-cardBorder))

	if spec.Sold {
		dimRect(card, image.Rect(cardBorder, cardBorder, cardSize-cardBorder, cardSize-cardBorder))
	}

	drawCardFrame(card, spec.Rare || spec.Special)

	if spec.Number > 0 {
		drawCornerBadge(card, strconv.Itoa(spec.Number), cardBorder+2, cardBorder+2, colInk, colGridText)
	}
	switch {
	case spec.Special:
		label := "S"
		bw := textWidth(label) + 4
		drawCornerBadge(card, label, cardSize-cardBorder-2-bw, cardBorder+2, colEmber, colGridText)
	case spec.Rare:
		label := "R"
		bw := textWidth(label) + 4
		drawCornerBadge(card, label, cardSize-cardBorder-2-bw, cardBorder+2, colGemMagenta, colGridText)
	}
	return card, nil
}

// previewSprite builds or loads the native-scale pixel art for one item.
func (s *Studio) previewSprite(spec PreviewSpec) (*image.NRGBA, error) {
	switch spec.Kind {
	case PreviewGalih:
		img, ok := s.lib.Galih(spec.ID)
		if !ok {
			return nil, fmt.Errorf("%w: galih %q", ErrUnknown, spec.ID)
		}
		return img, nil
	case PreviewFloor:
		img, ok := s.lib.Floor(spec.ID)
		if !ok {
			return nil, fmt.Errorf("%w: floor %q", ErrUnknown, spec.ID)
		}
		return floorSwatch(img), nil
	case PreviewWall:
		img, ok := s.lib.Wall(spec.ID)
		if !ok {
			return nil, fmt.Errorf("%w: wall %q", ErrUnknown, spec.ID)
		}
		return wallSwatch(img, s.lib.Palette()), nil
	case PreviewFurniture:
		if img, ok := s.lib.Furniture(spec.ID); ok {
			return trimTransparent(img), nil
		}
		return placeholder(max(1, spec.W), max(1, spec.D)), nil
	case PreviewWallDecor:
		if img, ok := s.lib.Decor(spec.ID); ok {
			return trimTransparent(img), nil
		}
		return decorPlaceholder(max(1, spec.W), max(1, spec.D)), nil
	case PreviewFood:
		if img, ok := s.lib.Food(spec.ID); ok {
			return trimTransparent(img), nil
		}
		return foodPlaceholder(), nil
	case PreviewToken:
		if img, ok := s.lib.Token(spec.ID); ok {
			return trimTransparent(img), nil
		}
		return tokenPlaceholder(), nil
	default:
		return nil, fmt.Errorf("%w: preview kind %q", ErrUnknown, spec.Kind)
	}
}

// floorSwatch draws a 2x2 isometric diamond of a floor tile (64x38) with the room's thick slab edge and ink outline.
func floorSwatch(tile *image.NRGBA) *image.NRGBA {
	const (
		swW, swH = 64, 32 + SlabThick
		midX     = 32
	)
	dst := image.NewNRGBA(image.Rect(0, 0, swW, swH))
	var fl [swH][swW]bool
	var sl [swH][swW]bool

	for sum := 0; sum <= 2; sum++ {
		for tx := 0; tx < 2; tx++ {
			ty := sum - tx
			if ty < 0 || ty >= 2 {
				continue
			}
			ox, oy := 16+16*(tx-ty), 8*(tx+ty)
			stamp(dst, tile, ox, oy)
			for r := 0; r < TileH; r++ {
				lo, hi := tileSpan(r)
				for c := lo; c <= hi; c++ {
					fl[oy+r][ox+c] = true
				}
			}
		}
	}
	inFl := func(x, y int) bool { return x >= 0 && y >= 0 && x < swW && y < swH && fl[y][x] }
	for y := 0; y < swH; y++ {
		for x := 0; x < swW; x++ {
			if fl[y][x] {
				continue
			}
			for k := 1; k <= SlabThick; k++ {
				if inFl(x, y-k) {
					sl[y][x] = true
					if x < midX {
						dst.SetNRGBA(x, y, colSlabLeft)
					} else {
						dst.SetNRGBA(x, y, colSlabRight)
					}
					break
				}
			}
		}
	}
	inAll := func(x, y int) bool { return x >= 0 && y >= 0 && x < swW && y < swH && (fl[y][x] || sl[y][x]) }
	for y := 0; y < swH; y++ {
		for x := 0; x < swW; x++ {
			if !inAll(x, y) {
				continue
			}
			edge := !inAll(x-1, y) || !inAll(x+1, y) || !inAll(x, y-1) || !inAll(x, y+1)
			front := fl[y][x] && y+1 < swH && sl[y+1][x]
			middle := sl[y][x] && x == midX
			if edge || front || middle {
				dst.SetNRGBA(x, y, colInk)
			}
		}
	}
	return dst
}

// wallSwatch draws a 2-strip corner wall (2 lit left strips and 2 shaded right strips, 64x88) with ink outline and corner seam.
func wallSwatch(strip *image.NRGBA, pal *Palette) *image.NRGBA {
	const (
		swW, swH = 64, WallH + 8
		midX     = 32
	)
	dst := image.NewNRGBA(image.Rect(0, 0, swW, swH))
	right := shadeMirror(strip, pal)
	for i := 0; i < 2; i++ {
		y := 8 * i
		stamp(dst, strip, 16-16*i, y)
		stamp(dst, right, midX+16*i, y)
	}
	outline(dst)
	for y := 0; y < swH; y++ {
		if dst.NRGBAAt(midX, y).A != 0 {
			dst.SetNRGBA(midX, y, colInk)
		}
	}
	return dst
}

// foodPlaceholder draws a small palette-colored treat icon until real food art exists.
func foodPlaceholder() *image.NRGBA {
	art := []string{
		"........OOOO........",
		"......OOppppOO......",
		".....OppppppppO.....",
		"....OpppeeeepppO....",
		"....OppeesseeppO....",
		"...OppeesssseeppO...",
		"...OppeesssseeppO...",
		"....OppeesseeppO....",
		"....OpppeeeepppO....",
		"...OOppppppppppOO...",
		"..ObbbbbbbbbbbbbbO..",
		".ObbllllllllllllbbO.",
		".ObbbbbbbbbbbbbbbbO.",
		"..OObbbbbbbbbbbbOO..",
		"....OOOOOOOOOOOO....",
	}
	return fromPattern(art, map[byte]color.NRGBA{
		'O': colInk,
		'p': colPaper,
		'e': colEmber,
		's': colSakura,
		'b': colSlabLeft,
		'l': colLantern,
	})
}

// tokenPlaceholder draws a small notched gacha ticket icon until real token art exists.
func tokenPlaceholder() *image.NRGBA {
	art := []string{
		"..OOOOOOOOOOOOOOOOOOOOOOO..",
		".OlllllllllllllllllllllllO.",
		".OlbbbbbbbbbbbbbbbbbbbbblO.",
		".OlbllllllOlllllOllllllblO.",
		".OOlblllllOllgllOlllllblOO.",
		"..OlblllllOlggglOlllllblO..",
		"..OlblllllOllgllOlllllblO..",
		".OOlblllllOlllllOlllllblOO.",
		".OlbllllllOlllllOllllllblO.",
		".OlbbbbbbbbbbbbbbbbbbbbblO.",
		".OlllllllllllllllllllllllO.",
		"..OOOOOOOOOOOOOOOOOOOOOOO..",
	}
	return fromPattern(art, map[byte]color.NRGBA{
		'O': colInk,
		'l': colLamplight,
		'b': colLantern,
		'g': colGlow,
	})
}

// fromPattern turns an ASCII pixel map into an NRGBA image; '.' stays transparent.
func fromPattern(rows []string, colors map[byte]color.NRGBA) *image.NRGBA {
	h := len(rows)
	w := 0
	for _, r := range rows {
		w = max(w, len(r))
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y, r := range rows {
		for x := 0; x < len(r); x++ {
			if c, ok := colors[r[x]]; ok {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img
}

// drawCardFrame draws the 2-pixel border of a preview card: 1 px ink on the outside, then dusk (common) or lantern gold with glow corners (rare).
func drawCardFrame(dst *image.NRGBA, rare bool) {
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	inner := colDusk
	corner := colTwilight
	if rare {
		inner = colLantern
		corner = colGlow
	}
	for x := 0; x < w; x++ {
		dst.SetNRGBA(x, 0, colInk)
		dst.SetNRGBA(x, h-1, colInk)
	}
	for y := 0; y < h; y++ {
		dst.SetNRGBA(0, y, colInk)
		dst.SetNRGBA(w-1, y, colInk)
	}
	for x := 1; x < w-1; x++ {
		dst.SetNRGBA(x, 1, inner)
		dst.SetNRGBA(x, h-2, inner)
	}
	for y := 1; y < h-1; y++ {
		dst.SetNRGBA(1, y, inner)
		dst.SetNRGBA(w-2, y, inner)
	}
	for _, pt := range []image.Point{{1, 1}, {w - 2, 1}, {1, h - 2}, {w - 2, h - 2}} {
		dst.SetNRGBA(pt.X, pt.Y, corner)
	}
}

// drawCornerBadge draws a tiny pill with pixel text inside it.
func drawCornerBadge(dst *image.NRGBA, label string, x, y int, bg, fg color.NRGBA) {
	tw := textWidth(label)
	bw, bh := tw+4, 9
	for py := y; py < y+bh; py++ {
		for px := x; px < x+bw; px++ {
			if image.Pt(px, py).In(dst.Bounds()) {
				dst.SetNRGBA(px, py, bg)
			}
		}
	}
	cx := x + 2
	for i := 0; i < len(label); i++ {
		g, ok := glyphs[label[i]]
		if !ok {
			continue
		}
		for row, line := range g {
			for col := 0; col < len(line); col++ {
				if line[col] == '1' && image.Pt(cx+col, y+2+row).In(dst.Bounds()) {
					dst.SetNRGBA(cx+col, y+2+row, fg)
				}
			}
		}
		cx += len(g[0]) + 1
	}
}

// stampClipped copies opaque pixels of src onto dst at (x, y), clipped to clip.
func stampClipped(dst, src *image.NRGBA, x, y int, clip image.Rectangle) {
	b := src.Bounds()
	for sy := b.Min.Y; sy < b.Max.Y; sy++ {
		for sx := b.Min.X; sx < b.Max.X; sx++ {
			c := src.NRGBAAt(sx, sy)
			if c.A == 0 {
				continue
			}
			pt := image.Pt(x+sx-b.Min.X, y+sy-b.Min.Y)
			if pt.In(clip) && pt.In(dst.Bounds()) {
				dst.SetNRGBA(pt.X, pt.Y, c)
			}
		}
	}
}

// trimTransparent crops empty transparent borders around a sprite so embed preview cards center and zoom the artwork cleanly.
func trimTransparent(src *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if src.NRGBAAt(x, y).A != 0 {
				minX = min(minX, x)
				minY = min(minY, y)
				maxX = max(maxX, x)
				maxY = max(maxY, y)
			}
		}
	}
	if maxX < minX || maxY < minY {
		return src
	}
	w, h := maxX-minX+1, maxY-minY+1
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), src, image.Pt(minX, minY), draw.Src)
	return out
}

// dimRect softly darkens a card interior toward colInk so sold-out or owned slots read as unavailable.
func dimRect(dst *image.NRGBA, rect image.Rectangle) {
	r := rect.Intersect(dst.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := dst.NRGBAAt(x, y)
			c.R = uint8((int(c.R)*45 + int(colInk.R)*55) / 100)
			c.G = uint8((int(c.G)*45 + int(colInk.G)*55) / 100)
			c.B = uint8((int(c.B)*45 + int(colInk.B)*55) / 100)
			dst.SetNRGBA(x, y, c)
		}
	}
}
