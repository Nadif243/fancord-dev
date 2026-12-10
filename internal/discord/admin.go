package discord

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

// GameBackuper creates an immediate on-disk backup and returns a ZIP snapshot of the game save files.
type GameBackuper interface {
	BackupNow() (day string, zipBytes []byte, players int, err error)
}

const maxBackupZipBytes = 8 * 1024 * 1024 // 8 MB safe cap for Discord attachment

// addGameAdmin registers /galihadmin with two-tier access (Server Admins: inspect & backup; GAME_DEV_USERS: all subcommands).
func (r *Router) addGameAdmin() {
	sub := func(name, description string, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: description, Options: options}
	}
	userOpt := &discordgo.ApplicationCommandOption{
		Type: discordgo.ApplicationCommandOptionUser, Name: "user", Description: msg.AdminUserOption, Required: true,
	}
	one := 1.0
	zero := 0.0
	deltaOpts := func() []*discordgo.ApplicationCommandOption {
		return []*discordgo.ApplicationCommandOption{
			userOpt,
			{Type: discordgo.ApplicationCommandOptionInteger, Name: "coins", Description: msg.AdminCoinsOption, MinValue: &one, MaxValue: 100000},
			{Type: discordgo.ApplicationCommandOptionInteger, Name: "fragments", Description: msg.AdminFragsOption, MinValue: &one, MaxValue: 10000},
			{Type: discordgo.ApplicationCommandOptionInteger, Name: "tickets", Description: msg.AdminTicketsOption, MinValue: &one, MaxValue: 1000},
			{Type: discordgo.ApplicationCommandOptionString, Name: "item", Description: msg.AdminItemOption, Autocomplete: true},
			{Type: discordgo.ApplicationCommandOptionInteger, Name: "count", Description: msg.AdminCountOption, MinValue: &one, MaxValue: float64(game.MaxBuy)},
		}
	}
	r.add(&discordgo.ApplicationCommand{
		Name:        "galihadmin",
		Description: msg.AdminDescription,
		Options: []*discordgo.ApplicationCommandOption{
			sub("inspect", msg.AdminInspectDescription, userOpt),
			sub("backup", msg.AdminBackupDescription),
			sub("give", msg.AdminGiveDescription, deltaOpts()...),
			sub("take", msg.AdminTakeDescription, deltaOpts()...),
			sub("repair", msg.AdminRepairDescription,
				userOpt,
				&discordgo.ApplicationCommandOption{
					Type: discordgo.ApplicationCommandOptionString, Name: "action", Description: msg.AdminRepairActionOpt, Required: true,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: msg.AdminRepairClearOfferChoice, Value: game.RepairClearOffer},
						{Name: msg.AdminRepairClearClaimsChoice, Value: game.RepairClearClaims},
						{Name: msg.AdminRepairSetStreakChoice, Value: game.RepairSetStreak},
					},
				},
				&discordgo.ApplicationCommandOption{
					Type: discordgo.ApplicationCommandOptionInteger, Name: "streak", Description: msg.AdminStreakOption, MinValue: &zero, MaxValue: 1000,
				},
			),
		},
	}, r.handleGameAdmin)
	r.suggest["galihadmin"] = r.adminChoices
}

func (r *Router) isGameDev(userID string) bool {
	return userID != "" && slices.Contains(r.deps.GameDevUsers, userID)
}

func (r *Router) inAdminChannel(i *discordgo.InteractionCreate) bool {
	dev, gm := r.devChannel(), r.gameChannel()
	if dev != "" && i.ChannelID == dev {
		return true
	}
	if gm != "" && i.ChannelID == gm {
		return true
	}
	return false
}

func adminIntOption(o *discordgo.ApplicationCommandInteractionDataOption, maxVal int) int {
	f, _ := o.Value.(float64)
	return int(max(0, min(f, float64(maxVal))))
}

