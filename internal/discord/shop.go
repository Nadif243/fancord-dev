package discord

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// addShop registers /shop: look at today's stock, buy an item, buy the next room.
// Successful views and purchases are shown publicly in the game channel (with interactive menus locked to the player who opened them); refusals stay private.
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
		embed, files := r.shopOverviewEmbed(i, v)
		return replyEmbed(s, i, embed, false, files, shopOverviewComponents(user, v))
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
		embed, files := r.shopBoughtEmbed(i, res)
		return replyEmbed(s, i, embed, false, files, nil)
	case "room":
		res, err := r.deps.Game.UnlockRoom(user)
		if err != nil {
			return shopFailure(s, i, user, "room", err)
		}
		embed, files := shopRoomEmbed(i, res)
		return replyEmbed(s, i, embed, false, files, nil)
	}
	return replyPrivate(s, i, msg.CommandFailed)
}

// shopFailure answers a refused purchase with a private error embed. Only a real fault (a damaged or unsaveable record) comes back as an error to log.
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
			return replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
				Author:      embedAuthor(i, msg.ShopErrorHeader),
				Description: t,
				Color:       colorError,
			})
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

// shopLineOf turns one game.ShopEntry into msg.ShopLine.
func shopLineOf(e game.ShopEntry) msg.ShopLine {
	return msg.ShopLine{
		Name:    e.Name,
		Rare:    e.Rarity == catalog.Rare,
		Price:   e.Price,
		Left:    e.Left,
		Owned:   e.Owned,
		IsStyle: e.Kind == catalog.Floor || e.Kind == catalog.Wall,
	}
}

// shopText copies the game's shop into the text's own values.
func shopText(v game.ShopView) msg.ShopShown {
	out := msg.ShopShown{Coins: v.Coins, RoomHave: v.Room.Have, RoomNext: v.Room.Next, RoomPrice: v.Room.Price}
	for _, e := range v.Rotating {
		out.Rotating = append(out.Rotating, shopLineOf(e))
	}
	for _, e := range v.Always {
		out.Always = append(out.Always, shopLineOf(e))
	}
	return out
}

// shopAllEntries returns today's rotating items followed by always-available items in shelf slot order.
func shopAllEntries(v game.ShopView) []game.ShopEntry {
	out := make([]game.ShopEntry, 0, len(v.Rotating)+len(v.Always))
	out = append(out, v.Rotating...)
	out = append(out, v.Always...)
	return out
}

