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
)

const colorEvent = 0xc93b4b

// addEvent registers /event (seasonal info, free claim, and Event Shop).
func (r *Router) addEvent() {
	sub := func(name, description string, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: description, Options: options}
	}
	minCount := 1.0
	r.add(&discordgo.ApplicationCommand{
		Name:        "event",
		Description: msg.EventDescription,
		Options: []*discordgo.ApplicationCommandOption{
			sub("view", msg.EventViewDescription),
			sub("shop", msg.EventShopDescription),
			sub("claim", msg.EventClaimDescription,
				&discordgo.ApplicationCommandOption{
					Type:         discordgo.ApplicationCommandOptionString,
					Name:         "set",
					Description:  msg.EventClaimSetOption,
					Required:     false,
					Autocomplete: true,
				},
			),
			sub("buy", msg.EventBuyDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "item", Description: msg.EventBuyItemOption, Required: true, Autocomplete: true},
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "count", Description: msg.EventBuyCountOption, MinValue: &minCount, MaxValue: float64(game.MaxBuy)},
			),
		},
	}, r.handleEvent)
	r.suggest["event"] = r.eventChoices
}

func (r *Router) handleEvent(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	if ok, err := r.inGameChannel(s, i); !ok {
		return err
	}
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	opts := i.ApplicationCommandData().Options
	if len(opts) == 0 {
		return replyPrivate(s, i, msg.CommandFailed)
	}
	switch opts[0].Name {
	case "view", "shop":
		v, err := r.deps.Game.Event(user)
		if err != nil {
			return eventFailure(s, i, user, opts[0].Name, err)
		}
		if !v.Active {
			return replyEmbedPrivate(s, i, eventInactiveEmbed(i, v))
		}
		if opts[0].Name == "shop" {
			embed, files := r.eventShopEmbed(i, v)
			return replyEmbed(s, i, embed, false, files, eventShopComponents(user, v, ""))
		}
		embed := eventInfoEmbed(i, v, "")
		return replyEmbed(s, i, embed, false, nil, eventInfoComponents(user, v))

	case "claim":
		res, err := r.deps.Game.ClaimEvent(user, optValue(opts[0].Options, "set"))
		if err != nil {
			return eventFailure(s, i, user, "claim", err)
		}
		return replyEmbed(s, i, eventClaimedEmbed(i, res), false, nil, nil)

	case "buy":
		count := 1
		for _, o := range opts[0].Options {
			if o.Name == "count" {
				count = intOption(o)
			}
		}
		res, err := r.deps.Game.BuyEvent(user, optValue(opts[0].Options, "item"), count)
		if err != nil {
			return eventFailure(s, i, user, "buy", err)
		}
		embed, files := r.eventBoughtEmbed(i, res)
		return replyEmbed(s, i, embed, false, files, nil)
	}
	return replyPrivate(s, i, msg.CommandFailed)
}

func (r *Router) eventChoices(i *discordgo.InteractionCreate) []*discordgo.ApplicationCommandOptionChoice {
	user, opts := userKey(i), i.ApplicationCommandData().Options
	if r.deps.Game == nil || user == "" || len(opts) == 0 {
		return nil
	}
	var typed string
	switch opts[0].Name {
	case "claim":
		for _, o := range opts[0].Options {
			if o.Focused && o.Name == "set" {
				typed, _ = o.Value.(string)
			}
		}
		_, _, choices := r.deps.Game.EventClaimChoices()
		typed = strings.ToLower(strings.TrimSpace(typed))
		var out []*discordgo.ApplicationCommandOptionChoice
		for _, c := range choices {
			if typed != "" && !strings.Contains(strings.ToLower(c.Title), typed) && !strings.Contains(c.ID, typed) {
				continue
			}
			out = append(out, &discordgo.ApplicationCommandOptionChoice{Name: shortChoice(c.Title), Value: c.ID})
		}
		return out

	case "buy":
		for _, o := range opts[0].Options {
			if o.Focused && o.Name == "item" {
				typed, _ = o.Value.(string)
			}
		}
		list, err := r.deps.Game.EventForSale(user)
		if err != nil {
			return nil
		}
		typed = strings.ToLower(strings.TrimSpace(typed))
		var out []*discordgo.ApplicationCommandOptionChoice
		for _, e := range list {
			if typed != "" && !strings.Contains(strings.ToLower(e.Name), typed) && !strings.Contains(e.ID, typed) {
				continue
			}
			out = append(out, &discordgo.ApplicationCommandOptionChoice{Name: shortChoice(fmt.Sprintf("%s — %d koin", e.Name, e.Price)), Value: e.ID})
			if len(out) == 25 {
				break
			}
		}
		return out
	}
	return nil
}

func eventFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, err error) error {
	text := map[error]string{
		game.ErrNoActiveEvent:       msg.EventNoActive,
		game.ErrEventClaimNotOpen:   msg.EventClaimNotOpenErr,
		game.ErrEventClaimClosed:    msg.EventClaimClosedErr,
		game.ErrEventAlreadyClaimed: msg.EventAlreadyClaimedErr,
		game.ErrEventUnknownSet:     msg.EventUnknownSetErr,
		game.ErrNotForSale:          msg.EventNotForSaleErr,
		game.ErrSoldOut:             msg.EventSoldOutErr,
		game.ErrNotEnoughCoins:      msg.ShopNotEnoughCoins,
		game.ErrAlreadyHave:         msg.ShopAlreadyHave,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
				Author:      embedAuthor(i, msg.EventErrorHeader),
				Description: t,
				Color:       colorError,
			})
		}
	}
	return galihFailure(s, i, user, "event "+what, 0, err)
}

func eventInactiveEmbed(i *discordgo.InteractionCreate, v game.EventView) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.EventHeader),
		Description: msg.EventInactiveDesc(v.NextName, v.NextStart),
		Color:       colorEvent,
	}
}

func eventInfoEmbed(i *discordgo.InteractionCreate, v game.EventView, notice string) *discordgo.MessageEmbed {
	fields := []*discordgo.MessageEmbedField{
		{Name: msg.EventFieldSchedule, Value: msg.EventScheduleText(v.Start, v.ClaimStart, v.ClaimEnd, v.LastDay, v.End)},
		{Name: msg.EventFieldClaimStatus, Value: msg.EventClaimStatusText(v.ClaimOpen, v.ClaimClosed, v.ClaimStart, v.ClaimEnd, v.ClaimedSetName, len(v.ClaimSets))},
	}
	if len(v.ClaimSets) > 0 {
		var blocks []string
		for _, cs := range v.ClaimSets {
			names := make([]string, 0, len(cs.Items))
			ownedCount := 0
			for _, it := range cs.Items {
				names = append(names, it.Name)
				if it.Owned {
					ownedCount++
				}
			}
			blocks = append(blocks, msg.EventSetPreviewLine(cs.Name, names, ownedCount))
		}
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:  msg.EventFieldClaimSets,
			Value: strings.Join(blocks, "\n\n"),
		})
	}
	if settled := msg.RoomSettled(collectedText(v.Settled)); settled != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: settled})
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.EventHeader),
		Title:       v.Name,
		Description: strings.TrimSpace(notice + "\n" + msg.ShopCoinsLine(v.Coins)),
		Color:       colorEvent,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.EventInfoFooter},
	}
	appendUnlockedField(embed, v.Unlocked)
	return embed
}

func eventShopLines(v game.EventView) []msg.ShopLine {
	lines := make([]msg.ShopLine, 0, len(v.Shop))
	for _, e := range v.Shop {
		lines = append(lines, msg.ShopLine{
			Name:    e.Name,
			Price:   e.Price,
			Left:    e.Left,
			Owned:   e.Owned,
			IsStyle: e.Kind == catalog.Floor || e.Kind == catalog.Wall,
		})
	}
	return lines
}

func (r *Router) eventShopEmbed(i *discordgo.InteractionCreate, v game.EventView) (*discordgo.MessageEmbed, []embedFile) {
	fields := []*discordgo.MessageEmbedField{
		{Name: msg.EventFieldShop, Value: msg.EventShopNumberedLines(eventShopLines(v))},
		{Name: msg.EventFieldSchedule, Value: msg.EventScheduleText(v.Start, v.ClaimStart, v.ClaimEnd, v.LastDay, v.End)},
	}
	if settled := msg.RoomSettled(collectedText(v.Settled)); settled != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: settled})
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.EventShopHeader),
		Title:       v.Name,
		Description: msg.ShopCoinsLine(v.Coins),
		Color:       colorEvent,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.EventShopFooter},
	}
	appendUnlockedField(embed, v.Unlocked)
	var files []embedFile
	if r.deps.Game != nil {
		if f, ok := attachImage(embed, "event_shop.png", r.deps.Game.EventShelf(v)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) eventItemEmbed(i *discordgo.InteractionCreate, v game.EventView, e game.EventShopEntry, notice string, settled []game.TrainDone, unlocked []game.AchievementUnlocked) (*discordgo.MessageEmbed, []embedFile) {
	isStyle := e.Kind == catalog.Floor || e.Kind == catalog.Wall
	fields := []*discordgo.MessageEmbedField{
		{Name: msg.ShopFieldKind, Value: msg.ShopKindLabel(string(e.Kind)), Inline: true},
		{Name: msg.ShopFieldPrice, Value: fmt.Sprintf("%d koin", e.Price), Inline: true},
		{Name: msg.ShopFieldWallet, Value: fmt.Sprintf("%d koin", v.Coins), Inline: true},
		{Name: msg.EventFieldLimit, Value: msg.EventShopStockText(e.Left, e.Owned, isStyle), Inline: true},
		{Name: msg.ShopFieldOwned, Value: fmt.Sprintf("%d", e.Owned), Inline: true},
	}
	if e.Set != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.SetFieldBadge, Value: e.Set, Inline: true})
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.EventDetailHeader),
		Title:       e.Name + " · " + msg.EventSpecialBadge,
		Description: notice,
		Color:       colorEvent,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.EventDetailFooter},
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

