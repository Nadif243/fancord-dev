package discord

import (
	"errors"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

// handleRoomSets answers /room sets publicly with owner-locked reward claim controls.
func (r *Router) handleRoomSets(s *discordgo.Session, i *discordgo.InteractionCreate, user string) error {
	v, err := r.deps.Game.Sets(user)
	if err != nil {
		return roomFailure(s, i, user, "sets", err)
	}
	embed := setsEmbed(i, v, "")
	return replyEmbed(s, i, embed, false, nil, setsComponents(user, v))
}

// handleRoomApplySet answers /room applyset publicly with the newly decorated room picture.
func (r *Router) handleRoomApplySet(s *discordgo.Session, i *discordgo.InteractionCreate, user string, roomIdx int, setID string) error {
	res, err := r.deps.Game.ApplySet(user, setID, roomIdx)
	if err != nil {
		return roomFailure(s, i, user, "applyset", err)
	}
	embed, files := roomApplySetEmbed(i, res)
	return replyEmbed(s, i, embed, false, files, nil)
}

func setsEmbed(i *discordgo.InteractionCreate, v game.SetsView, notice string) *discordgo.MessageEmbed {
	color := colorRoom
	if v.Ready > 0 {
		color = colorShop
	}
	footer := msg.SetFooter
	if v.Total > 0 && v.Claimed == v.Total {
		footer = msg.SetFooterAllClaimed
	}
	fields := make([]*discordgo.MessageEmbedField, 0, len(v.Sets)+2)
	for _, sv := range v.Sets {
		items := make([]msg.SetItemShown, 0, len(sv.Items))
		for _, it := range sv.Items {
			items = append(items, msg.SetItemShown{Name: it.Name, Owned: it.Owned})
		}
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:  msg.SetFieldName(sv.Name, sv.Owned, sv.Total, int(sv.State)),
			Value: msg.SetFieldValue(items, int(sv.State), achRewardMsg(sv.Reward)),
		})
	}
	if s := msg.RoomSettled(collectedText(v.Settled)); s != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.SetEmbedHeader),
		Description: msg.SetSummaryDesc(notice, v.Completed, v.Total, v.Ready),
		Color:       color,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: footer},
	}
	// If opening /room sets also unlocked a regular achievement (from settled training), show it.
	var achOnly []game.AchievementUnlocked
	for _, u := range v.Unlocked {
		if !u.IsSet {
			achOnly = append(achOnly, u)
		}
	}
	appendUnlockedField(embed, achOnly)
	return embed
}

func roomApplySetEmbed(i *discordgo.InteractionCreate, res game.ApplySetResult) (*discordgo.MessageEmbed, []embedFile) {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.SetApplyHeader),
		Description: msg.RoomSetApplied(res.SetName, res.Room, res.PickedUp, res.PlacedCount, res.DecorCount, res.MovedGalih),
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

// ---- interactive /room sets components (Claim All + single-set claim select menu) ----

type setActionKind string

const (
	setActAll setActionKind = "all"
	setActOne setActionKind = "one"
)

type setComponent struct {
	Kind  setActionKind
	Owner string
}

func setAllID(owner string) string { return "set:all:" + owner }
func setOneID(owner string) string { return "set:one:" + owner }

func parseSetComponent(id string) (setComponent, bool) {
	parts := strings.Split(id, ":")
	if len(parts) != 3 || parts[0] != "set" || !digits(parts[2], 20) {
		return setComponent{}, false
	}
	switch setActionKind(parts[1]) {
	case setActAll, setActOne:
		return setComponent{Kind: setActionKind(parts[1]), Owner: parts[2]}, true
	}
	return setComponent{}, false
}

func setsComponents(owner string, v game.SetsView) []discordgo.MessageComponent {
	var claimable []game.SetView
	for _, sv := range v.Sets {
		if sv.State == game.AchReady {
			claimable = append(claimable, sv)
		}
	}
	if len(claimable) == 0 {
		return []discordgo.MessageComponent{}
	}
	rows := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					Label:    msg.SetClaimAllLabel(len(claimable)),
					Style:    discordgo.SuccessButton,
					CustomID: setAllID(owner),
				},
			},
		},
	}
	limit := min(len(claimable), 25)
	opts := make([]discordgo.SelectMenuOption, 0, limit)
	for _, sv := range claimable[:limit] {
		opts = append(opts, discordgo.SelectMenuOption{
			Label:       shortChoice(sv.Name),
			Value:       sv.ID,
			Description: shortChoice(msg.AchRewardSummary(achRewardMsg(sv.Reward))),
		})
	}
	rows = append(rows, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.SelectMenu{
				MenuType:    discordgo.StringSelectMenu,
				CustomID:    setOneID(owner),
				Placeholder: msg.SetSelectPlaceholder,
				Options:     opts,
			},
		},
	})
	return rows
}

func setClaimFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, err error) error {
	text := map[error]string{
		game.ErrUnknownSet:        msg.SetErrUnknown,
		game.ErrSetIncomplete:     msg.SetErrIncomplete,
		game.ErrSetAlreadyClaimed: msg.SetErrAlreadyClaimed,
		game.ErrNoClaimableSets:   msg.SetErrNoneClaimable,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
				Author:      embedAuthor(i, msg.SetErrorHeader),
				Description: t,
				Color:       colorError,
			})
		}
	}
	return galihFailure(s, i, user, "room sets "+what, 0, err)
}

func (r *Router) onSetComponent(s *discordgo.Session, i *discordgo.InteractionCreate, sc setComponent) {
	log := r.log.With("component", "set", "kind", sc.Kind)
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
			Author:      embedAuthor(i, msg.SetErrorHeader),
			Description: msg.GalihNotYourMenu,
			Color:       colorError,
		})
		return
	}

	var (
		res game.AchievementClaimResult
		err error
	)
	switch sc.Kind {
	case setActAll:
		res, err = r.deps.Game.ClaimAllSets(user)
	case setActOne:
		vals := i.MessageComponentData().Values
		if len(vals) == 0 {
			_ = replyPrivate(s, i, msg.GalihBadInput)
			return
		}
		res, err = r.deps.Game.ClaimSet(user, vals[0])
	}
	if err != nil {
		if e := setClaimFailure(s, i, user, string(sc.Kind), err); e != nil {
			log.Error("could not claim set reward", "err", e)
		}
		return
	}
	names := make([]string, 0, len(res.Claimed))
	for _, c := range res.Claimed {
		names = append(names, c.Name)
	}
	notice := msg.SetClaimNotice(names, achClaimTotalMsg(res))

	v, err := r.deps.Game.Sets(user)
	if err != nil {
		if e := galihFailure(s, i, user, "room sets", 0, err); e != nil {
			log.Error("could not reload sets", "err", e)
		}
		return
	}
	v.Settled = append(res.Settled, v.Settled...)
	v.Unlocked = append(res.Unlocked, v.Unlocked...)
	embed := setsEmbed(i, v, notice)
	if err := updateEmbed(s, i, embed, nil, setsComponents(user, v)); err != nil {
		log.Error("could not update sets embed", "err", err)
	}
}