// shopOverviewEmbed builds the main /shop view embed with the composite daily shelf PNG attached.
func (r *Router) shopOverviewEmbed(i *discordgo.InteractionCreate, v game.ShopView) (*discordgo.MessageEmbed, []embedFile) {
	shown := shopText(v)
	fields := []*discordgo.MessageEmbedField{
		{Name: msg.ShopFieldRotating, Value: msg.ShopNumberedLines(shown.Rotating, 1)},
	}
	if len(shown.Always) > 0 {
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:  msg.ShopFieldAlways,
			Value: msg.ShopNumberedLines(shown.Always, len(shown.Rotating)+1),
		})
	}
	fields = append(fields, &discordgo.MessageEmbedField{
		Name:  msg.ShopFieldRoom,
		Value: msg.ShopRoomField(v.Room.Have, player.MaxRooms, v.Room.Next, v.Room.Price),
	})
	if settled := msg.RoomSettled(collectedText(v.Settled)); settled != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: settled})
	}

	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.ShopEmbedHeader),
		Description: msg.ShopCoinsLine(v.Coins),
		Color:       colorShop,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.ShopViewFooter},
	}
	appendUnlockedField(embed, v.Unlocked)
	var files []embedFile
	if r.deps.Game != nil {
		if f, ok := attachImage(embed, "shop.png", r.deps.Game.ShopShelf(v)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

// shopItemEmbed builds the close-up detail embed for one item selected from the shop dropdown, with its crisp preview card.
// notice is an optional confirmation banner shown after buying via a button.
func (r *Router) shopItemEmbed(i *discordgo.InteractionCreate, v game.ShopView, e game.ShopEntry, notice string, settled []game.TrainDone, unlocked []game.AchievementUnlocked) (*discordgo.MessageEmbed, []embedFile) {
	isStyle := e.Kind == catalog.Floor || e.Kind == catalog.Wall
	title := e.Name
	color := colorShop
	if e.Rarity == catalog.Rare {
		title += " · " + msg.ShopRareBadge
		color = colorRare
	}
	fields := []*discordgo.MessageEmbedField{
		{Name: msg.ShopFieldKind, Value: msg.ShopKindLabel(string(e.Kind)), Inline: true},
		{Name: msg.ShopFieldPrice, Value: fmt.Sprintf("%d koin", e.Price), Inline: true},
		{Name: msg.ShopFieldWallet, Value: fmt.Sprintf("%d koin", v.Coins), Inline: true},
		{Name: msg.ShopFieldStock, Value: msg.ShopStockText(e.Left, e.Owned, isStyle), Inline: true},
		{Name: msg.ShopFieldOwned, Value: fmt.Sprintf("%d", e.Owned), Inline: true},
	}
	if e.Set != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.SetFieldBadge, Value: e.Set, Inline: true})
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.ShopDetailHeader),
		Title:       title,
		Description: notice,
		Color:       color,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.ShopDetailFooter},
	}
	if s := msg.RoomSettled(collectedText(settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, unlocked)
	var files []embedFile
	if r.deps.Game != nil {
		if f, ok := attachImage(embed, "item.png", r.deps.Game.ItemPreview(e.ID)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

// shopBoughtEmbed builds the private receipt embed for /shop buy, with the bought item's preview as thumbnail.
func (r *Router) shopBoughtEmbed(i *discordgo.InteractionCreate, res game.BuyResult) (*discordgo.MessageEmbed, []embedFile) {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.ShopBoughtHeader),
		Description: msg.ShopBought(res.Name, res.Count, res.Spent, res.Coins, res.Left, nil),
		Color:       colorShop,
		Fields: []*discordgo.MessageEmbedField{
			{Name: msg.ShopFieldWallet, Value: fmt.Sprintf("%d koin", res.Coins), Inline: true},
			{Name: msg.ShopFieldRemaining, Value: msg.ShopStockText(res.Left, 0, false), Inline: true},
		},
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil {
		if f, ok := attachThumb(embed, "item.png", r.deps.Game.ItemPreview(res.Item)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

// shopRoomEmbed builds the private embed for unlocking a new room, with the new room picture inside the embed.
func shopRoomEmbed(i *discordgo.InteractionCreate, res game.UnlockResult) (*discordgo.MessageEmbed, []embedFile) {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.ShopRoomHeader),
		Description: msg.ShopRoomUnlocked(res.Room, res.Spent, res.Coins, nil),
		Color:       colorRoom,
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if f, ok := attachImage(embed, "room.png", res.Picture); ok {
		files = append(files, f)
	} else {
		embed.Description += "\n" + msg.GalihNoPicture
	}
	return embed, files
}

// ---- interactive shop components (select menu + buy/back/room buttons) ----

type shopActionKind string

const (
	shopActHome shopActionKind = "home"
	shopActPick shopActionKind = "pick"
	shopActBuy  shopActionKind = "buy"
	shopActRoom shopActionKind = "room"
)

type shopComponent struct {
	Kind  shopActionKind
	Owner string
	Item  string
	Count int
}

func shopPickID(owner string) string { return "shop:pick:" + owner }
func shopHomeID(owner string) string { return "shop:home:" + owner }
func shopRoomID(owner string) string { return "shop:room:" + owner }
func shopBuyID(owner, item string, count int) string {
	return fmt.Sprintf("shop:buy:%s:%s:%d", owner, item, count)
}

// parseShopComponent parses custom IDs belonging to the interactive shop embed.
func parseShopComponent(id string) (shopComponent, bool) {
	parts := strings.Split(id, ":")
	if len(parts) < 3 || parts[0] != "shop" || !digits(parts[2], 20) {
		return shopComponent{}, false
	}
	owner := parts[2]
	switch {
	case len(parts) == 3 && parts[1] == "home":
		return shopComponent{Kind: shopActHome, Owner: owner}, true
	case len(parts) == 3 && parts[1] == "pick":
		return shopComponent{Kind: shopActPick, Owner: owner}, true
	case len(parts) == 3 && parts[1] == "room":
		return shopComponent{Kind: shopActRoom, Owner: owner}, true
	case len(parts) == 5 && parts[1] == "buy" && parts[3] != "":
		n, err := strconv.Atoi(parts[4])
		if err == nil && n >= 1 && n <= game.MaxBuy {
			return shopComponent{Kind: shopActBuy, Owner: owner, Item: parts[3], Count: n}, true
		}
	}
	return shopComponent{}, false
}

// shopSelectRow builds the dropdown listing today's items (up to 25), optionally marking selectedID as active.
func shopSelectRow(owner string, v game.ShopView, selectedID string) (discordgo.MessageComponent, bool) {
	entries := shopAllEntries(v)
	if len(entries) == 0 {
		return nil, false
	}
	limit := min(len(entries), 25)
	opts := make([]discordgo.SelectMenuOption, 0, limit)
	for n, e := range entries[:limit] {
		opts = append(opts, discordgo.SelectMenuOption{
			Label:       shortChoice(fmt.Sprintf("#%d %s", n+1, e.Name)),
			Value:       e.ID,
			Description: shortChoice(msg.ShopOptionSummary(shopLineOf(e))),
			Default:     e.ID == selectedID,
		})
	}
	return discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.SelectMenu{
				MenuType:    discordgo.StringSelectMenu,
				CustomID:    shopPickID(owner),
				Placeholder: msg.ShopSelectPlaceholder,
				Options:     opts,
			},
		},
	}, true
}

func shopOverviewComponents(owner string, v game.ShopView) []discordgo.MessageComponent {
	var rows []discordgo.MessageComponent
	if sel, ok := shopSelectRow(owner, v, ""); ok {
		rows = append(rows, sel)
	}
	if v.Room.Next > 0 {
		rows = append(rows, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					Label:    msg.ShopButtonRoomLabel(v.Room.Next, v.Room.Price),
					Style:    discordgo.PrimaryButton,
					CustomID: shopRoomID(owner),
					Disabled: v.Coins < v.Room.Price,
				},
			},
		})
	}
	return rows
}

