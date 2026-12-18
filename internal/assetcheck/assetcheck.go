// Package assetcheck looks at the game's pictures and the catalog together and says whether they agree.
//
// It is used in two places: the bot calls Load while starting (so a broken asset stops the bot at once, with every problem listed),
// and `go run ./cmd/galihcheck` calls it so you can check your work before building.
package assetcheck

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"slices"
	"strings"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/room"
	"github.com/Nadif243/fancord-bot/internal/tuning"
)

// Report is what the check found. An error must be fixed; a warning is only something to know.
type Report struct {
	Errors   []string
	Warnings []string
}

// OK says there is nothing that must be fixed.
func (r Report) OK() bool { return len(r.Errors) == 0 }

// Bundle is everything that was loaded, ready for the game to use.
type Bundle struct {
	Palette *room.Palette
	Library *room.Library
	Catalog *catalog.Catalog
	Tuning  *tuning.Tuning
}

// Options change how strict the check is.
type Options struct {
	// Launch is for the day before the real server: an item that is live but has no picture yet is then an error, not a warning.
	Launch bool
}

// Load reads and checks everything in fsys. The Bundle is nil when there are errors the game cannot work around.
func Load(fsys fs.FS, opt Options) (*Bundle, Report) {
	var rep Report
	lib, err := room.Load(fsys)
	if err != nil {
		rep.Errors = append(rep.Errors, flatten(err)...)
	}
	cat, err := loadCatalog(fsys)
	if err != nil {
		rep.Errors = append(rep.Errors, flatten(err)...)
	}
	tn, err := loadTuning(fsys)
	if err != nil {
		rep.Errors = append(rep.Errors, flatten(err)...)
	}
	if lib == nil || cat == nil || tn == nil {
		return nil, rep // nothing to cross-check without all three
	}
	crossCheck(lib, cat, opt, &rep)
	checkTuning(tn, cat, &rep)
	if !rep.OK() {
		return nil, rep
	}
	return &Bundle{Palette: lib.Palette(), Library: lib, Catalog: cat, Tuning: tn}, rep
}

func loadCatalog(fsys fs.FS) (*catalog.Catalog, error) {
	f, err := fsys.Open("catalog.json")
	if err != nil {
		return nil, fmt.Errorf("catalog.json: %w", err)
	}
	defer f.Close()
	return catalog.Parse(f)
}

func loadTuning(fsys fs.FS) (*tuning.Tuning, error) {
	f, err := fsys.Open("tuning.json")
	if err != nil {
		return nil, fmt.Errorf("tuning.json: %w", err)
	}
	defer f.Close()
	return tuning.Parse(f)
}

// checkTuning compares the numbers file with the catalog: every food the numbers know must be a live food in the catalog, and every live food must have its bond points.
func checkTuning(tn *tuning.Tuning, cat *catalog.Catalog, rep *Report) {
	for id := range tn.Foods {
		it, ok := cat.Get(id)
		switch {
		case !ok:
			rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: food %q is not in catalog.json", id))
		case it.Kind != catalog.Food:
			rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: %q is a %s in the catalog, not a food", id, it.Kind))
		case it.Status != catalog.Live:
			rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: food %q is %s in the catalog; players cannot be given it", id, it.Status))
		}
	}
	for _, it := range cat.Live(catalog.Food) {
		if _, ok := tn.Foods[it.ID]; !ok {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s: a live food with no bond points; add it under \"foods\" in tuning.json", it.ID))
		}
	}
	checkShop(tn, cat, rep)
	checkGacha(cat, rep)
	checkEvents(tn, cat, rep)
}