func adminErrorEmbed(i *discordgo.InteractionCreate, text string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.AdminHeaderError),
		Description: text,
		Color:       colorError,
	}
}

func (r *Router) adminChoices(i *discordgo.InteractionCreate) []*discordgo.ApplicationCommandOptionChoice {
	if r.deps.Game == nil {
		return nil
	}
	opts := i.ApplicationCommandData().Options
	if len(opts) == 0 || (opts[0].Name != "give" && opts[0].Name != "take") {
		return nil
	}
	var typed string
	focusedItem := false
	for _, o := range opts[0].Options {
		if o.Focused && o.Name == "item" {
			focusedItem = true
			typed, _ = o.Value.(string)
		}
	}
	if !focusedItem {
		return nil
	}
	typed = strings.ToLower(strings.TrimSpace(typed))
	var out []*discordgo.ApplicationCommandOptionChoice
	for _, c := range r.deps.Game.AdminItems() {
		if typed != "" && !strings.Contains(strings.ToLower(c.Title), typed) && !strings.Contains(strings.ToLower(c.ID), typed) {
			continue
		}
		out = append(out, &discordgo.ApplicationCommandOptionChoice{Name: shortChoice(c.Title), Value: c.ID})
		if len(out) == 25 {
			break
		}
	}
	return out
}

func (r *Router) handleGameAdmin(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	if !r.inAdminChannel(i) {
		return replyEmbedPrivate(s, i, adminErrorEmbed(i, msg.AdminWrongChannel(r.devChannel(), r.gameChannel())))
	}
	actor, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	opts := i.ApplicationCommandData().Options
	if len(opts) == 0 {
		return replyPrivate(s, i, msg.CommandFailed)
	}
	sub, args := opts[0].Name, opts[0].Options
	dev := r.isGameDev(actor)
	admin := dev || isManager(i.Member)

	switch sub {
	case "inspect":
		if !admin {
			return replyEmbedPrivate(s, i, adminErrorEmbed(i, msg.AdminDenied))
		}
		target := optUser(args, "user")
		if target == "" {
			return replyEmbedPrivate(s, i, adminErrorEmbed(i, msg.GalihBadInput))
		}
		v, err := r.deps.Game.Inspect(target)
		if err != nil {
			return adminFailure(s, i, actor, "inspect", err)
		}
		return replyEmbedPrivate(s, i, adminInspectEmbed(i, v))

	case "backup":
		if !admin {
			return replyEmbedPrivate(s, i, adminErrorEmbed(i, msg.AdminDenied))
		}
		if r.deps.GameBackup == nil {
			return replyEmbedPrivate(s, i, adminErrorEmbed(i, msg.AdminNoBackupService))
		}
		day, zipBytes, players, err := r.deps.GameBackup.BackupNow()
		if err != nil {
			_ = replyEmbedPrivate(s, i, adminErrorEmbed(i, msg.CommandFailed))
			return fmt.Errorf("galihadmin backup by %s: %w", actor, err)
		}
		r.log.Info("galihadmin backup", "actor", actor, "day", day, "players", players, "bytes", len(zipBytes))
		attach := len(zipBytes) > 0 && len(zipBytes) <= maxBackupZipBytes
		embed := &discordgo.MessageEmbed{
			Author:      embedAuthor(i, msg.AdminHeaderBackup),
			Description: msg.AdminBackupSummary(day, players, len(zipBytes), attach),
			Color:       colorGalih,
		}
		data := &discordgo.InteractionResponseData{
			Embeds:          []*discordgo.MessageEmbed{embed},
			AllowedMentions: nobody(),
			Flags:           discordgo.MessageFlagsEphemeral,
		}
		if attach {
			data.Files = []*discordgo.File{{
				Name:        fmt.Sprintf("galih-backup-%s.zip", day),
				ContentType: "application/zip",
				Reader:      bytes.NewReader(zipBytes),
			}}
		}
		return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: data,
		})

	case "give", "take":
		if !dev {
			return replyEmbedPrivate(s, i, adminErrorEmbed(i, msg.AdminDevOnly))
		}
		target := optUser(args, "user")
		if target == "" {
			return replyEmbedPrivate(s, i, adminErrorEmbed(i, msg.GalihBadInput))
		}
		req := readAdminDelta(args)
		var (
			res game.AdminDeltaResult
			err error
		)
		if sub == "give" {
			res, err = r.deps.Game.AdminGive(target, req)
		} else {
			res, err = r.deps.Game.AdminTake(target, req)
		}
		if err != nil {
			return adminFailure(s, i, actor, sub, err)
		}
		r.log.Info("galihadmin "+sub, "actor", actor, "target", target,
			"coins", res.Coins, "fragments", res.Fragments, "tickets", res.Tickets,
			"item", res.ItemID, "count", res.ItemCount)
		return replyEmbedPrivate(s, i, adminDeltaEmbed(i, sub == "give", res))

	case "repair":
		if !dev {
			return replyEmbedPrivate(s, i, adminErrorEmbed(i, msg.AdminDevOnly))
		}
		target := optUser(args, "user")
		action := optValue(args, "action")
		streak := 0
		hasStreak := false
		for _, o := range args {
			if o.Name == "streak" {
				streak = adminIntOption(o, 1000)
				hasStreak = true
			}
		}
		if target == "" || (action == game.RepairSetStreak && !hasStreak) {
			return replyEmbedPrivate(s, i, adminErrorEmbed(i, msg.AdminBadStreak))
		}
		res, err := r.deps.Game.AdminRepair(target, action, streak)
		if err != nil {
			return adminFailure(s, i, actor, "repair", err)
		}
		r.log.Info("galihadmin repair", "actor", actor, "target", target, "action", action, "changed", res.Changed, "streak", streak)
		embed := &discordgo.MessageEmbed{
			Author:      embedAuthor(i, msg.AdminHeaderRepair),
			Description: msg.AdminRepairSummary(res.UserID, res.Action, res.ClearedOffer, res.StreakBefore, res.StreakAfter, res.Changed),
			Color:       colorGalih,
		}
		return replyEmbedPrivate(s, i, embed)
	}
	return replyPrivate(s, i, msg.CommandFailed)
}