func shopItemComponents(owner string, v game.ShopView, e game.ShopEntry) []discordgo.MessageComponent {
	var rows []discordgo.MessageComponent
	if sel, ok := shopSelectRow(owner, v, e.ID); ok {
		rows = append(rows, sel)
	}
	canBuy1 := e.Left != 0 && v.Coins >= e.Price
	buttons := []discordgo.MessageComponent{
		discordgo.Button{
			Label:    msg.ShopButtonBuyLabel(1, e.Price),
			Style:    discordgo.SuccessButton,
			CustomID: shopBuyID(owner, e.ID, 1),
			Disabled: !canBuy1,
		},
	}
	isStyle := e.Kind == catalog.Floor || e.Kind == catalog.Wall
	if !isStyle && (e.Left < 0 || e.Left >= 5) {
		buttons = append(buttons, discordgo.Button{
			Label:    msg.ShopButtonBuyLabel(5, e.Price*5),
			Style:    discordgo.SuccessButton,
			CustomID: shopBuyID(owner, e.ID, 5),
			Disabled: v.Coins < e.Price*5,
		})
	}
	buttons = append(buttons, discordgo.Button{
		Label:    msg.ShopButtonBack,
		Style:    discordgo.SecondaryButton,
		CustomID: shopHomeID(owner),
	})
	rows = append(rows, discordgo.ActionsRow{Components: buttons})
	return rows
}

