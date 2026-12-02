package discord

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// GameService is what the game commands need from the game. *game.Service satisfies it.
// A nil GameService in Deps means the game is off, and /galih is not even offered.
type GameService interface {
	FirstGalihChoices() []game.Choice
	Start(userID, variant string) (game.Started, error)
}

// addGame registers /galih. Its choices are read from the game once, here, so a new Galih in the catalog shows up after the next start of the bot.
func (r *Router) addGame(g GameService) {
	var choices []*discordgo.ApplicationCommandOptionChoice
	for _, c := range g.FirstGalihChoices() {
		choices = append(choices, &discordgo.ApplicationCommandOptionChoice{Name: shortChoice(c.Title), Value: c.ID})
	}
	r.add(&discordgo.ApplicationCommand{
		Name:        "galih",
		Description: msg.GalihDescription,
		Options: []*discordgo.ApplicationCommandOption{{
			Type: discordgo.ApplicationCommandOptionSubCommand, Name: "start", Description: msg.GalihStartDescription,
			Options: []*discordgo.ApplicationCommandOption{{
				Type: discordgo.ApplicationCommandOptionString, Name: "variant", Description: msg.GalihVariantDescription,
				Required: true, Choices: choices[:min(len(choices), 25)], // Discord allows at most 25 choices
			}},
		}},
	}, r.handleGalih)
}

// shortChoice cuts a choice's name to the 100 characters Discord allows.
func shortChoice(s string) string {
	if r := []rune(s); len(r) > 100 {
		return string(r[:100])
	}
	return s
}

func (r *Router) gameChannel() string { return current(r.deps.GameChannel) }

// handleGalih is every /galih command. Each first checks that it was used in the game channel, then does its part.
func (r *Router) handleGalih(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	switch ch := r.gameChannel(); {
	case ch == "":
		return replyPrivate(s, i, msg.GalihNoChannel)
	case i.ChannelID != ch:
		return replyPrivate(s, i, msg.GalihWrongChannel(ch))
	}
	opts := i.ApplicationCommandData().Options
	if len(opts) == 0 {
		return replyPrivate(s, i, msg.CommandFailed)
	}
	switch opts[0].Name {
	case "start":
		return r.handleGalihStart(s, i, optValue(opts[0].Options, "variant"))
	}
	return replyPrivate(s, i, msg.CommandFailed)
}

// handleGalihStart gives a new player their first Galih. The welcome is public; every refusal is private.
func (r *Router) handleGalihStart(s *discordgo.Session, i *discordgo.InteractionCreate, variant string) error {
	user := userKey(i)
	if user == "" {
		return replyPrivate(s, i, msg.CommandFailed) // not used inside a server
	}
	started, err := r.deps.Game.Start(user, variant)
	switch {
	case errors.Is(err, game.ErrUnknownVariant):
		return replyPrivate(s, i, msg.GalihUnknown)
	case errors.Is(err, player.ErrCorrupt):
		_ = replyPrivate(s, i, msg.GalihSaveDamage)
		return fmt.Errorf("galih start for %s: %w", user, err)
	case errors.Is(err, player.ErrTooNew):
		_ = replyPrivate(s, i, msg.GalihTooNew)
		return fmt.Errorf("galih start for %s: %w", user, err)
	case err != nil:
		_ = replyPrivate(s, i, msg.GalihSaveFailed)
		return fmt.Errorf("galih start for %s: %w", user, err)
	case !started.Created:
		return replyPrivate(s, i, msg.GalihAlready(started.GalihName))
	}
	text := msg.GalihStarted(started.GalihName, started.ItemName)
	if started.Picture == nil {
		return reply(s, i, text+"\n"+msg.GalihNoPicture) // the start already counted; only the picture is missing
	}
	return replyFile(s, i, text, "room.png", started.Picture)
}

// replyFile answers publicly with text and one picture. It can never ping anyone.
func replyFile(s *discordgo.Session, i *discordgo.InteractionCreate, content, name string, png []byte) error {
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content:         content,
			AllowedMentions: nobody(),
			Files:           []*discordgo.File{{Name: name, ContentType: "image/png", Reader: bytes.NewReader(png)}},
		},
	})
}
