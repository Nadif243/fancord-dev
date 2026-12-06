package discord

import (
	"errors"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

// addGacha registers /gacha: look at the machine, pull, craft tickets. A pull is shown to everybody in the game channel (it is the fun part to watch);
// looking and crafting are private.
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
		return replyPrivate(s, i, msg.GachaInfo(gachaText(v), collectedText(v.Settled)))
	case "pull":
		res, err := r.deps.Game.Pull(user, optValue(opts[0].Options, "pay"))
		if err != nil {
			return gachaFailure(s, i, user, "pull", err)
		}
		return reply(s, i, msg.GachaPulled(pullText(res), collectedText(res.Settled)))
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
		return replyPrivate(s, i, msg.GachaCrafted(res.Count, res.Spent, res.Fragments, res.Tickets, collectedText(res.Settled)))
	}
	return replyPrivate(s, i, msg.CommandFailed)
}

// gachaFailure answers a refused command with its own private sentence. Only a real fault (a damaged or unsaveable record, an empty machine) comes back as an error to log.
func gachaFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, err error) error {
	text := map[error]string{
		game.ErrOfferPending:       msg.GachaOfferPending,
		game.ErrNoTicket:           msg.GachaNoTicket,
		game.ErrNotEnoughCoins:     msg.GachaNotEnoughCoins,
		game.ErrNotEnoughFragments: msg.GachaNotEnoughFrags,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyPrivate(s, i, t)
		}
	}
	if errors.Is(err, game.ErrEmptyPool) {
		if rerr := replyPrivate(s, i, msg.GachaEmpty); rerr != nil {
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
		RarePercent: v.RarePercent, PityAfter: v.PityAfter, UntilRare: v.UntilRare, Pulls: v.Pulls,
		DupCommon: v.DuplicateFragments["common"], DupRare: v.DuplicateFragments["rare"], Offer: v.Offer,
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
		Forced: r.Forced, Ticket: r.Ticket, Spent: r.Spent, Coins: r.Coins, Tickets: r.Tickets, UntilRare: r.UntilRare,
	}
}
