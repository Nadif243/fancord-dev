package discord

import (
	"bytes"
	"fmt"

	"github.com/bwmarrin/discordgo"
)

// Embed accent colors taken from the Galih palette (assets/palette.txt), so every game embed matches the pixel art.
const (
	colorGalih = 0xF299BC // sakura: /galih daily loop, status and care
	colorRoom  = 0xB4B274 // tatami: /room views and decorating
	colorShop  = 0xE8A94D // lantern: /shop views and purchases
	colorGacha = 0x7466A3 // twilight: /gacha info, common pulls and crafting
	colorRare  = 0xE0399A // gem_magenta: rare pulls and waiting rare Galih
	colorWarn  = 0xFE682B // ember: swap and extract confirmation warnings
	colorError = 0xB5390F // rust: private refusals and errors
)

// embedFile is one PNG image sent alongside an embed and referenced through attachment://<Name>.
type embedFile struct {
	Name string
	PNG  []byte
}

// embedAuthor builds the Tatsu-style header line ("Title • [ username ]") with the member's avatar when available.
func embedAuthor(i *discordgo.InteractionCreate, title string) *discordgo.MessageEmbedAuthor {
	name := userName(i)
	if name != "" {
		title = fmt.Sprintf("%s • [ %s ]", title, name)
	}
	return &discordgo.MessageEmbedAuthor{
		Name:    title,
		IconURL: userAvatarURL(i),
	}
}

// userAvatarURL returns the invoking member's avatar URL, or "" when Discord did not include one.
func userAvatarURL(i *discordgo.InteractionCreate) string {
	if i == nil || i.Member == nil {
		return ""
	}
	if i.Member.Avatar != "" {
		return i.Member.AvatarURL("64")
	}
	if i.Member.User != nil {
		return i.Member.User.AvatarURL("64")
	}
	return ""
}

// attachImage wires an attached PNG into an embed's main image slot and returns the file to send.
// When png is empty, the embed is left unchanged and ok is false.
func attachImage(embed *discordgo.MessageEmbed, name string, png []byte) (embedFile, bool) {
	if len(png) == 0 {
		return embedFile{}, false
	}
	embed.Image = &discordgo.MessageEmbedImage{URL: "attachment://" + name}
	return embedFile{Name: name, PNG: png}, true
}

// attachThumb wires an attached PNG into an embed's thumbnail slot and returns the file to send.
// When png is empty, the embed is left unchanged and ok is false.
func attachThumb(embed *discordgo.MessageEmbed, name string, png []byte) (embedFile, bool) {
	if len(png) == 0 {
		return embedFile{}, false
	}
	embed.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: "attachment://" + name}
	return embedFile{Name: name, PNG: png}, true
}

func discordFiles(list []embedFile) []*discordgo.File {
	if len(list) == 0 {
		return nil
	}
	out := make([]*discordgo.File, 0, len(list))
	for _, f := range list {
		if len(f.PNG) == 0 {
			continue
		}
		out = append(out, &discordgo.File{
			Name:        f.Name,
			ContentType: "image/png",
			Reader:      bytes.NewReader(f.PNG),
		})
	}
	return out
}

// replyEmbed answers an interaction with one embed, optional PNG attachments and optional components.
// It never pings anyone.
func replyEmbed(s *discordgo.Session, i *discordgo.InteractionCreate, embed *discordgo.MessageEmbed, private bool, files []embedFile, rows []discordgo.MessageComponent) error {
	data := &discordgo.InteractionResponseData{
		Embeds:          []*discordgo.MessageEmbed{embed},
		AllowedMentions: nobody(),
		Components:      rows,
		Files:           discordFiles(files),
	}
	if private {
		data.Flags = discordgo.MessageFlagsEphemeral
	}
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: data,
	})
}

// replyEmbedPrivate answers privately with a single embed and no attachments or components.
func replyEmbedPrivate(s *discordgo.Session, i *discordgo.InteractionCreate, embed *discordgo.MessageEmbed) error {
	return replyEmbed(s, i, embed, true, nil, nil)
}

// updateEmbed replaces the message under a button or select menu with a new embed, attachments and components.
// Any previous attachments are cleared so Discord replaces the picture cleanly instead of stacking old ones beside it.
// Pass an empty non-nil slice for rows to remove existing components.
func updateEmbed(s *discordgo.Session, i *discordgo.InteractionCreate, embed *discordgo.MessageEmbed, files []embedFile, rows []discordgo.MessageComponent) error {
	none := []*discordgo.MessageAttachment{}
	data := &discordgo.InteractionResponseData{
		Content:         "",
		Embeds:          []*discordgo.MessageEmbed{embed},
		AllowedMentions: nobody(),
		Components:      rows,
		Attachments:     &none,
		Files:           discordFiles(files),
	}
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: data,
	})
}
