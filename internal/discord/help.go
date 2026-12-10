package discord

import (
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/msg"
)

const (
	helpPageGalih     = "galih"
	helpPageRoom      = "room"
	helpPageShop      = "shop"
	helpPageCommunity = "community"
	helpPageStaff     = "staff"
)

func (r *Router) helpPages(inStaff bool) []string {
	var pages []string
	if r.deps.Game != nil {
		pages = append(pages, helpPageGalih, helpPageRoom, helpPageShop)
	}
	pages = append(pages, helpPageCommunity)
	if inStaff {
		pages = append(pages, helpPageStaff)
	}
	return pages
}

func (r *Router) addHelp() {
	var choices []*discordgo.ApplicationCommandOptionChoice
	for _, p := range r.helpPages(false) { // never expose the staff choice globally outside #staff
		choices = append(choices, &discordgo.ApplicationCommandOptionChoice{
			Name:  msg.HelpPageTitle(p),
			Value: p,
		})
	}
	r.add(&discordgo.ApplicationCommand{
		Name:        "help",
		Description: msg.HelpDescription,
		Options: []*discordgo.ApplicationCommandOption{{
			Type:        discordgo.ApplicationCommandOptionString,
			Name:        "page",
			Description: msg.HelpPageOption,
			Choices:     choices,
		}},
	}, r.handleHelp)
}

func (r *Router) normalizeHelpPage(requested string, inStaff bool) string {
	pages := r.helpPages(inStaff)
	for _, p := range pages {
		if p == requested {
			return p
		}
	}
	return pages[0]
}

func (r *Router) handleHelp(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	inStaff := r.inDevChannel(i)
	page := r.normalizeHelpPage(optValue(i.ApplicationCommandData().Options, "page"), inStaff)
	return replyEmbed(s, i, r.helpEmbed(i, page, inStaff), false, nil, r.helpButtons(page, inStaff))
}

func (r *Router) helpEmbed(i *discordgo.InteractionCreate, page string, inStaff bool) *discordgo.MessageEmbed {
	var (
		sections []msg.HelpPageSection
		desc     string
		color    = colorGalih
	)
	switch page {
	case helpPageGalih:
		sections = msg.HelpGalihSections()
		desc = msg.HelpGameNote(r.gameChannel())
		color = colorGalih
	case helpPageRoom:
		sections = msg.HelpRoomSections()
		desc = msg.HelpGameNote(r.gameChannel())
		color = colorRoom
	case helpPageShop:
		sections = msg.HelpShopSections()
		desc = msg.HelpGameNote(r.gameChannel())
		color = colorShop
	case helpPageStaff:
		sections = msg.HelpStaffSections(r.deps.Game != nil, r.deps.Roles != nil, r.deps.GameClock != nil)
		color = colorGacha
	default:
		sections = msg.HelpCommunitySections(r.deps.Glaze != nil)
		color = colorGacha
	}

	fields := make([]*discordgo.MessageEmbedField, 0, len(sections))
	for _, sec := range sections {
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:  sec.Heading,
			Value: msg.HelpBody(sec.Lines),
		})
	}
	footer := msg.HelpFooterPublic
	if inStaff {
		footer = msg.HelpFooterStaff
	}
	return &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.HelpEmbedHeader),
		Title:       msg.HelpPageTitle(page),
		Description: desc,
		Color:       color,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: footer},
	}
}

func helpButtonID(page string) string { return "help:" + page }

func parseHelpButton(id string) (string, bool) {
	page, ok := strings.CutPrefix(id, "help:")
	if !ok {
		return "", false
	}
	switch page {
	case helpPageGalih, helpPageRoom, helpPageShop, helpPageCommunity, helpPageStaff:
		return page, true
	}
	return "", false
}

func (r *Router) helpButtons(active string, inStaff bool) []discordgo.MessageComponent {
	var row discordgo.ActionsRow
	for _, page := range r.helpPages(inStaff) {
		style := discordgo.SecondaryButton
		if page == active {
			style = discordgo.PrimaryButton
		}
		row.Components = append(row.Components, discordgo.Button{
			Label:    msg.HelpPageTitle(page),
			Style:    style,
			CustomID: helpButtonID(page),
		})
	}
	return []discordgo.MessageComponent{row}
}

func (r *Router) onHelpButton(s *discordgo.Session, i *discordgo.InteractionCreate, requested string) {
	log := r.log.With("button", "help", "page", requested)
	defer recoverButton(s, i, log, msg.CommandFailed)
	inStaff := r.inDevChannel(i)
	page := r.normalizeHelpPage(requested, inStaff)
	if err := updateEmbed(s, i, r.helpEmbed(i, page, inStaff), nil, r.helpButtons(page, inStaff)); err != nil {
		log.Error("could not update help embed", "err", err)
	}
}
