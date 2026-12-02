package room

import (
	"bytes"
	"errors"
	"fmt"
	"image"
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
)

// maxGalihHeight keeps a Galih picture from being taller than the room's canvas can sensibly hold.
const maxGalihHeight = 64

var idPattern = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

// Library is every picture the renderer can use, loaded and checked.
type Library struct {
	floors map[string]*image.NRGBA
	walls  map[string]*image.NRGBA
	galih  map[string]*image.NRGBA
}

// Load reads every picture from fsys and checks it. It stops with ALL the problems it found, not only the first,
// so one run of the bot is enough to see everything that must be fixed. The bot calls this while starting: a bad picture stops the bot
// right there, instead of showing up as a broken room much later.
func Load(fsys fs.FS) (*Library, error) {
	var problems []error
	lib := &Library{}
	var errs []error

	lib.floors, errs = loadDir(fsys, dirFloors, "floor_", checkFloor)
	problems = append(problems, errs...)
	lib.walls, errs = loadDir(fsys, dirWalls, "wall_", checkWall)
	problems = append(problems, errs...)
	lib.galih, errs = loadDir(fsys, dirGalih, "galih_", checkGalih)
	problems = append(problems, errs...)

	if err := errors.Join(problems...); err != nil {
		return nil, fmt.Errorf("room assets: %w", err)
	}
	return lib, nil
}

// loadDir loads every .png of one folder. check is the rule that folder's pictures must follow.
func loadDir(fsys fs.FS, dir, prefix string, check func(*image.NRGBA) error) (map[string]*image.NRGBA, []error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, []error{fmt.Errorf("%s: %w", dir, err)}
	}
	var problems []error
	out := map[string]*image.NRGBA{}
	for _, e := range entries {
		name := e.Name()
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
	if len(out) == 0 && len(problems) == 0 {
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

// FloorIDs, WallIDs and GalihIDs list the IDs that can be used, in alphabetical order.
func (l *Library) FloorIDs() []string { return sortedKeys(l.floors) }
func (l *Library) WallIDs() []string  { return sortedKeys(l.walls) }
func (l *Library) GalihIDs() []string { return sortedKeys(l.galih) }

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
