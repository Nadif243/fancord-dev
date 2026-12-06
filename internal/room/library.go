package room

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

// The folders of the assets, and the prefix every ID in each folder starts with.
const (
	dirGalih  = "galih"
	dirFloors = "floor_styles"
	dirWalls  = "wall_styles"
	dirFurn   = "furniture"
	dirDecor  = "wall_decor"
	dirFoods  = "foods"
	dirTokens = "tokens"

	paletteFile = "palette.txt"
)

// maxGalihHeight keeps a Galih picture from being taller than the room's canvas can sensibly hold.
const maxGalihHeight = 64

// maxIconSize is the largest width and height allowed for a food or token icon.
const maxIconSize = 32

var idPattern = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

// Library is every picture the renderer can use, loaded and checked.
type Library struct {
	pal    *Palette
	floors map[string]*image.NRGBA
	walls  map[string]*image.NRGBA
	galih  map[string]*image.NRGBA
	furn   map[string]*image.NRGBA
	decor  map[string]*image.NRGBA
	foods  map[string]*image.NRGBA
	tokens map[string]*image.NRGBA
}

// Load reads every picture from fsys and checks it. It stops with ALL the problems it found, not only the first,
// so one run of the bot is enough to see everything that must be fixed. The bot calls this while starting: a bad picture stops the bot
// right there, instead of showing up as a broken room much later.
func Load(fsys fs.FS) (*Library, error) {
	var problems []error
	lib := &Library{}
	var errs []error

	lib.pal, errs = loadPalette(fsys)
	problems = append(problems, errs...)

	lib.floors, errs = loadDir(fsys, dirFloors, "floor_", false, checkFloor)
	problems = append(problems, errs...)
	lib.walls, errs = loadDir(fsys, dirWalls, "wall_", false, checkWall)
	problems = append(problems, errs...)
	lib.galih, errs = loadDir(fsys, dirGalih, "galih_", false, checkGalih)
	problems = append(problems, errs...)
	lib.furn, errs = loadDir(fsys, dirFurn, "furniture_", true, checkFurniture) // furniture may not be drawn yet
	problems = append(problems, errs...)
	lib.decor, errs = loadDir(fsys, dirDecor, "decor_", true, checkDecor) // wall decor may not be drawn yet either
	problems = append(problems, errs...)
	lib.foods, errs = loadDir(fsys, dirFoods, "food_", true, checkIcon) // food icons may not be drawn yet
	problems = append(problems, errs...)
	lib.tokens, errs = loadDir(fsys, dirTokens, "token_", true, checkIcon) // token icons may not be drawn yet
	problems = append(problems, errs...)

	if err := errors.Join(problems...); err != nil {
		return nil, fmt.Errorf("room assets: %w", err)
	}
	return lib, nil
}

// loadPalette reads palette.txt and checks that it holds the colors the renderer itself paints (outline, background, floor edge).
func loadPalette(fsys fs.FS) (*Palette, []error) {
	f, err := fsys.Open(paletteFile)
	if err != nil {
		return nil, []error{fmt.Errorf("%s: %w", paletteFile, err)}
	}
	defer f.Close()
	pal, err := ParsePalette(f)
	if err != nil {
		return nil, []error{fmt.Errorf("%s: %w", paletteFile, err)}
	}
	var problems []error
	for name, c := range map[string]color.NRGBA{"outline": colInk, "room background": colNight, "floor edge (left)": colSlabLeft, "floor edge (right)": colSlabRight} {
		if !pal.Has(c) {
			problems = append(problems, fmt.Errorf("%s: the palette must contain #%02x%02x%02x, which the renderer uses for the %s", paletteFile, c.R, c.G, c.B, name))
		}
	}
	return pal, problems
}

// loadDir loads every .png of one folder. check is the rule that folder's pictures must follow; mayBeEmpty says whether having no pictures at all is fine.
func loadDir(fsys fs.FS, dir, prefix string, mayBeEmpty bool, check func(*image.NRGBA) error) (map[string]*image.NRGBA, []error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, []error{fmt.Errorf("%s: %w", dir, err)}
	}
	var problems []error
	out := map[string]*image.NRGBA{}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasPrefix(name, "README") { // a note for people; Go also cannot embed a folder with nothing in it
			continue
		}
		if e.IsDir() || !strings.HasSuffix(name, ".png") {
			problems = append(problems, fmt.Errorf("%s/%s: only .png files belong here", dir, name))
			continue
		}
		id := strings.TrimSuffix(name, ".png")
		if !idPattern.MatchString(id) || !strings.HasPrefix(id, prefix) {
			problems = append(problems, fmt.Errorf("%s/%s: the ID must be lowercase letters, digits and _ (at most 40), starting with %q", dir, name, prefix))
			continue
		}
		img, err := readPNG(fsys, dir+"/"+name)
		if err == nil {
			err = checkPixels(img)
		}
		if err == nil {
			err = check(img)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s/%s: %w", dir, name, err))
			continue
		}
		out[id] = img
	}
	if len(out) == 0 && len(problems) == 0 && !mayBeEmpty {
		problems = append(problems, fmt.Errorf("%s: no pictures found", dir))
	}
	return out, problems
}

