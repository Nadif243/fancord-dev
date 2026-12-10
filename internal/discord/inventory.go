package discord

import (
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

const (
	invTabFurniture = "furniture"
	invTabDecor     = "decor"
	invTabFloor     = "floor"
	invTabWall      = "wall"
)

var invTabs = []string{invTabFurniture, invTabDecor, invTabFloor, invTabWall}

func validInvTab(s string) bool {
	for _, t := range invTabs {
		if t == s {
			return true
		}
	}
	return false
}

func invItemsForTab(v game.InventoryView, tab string) (items []game.InventoryItem, total int) {
	switch tab {
	case invTabDecor:
		return v.Decor, v.DecorTotal
	case invTabFloor:
		return v.Floors, v.FloorsTotal
	case invTabWall:
		return v.Walls, v.WallsTotal
	default:
		return v.Furniture, v.FurnitureTotal
	}
}

func invItemMsg(it game.InventoryItem) msg.InvItemShown {
	return msg.InvItemShown{
		Name:      it.Name,
		Rare:      it.Rarity == catalog.Rare,
		Set:       it.Set,
		Starter:   it.Starter,
		IsStyle:   it.Kind == catalog.Floor || it.Kind == catalog.Wall,
		W:         it.W,
		D:         it.D,
		Owned:     it.Owned,
		Placed:    it.Placed,
		Free:      it.Free,
		UsedRooms: it.UsedRooms,
	}
}

// handleRoomInventory answers /room inventory publicly with owner-locked category tabs and item preview picker.
func (r *Router) handleRoomInventory(s *discordgo.Session, i *discordgo.InteractionCreate, user string) error {
	v, err := r.deps.Game.Inventory(user)
	if err != nil {
		return roomFailure(s, i, user, "inventory", err)
	}
	embed, files := r.invEmbed(i, v, invTabFurniture, "")
	return replyEmbed(s, i, embed, false, files, invComponents(user, v, invTabFurniture, ""))
}

func (r *Router) invEmbed(i *discordgo.InteractionCreate, v game.InventoryView, tab, selectedID string) (*discordgo.MessageEmbed, []embedFile) {
	raw, tabTotal := invItemsForTab(v, tab)
	shown := make([]msg.InvItemShown, 0, len(raw))
	var selected *game.InventoryItem
	for idx := range raw {
		shown = append(shown, invItemMsg(raw[idx]))
		if raw[idx].ID == selectedID {
			selected = &raw[idx]
		}
	}

	color := colorRoom
	if selected != nil && selected.Rarity == catalog.Rare {
		color = colorRare
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.InvEmbedHeader),
		Title:       msg.InvTabTitle(tab),
		Description: msg.InvPageDesc(tab, v.OwnedKinds, v.TotalKinds, len(raw), tabTotal, shown),
		Color:       color,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.InvFooter},
	}

	var files []embedFile
	if selected != nil {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  msg.InvPreviewField,
			Value: msg.InvPreviewDetail(invItemMsg(*selected)),
		})
		if r.deps.Game != nil {
			if f, ok := attachImage(embed, "item.png", r.deps.Game.ItemPreview(selected.ID)); ok {
				files = append(files, f)
			}
		}
	}
	if s := msg.RoomSettled(collectedText(v.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, v.Unlocked)
	return embed, files
}

// ---- interactive /room inventory components (4 category tab buttons + item preview select menu) ----

type invActionKind string

const (
	invActTab  invActionKind = "tab"
	invActPick invActionKind = "pick"
)

type invComponent struct {
	Kind  invActionKind
	Owner string
	Tab   string
}

func invTabID(owner, tab string) string  { return "inv:tab:" + owner + ":" + tab }
func invPickID(owner, tab string) string { return "inv:pick:" + owner + ":" + tab }

func parseInvComponent(id string) (invComponent, bool) {
	parts := strings.Split(id, ":")
	if len(parts) != 4 || parts[0] != "inv" || !digits(parts[2], 20) || !validInvTab(parts[3]) {
		return invComponent{}, false
	}
	switch invActionKind(parts[1]) {
	case invActTab, invActPick:
		return invComponent{Kind: invActionKind(parts[1]), Owner: parts[2], Tab: parts[3]}, true
	}
	return invComponent{}, false
}

func invComponents(owner string, v game.InventoryView, active, selectedID string) []discordgo.MessageComponent {
	var nav discordgo.ActionsRow
	for _, tab := range invTabs {
		items, tot := invItemsForTab(v, tab)
		style := discordgo.SecondaryButton
		if tab == active {
			style = discordgo.PrimaryButton
		}
		nav.Components = append(nav.Components, discordgo.Button{
			Label:    shortChoice(msg.InvTabButtonLabel(tab, len(items), tot)),
			Style:    style,
			CustomID: invTabID(owner, tab),
		})
	}
	rows := []discordgo.MessageComponent{nav}

	items, _ := invItemsForTab(v, active)
	if len(items) > 0 {
		limit := min(len(items), 25)
		opts := make([]discordgo.SelectMenuOption, 0, limit)
		for _, it := range items[:limit] {
			opts = append(opts, discordgo.SelectMenuOption{
				Label:       shortChoice(it.Name),
				Value:       it.ID,
				Description: shortChoice(msg.InvOptionSummary(invItemMsg(it))),
				Default:     it.ID == selectedID,
			})
		}
		rows = append(rows, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    invPickID(owner, active),
					Placeholder: msg.InvSelectPlaceholder,
					Options:     opts,
				},
			},
		})
	}
	return rows
}

func (r *Router) onInvComponent(s *discordgo.Session, i *discordgo.InteractionCreate, ic invComponent) {
	log := r.log.With("component", "inv", "kind", ic.Kind, "tab", ic.Tab)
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
	if user != ic.Owner {
		_ = replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
			Author:      embedAuthor(i, msg.InvErrorHeader),
			Description: msg.GalihNotYourMenu,
			Color:       colorError,
		})
		return
	}

	selectedID := ""
	if ic.Kind == invActPick {
		vals := i.MessageComponentData().Values
		if len(vals) > 0 {
			selectedID = vals[0]
		}
	}

	v, err := r.deps.Game.Inventory(user)
	if err != nil {
		if e := roomFailure(s, i, user, "inventory", err); e != nil {
			log.Error("could not load inventory", "err", e)
		}
		return
	}
	embed, files := r.invEmbed(i, v, ic.Tab, selectedID)
	if err := updateEmbed(s, i, embed, files, invComponents(user, v, ic.Tab, selectedID)); err != nil {
		log.Error("could not update inventory embed", "err", err)
	}
}
