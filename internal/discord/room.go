package discord

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// publicRoomAnswers lists which /room commands answer in front of everybody. Looking at a room is for showing off; decorating is the player's own business and stays private.
// To change who sees what, change this one list.
var publicRoomAnswers = map[string]bool{"view": true}

// addRoom registers /room, the commands for looking at rooms and decorating them.
func (r *Router) addRoom() {
	sub := func(name, description string, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: description, Options: options}
	}
	one := 1.0
	tile := func(name, description string) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: name, Description: description, Required: true, MinValue: &one, MaxValue: float64(player.Grid)}
	}
	roomNumber := func() *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "room", Description: msg.RoomRoomOption, MinValue: &one, MaxValue: float64(player.MaxRooms)}
	}
	style := &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "style", Description: msg.RoomStyleOption, Required: true, Autocomplete: true}
	r.add(&discordgo.ApplicationCommand{
		Name:        "room",
		Description: msg.RoomDescription,
		Options: []*discordgo.ApplicationCommandOption{
			sub("view", msg.RoomViewDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionUser, Name: "user", Description: msg.RoomViewUserOption},
				roomNumber(),
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionBoolean, Name: "grid", Description: msg.RoomViewGridOption},
			),
			sub("place", msg.RoomPlaceDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "item", Description: msg.RoomItemOption, Required: true, Autocomplete: true},
				tile("x", msg.RoomXOption), tile("y", msg.RoomYOption), roomNumber()),
			sub("move", msg.RoomMoveDescription,
				tile("x", msg.RoomFromXOption), tile("y", msg.RoomFromYOption), tile("to_x", msg.RoomToXOption), tile("to_y", msg.RoomToYOption), roomNumber()),
			sub("pickup", msg.RoomPickupDescription, tile("x", msg.RoomFromXOption), tile("y", msg.RoomFromYOption), roomNumber()),
			sub("floor", msg.RoomFloorDescription, style, roomNumber()),
			sub("wall", msg.RoomWallDescription, style, roomNumber()),
		},
	}, r.handleRoom)
	r.suggest["room"] = r.roomChoices
}