func eventClaimedEmbed(i *discordgo.InteractionCreate, res game.EventClaimResult) *discordgo.MessageEmbed {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.EventClaimHeader),
		Description: msg.EventClaimedDesc(res.EventName, res.SetName, res.Granted, res.SkippedOwned),
		Color:       colorEvent,
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	return embed
}

func (r *Router) eventBoughtEmbed(i *discordgo.InteractionCreate, res game.EventBuyResult) (*discordgo.MessageEmbed, []embedFile) {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.EventBoughtHeader),
		Description: msg.EventBoughtDesc(res.EventName, res.Name, res.Count, res.Spent, res.Coins, res.Left),
		Color:       colorEvent,
		Fields: []*discordgo.MessageEmbedField{
			{Name: msg.ShopFieldWallet, Value: fmt.Sprintf("%d koin", res.Coins), Inline: true},
			{Name: msg.EventFieldLimit, Value: msg.EventShopStockText(res.Left, 0, false), Inline: true},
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

// ---- interactive /event components (owner-locked) ----

type eventActionKind string

const (
	evtActInfo  eventActionKind = "info"
	evtActShop  eventActionKind = "shop"
	evtActClaim eventActionKind = "claim"
	evtActPick  eventActionKind = "pick"
	evtActBuy   eventActionKind = "buy"
)

type eventComponent struct {
	Kind  eventActionKind
	Owner string
	Arg   string
	Count int
}

func evtInfoID(owner string) string         { return "evt:info:" + owner }
func evtShopID(owner string) string         { return "evt:shop:" + owner }
func evtPickID(owner string) string         { return "evt:pick:" + owner }
func evtClaimID(owner, setID string) string { return "evt:claim:" + owner + ":" + setID }
func evtBuyID(owner, item string, count int) string {
	return fmt.Sprintf("evt:buy:%s:%s:%d", owner, item, count)
}

func parseEventComponent(id string) (eventComponent, bool) {
	parts := strings.Split(id, ":")
	if len(parts) < 3 || parts[0] != "evt" || !digits(parts[2], 20) {
		return eventComponent{}, false
	}
	owner := parts[2]
	switch parts[1] {
	case string(evtActInfo):
		if len(parts) == 3 {
			return eventComponent{Kind: evtActInfo, Owner: owner}, true
		}
	case string(evtActShop):
		if len(parts) == 3 {
			return eventComponent{Kind: evtActShop, Owner: owner}, true
		}
	case string(evtActPick):
		if len(parts) == 3 {
			return eventComponent{Kind: evtActPick, Owner: owner}, true
		}
	case string(evtActClaim):
		if len(parts) == 3 || len(parts) == 4 {
			arg := ""
			if len(parts) == 4 {
				arg = parts[3]
			}
			return eventComponent{Kind: evtActClaim, Owner: owner, Arg: arg}, true
		}
	case string(evtActBuy):
		if len(parts) == 5 && parts[3] != "" {
			n, err := strconv.Atoi(parts[4])
			if err == nil && n >= 1 && n <= game.MaxBuy {
				return eventComponent{Kind: evtActBuy, Owner: owner, Arg: parts[3], Count: n}, true
			}
		}
	}
	return eventComponent{}, false
}

func eventInfoComponents(owner string, v game.EventView) []discordgo.MessageComponent {
	if !v.Active {
		return nil
	}
	var rows []discordgo.MessageComponent
	if v.ClaimOpen && v.ClaimedSet == "" && len(v.ClaimSets) > 1 {
		opts := make([]discordgo.SelectMenuOption, 0, len(v.ClaimSets))
		for _, cs := range v.ClaimSets {
			opts = append(opts, discordgo.SelectMenuOption{
				Label:       shortChoice(cs.Name),
				Value:       cs.ID,
				Description: shortChoice(fmt.Sprintf("%d item (%s)", len(cs.Items), msg.EventSpecialBadge)),
			})
		}
		rows = append(rows, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    evtClaimID(owner, ""),
					Placeholder: msg.EventSelectSetHint,
					Options:     opts,
				},
			},
		})
	}

	var buttons []discordgo.MessageComponent
	if v.ClaimedSet == "" && len(v.ClaimSets) <= 1 {
		setID := ""
		if len(v.ClaimSets) == 1 {
			setID = v.ClaimSets[0].ID
		}
		buttons = append(buttons, discordgo.Button{
			Label:    msg.EventButtonClaim,
			Style:    discordgo.SuccessButton,
			CustomID: evtClaimID(owner, setID),
			Disabled: !v.ClaimOpen,
		})
	}
	if len(v.Shop) > 0 {
		buttons = append(buttons, discordgo.Button{
			Label:    msg.EventButtonShop,
			Style:    discordgo.PrimaryButton,
			CustomID: evtShopID(owner),
		})
	}
	if len(buttons) > 0 {
		rows = append(rows, discordgo.ActionsRow{Components: buttons})
	}
	return rows
}

