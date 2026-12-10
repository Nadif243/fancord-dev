package discord

import (
	"errors"
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

// handleGalihOffer is /galih offer, swap, scrap, extract and apply: what to do with a Galih won while the team was full, and how trained points are moved.
// Gameplay answers are shown publicly in the game channel (with interactive buttons locked to the player who ran the command); refusals stay private.
func (r *Router) handleGalihOffer(s *discordgo.Session, i *discordgo.InteractionCreate, name string, opts []*discordgo.ApplicationCommandInteractionDataOption) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	slot := 0 // 0 means "not given"; the slots the player types count from 1
	item := 0
	for _, o := range opts {
		switch o.Name {
		case "galih":
			slot = intOption(o)
		case "item":
			item = intOption(o)
		}
	}
	fail := func(err error) error { return offerFailure(s, i, user, name, slot, err) }
	switch name {
	case "offer":
		v, err := r.deps.Game.Offer(user)
		if err != nil {
			return fail(err)
		}
		embed, files := r.offerViewEmbed(i, v)
		return replyEmbed(s, i, embed, false, files, offerViewButtons(user, v))
	case "swap":
		if slot < 1 {
			return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihBadInput))
		}
		res, err := r.deps.Game.Swap(user, slot-1, false)
		if err != nil {
			return fail(err)
		}
		if res.NeedsConfirm {
			embed, files := r.swapAskEmbed(i, res)
			return replyEmbed(s, i, embed, false, files, swapConfirmButtons(user, res.Slot))
		}
		embed, files := r.swapDoneEmbed(i, res)
		return replyEmbed(s, i, embed, false, files, nil)
	case "scrap":
		res, err := r.deps.Game.Scrap(user)
		if err != nil {
			return fail(err)
		}
		embed, files := r.scrapDoneEmbed(i, res)
		return replyEmbed(s, i, embed, false, files, nil)
	case "extract":
		if slot < 1 {
			return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihBadInput))
		}
		res, err := r.deps.Game.Extract(user, slot-1, false)
		if err != nil {
			return fail(err)
		}
		if res.NeedsConfirm {
			embed, files := r.extractAskEmbed(i, res)
			return replyEmbed(s, i, embed, false, files, extractConfirmButtons(user, res.Slot, res.Price))
		}
		embed, files := r.extractDoneEmbed(i, res)
		return replyEmbed(s, i, embed, false, files, nil)
	case "apply":
		if slot == 0 {
			slot = 1 // the Galih defaults to the first one, as in /galih train
		}
		if item < 1 || slot < 1 {
			return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihBadInput))
		}
		res, err := r.deps.Game.Apply(user, item, slot-1)
		if err != nil {
			return fail(err)
		}
		embed, files := r.applyDoneEmbed(i, res)
		return replyEmbed(s, i, embed, false, files, nil)
	}
	return replyPrivate(s, i, msg.CommandFailed)
}

// offerFailure answers a refused command with a private error embed; only a real fault comes back as an error to log.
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
			return replyEmbedPrivate(s, i, galihErrorEmbed(i, t))
		}
	}
	return galihFailure(s, i, user, "galih "+what, slot, err)
}

// ---- embed builders ----