func readAdminDelta(opts []*discordgo.ApplicationCommandInteractionDataOption) game.AdminDelta {
	var d game.AdminDelta
	for _, o := range opts {
		switch o.Name {
		case "coins":
			d.Coins = adminIntOption(o, 100000)
		case "fragments":
			d.Fragments = adminIntOption(o, 10000)
		case "tickets":
			d.Tickets = adminIntOption(o, 1000)
		case "item":
			d.Item, _ = o.Value.(string)
		case "count":
			d.ItemCount = adminIntOption(o, game.MaxBuy)
		}
	}
	return d
}

func adminFailure(s *discordgo.Session, i *discordgo.InteractionCreate, actor, what string, err error) error {
	text := map[error]string{
		game.ErrNotStarted:        msg.AdminTargetNotFound,
		game.ErrAdminNothingGiven: msg.AdminNothingGiven,
		game.ErrAdminBadItem:      msg.AdminBadItem,
		game.ErrAdminItemPlaced:   msg.AdminItemPlaced,
		game.ErrAdminBadRepair:    msg.AdminBadRepair,
		game.ErrAdminBadStreak:    msg.AdminBadStreak,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyEmbedPrivate(s, i, adminErrorEmbed(i, t))
		}
	}
	return galihFailure(s, i, actor, "admin "+what, 0, err)
}

