package discord

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

// addShop registers /shop: look at today's stock, buy an item, buy the next room. Everything it answers is seen only by the player,
// so browsing and buying never fill the game channel.
func (r *Router) addShop() {
	sub := func(name, description string, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: description, Options: options}
	}
	minCount := 1.0
	r.add(&discordgo.ApplicationCommand{
		Name:        "shop",
		Description: msg.ShopDescription,
		Options: []*discordgo.ApplicationCommandOption{
			sub("view", msg.ShopViewDescription),
			sub("buy", msg.ShopBuyDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "item", Description: msg.ShopItemOption, Required: true, Autocomplete: true},
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "count", Description: msg.ShopCountOption, MinValue: &minCount, MaxValue: float64(game.MaxBuy)}),
			sub("room", msg.ShopRoomDescription),
		},
	}, r.handleShop)
	r.suggest["shop"] = r.shopChoices
}

// handleShop is every /shop command. Each first checks that it was used in the game channel.
func (r *Router) handleShop(s *discordgo.Session, i *discordgo.InteractionCreate) error {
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
	case "view":
		v, err := r.deps.Game.Shop(user)
		if err != nil {
			return shopFailure(s, i, user, "view", err)
		}
		return replyPrivate(s, i, msg.ShopView(shopText(v), collectedText(v.Settled)))
	case "buy":
		count := 1
		for _, o := range opts[0].Options {
			if o.Name == "count" {
				count = intOption(o)
			}
		}
		res, err := r.deps.Game.Buy(user, optValue(opts[0].Options, "item"), count)
		if err != nil {
			return shopFailure(s, i, user, "buy", err)
		}
		return replyPrivate(s, i, msg.ShopBought(res.Name, res.Count, res.Spent, res.Coins, res.Left, collectedText(res.Settled)))
	case "room":
		res, err := r.deps.Game.UnlockRoom(user)
		if err != nil {
			return shopFailure(s, i, user, "room", err)
		}
		text := msg.ShopRoomUnlocked(res.Room, res.Spent, res.Coins, collectedText(res.Settled))
		data := &discordgo.InteractionResponseData{Content: text, AllowedMentions: nobody(), Flags: discordgo.MessageFlagsEphemeral}
		if res.Picture == nil {
			data.Content += "\n" + msg.GalihNoPicture
		} else {
			data.Files = []*discordgo.File{{Name: "room.png", ContentType: "image/png", Reader: bytes.NewReader(res.Picture)}}
		}
		return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource, Data: data})
	}
	return replyPrivate(s, i, msg.CommandFailed)
}

// shopFailure answers a refused purchase with its own private sentence. Only a real fault (a damaged or unsaveable record) comes back as an error to log.
func shopFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, err error) error {
	text := map[error]string{
		game.ErrNotForSale:     msg.ShopNotForSale,
		game.ErrSoldOut:        msg.ShopSoldOut,
		game.ErrNotEnoughCoins: msg.ShopNotEnoughCoins,
		game.ErrAlreadyHave:    msg.ShopAlreadyHave,
		game.ErrNoMoreRooms:    msg.ShopNoMoreRooms,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyPrivate(s, i, t)
		}
	}
	return galihFailure(s, i, user, "shop "+what, 0, err)
}

// shopChoices offers what can be typed into /shop buy: what is for sale and still buyable for this player today.
func (r *Router) shopChoices(i *discordgo.InteractionCreate) []*discordgo.ApplicationCommandOptionChoice {
	user, opts := userKey(i), i.ApplicationCommandData().Options
	if r.deps.Game == nil || user == "" || len(opts) == 0 || opts[0].Name != "buy" {
		return nil
	}
	var typed string
	for _, o := range opts[0].Options {
		if o.Focused && o.Name == "item" {
			typed, _ = o.Value.(string)
		}
	}
	list, err := r.deps.Game.ForSale(user)
	if err != nil {
		return nil // nothing to offer; never break typing
	}
	typed = strings.ToLower(strings.TrimSpace(typed))
	var out []*discordgo.ApplicationCommandOptionChoice
	for _, e := range list {
		if typed != "" && !strings.Contains(strings.ToLower(e.Name), typed) && !strings.Contains(e.ID, typed) {
			continue
		}
		out = append(out, &discordgo.ApplicationCommandOptionChoice{Name: shortChoice(fmt.Sprintf("%s — %d koin", e.Name, e.Price)), Value: e.ID})
		if len(out) == 25 { // Discord allows at most 25 choices
			break
		}
	}
	return out
}

// shopText copies the game's shop into the text's own values.
func shopText(v game.ShopView) msg.ShopShown {
	line := func(e game.ShopEntry) msg.ShopLine {
		return msg.ShopLine{Name: e.Name, Rare: e.Rarity == catalog.Rare, Price: e.Price, Left: e.Left, Owned: e.Owned, IsStyle: e.Kind == catalog.Floor || e.Kind == catalog.Wall}
	}
	out := msg.ShopShown{Coins: v.Coins, RoomHave: v.Room.Have, RoomNext: v.Room.Next, RoomPrice: v.Room.Price}
	for _, e := range v.Rotating {
		out.Rotating = append(out.Rotating, line(e))
	}
	for _, e := range v.Always {
		out.Always = append(out.Always, line(e))
	}
	return out
}