func readPNG(fsys fs.FS, path string) (*image.NRGBA, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, err
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("not a readable png: %w", err)
	}
	out := image.NewNRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src) // whatever the file's color type, we work with plain RGBA
	return out, nil
}

// checkPixels refuses half-transparent pixels: pixel art is either there or not, and the renderer relies on that.
func checkPixels(img *image.NRGBA) error {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if a := img.NRGBAAt(x, y).A; a != 0 && a != 255 {
				return fmt.Errorf("pixel (%d,%d) is half transparent (alpha %d); use fully opaque or fully empty pixels", x, y, a)
			}
		}
	}
	return nil
}

// checkFloor wants a 32x16 picture that fills the tile's diamond exactly, nothing more and nothing less.
func checkFloor(img *image.NRGBA) error {
	if b := img.Bounds(); b.Dx() != TileW || b.Dy() != TileH {
		return fmt.Errorf("a floor tile must be %dx%d, this is %dx%d", TileW, TileH, b.Dx(), b.Dy())
	}
	for y := 0; y < TileH; y++ {
		lo, hi := tileSpan(y)
		for x := 0; x < TileW; x++ {
			inside := x >= lo && x <= hi
			if filled := img.NRGBAAt(x, y).A != 0; filled != inside {
				if inside {
					return fmt.Errorf("pixel (%d,%d) is empty but belongs to the tile's diamond", x, y)
				}
				return fmt.Errorf("pixel (%d,%d) is drawn outside the tile's diamond", x, y)
			}
		}
	}
	return nil
}

// checkWall wants a 16x80 picture whose filled area is the strip shape (its top and bottom edges slope together).
func checkWall(img *image.NRGBA) error {
	if b := img.Bounds(); b.Dx() != WallW || b.Dy() != WallH {
		return fmt.Errorf("a wall strip must be %dx%d, this is %dx%d", WallW, WallH, b.Dx(), b.Dy())
	}
	for x := 0; x < WallW; x++ {
		top, bottom := wallColumn(x)
		for y := 0; y < WallH; y++ {
			inside := y >= top && y <= bottom
			if filled := img.NRGBAAt(x, y).A != 0; filled != inside {
				if inside {
					return fmt.Errorf("pixel (%d,%d) is empty but belongs to the wall strip", x, y)
				}
				return fmt.Errorf("pixel (%d,%d) is drawn outside the wall strip's shape", x, y)
			}
		}
	}
	return nil
}

// checkGalih wants a picture as wide as one tile and not too tall. It must also show something.
func checkGalih(img *image.NRGBA) error {
	b := img.Bounds()
	if b.Dx() != SpriteWidth(1, 1) || b.Dy() > maxGalihHeight {
		return fmt.Errorf("a Galih picture must be %d wide and at most %d tall, this is %dx%d", SpriteWidth(1, 1), maxGalihHeight, b.Dx(), b.Dy())
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A != 0 {
				return nil
			}
		}
	}
	return errors.New("the picture is empty")
}

// checkFurniture only wants a picture that shows something. Its width must match the item's footprint, which only the catalog knows, so that is checked by the asset check.
func checkFurniture(img *image.NRGBA) error {
	b := img.Bounds()
	if b.Dy() > ArtH || b.Dx() > ArtW {
		return fmt.Errorf("a furniture picture cannot be larger than the room (%dx%d), this is %dx%d", ArtW, ArtH, b.Dx(), b.Dy())
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A != 0 {
				return nil
			}
		}
	}
	return errors.New("the picture is empty")
}

// decorCells works out how many columns and rows a decoration's picture is made for, from its size. ok is false for a size no decoration has.
func decorCells(width, height int) (w, d int, ok bool) {
	if width%WallW != 0 || width < WallW || width > DecorCols*WallW {
		return 0, 0, false
	}
	w = width / WallW
	rest := height - (8*w - 1)
	if rest < DecorRowH || rest%DecorRowH != 0 || rest/DecorRowH > DecorRows {
		return 0, 0, false
	}
	return w, rest / DecorRowH, true
}

