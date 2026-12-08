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
	pal        *Palette
	floors     map[string]*image.NRGBA
	walls      map[string]*image.NRGBA
	galih      map[string]*image.NRGBA
	furn       map[string]*image.NRGBA // default / _left furniture sprites
	furnRight  map[string]*image.NRGBA // optional _right furniture sprites
	furnFile   map[string]string       // filename stem for furn (e.g. "furniture_low_table_left" or "furniture_food_bowl")
	decor      map[string]*image.NRGBA // default / _left wall decor sprites
	decorRight map[string]*image.NRGBA // optional _right wall decor sprites
	decorFile  map[string]string       // filename stem for decor
	foods      map[string]*image.NRGBA
	tokens     map[string]*image.NRGBA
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
	lib.furn, lib.furnRight, lib.furnFile, errs = loadDirectionalDir(fsys, dirFurn, "furniture_", checkFurniture, checkFurniture) // furniture may not be drawn yet
	problems = append(problems, errs...)
	// Wall decor _left faces front-left (sits on the right wall, band slopes down-right);
	// _right faces front-right (sits on the left wall, band slopes up-right). Plain <id>.png stays left-wall.
	lib.decor, lib.decorRight, lib.decorFile, errs = loadDecorDir(fsys, dirDecor, "decor_")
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

// loadDirectionalDir loads a folder whose items may be stored either as a single <id>.png or as <id>_left.png (and optional <id>_right.png).
// Both forms cannot be mixed for the same ID, and <id>_right.png requires <id>_left.png so every item has a left/default sprite.
func loadDirectionalDir(fsys fs.FS, dir, prefix string, checkLeft, checkRight func(*image.NRGBA) error) (left, right map[string]*image.NRGBA, leftStem map[string]string, problems []error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, nil, nil, []error{fmt.Errorf("%s: %w", dir, err)}
	}
	left = map[string]*image.NRGBA{}
	right = map[string]*image.NRGBA{}
	leftStem = map[string]string{}
	plain := map[string]bool{}
	explicitLeft := map[string]bool{}

	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasPrefix(name, "README") {
			continue
		}
		if e.IsDir() || !strings.HasSuffix(name, ".png") {
			problems = append(problems, fmt.Errorf("%s/%s: only .png files belong here", dir, name))
			continue
		}
		stem := strings.TrimSuffix(name, ".png")
		var (
			id      = stem
			isLeft  bool
			isRight bool
		)
		switch {
		case strings.HasSuffix(stem, "_left"):
			id = strings.TrimSuffix(stem, "_left")
			isLeft = true
		case strings.HasSuffix(stem, "_right"):
			id = strings.TrimSuffix(stem, "_right")
			isRight = true
		}
		if !idPattern.MatchString(id) || !strings.HasPrefix(id, prefix) {
			problems = append(problems, fmt.Errorf("%s/%s: the item ID %q must be lowercase letters, digits and _ (at most 40), starting with %q", dir, name, id, prefix))
			continue
		}
		img, err := readPNG(fsys, dir+"/"+name)
		if err == nil {
			err = checkPixels(img)
		}
		if err == nil {
			if isRight {
				err = checkRight(img)
			} else {
				err = checkLeft(img)
			}
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s/%s: %w", dir, name, err))
			continue
		}
		switch {
		case isRight:
			right[id] = img
		case isLeft:
			left[id] = img
			leftStem[id] = stem
			explicitLeft[id] = true
		default:
			left[id] = img
			leftStem[id] = stem
			plain[id] = true
		}
	}

	for id := range plain {
		if explicitLeft[id] || right[id] != nil {
			problems = append(problems, fmt.Errorf("%s/%s.png: do not mix %s.png with %s_left.png or %s_right.png", dir, id, id, id, id))
		}
	}
	for id := range right {
		if !explicitLeft[id] && !plain[id] {
			problems = append(problems, fmt.Errorf("%s/%s_right.png: missing %s_left.png (the default/left sprite is required)", dir, id, id))
		}
	}
	return left, right, leftStem, problems
}

