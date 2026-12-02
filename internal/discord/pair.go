package discord

import (
	"slices"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/msg"
	"github.com/Nadif243/fancord-bot/internal/rodok"
)

// /rodok and /glaze are the same command with different words: one person does something to another, it is counted per pair,
// spam is limited, and a leaderboard shows who does it most and who gets it most. pairSpec is everything that differs between them,
// so the code below is written once.

// pairSpec describes one pair command and its leaderboard command.
type pairSpec struct {
	command string // "rodok"
	board   string // "rodokboard"
	svc     Rodoker
	// protected says whether the person picked cannot be the target. data is the whole command, which holds the picked member's roles.
	protected func(data discordgo.ApplicationCommandInteractionData, target string) bool
	texts     pairTexts
}

// pairTexts are the words. They come from the msg package, so changing a text never touches this file.
type pairTexts struct {
	Description, OptionDescription, GuildOnly, Self, Bot, Protected string
	Done                                                            func(who, target string, n int) string
	Cooling, Locked                                                 func(wait time.Duration) string

	BoardDescription, BoardOptionDescription, BoardChoiceDoers, BoardChoiceTargets string
	BoardEmpty, BoardOff                                                           string
	BoardTitle                                                                     func(doers bool) string
	BoardLine                                                                      func(rank int, id string, total, people int, doers bool) string
	BoardYou                                                                       func(rank, total int) string
	BoardFooter                                                                    func(total int) string
}

func (r *Router) rodokSpec() pairSpec {
	return pairSpec{
		command: "rodok", board: "rodokboard", svc: r.deps.Rodok,
		protected: func(data discordgo.ApplicationCommandInteractionData, _ string) bool {
			return r.deps.RodokProtectedRole != "" && slices.Contains(pickRoles(data, "user"), r.deps.RodokProtectedRole)
		},
		texts: pairTexts{
			Description: msg.RodokDescription, OptionDescription: msg.RodokOptionDescription,
			GuildOnly: msg.RodokGuildOnly, Self: msg.RodokSelf, Bot: msg.RodokBot, Protected: msg.RodokProtected,
			Done: msg.Rodok, Cooling: msg.RodokCooling, Locked: msg.RodokLocked,
			BoardDescription: msg.RodokBoardDescription, BoardOptionDescription: msg.RodokBoardOptionDescription,
			BoardChoiceDoers: msg.RodokBoardChoiceDoers, BoardChoiceTargets: msg.RodokBoardChoiceTargets,
			BoardEmpty: msg.RodokBoardEmpty, BoardOff: msg.RodokBoardOff,
			BoardTitle: msg.RodokBoardTitle, BoardLine: msg.RodokBoardLine, BoardYou: msg.RodokBoardYou, BoardFooter: msg.RodokBoardFooter,
		},
	}
}

func (r *Router) glazeSpec() pairSpec {
	return pairSpec{
		command: "glaze", board: "glazeboard", svc: r.deps.Glaze,
		protected: func(_ discordgo.ApplicationCommandInteractionData, target string) bool {
			return slices.Contains(r.deps.GlazeProtectedUsers, target)
		},
		texts: pairTexts{
			Description: msg.GlazeDescription, OptionDescription: msg.GlazeOptionDescription,
			GuildOnly: msg.GlazeGuildOnly, Self: msg.GlazeSelf, Bot: msg.GlazeBot, Protected: msg.GlazeProtected,
			Done: msg.Glaze, Cooling: msg.GlazeCooling, Locked: msg.GlazeLocked,
			BoardDescription: msg.GlazeBoardDescription, BoardOptionDescription: msg.GlazeBoardOptionDescription,
			BoardChoiceDoers: msg.GlazeBoardChoiceDoers, BoardChoiceTargets: msg.GlazeBoardChoiceTargets,
			BoardEmpty: msg.GlazeBoardEmpty, BoardOff: msg.GlazeBoardOff,
			BoardTitle: msg.GlazeBoardTitle, BoardLine: msg.GlazeBoardLine, BoardYou: msg.GlazeBoardYou, BoardFooter: msg.GlazeBoardFooter,
		},
	}
}