// checkDecor wants a picture of the size of some w x d decoration that only draws inside the band that follows the wall, and shows something.
// (The band may be left partly empty: a poster does not have to fill its cells. Whether the size is the one the catalog says is for the asset check.)
func checkDecor(img *image.NRGBA) error {
	b := img.Bounds()
	w, d, ok := decorCells(b.Dx(), b.Dy())
	if !ok {
		return fmt.Errorf("a wall decor picture is 16*w wide and 36*d + 8*w - 1 tall (for example 16x43, 32x51, 16x79 or 32x87), this is %dx%d", b.Dx(), b.Dy())
	}
	seen := false
	for x := 0; x < b.Dx(); x++ {
		top, bottom := decorColumn(x, w, d)
		for y := 0; y < b.Dy(); y++ {
			if img.NRGBAAt(b.Min.X+x, b.Min.Y+y).A == 0 {
				continue
			}
			seen = true
			if y < top || y > bottom {
				return fmt.Errorf("pixel (%d,%d) is drawn outside the slanted band of the wall (rows %d to %d in this column)", x, y, top, bottom)
			}
		}
	}
	if !seen {
		return errors.New("the picture is empty")
	}
	return nil
}

// checkIcon wants a food or token picture at most 32x32 pixels that shows something.
func checkIcon(img *image.NRGBA) error {
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 || b.Dx() > maxIconSize || b.Dy() > maxIconSize {
		return fmt.Errorf("an icon picture must be at most %dx%d, this is %dx%d", maxIconSize, maxIconSize, b.Dx(), b.Dy())
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A != 0 {
				return nil
			}
		}
	}
	return errors.New("the picture is empty")
}

// Palette is the palette the pictures must follow.
func (l *Library) Palette() *Palette { return l.pal }

// FloorIDs, WallIDs and GalihIDs list the IDs that can be used, in alphabetical order.
func (l *Library) FloorIDs() []string { return sortedKeys(l.floors) }
func (l *Library) WallIDs() []string  { return sortedKeys(l.walls) }
func (l *Library) GalihIDs() []string { return sortedKeys(l.galih) }

// FurnitureIDs lists the furniture pictures that exist (an item in the catalog may not have one yet).
func (l *Library) FurnitureIDs() []string { return sortedKeys(l.furn) }

func sortedKeys(m map[string]*image.NRGBA) []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Floor, Wall and Galih give one picture by ID. The bool says whether the ID exists.
// The pictures are shared: nobody may draw on them.
func (l *Library) Floor(id string) (*image.NRGBA, bool) { img, ok := l.floors[id]; return img, ok }
func (l *Library) Wall(id string) (*image.NRGBA, bool)  { img, ok := l.walls[id]; return img, ok }
func (l *Library) Galih(id string) (*image.NRGBA, bool) { img, ok := l.galih[id]; return img, ok }

// DecorIDs lists the wall decor pictures that exist.
func (l *Library) DecorIDs() []string { return sortedKeys(l.decor) }

// Decor gives a wall decor picture by ID.
func (l *Library) Decor(id string) (*image.NRGBA, bool) { img, ok := l.decor[id]; return img, ok }

// Furniture gives a furniture picture by ID.
func (l *Library) Furniture(id string) (*image.NRGBA, bool) { img, ok := l.furn[id]; return img, ok }

// FoodIDs and TokenIDs list the food and token icons that exist.
func (l *Library) FoodIDs() []string  { return sortedKeys(l.foods) }
func (l *Library) TokenIDs() []string { return sortedKeys(l.tokens) }

// Food and Token give one icon by ID.
func (l *Library) Food(id string) (*image.NRGBA, bool)  { img, ok := l.foods[id]; return img, ok }
func (l *Library) Token(id string) (*image.NRGBA, bool) { img, ok := l.tokens[id]; return img, ok }

// Each calls fn for every picture with the folder it came from, in a steady order. The asset check uses it to look at every picture.
func (l *Library) Each(fn func(folder, id string, img *image.NRGBA)) {
	for _, d := range []struct {
		folder string
		m      map[string]*image.NRGBA
	}{
		{dirGalih, l.galih}, {dirFloors, l.floors}, {dirWalls, l.walls},
		{dirFurn, l.furn}, {dirDecor, l.decor}, {dirFoods, l.foods}, {dirTokens, l.tokens},
	} {
		for _, id := range sortedKeys(d.m) {
			fn(d.folder, id, d.m[id])
		}
	}
}