// loadDecorDir loads wall_decor/ using the facing convention:
//   - <id>_left.png faces front-left (right wall, band slopes down-right via checkDecorRight) and is used for embed previews
//   - <id>_right.png faces front-right (left wall, band slopes up-right via checkDecor)
//   - plain <id>.png is a single left-wall sprite (band slopes up-right via checkDecor), mirrored automatically for the right wall.
func loadDecorDir(fsys fs.FS, dir, prefix string) (left, right map[string]*image.NRGBA, leftStem map[string]string, problems []error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, nil, nil, []error{fmt.Errorf("%s: %w", dir, err)}
	}
	left = map[string]*image.NRGBA{}
	right = map[string]*image.NRGBA{}
	leftStem = map[string]string{}
	plain := map[string]bool{}
	explicitLeft := map[string]bool{}

	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasPrefix(name, "README") {
			continue
		}
		if e.IsDir() || !strings.HasSuffix(name, ".png") {
			problems = append(problems, fmt.Errorf("%s/%s: only .png files belong here", dir, name))
			continue
		}
		stem := strings.TrimSuffix(name, ".png")
		var (
			id      = stem
			isLeft  bool
			isRight bool
		)
		switch {
		case strings.HasSuffix(stem, "_left"):
			id = strings.TrimSuffix(stem, "_left")
			isLeft = true
		case strings.HasSuffix(stem, "_right"):
			id = strings.TrimSuffix(stem, "_right")
			isRight = true
		}
		if !idPattern.MatchString(id) || !strings.HasPrefix(id, prefix) {
			problems = append(problems, fmt.Errorf("%s/%s: the item ID %q must be lowercase letters, digits and _ (at most 40), starting with %q", dir, name, id, prefix))
			continue
		}
		img, err := readPNG(fsys, dir+"/"+name)
		if err == nil {
			err = checkPixels(img)
		}
		if err == nil {
			if isLeft {
				err = checkDecorRight(img) // faces front-left -> right wall slope
			} else {
				err = checkDecor(img) // _right or plain -> left wall slope
			}
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s/%s: %w", dir, name, err))
			continue
		}
		switch {
		case isRight:
			right[id] = img
		case isLeft:
			left[id] = img
			leftStem[id] = stem
			explicitLeft[id] = true
		default:
			left[id] = img
			leftStem[id] = stem
			plain[id] = true
		}
	}

	for id := range plain {
		if explicitLeft[id] || right[id] != nil {
			problems = append(problems, fmt.Errorf("%s/%s.png: do not mix %s.png with %s_left.png or %s_right.png", dir, id, id, id, id))
		}
	}
	for id := range right {
		if !explicitLeft[id] && !plain[id] {
			problems = append(problems, fmt.Errorf("%s/%s_right.png: missing %s_left.png (the default/left sprite is required)", dir, id, id))
		}
	}
	return left, right, leftStem, problems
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

// checkDecor wants a picture of the size of some w x d left-wall decoration that only draws inside the slanted wall band and shows something.
func checkDecor(img *image.NRGBA) error {
	return checkDecorBand(img, decorColumn)
}

// checkDecorRight checks a custom right-wall (_right.png) decoration against the mirrored right-wall slanted band.
func checkDecorRight(img *image.NRGBA) error {
	return checkDecorBand(img, decorColumnRight)
}