// addPair registers the command and its leaderboard.
func (r *Router) addPair(p pairSpec) {
	t := p.texts
	r.add(&discordgo.ApplicationCommand{
		Name:        p.command,
		Description: t.Description,
		Options: []*discordgo.ApplicationCommandOption{{
			Type:        discordgo.ApplicationCommandOptionUser,
			Name:        "user",
			Description: t.OptionDescription,
			Required:    true,
		}},
	}, func(s *discordgo.Session, i *discordgo.InteractionCreate) error { return r.handlePair(s, i, p) })

	r.add(&discordgo.ApplicationCommand{
		Name:        p.board,
		Description: t.BoardDescription,
		Options: []*discordgo.ApplicationCommandOption{{
			Type:        discordgo.ApplicationCommandOptionString,
			Name:        "peringkat",
			Description: t.BoardOptionDescription,
			Required:    true,
			Choices: []*discordgo.ApplicationCommandOptionChoice{
				{Name: t.BoardChoiceDoers, Value: boardDoers},
				{Name: t.BoardChoiceTargets, Value: boardTargets},
			},
		}},
	}, func(s *discordgo.Session, i *discordgo.InteractionCreate) error { return r.handlePairBoard(s, i, p) })
}

// handlePair answers "A did it to B Nx". Answers are public but ping nobody (see reply). The playful refusals for self, bot and protected people are public too, like the normal answer; only the spam messages (cooldown, lockout) are private, so a spammer does not fill the channel.
func (r *Router) handlePair(s *discordgo.Session, i *discordgo.InteractionCreate, p pairSpec) error {
	if p.svc == nil {
		return replyPrivate(s, i, msg.CollabLinkOff)
	}
	data := i.ApplicationCommandData()
	target, isBot := pickUser(data, "user")
	text, public, err := pairAnswer(p.svc, p.texts, userKey(i), target, isBot, p.protected(data, target))
	if err != nil {
		// The count is right for this run but could not be saved.
		r.log.Error("could not save the counts", "command", p.command, "err", err)
	}
	if public {
		return reply(s, i, text)
	}
	return replyPrivate(s, i, text)
}

// The two values of the leaderboard's choice.
const (
	boardDoers   = "pelaku"
	boardTargets = "korban"
)

// boardSize is how many people the leaderboard lists.
const boardSize = 10

// boardColor is the colour of the embed's stripe (a warm red).
const boardColor = 0xE8505B

// handlePairBoard shows the leaderboard as an embed. Like the normal answer it is public, and the mentions in it show names without pinging anyone.
func (r *Router) handlePairBoard(s *discordgo.Session, i *discordgo.InteractionCreate, p pairSpec) error {
	board, ok := p.svc.(rodok.Board) // false too when there is no counter at all
	if !ok {
		return replyPrivate(s, i, p.texts.BoardOff)
	}
	embed := pairBoardEmbed(board, p.texts, optValue(i.ApplicationCommandData().Options, "peringkat") == boardDoers, userKey(i))
	if embed == nil {
		return reply(s, i, p.texts.BoardEmpty)
	}
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}, AllowedMentions: nobody()},
	})
}

// pairBoardEmbed builds the leaderboard; nil when nobody has done it yet.
// viewer is whoever asked: when they are not on the list, their own place is shown under it.
func pairBoardEmbed(b rodok.Board, t pairTexts, doers bool, viewer string) *discordgo.MessageEmbed {
	role := rodok.Targets
	if doers {
		role = rodok.Doers
	}
	top := b.Top(role, boardSize)
	if len(top) == 0 {
		return nil
	}
	var lines []string
	onList := false
	for n, e := range top {
		lines = append(lines, t.BoardLine(n+1, e.ID, e.Total, e.People, doers))
		if e.ID == viewer {
			onList = true
		}
	}
	text := strings.Join(lines, "\n")
	if viewer != "" && !onList {
		if rank, e, ok := b.Rank(role, viewer); ok {
			text += "\n\n" + t.BoardYou(rank, e.Total)
		}
	}
	return &discordgo.MessageEmbed{
		Title:       t.BoardTitle(doers),
		Description: text,
		Color:       boardColor,
		Footer:      &discordgo.MessageEmbedFooter{Text: t.BoardFooter(b.Total())},
	}
}

// pairAnswer decides what to say. public is false only for the spam messages and the "not in a server" case. An error only means the count could not be saved; the text is still right.
func pairAnswer(r Rodoker, t pairTexts, actor, target string, targetIsBot, targetProtected bool) (text string, public bool, err error) {
	if actor == "" || target == "" { // a direct message: there is no server member
		return t.GuildOnly, false, nil
	}
	// These three are refused before the limiter, so they use up nothing.
	if target == actor {
		return t.Self, true, nil
	}
	if targetIsBot {
		return t.Bot, true, nil
	}
	if targetProtected {
		return t.Protected, true, nil
	}

	res, err := r.Do(actor, target)
	switch res.Outcome {
	case rodok.Cooling:
		return t.Cooling(res.Wait), false, err
	case rodok.Locked:
		return t.Locked(res.Wait), false, err
	}
	return t.Done(actor, target, res.Count), true, err
}