// checkShop compares the shop's numbers with the catalog: what is always for sale must be a live food that names the shop as a source,
// every price must belong to a real item, and the daily stock needs enough items to fill its slots.
func checkShop(tn *tuning.Tuning, cat *catalog.Catalog, rep *Report) {
	for _, id := range tn.Shop.Always {
		it, ok := cat.Get(id)
		switch {
		case !ok:
			rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: shop.always has %q, which is not in catalog.json", id))
		case it.Kind != catalog.Food:
			rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: shop.always has %q, a %s; only food is sold every day (the rest rotates)", id, it.Kind))
		case it.Status != catalog.Live:
			rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: shop.always has %q, which is %s in the catalog", id, it.Status))
		case !it.HasSource(catalog.Shop):
			rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: shop.always has %q, but its catalog sources do not include \"shop\"", id))
		}
	}
	for id := range tn.Shop.Overrides {
		if _, ok := cat.Get(id); !ok {
			rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: shop.price_overrides has %q, which is not in catalog.json", id))
		}
	}
	for _, it := range cat.Live(catalog.Food) {
		if it.HasSource(catalog.Shop) && !slices.Contains(tn.Shop.Always, it.ID) {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s: a live food from the shop that shop.always does not list, so nobody can buy it", it.ID))
		}
	}
	if n := len(cat.Rotating()); n < tn.Shop.Slots {
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("the shop has %d slots but only %d items can rotate through them; the shop will show %d", tn.Shop.Slots, n, n))
	}
}

// checkEvents verifies that every seasonal event references live catalog items and valid non-empty sets.
func checkEvents(tn *tuning.Tuning, cat *catalog.Catalog, rep *Report) {
	setLive := map[string]int{}
	for _, it := range cat.Items() {
		if it.Status == catalog.Live && it.Set != "" {
			setLive[it.Set]++
		}
	}
	for _, ev := range tn.Events {
		for _, sid := range ev.ClaimSets {
			if setLive[sid] == 0 {
				rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: event %q claim_set %q has no live items in catalog.json", ev.ID, sid))
			}
		}
		for _, si := range ev.Shop {
			it, ok := cat.Get(si.Item)
			switch {
			case !ok:
				rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: event %q shop has %q, which is not in catalog.json", ev.ID, si.Item))
			case it.Status != catalog.Live:
				rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: event %q shop has %q, which is %s in catalog.json", ev.ID, si.Item, it.Status))
			case it.Kind != catalog.Floor && it.Kind != catalog.Wall && it.Kind != catalog.Furniture && it.Kind != catalog.WallDecor:
				rep.Errors = append(rep.Errors, fmt.Sprintf("tuning.json: event %q shop item %q (%s) is not a housing item", ev.ID, si.Item, it.Kind))
			case (it.Kind == catalog.Floor || it.Kind == catalog.Wall) && si.Limit > 1:
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("tuning.json: event %q style %q has limit %d (1 is enough for styles)", ev.ID, si.Item, si.Limit))
			}
		}
	}
}

// checkGacha compares the gacha's numbers with the catalog: the pull ticket must exist, and both rarities need something to give.
func checkGacha(cat *catalog.Catalog, rep *Report) {
	tok, ok := cat.Get(catalog.PullToken)
	switch {
	case !ok:
		rep.Errors = append(rep.Errors, fmt.Sprintf("catalog.json: the pull ticket %q is missing; the gacha needs it", catalog.PullToken))
	case tok.Kind != catalog.Token:
		rep.Errors = append(rep.Errors, fmt.Sprintf("catalog.json: %q is a %s, not a token", catalog.PullToken, tok.Kind))
	case tok.Status != catalog.Live:
		rep.Errors = append(rep.Errors, fmt.Sprintf("catalog.json: the pull ticket %q is %s; it must be live", catalog.PullToken, tok.Status))
	}
	count := map[catalog.Rarity]int{}
	for _, it := range cat.GachaPool() {
		count[it.Rarity]++
	}
	for _, r := range []catalog.Rarity{catalog.Common, catalog.Rare} {
		if count[r] == 0 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("catalog.json: the gacha has no live %s item, so some pulls would have nothing to give", r))
		}
	}
	for _, k := range []catalog.Kind{catalog.Food, catalog.Token} {
		for _, it := range cat.Live(k) {
			if it.HasSource(catalog.Gacha) {
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s: a %s that lists \"gacha\" as a source, but the gacha never gives that kind", it.ID, k))
			}
		}
	}
}