func (r *Router) offerViewEmbed(i *discordgo.InteractionCreate, v game.OfferView) (*discordgo.MessageEmbed, []embedFile) {
	o := offerText(v)
	color := colorWarn
	if o.Rare {
		color = colorRare
	}
	embed := &discordgo.MessageEmbed{
		Author: embedAuthor(i, msg.OfferEmbedHeader),
		Title:  msg.OfferTitle(o.Name, o.Rare),
		Color:  color,
		Fields: []*discordgo.MessageEmbedField{
			{Name: msg.OfferFieldBaseStats, Value: msg.OfferValueList(o.Base), Inline: true},
			{Name: msg.OfferFieldScrapValue, Value: msg.OfferScrapValue(o.Fragments), Inline: true},
			{Name: msg.OfferFieldTeam, Value: msg.OfferTeamField(o.Slots)},
		},
		Footer: &discordgo.MessageEmbedFooter{Text: msg.OfferFooter(o.Price)},
	}
	if s := msg.RoomSettled(collectedText(v.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, v.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && v.Variant != "" {
		if f, ok := attachImage(embed, "galih.png", r.deps.Game.ItemPreview(v.Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) swapAskEmbed(i *discordgo.InteractionCreate, res game.SwapResult) (*discordgo.MessageEmbed, []embedFile) {
	sw := swapText(res)
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.SwapAskHeader),
		Description: msg.GalihSwapAskEmbedDesc(sw),
		Color:       colorWarn,
		Fields: []*discordgo.MessageEmbedField{
			{Name: msg.OfferFieldLost, Value: sw.Lost.LostSummary()},
		},
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && res.Variant != "" {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) swapDoneEmbed(i *discordgo.InteractionCreate, res game.SwapResult) (*discordgo.MessageEmbed, []embedFile) {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.SwapDoneHeader),
		Description: msg.GalihSwapped(swapText(res), nil),
		Color:       colorGalih,
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && res.Variant != "" {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) scrapDoneEmbed(i *discordgo.InteractionCreate, res game.ScrapResult) (*discordgo.MessageEmbed, []embedFile) {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.ScrapDoneHeader),
		Description: msg.GalihScrapped(res.Name, res.Fragments, res.Total, nil),
		Color:       colorGalih,
		Fields: []*discordgo.MessageEmbedField{
			{Name: msg.OfferFieldFragsGained, Value: fmt.Sprintf("+%d", res.Fragments), Inline: true},
			{Name: msg.OfferFieldFragsTotal, Value: fmt.Sprintf("%d", res.Total), Inline: true},
		},
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && res.Variant != "" {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) extractAskEmbed(i *discordgo.InteractionCreate, res game.ExtractResult) (*discordgo.MessageEmbed, []embedFile) {
	ex := extractText(res)
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.ExtractAskHeader),
		Description: msg.GalihExtractAskEmbedDesc(ex),
		Color:       colorWarn,
		Fields: []*discordgo.MessageEmbedField{
			{Name: msg.OfferFieldExtractStats, Value: msg.OfferPlusList(ex.Stats), Inline: true},
			{Name: msg.OfferFieldExtractPrice, Value: fmt.Sprintf("%d koin", ex.Price), Inline: true},
		},
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && res.Variant != "" {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) extractDoneEmbed(i *discordgo.InteractionCreate, res game.ExtractResult) (*discordgo.MessageEmbed, []embedFile) {
	ex := extractText(res)
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.ExtractDoneHeader),
		Description: msg.GalihExtracted(ex, nil),
		Color:       colorGalih,
		Fields: []*discordgo.MessageEmbedField{
			{Name: msg.OfferFieldExtractItem, Value: fmt.Sprintf("#%d (%s)", ex.Index, msg.OfferPlusList(ex.Stats)), Inline: true},
			{Name: msg.OfferFieldCoinsLeft, Value: fmt.Sprintf("%d koin", ex.Coins), Inline: true},
		},
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && res.Variant != "" {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) applyDoneEmbed(i *discordgo.InteractionCreate, res game.ApplyResult) (*discordgo.MessageEmbed, []embedFile) {
	ap := applyText(res)
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.ApplyDoneHeader),
		Description: msg.GalihApplied(ap, nil),
		Color:       colorGalih,
		Fields: []*discordgo.MessageEmbedField{
			{Name: msg.OfferFieldAppliedMoved, Value: msg.OfferPlusList(ap.Moved), Inline: true},
			{Name: msg.OfferFieldAppliedStatus, Value: msg.GalihApplyStatusText(ap), Inline: true},
			{Name: msg.OfferFieldAppliedCap, Value: fmt.Sprintf("+%d", ap.Cap), Inline: true},
		},
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && res.Variant != "" {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

// ---- interactive buttons ----

func offerViewButtons(owner string, v game.OfferView) []discordgo.MessageComponent {
	var row discordgo.ActionsRow
	for _, sl := range v.Slots {
		row.Components = append(row.Components, discordgo.Button{
			Label:    msg.OfferButtonSwapLabel(sl.Slot + 1),
			Style:    discordgo.PrimaryButton,
			CustomID: game.OfferSwapButtonID(owner, sl.Slot),
		})
	}
	row.Components = append(row.Components, discordgo.Button{
		Label:    msg.OfferButtonScrapLabel(v.Fragments),
		Style:    discordgo.SecondaryButton,
		CustomID: game.OfferScrapButtonID(owner),
	})
	return []discordgo.MessageComponent{row}
}

func swapConfirmButtons(owner string, slot int) []discordgo.MessageComponent {
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{Label: msg.OfferButtonConfirmSwap, Style: discordgo.DangerButton, CustomID: game.ConfirmSwapID(owner, slot)},
				discordgo.Button{Label: msg.OfferButtonCancel, Style: discordgo.SecondaryButton, CustomID: game.CancelOfferButtonID(owner)},
			},
		},
	}
}

func extractConfirmButtons(owner string, slot, price int) []discordgo.MessageComponent {
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{Label: msg.OfferButtonConfirmExtractLabel(price), Style: discordgo.DangerButton, CustomID: game.ConfirmExtractID(owner, slot)},
				discordgo.Button{Label: msg.OfferButtonCancel, Style: discordgo.SecondaryButton, CustomID: game.CancelOfferButtonID(owner)},
			},
		},
	}
}