// handleRoom is every /room command. Each first checks that it was used in the game channel.
func (r *Router) handleRoom(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	if ok, err := r.inGameChannel(s, i); !ok {
		return err
	}
	opts := i.ApplicationCommandData().Options
	user := userKey(i)
	if len(opts) == 0 || user == "" {
		return replyPrivate(s, i, msg.CommandFailed)
	}
	sub, args := opts[0].Name, opts[0].Options
	room := roomIndex(args)
	g := r.deps.Game
	switch sub {
	case "view":
		owner := user
		if o := optUser(args, "user"); o != "" {
			owner = o
		}
		look, err := g.Look(user, owner, room, optBool(args, "grid"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		shown := msg.RoomShown{
			Owner: look.Owner, Mine: look.Mine, Room: look.Room, Rooms: look.Rooms, Floor: look.FloorName, Wall: look.WallName,
			FreeTiles: look.FreeTiles, Grid: optBool(args, "grid"),
		}
		for _, p := range look.Items {
			shown.Pieces = append(shown.Pieces, msg.RoomPiece{Name: p.Name, X: p.X, Y: p.Y, W: p.W, D: p.D})
		}
		return roomSay(s, i, sub, true, msg.RoomView(shown, collectedText(look.Settled)), look.Picture)
	case "place":
		res, err := g.Place(user, room, optValue(args, "item"), intArg(args, "x"), intArg(args, "y"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, res.Changed, msg.RoomPlaced(res.ItemName, res.X, res.Y, res.Room, collectedText(res.Settled)), res.Picture)
	case "move":
		res, err := g.Move(user, room, intArg(args, "x"), intArg(args, "y"), intArg(args, "to_x"), intArg(args, "to_y"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, res.Changed, msg.RoomMoved(res.ItemName, res.X, res.Y, res.Room, res.Changed, collectedText(res.Settled)), res.Picture)
	case "pickup":
		res, err := g.PickUp(user, room, intArg(args, "x"), intArg(args, "y"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, res.Changed, msg.RoomPickedUp(res.ItemName, res.Room, collectedText(res.Settled)), res.Picture)
	case "floor", "wall":
		kind := catalog.Floor
		if sub == "wall" {
			kind = catalog.Wall
		}
		res, err := g.SetStyle(user, room, kind, optValue(args, "style"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, res.Changed, msg.RoomStyleSet(sub == "wall", res.ItemName, res.Room, res.Changed, collectedText(res.Settled)), res.Picture)
	}
	return replyPrivate(s, i, msg.CommandFailed)
}

// roomIndex is the room the command is about, counted from 0. Without the option it is the first one.
func roomIndex(opts []*discordgo.ApplicationCommandInteractionDataOption) int {
	for _, o := range opts {
		if o.Name == "room" {
			return intOption(o) - 1
		}
	}
	return 0
}

func intArg(opts []*discordgo.ApplicationCommandInteractionDataOption, name string) int {
	for _, o := range opts {
		if o.Name == name {
			return intOption(o)
		}
	}
	return 0
}

func optBool(opts []*discordgo.ApplicationCommandInteractionDataOption, name string) bool {
	for _, o := range opts {
		if o.Name == name {
			v, _ := o.Value.(bool)
			return v
		}
	}
	return false
}

// optUser is the ID of the member picked in a user option of a subcommand, or "".
func optUser(opts []*discordgo.ApplicationCommandInteractionDataOption, name string) string {
	return optValue(opts, name)
}

// roomSay answers with the text and the picture of the room. Public only when the command is on the public list and it really did something.
func roomSay(s *discordgo.Session, i *discordgo.InteractionCreate, command string, happened bool, text string, png []byte) error {
	private := !(happened && publicRoomAnswers[command])
	data := &discordgo.InteractionResponseData{Content: text, AllowedMentions: nobody()}
	if private {
		data.Flags = discordgo.MessageFlagsEphemeral
	}
	if png == nil {
		data.Content += "\n" + msg.GalihNoPicture
	} else {
		data.Files = []*discordgo.File{{Name: "room.png", ContentType: "image/png", Reader: bytes.NewReader(png)}}
	}
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource, Data: data})
}

// roomFailure answers a refused room change with its own private sentence. Only a real fault (a damaged or unsaveable record) comes back as an error to log.
func roomFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, err error) error {
	text := map[error]string{
		game.ErrNotStarted:    msg.GalihNotStarted,
		game.ErrNoSuchPlayer:  msg.RoomNoSuchPlayer,
		game.ErrNoSuchRoom:    msg.RoomNoSuchRoom,
		game.ErrNotFurniture:  msg.RoomNotFurniture,
		game.ErrNotOwned:      msg.RoomNotOwned,
		game.ErrOutOfRoom:     msg.RoomOutOfRoom,
		game.ErrBlocked:       msg.RoomBlocked,
		game.ErrNoStanding:    msg.RoomNoStanding(player.MaxGalih),
		game.ErrNothingThere:  msg.RoomNothingThere,
		game.ErrNotAStyle:     msg.RoomNotAStyle,
		game.ErrStyleNotOwned: msg.RoomStyleNotOwned,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyPrivate(s, i, t)
		}
	}
	return galihFailure(s, i, user, "room "+what, 0, err)
}

// roomChoices offers what can be typed into the item or style option: what the player owns that can go there.
func (r *Router) roomChoices(i *discordgo.InteractionCreate) []*discordgo.ApplicationCommandOptionChoice {
	user, opts := userKey(i), i.ApplicationCommandData().Options
	if r.deps.Game == nil || user == "" || len(opts) == 0 {
		return nil
	}
	var typed, focused string
	for _, o := range opts[0].Options {
		if o.Focused {
			focused = o.Name
			typed, _ = o.Value.(string)
		}
	}
	var list []game.OwnedItem
	var err error
	switch {
	case opts[0].Name == "place" && focused == "item":
		list, err = r.deps.Game.Unplaced(user)
	case opts[0].Name == "floor" && focused == "style":
		list, err = r.deps.Game.Styles(user, catalog.Floor)
	case opts[0].Name == "wall" && focused == "style":
		list, err = r.deps.Game.Styles(user, catalog.Wall)
	default:
		return nil
	}
	if err != nil {
		return nil // nothing to offer; never break typing
	}
	typed = strings.ToLower(strings.TrimSpace(typed))
	var out []*discordgo.ApplicationCommandOptionChoice
	for _, it := range list {
		if typed != "" && !strings.Contains(strings.ToLower(it.Name), typed) && !strings.Contains(it.ID, typed) {
			continue
		}
		out = append(out, &discordgo.ApplicationCommandOptionChoice{Name: shortChoice(fmt.Sprintf("%s ×%d", it.Name, it.Count)), Value: it.ID})
		if len(out) == 25 { // Discord allows at most 25 choices
			break
		}
	}
	return out
}
