package discord

import (
	"errors"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

// appendUnlockedField appends "Pencapaian Baru!" and/or "Set Item Lengkap!" fields to embed whenever a command unlocked any.
func appendUnlockedField(embed *discordgo.MessageEmbed, unlocked []game.AchievementUnlocked) {
	if embed == nil || len(unlocked) == 0 {
		return
	}
	var achLines, setLines []msg.AchUnlockedLine
	for _, u := range unlocked {
		line := msg.AchUnlockedLine{
			Name:   u.Name,
			Reward: achRewardMsg(u.Reward),
		}
		if u.IsSet {
			setLines = append(setLines, line)
		} else {
			achLines = append(achLines, line)
		}
	}
	if text := msg.AchUnlockedField(achLines); text != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  msg.AchFieldUnlocked,
			Value: text,
		})
	}
	if text := msg.SetUnlockedField(setLines); text != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  msg.SetFieldUnlocked,
			Value: text,
		})
	}
}

func achRewardMsg(r game.AchievementReward) msg.AchRewardShown {
	out := msg.AchRewardShown{Coins: r.Coins, Fragments: r.Fragments, Tickets: r.Tickets}
	if r.FoodName != "" && r.FoodCount > 0 {
		out.Foods = []msg.StatusFood{{Name: r.FoodName, Count: r.FoodCount}}
	}
	return out
}

func achClaimTotalMsg(res game.AchievementClaimResult) msg.AchRewardShown {
	out := msg.AchRewardShown{Coins: res.Coins, Fragments: res.Fragments, Tickets: res.Tickets}
	for _, f := range res.Foods {
		out.Foods = append(out.Foods, msg.StatusFood{Name: f.Name, Count: f.Count})
	}
	return out
}

// handleGalihAchievements answers /galih achievements publicly with owner-locked category tabs and claim controls.
func (r *Router) handleGalihAchievements(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	v, err := r.deps.Game.Achievements(user)
	if err != nil {
		return galihFailure(s, i, user, "achievements", 0, err)
	}
	cat := defaultAchCategory(v)
	embed := achEmbed(i, v, cat, "")
	return replyEmbed(s, i, embed, false, nil, achComponents(user, v, cat))
}

// defaultAchCategory picks the first category with an unclaimed achievement, or the first category if none are ready.
func defaultAchCategory(v game.AchievementsView) game.AchievementCategory {
	for _, cat := range game.AchievementCategories {
		for _, it := range v.Items {
			if it.Category == cat && it.State == game.AchReady {
				return cat
			}
		}
	}
	return game.AchievementCategories[0]
}

func validAchCategory(s string) (game.AchievementCategory, bool) {
	for _, c := range game.AchievementCategories {
		if string(c) == s {
			return c, true
		}
	}
	return "", false
}

func achEmbed(i *discordgo.InteractionCreate, v game.AchievementsView, cat game.AchievementCategory, notice string) *discordgo.MessageEmbed {
	entries := make([]msg.AchEntryShown, 0, 10)
	for _, it := range v.Items {
		if it.Category != cat {
			continue
		}
		entries = append(entries, msg.AchEntryShown{
			Name:     it.Name,
			Desc:     it.Desc,
			Progress: it.Progress,
			Target:   it.Target,
			State:    int(it.State),
			Reward:   achRewardMsg(it.Reward),
		})
	}
	color := colorGalih
	if v.Ready > 0 {
		color = colorShop
	}
	footer := msg.AchFooter
	if v.Total > 0 && v.Claimed == v.Total {
		footer = msg.AchFooterDone
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.AchEmbedHeader),
		Title:       msg.AchCategoryTitle(string(cat)),
		Description: msg.AchPageDesc(notice, v.Completed, v.Total, v.Ready, entries),
		Color:       color,
		Footer:      &discordgo.MessageEmbedFooter{Text: footer},
	}
	if s := msg.RoomSettled(collectedText(v.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	return embed
}

// ---- interactive achievement components (category tabs + Claim All + single-claim select menu) ----

type achActionKind string

const (
	achActTab achActionKind = "tab"
	achActAll achActionKind = "all"
	achActOne achActionKind = "one"
)

type achComponent struct {
	Kind  achActionKind
	Owner string
	Cat   game.AchievementCategory
}

func achTabID(owner string, cat game.AchievementCategory) string {
	return "ach:tab:" + owner + ":" + string(cat)
}
func achAllID(owner string, cat game.AchievementCategory) string {
	return "ach:all:" + owner + ":" + string(cat)
}
func achOneID(owner string, cat game.AchievementCategory) string {
	return "ach:one:" + owner + ":" + string(cat)
}

func parseAchComponent(id string) (achComponent, bool) {
	parts := strings.Split(id, ":")
	if len(parts) != 4 || parts[0] != "ach" || !digits(parts[2], 20) {
		return achComponent{}, false
	}
	cat, ok := validAchCategory(parts[3])
	if !ok {
		return achComponent{}, false
	}
	switch achActionKind(parts[1]) {
	case achActTab, achActAll, achActOne:
		return achComponent{Kind: achActionKind(parts[1]), Owner: parts[2], Cat: cat}, true
	}
	return achComponent{}, false
}

func achComponents(owner string, v game.AchievementsView, active game.AchievementCategory) []discordgo.MessageComponent {
	readyByCat := map[game.AchievementCategory]int{}
	var claimable []game.AchievementView
	for _, it := range v.Items {
		if it.State == game.AchReady {
			readyByCat[it.Category]++
			claimable = append(claimable, it)
		}
	}

	var nav discordgo.ActionsRow
	for _, cat := range game.AchievementCategories {
		style := discordgo.SecondaryButton
		if cat == active {
			style = discordgo.PrimaryButton
		}
		nav.Components = append(nav.Components, discordgo.Button{
			Label:    shortChoice(msg.AchCategoryButtonLabel(string(cat), readyByCat[cat])),
			Style:    style,
			CustomID: achTabID(owner, cat),
		})
	}
	nav.Components = append(nav.Components, discordgo.Button{
		Label:    msg.AchClaimAllLabel(v.Ready),
		Style:    discordgo.SuccessButton,
		CustomID: achAllID(owner, active),
		Disabled: v.Ready == 0,
	})
	rows := []discordgo.MessageComponent{nav}

	if len(claimable) > 0 {
		limit := min(len(claimable), 25)
		opts := make([]discordgo.SelectMenuOption, 0, limit)
		for _, it := range claimable[:limit] {
			opts = append(opts, discordgo.SelectMenuOption{
				Label:       shortChoice(it.Name),
				Value:       it.ID,
				Description: shortChoice(msg.AchRewardSummary(achRewardMsg(it.Reward))),
			})
		}
		rows = append(rows, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					MenuType:    discordgo.StringSelectMenu,
					CustomID:    achOneID(owner, active),
					Placeholder: msg.AchSelectPlaceholder,
					Options:     opts,
				},
			},
		})
	}
	return rows
}

func achClaimFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, err error) error {
	text := map[error]string{
		game.ErrUnknownAchievement:      msg.AchErrUnknown,
		game.ErrAchievementLocked:       msg.AchErrLocked,
		game.ErrAchievementClaimed:      msg.AchErrAlreadyClaimed,
		game.ErrNoClaimableAchievements: msg.AchErrNoneClaimable,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
				Author:      embedAuthor(i, msg.AchErrorHeader),
				Description: t,
				Color:       colorError,
			})
		}
	}
	return galihFailure(s, i, user, "achievements "+what, 0, err)
}

func (r *Router) onAchComponent(s *discordgo.Session, i *discordgo.InteractionCreate, ac achComponent) {
	log := r.log.With("component", "ach", "kind", ac.Kind)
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
	if user != ac.Owner {
		_ = replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
			Author:      embedAuthor(i, msg.AchErrorHeader),
			Description: msg.GalihNotYourMenu,
			Color:       colorError,
		})
		return
	}

	var (
		notice  string
		settled []game.TrainDone
	)
	switch ac.Kind {
	case achActTab:
		// Just reload and switch category page.
	case achActAll:
		res, err := r.deps.Game.ClaimAllAchievements(user)
		if err != nil {
			if e := achClaimFailure(s, i, user, "claim_all", err); e != nil {
				log.Error("could not claim all achievements", "err", e)
			}
			return
		}
		names := make([]string, 0, len(res.Claimed))
		for _, c := range res.Claimed {
			names = append(names, c.Name)
		}
		notice = msg.AchClaimNotice(names, achClaimTotalMsg(res))
		settled = res.Settled
	case achActOne:
		vals := i.MessageComponentData().Values
		if len(vals) == 0 {
			_ = replyPrivate(s, i, msg.GalihBadInput)
			return
		}
		res, err := r.deps.Game.ClaimAchievement(user, vals[0])
		if err != nil {
			if e := achClaimFailure(s, i, user, "claim_one", err); e != nil {
				log.Error("could not claim achievement", "err", e)
			}
			return
		}
		names := make([]string, 0, len(res.Claimed))
		for _, c := range res.Claimed {
			names = append(names, c.Name)
		}
		notice = msg.AchClaimNotice(names, achClaimTotalMsg(res))
		settled = res.Settled
	}

	v, err := r.deps.Game.Achievements(user)
	if err != nil {
		if e := galihFailure(s, i, user, "achievements", 0, err); e != nil {
			log.Error("could not load achievements", "err", e)
		}
		return
	}
	v.Settled = append(settled, v.Settled...)
	embed := achEmbed(i, v, ac.Cat, notice)
	if err := updateEmbed(s, i, embed, nil, achComponents(user, v, ac.Cat)); err != nil {
		log.Error("could not update achievements embed", "err", err)
	}
}