// onOfferButton handles the interactive buttons under /galih offer, /galih swap, and /galih extract.
// Only the player who opened the prompt may click its buttons; anyone else gets a private notice.
func (r *Router) onOfferButton(s *discordgo.Session, i *discordgo.InteractionCreate, b game.OfferButton) {
	log := r.log.With("button", "offer", "kind", b.Kind, "slot", b.Slot)
	defer recoverButton(s, i, log, msg.CommandFailed)
	if r.deps.Game == nil {
		_ = replyPrivate(s, i, msg.CommandFailed)
		return
	}
	if ok, err := r.inGameChannel(s, i); !ok {
		if err != nil {
			log.Error("could not answer", "err", err)
		}
		return
	}
	user, ok := galihUser(s, i)
	if !ok {
		return
	}
	if user != b.Owner {
		_ = replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihNotYourMenu))
		return
	}
	clearRows := []discordgo.MessageComponent{}

	switch b.Kind {
	case game.ButtonCancel:
		embed := &discordgo.MessageEmbed{
			Author:      embedAuthor(i, msg.OfferCancelledHeader),
			Description: msg.OfferCancelledText,
			Color:       colorGalih,
		}
		if err := updateEmbed(s, i, embed, nil, clearRows); err != nil {
			log.Error("could not update cancelled message", "err", err)
		}

	case game.ButtonOfferSwap:
		res, err := r.deps.Game.Swap(user, b.Slot, false)
		if err != nil {
			if e := offerFailure(s, i, user, "swap", b.Slot+1, err); e != nil {
				log.Error("could not swap galih", "err", e)
			}
			return
		}
		if res.NeedsConfirm {
			embed, files := r.swapAskEmbed(i, res)
			if err := updateEmbed(s, i, embed, files, swapConfirmButtons(user, res.Slot)); err != nil {
				log.Error("could not update swap confirm", "err", err)
			}
			return
		}
		embed, files := r.swapDoneEmbed(i, res)
		if err := updateEmbed(s, i, embed, files, clearRows); err != nil {
			log.Error("could not update swap done", "err", err)
		}

	case game.ButtonOfferScrap:
		res, err := r.deps.Game.Scrap(user)
		if err != nil {
			if e := offerFailure(s, i, user, "scrap", 0, err); e != nil {
				log.Error("could not scrap galih", "err", e)
			}
			return
		}
		embed, files := r.scrapDoneEmbed(i, res)
		if err := updateEmbed(s, i, embed, files, clearRows); err != nil {
			log.Error("could not update scrap done", "err", err)
		}

	case game.ButtonConfirmSwap:
		res, err := r.deps.Game.Swap(user, b.Slot, true)
		if err != nil {
			if e := offerFailure(s, i, user, "swap", b.Slot+1, err); e != nil {
				log.Error("could not confirm swap", "err", e)
			}
			return
		}
		embed, files := r.swapDoneEmbed(i, res)
		if err := updateEmbed(s, i, embed, files, clearRows); err != nil {
			log.Error("could not update swap confirmed", "err", err)
		}

	case game.ButtonConfirmExtract:
		res, err := r.deps.Game.Extract(user, b.Slot, true)
		if err != nil {
			if e := offerFailure(s, i, user, "extract", b.Slot+1, err); e != nil {
				log.Error("could not confirm extract", "err", e)
			}
			return
		}
		embed, files := r.extractDoneEmbed(i, res)
		if err := updateEmbed(s, i, embed, files, clearRows); err != nil {
			log.Error("could not update extract confirmed", "err", err)
		}
	}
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