func adminInspectEmbed(i *discordgo.InteractionCreate, v game.InspectView) *discordgo.MessageEmbed {
	offer := "Tidak ada"
	if v.Offer != "" {
		offer = v.Offer
	}
	var teamLines []string
	for _, g := range v.Galih {
		tag := ""
		if g.Main {
			tag = " [Utama]"
		}
		loc := "Tidak di kamar"
		if g.Room > 0 {
			loc = fmt.Sprintf("Kamar %d (%d,%d)", g.Room, g.X, g.Y)
		}
		var stats []string
		for _, st := range catalog.StatNames {
			base, _ := g.Base.Get(st)
			tr, _ := g.Trained.Get(st)
			stats = append(stats, fmt.Sprintf("%s %d(+%d)", msg.StatLabel(st), base+tr, tr))
		}
		teamLines = append(teamLines, fmt.Sprintf("%d. **%s**%s · Lv %d (%d/%d) · %s\n└ %s",
			g.Slot+1, g.Name, tag, g.Level, g.Progress, g.Need, loc, strings.Join(stats, " · ")))
	}
	teamVal := "-"
	if len(teamLines) > 0 {
		teamVal = strings.Join(teamLines, "\n")
	}

	claims := fmt.Sprintf("Daily: `%s` · Weekly: `%s`\nHari ini (%s): Rawat %d · Latihan %d · Kunjungan %d",
		dashEmpty(v.DailyClaim), dashEmpty(v.WeeklyClaim), dashEmpty(v.TodayDay),
		v.TodayCare, v.TodayTrain, v.TodayVisits)

	return &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.AdminHeaderInspect),
		Description: fmt.Sprintf("Target: <@%s> (`%s`)", v.UserID, v.UserID),
		Color:       colorGacha,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Dompet", Value: fmt.Sprintf("Koin: **%d** · Fragmen: **%d** · Kristal: **%d**", v.Coins, v.Fragments, v.Tickets), Inline: true},
			{Name: "Kamar & Tas", Value: fmt.Sprintf("Kamar: **%d/4** · Item: **%d** jenis (%d total) · Esensi: **%d**", v.Rooms, v.UniqueItems, v.TotalItems, v.Extracts), Inline: true},
			{Name: "Streak", Value: fmt.Sprintf("Aktif: **%d** (terakhir `%s`) · Maks: **%d**", v.Streak, dashEmpty(v.StreakLast), v.MaxStreak), Inline: true},
			{Name: "Gacha & Progres", Value: fmt.Sprintf("Pull: **%d** · Pity: **%d** · Latihan: **%d** · Kunjungan: **%d**", v.GachaPulls, v.GachaPity, v.TrainedTotal, v.VisitsTotal), Inline: true},
			{Name: "Pencapaian & Set", Value: fmt.Sprintf("Pencapaian: **%d/%d** (siap %d) · Set: **%d/%d** (siap %d)", v.AchClaimed, v.AchTotal, v.AchReady, v.SetsClaimed, v.SetsTotal, v.SetsReady), Inline: true},
			{Name: "Galih Baru", Value: offer, Inline: true},
			{Name: "Klaim & Harian", Value: claims},
			{Name: "Tim Galih", Value: teamVal},
		},
	}
}

func adminDeltaEmbed(i *discordgo.InteractionCreate, give bool, res game.AdminDeltaResult) *discordgo.MessageEmbed {
	header := msg.AdminHeaderGive
	if !give {
		header = msg.AdminHeaderTake
	}
	after := fmt.Sprintf("Koin: **%d** · Fragmen: **%d** · Kristal: **%d**", res.CoinsAfter, res.FragsAfter, res.TicketsAfter)
	if res.ItemID != "" {
		after += fmt.Sprintf("\n%s: **%d**", res.ItemName, res.ItemAfter)
	}
	return &discordgo.MessageEmbed{
		Author:      embedAuthor(i, header),
		Description: fmt.Sprintf("Target: <@%s>\n%s", res.UserID, msg.AdminDeltaLines(give, res.Coins, res.Fragments, res.Tickets, res.ItemName, res.ItemCount)),
		Color:       colorGalih,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Saldo Setelah Perubahan", Value: after},
		},
	}
}

func dashEmpty(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
