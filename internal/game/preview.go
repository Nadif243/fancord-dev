package game

import (
	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/room"
)

// previewSpec turns a catalog item into the room package's preview description.
func previewSpec(it catalog.Item) room.PreviewSpec {
	sp := room.PreviewSpec{
		Kind:    room.PreviewKind(it.Kind),
		ID:      it.ID,
		Rare:    it.Rarity == catalog.Rare,
		Special: it.Rarity == catalog.Special,
	}
	if it.Footprint != nil {
		sp.W, sp.D = it.Footprint.W, it.Footprint.D
	}
	return sp
}

// ItemPreview draws one catalog item as a crisp PNG for a Discord embed.
// It returns nil when the item is unknown or cannot be drawn, logging the fault so a missing preview never stops a command from answering.
func (s *Service) ItemPreview(id string) []byte {
	if s.paint == nil {
		return nil
	}
	it, ok := s.cat.Get(id)
	if !ok {
		return nil
	}
	png, err := s.paint.RenderPreview(previewSpec(it))
	if err != nil {
		s.log.Error("could not draw an item preview", "item", id, "err", err)
		return nil
	}
	return png
}

// ShopShelf draws today's shop items (rotating stock followed by always-available foods) as one composite shelf PNG.
// Slots are numbered from 1 in display order; sold-out or already-owned styles are dimmed.
// It returns nil when the shop has no items or the shelf cannot be drawn.
func (s *Service) ShopShelf(v ShopView) []byte {
	entries := make([]ShopEntry, 0, len(v.Rotating)+len(v.Always))
	entries = append(entries, v.Rotating...)
	entries = append(entries, v.Always...)
	return s.renderEntryShelf(entries, "day", v.Day)
}

func (s *Service) renderEntryShelf(entries []ShopEntry, logKey, logVal string) []byte {
	if s.paint == nil || len(entries) == 0 {
		return nil
	}
	specs := make([]room.PreviewSpec, 0, len(entries))
	for n, e := range entries {
		it, ok := s.cat.Get(e.ID)
		if !ok {
			continue
		}
		sp := previewSpec(it)
		sp.Number = n + 1
		sp.Sold = e.Left == 0
		specs = append(specs, sp)
	}
	if len(specs) == 0 {
		return nil
	}
	png, err := s.paint.RenderShelf(specs)
	if err != nil {
		s.log.Error("could not draw shelf", logKey, logVal, "err", err)
		return nil
	}
	return png
}
