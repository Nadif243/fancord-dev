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
var publicRoomAnswers = map[string]bool{"view": true, "house": true}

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
	cell := func(name, description string, max int) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: name, Description: description, Required: true, MinValue: &one, MaxValue: float64(max)}
	}
	wallOption := func() *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "wall", Description: msg.RoomWallOption, Required: true,
			Choices: []*discordgo.ApplicationCommandOptionChoice{
				{Name: msg.RoomWallLeftChoice, Value: player.WallLeft}, {Name: msg.RoomWallRightChoice, Value: player.WallRight},
			}}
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
			sub("house", msg.RoomHouseDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionUser, Name: "user", Description: msg.RoomViewUserOption},
			),
			sub("place", msg.RoomPlaceDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "item", Description: msg.RoomItemOption, Required: true, Autocomplete: true},
				tile("x", msg.RoomXOption), tile("y", msg.RoomYOption), roomNumber()),
			sub("move", msg.RoomMoveDescription,
				tile("x", msg.RoomFromXOption), tile("y", msg.RoomFromYOption), tile("to_x", msg.RoomToXOption), tile("to_y", msg.RoomToYOption), roomNumber()),
			sub("pickup", msg.RoomPickupDescription, tile("x", msg.RoomFromXOption), tile("y", msg.RoomFromYOption), roomNumber()),
			sub("hang", msg.RoomHangDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "item", Description: msg.RoomDecorOption, Required: true, Autocomplete: true},
				wallOption(), cell("column", msg.RoomColumnOption, player.Grid), cell("row", msg.RoomRowOption, player.WallRows), roomNumber()),
			sub("unhang", msg.RoomUnhangDescription,
				wallOption(), cell("column", msg.RoomColumnOption, player.Grid), cell("row", msg.RoomRowOption, player.WallRows), roomNumber()),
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
		grid := optBool(args, "grid")
		return roomSay(s, i, sub, true, roomViewText(look, grid), look.Picture, roomButtons(look.Owner, look.Room, look.Rooms, grid))
	case "house":
		owner := user
		if o := optUser(args, "user"); o != "" {
			owner = o
		}
		h, err := g.House(user, owner)
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, true, msg.RoomHouse(h.Owner, h.Rooms, player.MaxRooms, collectedText(h.Settled)), h.Picture, roomButtons(h.Owner, onHouse, h.Rooms, false))
	case "place":
		res, err := g.Place(user, room, optValue(args, "item"), intArg(args, "x"), intArg(args, "y"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, res.Changed, msg.RoomPlaced(res.ItemName, res.X, res.Y, res.Room, collectedText(res.Settled)), res.Picture, nil)
	case "move":
		res, err := g.Move(user, room, intArg(args, "x"), intArg(args, "y"), intArg(args, "to_x"), intArg(args, "to_y"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, res.Changed, msg.RoomMoved(res.ItemName, res.X, res.Y, res.Room, res.Changed, collectedText(res.Settled)), res.Picture, nil)
	case "pickup":
		res, err := g.PickUp(user, room, intArg(args, "x"), intArg(args, "y"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, res.Changed, msg.RoomPickedUp(res.ItemName, res.Room, collectedText(res.Settled)), res.Picture, nil)
	case "hang":
		res, err := g.Hang(user, room, optValue(args, "item"), optValue(args, "wall"), intArg(args, "column"), intArg(args, "row"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, res.Changed, msg.RoomHung(res.ItemName, res.Wall, res.X, res.Y, res.Room, collectedText(res.Settled)), res.Picture, nil)
	case "unhang":
		res, err := g.Unhang(user, room, optValue(args, "wall"), intArg(args, "column"), intArg(args, "row"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, res.Changed, msg.RoomUnhung(res.ItemName, res.Room, collectedText(res.Settled)), res.Picture, nil)
	case "floor", "wall":
		kind := catalog.Floor
		if sub == "wall" {
			kind = catalog.Wall
		}
		res, err := g.SetStyle(user, room, kind, optValue(args, "style"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		return roomSay(s, i, sub, res.Changed, msg.RoomStyleSet(sub == "wall", res.ItemName, res.Room, res.Changed, collectedText(res.Settled)), res.Picture, nil)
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
func roomSay(s *discordgo.Session, i *discordgo.InteractionCreate, command string, happened bool, text string, png []byte, rows []discordgo.MessageComponent) error {
	private := !(happened && publicRoomAnswers[command])
	data := &discordgo.InteractionResponseData{Content: text, AllowedMentions: nobody(), Components: rows}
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
		game.ErrNotDecor:      msg.RoomNotDecor,
		game.ErrNoSuchWall:    msg.RoomNoSuchWall,
		game.ErrOffWall:       msg.RoomOffWall,
		game.ErrWallBlocked:   msg.RoomWallBlocked,
		game.ErrNothingHung:   msg.RoomNothingHung,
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
		list, err = r.deps.Game.Unplaced(user, catalog.Furniture)
	case opts[0].Name == "hang" && focused == "item":
		list, err = r.deps.Game.Unplaced(user, catalog.WallDecor)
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

// roomViewText is the text under the picture of one room.
func roomViewText(look game.RoomLook, grid bool) string {
	shown := msg.RoomShown{
		Owner: look.Owner, Mine: look.Mine, Room: look.Room, Rooms: look.Rooms, Floor: look.FloorName, Wall: look.WallName,
		FreeTiles: look.FreeTiles, Grid: grid,
	}
	for _, p := range look.Items {
		shown.Pieces = append(shown.Pieces, msg.RoomPiece{Name: p.Name, X: p.X, Y: p.Y, W: p.W, D: p.D})
	}
	for _, d := range look.Decor {
		shown.Hung = append(shown.Hung, msg.RoomHungPiece{Name: d.Name, Wall: d.Wall, X: d.X, Y: d.Y})
	}
	return msg.RoomView(shown, collectedText(look.Settled))
}

// onHouse stands for "the whole house" where a room number is expected.
const onHouse = -1

// roomButton is what a press on a picker button asks for: one room of an owner, or the owner's whole house.
type roomButton struct {
	House bool
	Owner string
	Room  int // counted from 0; unused for the house
	Grid  bool
}

// The picker's custom IDs: "room:v:<owner>:<room from 0>:<grid 0 or 1>" for a room and "room:h:<owner>" for the house.
// Discord allows 100 characters; the longest of these is about 40.
func roomButtonID(owner string, room int, grid bool) string {
	g := "0"
	if grid {
		g = "1"
	}
	return fmt.Sprintf("room:v:%s:%d:%s", owner, room, g)
}

func houseButtonID(owner string) string { return "room:h:" + owner }

// digits says whether s is 1 to max characters, all of them 0 to 9 (strconv would also accept a sign).
func digits(s string, max int) bool {
	if s == "" || len(s) > max {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// parseRoomButton undoes roomButtonID and houseButtonID. ok is false for any other component, and for one of ours that is not well formed.
func parseRoomButton(id string) (b roomButton, ok bool) {
	parts := strings.Split(id, ":")
	if len(parts) < 3 || parts[0] != "room" || !digits(parts[2], 20) {
		return roomButton{}, false
	}
	b.Owner = parts[2]
	switch {
	case parts[1] == "h" && len(parts) == 3:
		b.House = true
		return b, true
	case parts[1] == "v" && len(parts) == 5 && digits(parts[3], 1) && (parts[4] == "0" || parts[4] == "1"):
		b.Room = int(parts[3][0] - '0')
		b.Grid = parts[4] == "1"
		return b, b.Room < player.MaxRooms
	}
	return roomButton{}, false
}

// roomButtons is the picker under a room or the house: a button for each room, then one for the whole house.
// current is the room being shown (counted from 0) or onHouse; its button is highlighted. Rooms the owner has not got are locked.
// grid is carried along, so pressing another room keeps the coordinates on when they were asked for.
func roomButtons(owner string, current, rooms int, grid bool) []discordgo.MessageComponent {
	style := func(on bool) discordgo.ButtonStyle {
		if on {
			return discordgo.PrimaryButton
		}
		return discordgo.SecondaryButton
	}
	var row discordgo.ActionsRow
	for n := 0; n < player.MaxRooms; n++ {
		b := discordgo.Button{Label: fmt.Sprint(n + 1), Style: style(n == current), CustomID: roomButtonID(owner, n, grid)}
		if n >= rooms {
			b.Disabled = true
			b.Emoji = &discordgo.ComponentEmoji{Name: "🔒"}
		}
		row.Components = append(row.Components, b)
	}
	row.Components = append(row.Components, discordgo.Button{
		Label: msg.RoomButtonHouse, Style: style(current == onHouse), CustomID: houseButtonID(owner), Emoji: &discordgo.ComponentEmoji{Name: "🏠"},
	})
	return []discordgo.MessageComponent{row}
}

// onRoomButton handles a press on the picker. Anybody may press: it shows the same owner's other room (or the house) in place of the picture, and counts as looking.
func (r *Router) onRoomButton(s *discordgo.Session, i *discordgo.InteractionCreate, b roomButton) {
	log := r.log.With("button", "room", "owner", b.Owner)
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
	viewer := userKey(i)
	if viewer == "" {
		_ = replyPrivate(s, i, msg.CommandFailed)
		return
	}
	var (
		text string
		png  []byte
		rows []discordgo.MessageComponent
		err  error
	)
	if b.House {
		var h game.HouseLook
		if h, err = r.deps.Game.House(viewer, b.Owner); err == nil {
			text, png, rows = msg.RoomHouse(h.Owner, h.Rooms, player.MaxRooms, collectedText(h.Settled)), h.Picture, roomButtons(h.Owner, onHouse, h.Rooms, false)
		}
	} else {
		var look game.RoomLook
		if look, err = r.deps.Game.Look(viewer, b.Owner, b.Room, b.Grid); err == nil {
			text, png, rows = roomViewText(look, b.Grid), look.Picture, roomButtons(look.Owner, look.Room, look.Rooms, b.Grid)
		}
	}
	if err != nil {
		if e := roomFailure(s, i, viewer, "button", err); e != nil {
			log.Error("could not look at the room", "err", e)
		}
		return
	}
	if err := roomUpdate(s, i, text, png, rows); err != nil {
		log.Error("could not update the message", "err", err)
	}
}

// roomUpdate replaces the text, picture and buttons of the message a button is under. The old picture is removed first, or the new one would be added beside it.
func roomUpdate(s *discordgo.Session, i *discordgo.InteractionCreate, text string, png []byte, rows []discordgo.MessageComponent) error {
	none := []*discordgo.MessageAttachment{}
	data := &discordgo.InteractionResponseData{Content: text, AllowedMentions: nobody(), Components: rows, Attachments: &none}
	if png == nil {
		data.Content += "\n" + msg.GalihNoPicture
	} else {
		data.Files = []*discordgo.File{{Name: "room.png", ContentType: "image/png", Reader: bytes.NewReader(png)}}
	}
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseUpdateMessage, Data: data})
}
