package discord

import (
	"errors"
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

// addGacha registers /gacha: look at the machine, pull, craft tickets. Real actions and info are shown publicly in the game channel; refusals stay private.
func (r *Router) addGacha() {
	sub := func(name, description string, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: description, Options: options}
	}
	minCount := 1.0
	r.add(&discordgo.ApplicationCommand{
		Name:        "gacha",
		Description: msg.GachaDescription,
		Options: []*discordgo.ApplicationCommandOption{
			sub("info", msg.GachaInfoDescription),
			sub("pull", msg.GachaPullDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "pay", Description: msg.GachaPayOption,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: msg.GachaPayCoins, Value: game.PayCoins},
						{Name: msg.GachaPayTicket, Value: game.PayTicket},
					}}),
			sub("craft", msg.GachaCraftDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "count", Description: msg.GachaCraftOption, MinValue: &minCount, MaxValue: float64(game.MaxCraft)}),
		},
	}, r.handleGacha)
}

// handleGacha is every /gacha command. Each first checks that it was used in the game channel.
func (r *Router) handleGacha(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	if ok, err := r.inGameChannel(s, i); !ok {
		return err
	}
	opts := i.ApplicationCommandData().Options
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	if len(opts) == 0 {
		return replyPrivate(s, i, msg.CommandFailed)
	}
	switch opts[0].Name {
	case "info":
		v, err := r.deps.Game.Gacha(user)
		if err != nil {
			return gachaFailure(s, i, user, "info", err)
		}
		embed, files := r.gachaInfoEmbed(i, v)
		return replyEmbed(s, i, embed, false, files, nil)
	case "pull":
		res, err := r.deps.Game.Pull(user, optValue(opts[0].Options, "pay"))
		if err != nil {
			return gachaFailure(s, i, user, "pull", err)
		}
		embed, files := r.gachaPullEmbed(i, res)
		return replyEmbed(s, i, embed, false, files, nil)
	case "craft":
		count := 1
		for _, o := range opts[0].Options {
			if o.Name == "count" {
				count = intOption(o)
			}
		}
		res, err := r.deps.Game.Craft(user, count)
		if err != nil {
			return gachaFailure(s, i, user, "craft", err)
		}
		embed, files := r.gachaCraftEmbed(i, res)
		return replyEmbed(s, i, embed, false, files, nil)
	}
	return replyPrivate(s, i, msg.CommandFailed)
}

// gachaFailure answers a refused command with a private error embed. Only a real fault (a damaged or unsaveable record, an empty machine) comes back as an error to log.
func gachaFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, err error) error {
	text := map[error]string{
		game.ErrOfferPending:       msg.GachaOfferPending,
		game.ErrNoTicket:           msg.GachaNoTicket,
		game.ErrNotEnoughCoins:     msg.GachaNotEnoughCoins,
		game.ErrNotEnoughFragments: msg.GachaNotEnoughFrags,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
				Author:      embedAuthor(i, msg.GachaErrorHeader),
				Description: t,
				Color:       colorError,
			})
		}
	}
	if errors.Is(err, game.ErrEmptyPool) {
		if rerr := replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
			Author:      embedAuthor(i, msg.GachaErrorHeader),
			Description: msg.GachaEmpty,
			Color:       colorError,
		}); rerr != nil {
			return rerr
		}
		return err // the data is at fault: let it be logged
	}
	return galihFailure(s, i, user, "gacha "+what, 0, err)
}

// gachaText copies the game's gacha window into the text's own values.
func gachaText(v game.GachaView) msg.GachaShown {
	out := msg.GachaShown{
		PullCost: v.PullCost, Coins: v.Coins, Tickets: v.Tickets, Fragments: v.Fragments, CraftCost: v.CraftCost,
		RarePercent: v.RarePercent, RareGalihPercent: v.RareGalihPercent, PityAfter: v.PityAfter, UntilRare: v.UntilRare, Pulls: v.Pulls,
		DupCommon: v.DuplicateFragments["common"], DupRare: v.DuplicateFragments["rare"], Offer: v.Offer,
	}
	for _, st := range v.RareSteps {
		out.RareSteps = append(out.RareSteps, msg.GachaRateStep{From: st.From, To: st.To, Percent: st.Percent})
	}
	for _, e := range v.Pool {
		line := msg.GachaPoolLine{Name: e.Name, Have: e.Have}
		if e.Rarity == catalog.Rare {
			out.Rare = append(out.Rare, line)
		} else {
			out.Common = append(out.Common, line)
		}
	}
	return out
}

