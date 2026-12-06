package discord

import (
	"errors"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

// handleGalihOffer is /galih offer, swap, scrap, extract and apply: what to do with a Galih won while the team was full, and how trained points are moved.
// Every answer is private: these are decisions about the player's own team.
func (r *Router) handleGalihOffer(s *discordgo.Session, i *discordgo.InteractionCreate, name string, opts []*discordgo.ApplicationCommandInteractionDataOption) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	slot := 0 // 0 means "not given"; the slots the player types count from 1
	item := 0
	confirm := false
	for _, o := range opts {
		switch o.Name {
		case "galih":
			slot = intOption(o)
		case "item":
			item = intOption(o)
		case "confirm":
			confirm, _ = o.Value.(bool)
		}
	}
	fail := func(err error) error { return offerFailure(s, i, user, name, slot, err) }
	switch name {
	case "offer":
		v, err := r.deps.Game.Offer(user)
		if err != nil {
			return fail(err)
		}
		return replyPrivate(s, i, msg.GalihOffer(offerText(v), collectedText(v.Settled)))
	case "swap":
		if slot < 1 {
			return replyPrivate(s, i, msg.GalihBadInput)
		}
		res, err := r.deps.Game.Swap(user, slot-1, confirm)
		if err != nil {
			return fail(err)
		}
		if res.NeedsConfirm {
			return replyPrivate(s, i, msg.GalihSwapAsk(swapText(res), collectedText(res.Settled)))
		}
		return replyPrivate(s, i, msg.GalihSwapped(swapText(res), collectedText(res.Settled)))
	case "scrap":
		res, err := r.deps.Game.Scrap(user)
		if err != nil {
			return fail(err)
		}
		return replyPrivate(s, i, msg.GalihScrapped(res.Name, res.Fragments, res.Total, collectedText(res.Settled)))
	case "extract":
		if slot < 1 {
			return replyPrivate(s, i, msg.GalihBadInput)
		}
		res, err := r.deps.Game.Extract(user, slot-1, confirm)
		if err != nil {
			return fail(err)
		}
		if res.NeedsConfirm {
			return replyPrivate(s, i, msg.GalihExtractAsk(extractText(res), collectedText(res.Settled)))
		}
		return replyPrivate(s, i, msg.GalihExtracted(extractText(res), collectedText(res.Settled)))
	case "apply":
		if slot == 0 {
			slot = 1 // the Galih defaults to the first one, as in /galih train
		}
		if item < 1 || slot < 1 {
			return replyPrivate(s, i, msg.GalihBadInput)
		}
		res, err := r.deps.Game.Apply(user, item, slot-1)
		if err != nil {
			return fail(err)
		}
		return replyPrivate(s, i, msg.GalihApplied(applyText(res), collectedText(res.Settled)))
	}
	return replyPrivate(s, i, msg.CommandFailed)
}

// offerFailure answers a refused command with its own private sentence; only a real fault comes back as an error to log.
func offerFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, slot int, err error) error {
	text := map[error]string{
		game.ErrNoOffer:          msg.OfferNone,
		game.ErrNothingToExtract: msg.ExtractNothing,
		game.ErrTrainingBusy:     msg.ExtractBusy,
		game.ErrTooManyExtracts:  msg.ExtractTooMany,
		game.ErrNotEnoughCoins:   msg.ExtractNotEnoughCoins,
		game.ErrNoSuchExtract:    msg.ExtractNoItem,
		game.ErrNoRoomForStats:   msg.ExtractNoRoom,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyPrivate(s, i, t)
		}
	}
	return galihFailure(s, i, user, "galih "+what, slot, err)
}

// ---- from the game's values to the texts' values ----

// statParts lists a Galih's four stats with their points, in the usual order.
func statParts(st catalog.Stats) []msg.StatPart {
	out := make([]msg.StatPart, 0, len(catalog.StatNames))
	for _, name := range catalog.StatNames {
		v, _ := st.Get(name)
		out = append(out, msg.StatPart{Label: msg.StatLabel(name), Points: v})
	}
	return out
}

func slotText(o game.OfferSlot) msg.OfferSlotShown {
	out := msg.OfferSlotShown{Slot: o.Slot, Name: o.Name, Trained: statParts(o.Trained), BondLevel: o.BondLevel}
	if o.Training != "" {
		out.Training = msg.StatLabel(o.Training)
	}
	return out
}

func offerText(v game.OfferView) msg.OfferShown {
	out := msg.OfferShown{Name: v.Name, Rare: v.Rarity == catalog.Rare, Base: statParts(v.Base), Fragments: v.Fragments, Price: v.Price}
	for _, o := range v.Slots {
		out.Slots = append(out.Slots, slotText(o))
	}
	return out
}

func swapText(r game.SwapResult) msg.SwapShown {
	return msg.SwapShown{In: r.In, Out: r.Out, Slot: r.Slot, Lost: slotText(r.Lost), Price: r.Price}
}

func extractText(r game.ExtractResult) msg.ExtractShown {
	return msg.ExtractShown{Name: r.Name, Slot: r.Slot, Stats: statParts(r.Stats), Price: r.Price, Index: r.Index, Coins: r.Coins}
}

func applyText(r game.ApplyResult) msg.ApplyShown {
	return msg.ApplyShown{Item: r.Item, Name: r.Name, Moved: statParts(r.Moved), Left: statParts(r.Left), UsedUp: r.UsedUp, Trained: statParts(r.Trained), Cap: r.Cap}
}