func eventShopComponents(owner string, v game.EventView, selectedID string) []discordgo.MessageComponent {
	if !v.Active {
		return nil
	}
	var rows []discordgo.MessageComponent
	if len(v.Shop) > 0 {
		opts := make([]discordgo.SelectMenuOption, 0, min(len(v.Shop), 25))
		for n, e := range v.Shop {
			if len(opts) == 25 {
				break
			}
			l := msg.ShopLine{
				Name:    e.Name,
				Price:   e.Price,
				Left:    e.Left,
				Owned:   e.Owned,
				IsStyle: e.Kind == catalog.Floor || e.Kind == catalog.Wall,
			}
			opts = append(opts, discordgo.SelectMenuOption{
				Label:       shortChoice(fmt.Sprintf("#%d %s", n+1, e.Name)),
				Value:       e.ID,
				Description: shortChoice(msg.EventShopOptionSummary(l)),
				Default:     e.ID == selectedID,
			})
		}
		rows = append(rows, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    evtPickID(owner),
					Placeholder: msg.EventSelectItemHint,
					Options:     opts,
				},
			},
		})
	}
	rows = append(rows, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    msg.EventButtonInfo,
				Style:    discordgo.SecondaryButton,
				CustomID: evtInfoID(owner),
			},
		},
	})
	return rows
}

func eventItemComponents(owner string, v game.EventView, e game.EventShopEntry) []discordgo.MessageComponent {
	rows := eventShopComponents(owner, v, e.ID)
	// Keep only the dropdown row (if present), replacing the bottom button row with Buy + Back controls.
	if len(rows) > 1 {
		rows = rows[:1]
	} else {
		rows = nil
	}
	isStyle := e.Kind == catalog.Floor || e.Kind == catalog.Wall
	var buttons []discordgo.MessageComponent
	if e.Left != 0 {
		buttons = append(buttons, discordgo.Button{
			Label:    msg.ShopButtonBuyLabel(1, e.Price),
			Style:    discordgo.SuccessButton,
			CustomID: evtBuyID(owner, e.ID, 1),
			Disabled: v.Coins < e.Price,
		})
	}
	if !isStyle && (e.Left < 0 || e.Left >= 3) {
		buttons = append(buttons, discordgo.Button{
			Label:    msg.ShopButtonBuyLabel(3, e.Price*3),
			Style:    discordgo.SuccessButton,
			CustomID: evtBuyID(owner, e.ID, 3),
			Disabled: v.Coins < e.Price*3,
		})
	}
	buttons = append(buttons, discordgo.Button{
		Label:    msg.EventButtonBackShop,
		Style:    discordgo.SecondaryButton,
		CustomID: evtShopID(owner),
	})
	rows = append(rows, discordgo.ActionsRow{Components: buttons})
	return rows
}

func findEventEntry(v game.EventView, id string) (game.EventShopEntry, bool) {
	for _, e := range v.Shop {
		if e.ID == id {
			return e, true
		}
	}
	return game.EventShopEntry{}, false
}

