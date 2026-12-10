package discord

import (
	"errors"
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
)

// PostStreamLive sends a quiet (no-ping) embed to the #game channel when Yuura goes live.
func PostStreamLive(s *discordgo.Session, channelID, title, url string) error {
	if channelID == "" {
		return nil
	}
	_, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		AllowedMentions: nobody(),
		Embeds: []*discordgo.MessageEmbed{{
			Title:       msg.StreamLiveTitle,
			Description: msg.StreamLiveDesc(title, url),
			Color:       colorRare,
			Footer:      &discordgo.MessageEmbedFooter{Text: msg.StreamLiveFooter},
		}},
	})
	return err
}

// PostStreamEnded sends a quiet (no-ping) embed to #game with a Claim button when Yuura's stream ends.
func PostStreamEnded(s *discordgo.Session, channelID, videoID, title, url string, info game.StreamRewardInfo) error {
	if channelID == "" {
		return nil
	}
	_, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		AllowedMentions: nobody(),
		Embeds: []*discordgo.MessageEmbed{{
			Title:       msg.StreamEndedTitle,
			Description: msg.StreamEndedDesc(title, url, info.BondMin, info.BondMax, info.FragmentsMin, info.FragmentsMax),
			Color:       colorGalih,
			Footer:      &discordgo.MessageEmbedFooter{Text: msg.StreamClaimFooter(info.ClaimDays)},
		}},
		Components: []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{
						Label:    msg.StreamButtonClaim,
						Style:    discordgo.SuccessButton,
						CustomID: game.StreamButtonID(game.StreamKindNormal, videoID),
					},
				},
			},
		},
	})
	return err
}

// PostRecapCollab sends a celebratory (no-ping) embed to #game with a Claim button for a confirmed weekly-recap collab (e.g. CHAER1Sé, YuuGuRe).
func PostRecapCollab(s *discordgo.Session, channelID, videoID, group, title, url string, info game.StreamRewardInfo) error {
	if channelID == "" {
		return nil
	}
	_, err := s.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		AllowedMentions: nobody(),
		Embeds: []*discordgo.MessageEmbed{{
			Title:       msg.StreamCollabTitle(group),
			Description: msg.StreamCollabDesc(group, title, url),
			Color:       colorRare,
			Fields: []*discordgo.MessageEmbedField{
				{
					Name:  msg.StreamFieldReward,
					Value: msg.StreamCollabRewardSummary(info.CollabCoins, info.CollabTickets, info.CollabFood, info.CollabFoodCnt),
				},
			},
			Footer: &discordgo.MessageEmbedFooter{Text: msg.StreamClaimFooter(info.ClaimDays)},
		}},
		Components: []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{
						Label:    msg.StreamButtonCollab,
						Style:    discordgo.PrimaryButton,
						CustomID: game.StreamButtonID(game.StreamKindCollab, videoID),
					},
				},
			},
		},
	})
	return err
}

// onStreamButton handles clicks on "Klaim Hadiah" / "Klaim Hadiah Collab" buttons posted in #game.
// Because the button is shared by all players, replies are always new messages (never editing the announcement itself).
func (r *Router) onStreamButton(s *discordgo.Session, i *discordgo.InteractionCreate, kind, videoID string) {
	log := r.log.With("button", "stream", "kind", kind, "video", videoID)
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

	res, err := r.deps.Game.ClaimStreamReward(user, kind, videoID)
	if err != nil {
		if e := streamClaimFailure(s, i, user, err); e != nil {
			log.Error("could not claim stream reward", "err", e)
		}
		return
	}

	embed, files := r.streamClaimEmbed(i, res)
	if err := replyEmbed(s, i, embed, false, files, nil); err != nil {
		log.Error("could not send stream claim embed", "err", err)
	}
}

func streamClaimFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user string, err error) error {
	text := map[error]string{
		game.ErrNotStarted:           msg.GalihNotStarted,
		game.ErrStreamAlreadyClaimed: msg.StreamAlreadyClaimed,
		game.ErrStreamExpired:        msg.StreamExpired,
		game.ErrStreamNotFound:       msg.StreamNotFound,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
				Author:      embedAuthor(i, msg.StreamErrorHeader),
				Description: t,
				Color:       colorError,
			})
		}
	}
	return galihFailure(s, i, user, "stream claim", 0, err)
}

func (r *Router) streamClaimEmbed(i *discordgo.InteractionCreate, res game.StreamClaimResult) (*discordgo.MessageEmbed, []embedFile) {
	var files []embedFile
	if res.Kind == game.StreamKindCollab {
		header := msg.StreamCollabHeader
		if res.Group != "" {
			header = msg.StreamCollabHeader + " " + res.Group
		}
		fields := []*discordgo.MessageEmbedField{}
		if res.Coins > 0 {
			fields = append(fields, &discordgo.MessageEmbedField{
				Name: msg.GalihFieldCoins, Value: fmt.Sprintf("+%d (total %d)", res.Coins, res.CoinsLeft), Inline: true,
			})
		}
		if res.Tickets > 0 {
			fields = append(fields, &discordgo.MessageEmbedField{
				Name: msg.GachaFieldTickets, Value: fmt.Sprintf("+%d", res.Tickets), Inline: true,
			})
		}
		if res.FoodName != "" && res.FoodCount > 0 {
			fields = append(fields, &discordgo.MessageEmbedField{
				Name: msg.GalihFieldFoods, Value: fmt.Sprintf("+%d %s", res.FoodCount, res.FoodName), Inline: true,
			})
		}
		if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
			fields = append(fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
		}
		embed := &discordgo.MessageEmbed{
			Author:      embedAuthor(i, header),
			Description: msg.StreamClaimCollabDesc(res.Group, res.Title),
			Color:       colorRare,
			Fields:      fields,
		}
		appendUnlockedField(embed, res.Unlocked)
		if r.deps.Game != nil {
			if f, ok := attachThumb(embed, "token.png", r.deps.Game.ItemPreview(catalog.PullToken)); ok {
				files = append(files, f)
			}
		}
		return embed, files
	}

	// Normal stream claim
	lines := make([]msg.StreamGalihLine, 0, len(res.Galih))
	for _, g := range res.Galih {
		lines = append(lines, msg.StreamGalihLine{
			Name: g.Name, Points: g.Points, LevelsGained: g.LevelsGained,
			Level: g.Level, Progress: g.Progress, Need: g.Need,
		})
	}
	fields := []*discordgo.MessageEmbedField{
		{Name: msg.GalihFieldFrags, Value: fmt.Sprintf("+%d (total %d)", res.Fragments, res.FragTotal), Inline: true},
		{Name: msg.StreamFieldTeamBond, Value: msg.StreamClaimTeamLines(lines)},
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.StreamClaimHeader),
		Description: msg.StreamClaimNormalDesc(res.Title, res.Bond, res.Fragments),
		Color:       colorGalih,
		Fields:      fields,
	}
	appendUnlockedField(embed, res.Unlocked)
	if r.deps.Game != nil && len(res.Galih) > 0 {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Galih[0].Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}