func checkDecorBand(img *image.NRGBA, band func(x, w, d int) (top, bottom int)) error {
	b := img.Bounds()
	w, d, ok := decorCells(b.Dx(), b.Dy())
	if !ok {
		return fmt.Errorf("a wall decor picture is 16*w wide and 36*d + 8*w - 1 tall (for example 16x43, 32x51, 16x79 or 32x87), this is %dx%d", b.Dx(), b.Dy())
	}
	seen := false
	for x := 0; x < b.Dx(); x++ {
		top, bottom := band(x, w, d)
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

// Decor gives the left/default wall decor picture by ID (used for left wall and embed previews).
func (l *Library) Decor(id string) (*image.NRGBA, bool) { img, ok := l.decor[id]; return img, ok }

// DecorSprite returns the sprite to hang on the left wall (rightWall=false) or right wall (rightWall=true).
// Because directional wall_decor files are named by the direction they FACE:
//   - <id>_right.png faces front-right and sits on the LEFT wall (drawn as-is)
//   - <id>_left.png faces front-left and sits on the RIGHT wall (drawn as-is)
//   - plain <id>.png is a left-wall sprite (drawn as-is on left wall, shade-mirrored on right wall).
func (l *Library) DecorSprite(id string, rightWall bool) (img *image.NRGBA, preShaded bool, ok bool) {
	stem := l.decorFile[id]
	isExplicitLeft := strings.HasSuffix(stem, "_left")
	if !isExplicitLeft {
		// Plain <id>.png: drawn for left wall, auto shade-mirrored for right wall.
		img, ok = l.decor[id]
		return img, false, ok
	}
	if rightWall {
		// Right wall faces front-left -> use <id>_left.png directly!
		img, ok = l.decor[id]
		return img, true, ok
	}
	// Left wall faces front-right -> use <id>_right.png if present; otherwise flip <id>_left.png!
	if r, found := l.decorRight[id]; found {
		return r, true, true
	}
	if base, found := l.decor[id]; found {
		return flipH(base), true, true
	}
	return nil, false, false
}

// Furniture gives the left/default furniture picture by ID (used for default facing and embed previews).
func (l *Library) Furniture(id string) (*image.NRGBA, bool) { img, ok := l.furn[id]; return img, ok }

// FurnitureSprite returns the sprite for a piece of furniture facing left (default) or right.
// When right is true, a custom <id>_right.png is used if present; otherwise the left/default sprite is flipped horizontally.
func (l *Library) FurnitureSprite(id string, right bool) (*image.NRGBA, bool) {
	if right {
		if r, ok := l.furnRight[id]; ok {
			return r, true
		}
		if base, ok := l.furn[id]; ok {
			return flipH(base), true
		}
		return nil, false
	}
	img, ok := l.furn[id]
	return img, ok
}

// FoodIDs and TokenIDs list the food and token icons that exist.
func (l *Library) FoodIDs() []string  { return sortedKeys(l.foods) }
func (l *Library) TokenIDs() []string { return sortedKeys(l.tokens) }

// Food and Token give one icon by ID.
func (l *Library) Food(id string) (*image.NRGBA, bool)  { img, ok := l.foods[id]; return img, ok }
func (l *Library) Token(id string) (*image.NRGBA, bool) { img, ok := l.tokens[id]; return img, ok }

// Each calls fn for every picture with the folder it came from, in a steady order.
func (l *Library) Each(fn func(folder, id string, img *image.NRGBA)) {
	l.EachFile(func(folder, _, id string, img *image.NRGBA) { fn(folder, id, img) })
}

// EachFile calls fn for every loaded PNG with its folder, filename (e.g. "furniture_low_table_right.png"), base catalog ID, and image.
// The asset check uses this so both _left and _right sprites are validated against the catalog and palette with exact file names.
func (l *Library) EachFile(fn func(folder, file, id string, img *image.NRGBA)) {
	for _, d := range []struct {
		folder string
		m      map[string]*image.NRGBA
	}{
		{dirGalih, l.galih}, {dirFloors, l.floors}, {dirWalls, l.walls},
	} {
		for _, id := range sortedKeys(d.m) {
			fn(d.folder, id+".png", id, d.m[id])
		}
	}
	for _, id := range sortedKeys(l.furn) {
		stem := l.furnFile[id]
		if stem == "" {
			stem = id
		}
		fn(dirFurn, stem+".png", id, l.furn[id])
		if r, ok := l.furnRight[id]; ok {
			fn(dirFurn, id+"_right.png", id, r)
		}
	}
	for _, id := range sortedKeys(l.decor) {
		stem := l.decorFile[id]
		if stem == "" {
			stem = id
		}
		fn(dirDecor, stem+".png", id, l.decor[id])
		if r, ok := l.decorRight[id]; ok {
			fn(dirDecor, id+"_right.png", id, r)
		}
	}
	for _, d := range []struct {
		folder string
		m      map[string]*image.NRGBA
	}{
		{dirFoods, l.foods}, {dirTokens, l.tokens},
	} {
		for _, id := range sortedKeys(d.m) {
			fn(d.folder, id+".png", id, d.m[id])
		}
	}
}