func (r *Router) onEventComponent(s *discordgo.Session, i *discordgo.InteractionCreate, ec eventComponent) {
	log := r.log.With("component", "event", "kind", ec.Kind)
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
	if user != ec.Owner {
		_ = replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
			Author:      embedAuthor(i, msg.EventErrorHeader),
			Description: msg.GalihNotYourMenu,
			Color:       colorError,
		})
		return
	}

	switch ec.Kind {
	case evtActInfo:
		v, err := r.deps.Game.Event(user)
		if err != nil {
			if e := eventFailure(s, i, user, "info", err); e != nil {
				log.Error("could not load event", "err", e)
			}
			return
		}
		if !v.Active {
			_ = updateEmbed(s, i, eventInactiveEmbed(i, v), nil, []discordgo.MessageComponent{})
			return
		}
		if err := updateEmbed(s, i, eventInfoEmbed(i, v, ""), nil, eventInfoComponents(user, v)); err != nil {
			log.Error("could not update event info", "err", err)
		}

	case evtActShop:
		v, err := r.deps.Game.Event(user)
		if err != nil {
			if e := eventFailure(s, i, user, "shop", err); e != nil {
				log.Error("could not load event shop", "err", e)
			}
			return
		}
		if !v.Active {
			_ = updateEmbed(s, i, eventInactiveEmbed(i, v), nil, []discordgo.MessageComponent{})
			return
		}
		embed, files := r.eventShopEmbed(i, v)
		if err := updateEmbed(s, i, embed, files, eventShopComponents(user, v, "")); err != nil {
			log.Error("could not update event shop", "err", err)
		}

	case evtActClaim:
		setID := ec.Arg
		if setID == "" {
			if vals := i.MessageComponentData().Values; len(vals) > 0 {
				setID = vals[0]
			}
		}
		res, err := r.deps.Game.ClaimEvent(user, setID)
		if err != nil {
			if e := eventFailure(s, i, user, "claim", err); e != nil {
				log.Error("could not claim event reward", "err", e)
			}
			return
		}
		v, err := r.deps.Game.Event(user)
		if err != nil || !v.Active {
			_ = updateEmbed(s, i, eventClaimedEmbed(i, res), nil, []discordgo.MessageComponent{})
			return
		}
		notice := msg.EventClaimedDesc(res.EventName, res.SetName, res.Granted, res.SkippedOwned)
		v.Settled = res.Settled
		v.Unlocked = append(res.Unlocked, v.Unlocked...)
		if err := updateEmbed(s, i, eventInfoEmbed(i, v, notice), nil, eventInfoComponents(user, v)); err != nil {
			log.Error("could not update event after claim", "err", err)
		}

	case evtActPick:
		vals := i.MessageComponentData().Values
		if len(vals) == 0 {
			_ = replyPrivate(s, i, msg.GalihBadInput)
			return
		}
		v, err := r.deps.Game.Event(user)
		if err != nil {
			if e := eventFailure(s, i, user, "pick", err); e != nil {
				log.Error("could not load event item", "err", e)
			}
			return
		}
		if !v.Active {
			_ = updateEmbed(s, i, eventInactiveEmbed(i, v), nil, []discordgo.MessageComponent{})
			return
		}
		entry, found := findEventEntry(v, vals[0])
		if !found {
			_ = eventFailure(s, i, user, "pick", game.ErrNotForSale)
			return
		}
		embed, files := r.eventItemEmbed(i, v, entry, "", v.Settled, v.Unlocked)
		if err := updateEmbed(s, i, embed, files, eventItemComponents(user, v, entry)); err != nil {
			log.Error("could not update event item", "err", err)
		}

	case evtActBuy:
		res, err := r.deps.Game.BuyEvent(user, ec.Arg, ec.Count)
		if err != nil {
			if e := eventFailure(s, i, user, "buy", err); e != nil {
				log.Error("could not buy event item", "err", e)
			}
			return
		}
		v, err := r.deps.Game.Event(user)
		if err != nil || !v.Active {
			embed, files := r.eventBoughtEmbed(i, res)
			_ = updateEmbed(s, i, embed, files, []discordgo.MessageComponent{})
			return
		}
		notice := msg.EventBoughtDesc(res.EventName, res.Name, res.Count, res.Spent, res.Coins, res.Left)
		if entry, found := findEventEntry(v, ec.Arg); found {
			allUnlocked := append(res.Unlocked, v.Unlocked...)
			embed, files := r.eventItemEmbed(i, v, entry, notice, res.Settled, allUnlocked)
			if err := updateEmbed(s, i, embed, files, eventItemComponents(user, v, entry)); err != nil {
				log.Error("could not update event item after buy", "err", err)
			}
			return
		}
		embed, files := r.eventShopEmbed(i, v)
		_ = updateEmbed(s, i, embed, files, eventShopComponents(user, v, ""))
	}
}