// crossCheck compares the pictures with the catalog.
func crossCheck(lib *room.Library, cat *catalog.Catalog, opt Options, rep *Report) {
	hasPicture := map[string]bool{}

	// 1. Every picture belongs to a catalog item of the right kind, and fits it.
	lib.EachFile(func(folder, file, id string, img *image.NRGBA) {
		hasPicture[id] = true
		path := folder + "/" + file
		// (A picture in the wrong folder cannot get here: Load already refuses an ID whose start does not match its folder, and the catalog ties each ID start to one kind.)
		it, ok := cat.Get(id)
		if !ok {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s: there is no catalog entry with ID %q", path, id))
			return
		}
		if it.Kind == catalog.Furniture {
			if want := room.SpriteWidth(it.Footprint.W, it.Footprint.D); img.Bounds().Dx() != want {
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s: a %dx%d item needs a picture %d pixels wide, this one is %d", path, it.Footprint.W, it.Footprint.D, want, img.Bounds().Dx()))
			}
		}
		if it.Kind == catalog.WallDecor {
			if w, h := room.DecorSize(it.Footprint.W, it.Footprint.D); img.Bounds().Dx() != w || img.Bounds().Dy() != h {
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s: a decoration of %d columns by %d rows needs a picture %dx%d, this one is %dx%d", path, it.Footprint.W, it.Footprint.D, w, h, img.Bounds().Dx(), img.Bounds().Dy()))
			}
		}
		rep.Errors = append(rep.Errors, paletteProblems(path, img, lib.Palette())...)
	})

	// 2. Every catalog item has a picture, or is allowed not to have one yet.
	for _, it := range cat.Items() {
		if hasPicture[it.ID] || catalog.Folder(it.Kind) == "" {
			continue // (a kind with no pictures, such as food, has nothing to check)
		}
		line := fmt.Sprintf("%s: no picture yet in %s/", it.ID, catalog.Folder(it.Kind))
		switch {
		case it.Status == catalog.Draft:
			// still being made; nothing to say
		case it.Kind == catalog.Galih || it.Kind == catalog.Floor || it.Kind == catalog.Wall:
			// a Galih, floor or wall cannot be drawn without its picture
			rep.Errors = append(rep.Errors, line+" (a "+string(it.Kind)+" cannot be shown without it)")
		case opt.Launch && it.Status == catalog.Live:
			rep.Errors = append(rep.Errors, line+" (not allowed at launch)")
		default:
			rep.Warnings = append(rep.Warnings, line+"; a placeholder is drawn until it exists")
		}
	}

	// 3. The Galih should be about equally strong in total (the plan says no variant is strictly best).
	var lo, hi *catalog.Item
	for _, it := range cat.Live(catalog.Galih) {
		it := it
		if lo == nil || it.BaseStats.Total() < lo.BaseStats.Total() {
			lo = &it
		}
		if hi == nil || it.BaseStats.Total() > hi.BaseStats.Total() {
			hi = &it
		}
	}
	if lo != nil && hi.BaseStats.Total()-lo.BaseStats.Total() > 2 {
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("base stats: %s totals %d but %s totals %d; the plan wants about the same total for every variant", lo.ID, lo.BaseStats.Total(), hi.ID, hi.BaseStats.Total()))
	}

	slices.Sort(rep.Errors)
	slices.Sort(rep.Warnings)
}

// paletteProblems reports pixels whose color is not in the palette. Three are listed per picture, and a count says how many more there are.
func paletteProblems(name string, img *image.NRGBA, pal *room.Palette) []string {
	var out []string
	bad := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			if c.A == 0 || pal.Has(c) {
				continue
			}
			bad++
			if bad <= 3 {
				out = append(out, fmt.Sprintf("%s: pixel (%d,%d) is #%02x%02x%02x, which is not in the palette", name, x-b.Min.X, y-b.Min.Y, c.R, c.G, c.B))
			}
		}
	}
	if bad > 3 {
		out = append(out, fmt.Sprintf("%s: %d pixels in all are not in the palette", name, bad))
	}
	return out
}

// flatten turns a joined error into one line per problem.
func flatten(err error) []string {
	if err == nil {
		return nil
	}
	var multi interface{ Unwrap() []error }
	if errors.As(err, &multi) {
		var out []string
		for _, e := range multi.Unwrap() {
			out = append(out, flatten(e)...)
		}
		return out
	}
	if inner := errors.Unwrap(err); inner != nil && strings.HasPrefix(err.Error(), "room assets: ") {
		return flatten(inner)
	}
	return []string{err.Error()}
}