func findShopEntry(v game.ShopView, id string) (game.ShopEntry, bool) {
	for _, e := range shopAllEntries(v) {
		if e.ID == id {
			return e, true
		}
	}
	return game.ShopEntry{}, false
}

// onShopComponent handles select-menu picks and Buy / Back / Unlock Room buttons on a shop embed.
// Only the player who opened the shop may interact with it; anyone else gets a private notice.
func (r *Router) onShopComponent(s *discordgo.Session, i *discordgo.InteractionCreate, sc shopComponent) {
	log := r.log.With("component", "shop", "kind", sc.Kind)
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
	if user != sc.Owner {
		_ = replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
			Author:      embedAuthor(i, msg.ShopErrorHeader),
			Description: msg.GalihNotYourMenu,
			Color:       colorError,
		})
		return
	}

	switch sc.Kind {
	case shopActHome:
		v, err := r.deps.Game.Shop(user)
		if err != nil {
			if e := shopFailure(s, i, user, "home", err); e != nil {
				log.Error("could not load shop", "err", e)
			}
			return
		}
		embed, files := r.shopOverviewEmbed(i, v)
		if err := updateEmbed(s, i, embed, files, shopOverviewComponents(user, v)); err != nil {
			log.Error("could not update shop overview", "err", err)
		}

	case shopActPick:
		vals := i.MessageComponentData().Values
		if len(vals) == 0 {
			_ = replyPrivate(s, i, msg.GalihBadInput)
			return
		}
		v, err := r.deps.Game.Shop(user)
		if err != nil {
			if e := shopFailure(s, i, user, "pick", err); e != nil {
				log.Error("could not load shop", "err", e)
			}
			return
		}
		entry, found := findShopEntry(v, vals[0])
		if !found {
			_ = shopFailure(s, i, user, "pick", game.ErrNotForSale)
			return
		}
		embed, files := r.shopItemEmbed(i, v, entry, "", v.Settled, v.Unlocked)
		if err := updateEmbed(s, i, embed, files, shopItemComponents(user, v, entry)); err != nil {
			log.Error("could not update shop item", "err", err)
		}

	case shopActBuy:
		res, err := r.deps.Game.Buy(user, sc.Item, sc.Count)
		if err != nil {
			if e := shopFailure(s, i, user, "buy", err); e != nil {
				log.Error("could not buy item", "err", e)
			}
			return
		}
		v, err := r.deps.Game.Shop(user)
		if err != nil {
			embed, files := r.shopBoughtEmbed(i, res)
			if uerr := updateEmbed(s, i, embed, files, []discordgo.MessageComponent{}); uerr != nil {
				log.Error("could not update shop buy fallback", "err", uerr)
			}
			return
		}
		notice := msg.ShopBought(res.Name, res.Count, res.Spent, res.Coins, res.Left, nil)
		if entry, found := findShopEntry(v, sc.Item); found {
			allUnlocked := append(res.Unlocked, v.Unlocked...)
			embed, files := r.shopItemEmbed(i, v, entry, notice, res.Settled, allUnlocked)
			if err := updateEmbed(s, i, embed, files, shopItemComponents(user, v, entry)); err != nil {
				log.Error("could not update shop after buy", "err", err)
			}
			return
		}
		embed, files := r.shopBoughtEmbed(i, res)
		if err := updateEmbed(s, i, embed, files, shopOverviewComponents(user, v)); err != nil {
			log.Error("could not update shop receipt", "err", err)
		}

	case shopActRoom:
		res, err := r.deps.Game.UnlockRoom(user)
		if err != nil {
			if e := shopFailure(s, i, user, "room", err); e != nil {
				log.Error("could not unlock room", "err", e)
			}
			return
		}
		embed, files := shopRoomEmbed(i, res)
		backRow := []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{Label: msg.ShopButtonBack, Style: discordgo.SecondaryButton, CustomID: shopHomeID(user)},
				},
			},
		}
		if err := updateEmbed(s, i, embed, files, backRow); err != nil {
			log.Error("could not update shop room unlock", "err", err)
		}
	}
}