// pullText copies the result of a pull into the text's own values.
func pullText(r game.PullResult) msg.PullShown {
	return msg.PullShown{
		Name: r.Name, Rare: r.Rarity == catalog.Rare, Outcome: string(r.Outcome), Slot: r.Slot, Fragments: r.Fragments, FragmentsTotal: r.Total,
		Forced: r.Forced, Ticket: r.Ticket, Spent: r.Spent, Coins: r.Coins, Tickets: r.Tickets, UntilRare: r.UntilRare, Pulls: r.Pulls,
	}
}

// gachaInfoEmbed builds the private /gacha info embed with wallet, pity, pool lists and the pull ticket thumbnail.
func (r *Router) gachaInfoEmbed(i *discordgo.InteractionCreate, v game.GachaView) (*discordgo.MessageEmbed, []embedFile) {
	shown := gachaText(v)
	color := colorGacha
	if v.Offer != "" {
		color = colorWarn
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GachaInfoHeader),
		Description: msg.GachaInfoDesc(shown),
		Color:       color,
		Fields: []*discordgo.MessageEmbedField{
			{Name: msg.GachaFieldCoins, Value: fmt.Sprintf("%d", v.Coins), Inline: true},
			{Name: msg.GachaFieldTickets, Value: fmt.Sprintf("%d", v.Tickets), Inline: true},
			{Name: msg.GachaFieldFrags, Value: fmt.Sprintf("%d", v.Fragments), Inline: true},
			{Name: msg.GachaFieldPity, Value: msg.GachaPityText(v.UntilRare), Inline: true},
			{Name: msg.GachaFieldRare, Value: msg.GachaPoolField(shown.Rare)},
			{Name: msg.GachaFieldCommon, Value: msg.GachaPoolField(shown.Common)},
		},
		Footer: &discordgo.MessageEmbedFooter{Text: msg.GachaInfoFooter(v.Pulls)},
	}
	if s := msg.RoomSettled(collectedText(v.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, v.Unlocked)
	var files []embedFile
	if r.deps.Game != nil {
		if f, ok := attachThumb(embed, "token.png", r.deps.Game.ItemPreview(catalog.PullToken)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

// gachaPullEmbed builds the public showcase embed for /gacha pull with rarity accent color and the pulled item's preview image.
func (r *Router) gachaPullEmbed(i *discordgo.InteractionCreate, res game.PullResult) (*discordgo.MessageEmbed, []embedFile) {
	shown := pullText(res)
	rare := res.Rarity == catalog.Rare
	color := colorGacha
	if rare {
		color = colorRare
	}
	fields := []*discordgo.MessageEmbedField{
		{Name: msg.GachaFieldKind, Value: msg.ShopKindLabel(string(res.Kind)), Inline: true},
		{Name: msg.GachaFieldRarity, Value: msg.GachaPullRarityText(rare, res.Forced), Inline: true},
		{Name: msg.GachaFieldPaid, Value: msg.GachaPullPaidText(shown), Inline: true},
		{Name: msg.GachaFieldPity, Value: msg.GachaPityText(res.UntilRare), Inline: true},
	}
	if res.Set != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.SetFieldBadge, Value: res.Set, Inline: true})
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GachaPullHeader),
		Title:       msg.GachaPullTitle(res.Name, rare),
		Description: msg.GachaPullOutcomeDesc(shown),
		Color:       color,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.GachaPullFooter(res.Pulls, res.Outcome == game.OutcomeOffer)},
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil {
		if f, ok := attachImage(embed, "item.png", r.deps.Game.ItemPreview(res.Item)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

// gachaCraftEmbed builds the private embed for /gacha craft with the pull ticket thumbnail.
func (r *Router) gachaCraftEmbed(i *discordgo.InteractionCreate, res game.CraftResult) (*discordgo.MessageEmbed, []embedFile) {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GachaCraftHeader),
		Description: msg.GachaCrafted(res.Count, res.Spent, res.Fragments, res.Tickets, nil),
		Color:       colorGacha,
		Fields: []*discordgo.MessageEmbedField{
			{Name: msg.GachaFieldTickets, Value: fmt.Sprintf("%d", res.Tickets), Inline: true},
			{Name: msg.GachaFieldFragLeft, Value: fmt.Sprintf("%d", res.Fragments), Inline: true},
		},
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil {
		if f, ok := attachThumb(embed, "token.png", r.deps.Game.ItemPreview(catalog.PullToken)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}
