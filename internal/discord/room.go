package discord

import (
	"errors"
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// publicRoomAnswers lists which /room commands answer in front of everybody when they actually did something. No-op answers (res.Changed == false) and refusals stay private.
// To change who sees what, change this one list.
var publicRoomAnswers = map[string]bool{
	"view": true, "house": true,
	"place": true, "move": true, "rotate": true, "pickup": true,
	"hang": true, "unhang": true, "floor": true, "wall": true,
}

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
	facingOption := func() *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "facing", Description: msg.RoomFacingOption,
			Choices: []*discordgo.ApplicationCommandOptionChoice{
				{Name: msg.RoomFacingLeftChoice, Value: player.FacingLeft}, {Name: msg.RoomFacingRightChoice, Value: player.FacingRight},
			}}
	}
	style := &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "style", Description: msg.RoomStyleOption, Required: true, Autocomplete: true}
	var setChoices []*discordgo.ApplicationCommandOptionChoice
	if r.deps.Game != nil {
		for _, c := range r.deps.Game.SetChoices() {
			setChoices = append(setChoices, &discordgo.ApplicationCommandOptionChoice{Name: shortChoice(c.Title), Value: c.ID})
		}
	}
	setOpt := &discordgo.ApplicationCommandOption{
		Type: discordgo.ApplicationCommandOptionString, Name: "set", Description: msg.RoomApplySetOption,
		Required: true, Choices: setChoices[:min(len(setChoices), 25)],
	}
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
				tile("x", msg.RoomXOption), tile("y", msg.RoomYOption), facingOption(), roomNumber()),
			sub("move", msg.RoomMoveDescription,
				tile("x", msg.RoomFromXOption), tile("y", msg.RoomFromYOption), tile("to_x", msg.RoomToXOption), tile("to_y", msg.RoomToYOption), facingOption(), roomNumber()),
			sub("rotate", msg.RoomRotateDescription, tile("x", msg.RoomFromXOption), tile("y", msg.RoomFromYOption), roomNumber()),
			sub("pickup", msg.RoomPickupDescription, tile("x", msg.RoomFromXOption), tile("y", msg.RoomFromYOption), roomNumber()),
			sub("hang", msg.RoomHangDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "item", Description: msg.RoomDecorOption, Required: true, Autocomplete: true},
				wallOption(), cell("column", msg.RoomColumnOption, player.Grid), cell("row", msg.RoomRowOption, player.WallRows), roomNumber()),
			sub("unhang", msg.RoomUnhangDescription,
				wallOption(), cell("column", msg.RoomColumnOption, player.Grid), cell("row", msg.RoomRowOption, player.WallRows), roomNumber()),
			sub("floor", msg.RoomFloorDescription, style, roomNumber()),
			sub("wall", msg.RoomWallDescription, style, roomNumber()),
			sub("sets", msg.RoomSetsDescription),
			sub("applyset", msg.RoomApplySetDescription, setOpt, roomNumber()),
			sub("inventory", msg.RoomInventoryDescription),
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
		grid := optBool(args, "grid")
		look, err := g.Look(user, owner, room, grid)
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		embed, files := roomViewEmbed(i, look, grid)
		return roomSayEmbed(s, i, sub, true, embed, files, roomButtons(look.Owner, look.Room, look.Rooms, grid))
	case "house":
		owner := user
		if o := optUser(args, "user"); o != "" {
			owner = o
		}
		h, err := g.House(user, owner)
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		embed, files := roomHouseEmbed(i, h)
		return roomSayEmbed(s, i, sub, true, embed, files, roomButtons(h.Owner, onHouse, h.Rooms, false))
	case "place":
		res, err := g.Place(user, room, optValue(args, "item"), intArg(args, "x"), intArg(args, "y"), optValue(args, "facing"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		embed, files := r.roomActionEmbed(i, msg.RoomPlaced(res.ItemName, res.X, res.Y, res.Room, nil), res)
		return roomSayEmbed(s, i, sub, res.Changed, embed, files, nil)
	case "move":
		res, err := g.Move(user, room, intArg(args, "x"), intArg(args, "y"), intArg(args, "to_x"), intArg(args, "to_y"), optValue(args, "facing"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		embed, files := r.roomActionEmbed(i, msg.RoomMoved(res.ItemName, res.X, res.Y, res.Room, res.Changed, nil), res)
		return roomSayEmbed(s, i, sub, res.Changed, embed, files, nil)
	case "rotate":
		res, err := g.Rotate(user, room, intArg(args, "x"), intArg(args, "y"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		embed, files := r.roomActionEmbed(i, msg.RoomRotated(res.ItemName, res.Facing, res.X, res.Y, res.Room, nil), res)
		return roomSayEmbed(s, i, sub, res.Changed, embed, files, nil)
	case "pickup":
		res, err := g.PickUp(user, room, intArg(args, "x"), intArg(args, "y"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		desc := msg.RoomPickedUp(res.ItemName, res.Room, nil)
		if res.IsGalih {
			desc = msg.GalihPickedUp(res.ItemName, res.Room, res.Changed, nil)
		}
		embed, files := r.roomActionEmbed(i, desc, res)
		return roomSayEmbed(s, i, sub, res.Changed, embed, files, nil)
	case "hang":
		res, err := g.Hang(user, room, optValue(args, "item"), optValue(args, "wall"), intArg(args, "column"), intArg(args, "row"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		embed, files := r.roomActionEmbed(i, msg.RoomHung(res.ItemName, res.Wall, res.X, res.Y, res.Room, nil), res)
		return roomSayEmbed(s, i, sub, res.Changed, embed, files, nil)
	case "unhang":
		res, err := g.Unhang(user, room, optValue(args, "wall"), intArg(args, "column"), intArg(args, "row"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		embed, files := r.roomActionEmbed(i, msg.RoomUnhung(res.ItemName, res.Room, nil), res)
		return roomSayEmbed(s, i, sub, res.Changed, embed, files, nil)
	case "floor", "wall":
		kind := catalog.Floor
		if sub == "wall" {
			kind = catalog.Wall
		}
		res, err := g.SetStyle(user, room, kind, optValue(args, "style"))
		if err != nil {
			return roomFailure(s, i, user, sub, err)
		}
		embed, files := r.roomActionEmbed(i, msg.RoomStyleSet(sub == "wall", res.ItemName, res.Room, res.Changed, nil), res)
		return roomSayEmbed(s, i, sub, res.Changed, embed, files, nil)
	case "sets":
		return r.handleRoomSets(s, i, user)
	case "applyset":
		return r.handleRoomApplySet(s, i, user, room, optValue(args, "set"))
	case "inventory":
		return r.handleRoomInventory(s, i, user)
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

// roomSayEmbed answers with an embed and its room picture(s). Public only when the command is on the public list and it really did something.
func roomSayEmbed(s *discordgo.Session, i *discordgo.InteractionCreate, command string, happened bool, embed *discordgo.MessageEmbed, files []embedFile, rows []discordgo.MessageComponent) error {
	private := !(happened && publicRoomAnswers[command])
	return replyEmbed(s, i, embed, private, files, rows)
}

// roomFailure answers a refused room change with a private error embed. Only a real fault (a damaged or unsaveable record) comes back as an error to log.
func roomFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, err error) error {
	text := map[error]string{
		game.ErrNotStarted:        msg.GalihNotStarted,
		game.ErrNoSuchPlayer:      msg.RoomNoSuchPlayer,
		game.ErrNoSuchRoom:        msg.RoomNoSuchRoom,
		game.ErrNotFurniture:      msg.RoomNotFurniture,
		game.ErrNotOwned:          msg.RoomNotOwned,
		game.ErrOutOfRoom:         msg.RoomOutOfRoom,
		game.ErrBlocked:           msg.RoomBlocked,
		game.ErrGalihThere:        msg.RoomGalihThere,
		game.ErrMainGalihRequired: msg.RoomMainGalihRequired,
		game.ErrNoStanding:        msg.RoomNoStanding(player.MaxGalih),
		game.ErrNothingThere:      msg.RoomNothingThere,
		game.ErrNotDecor:          msg.RoomNotDecor,
		game.ErrNoSuchWall:        msg.RoomNoSuchWall,
		game.ErrOffWall:           msg.RoomOffWall,
		game.ErrWallBlocked:       msg.RoomWallBlocked,
		game.ErrNothingHung:       msg.RoomNothingHung,
		game.ErrNotAStyle:         msg.RoomNotAStyle,
		game.ErrStyleNotOwned:     msg.RoomStyleNotOwned,
		game.ErrBadFacing:         msg.RoomBadFacing,
		game.ErrUnknownSet:        msg.SetErrUnknown,
		game.ErrSetIncomplete:     msg.SetErrIncomplete,
		game.ErrSetAlreadyClaimed: msg.SetErrAlreadyClaimed,
		game.ErrNoClaimableSets:   msg.SetErrNoneClaimable,
		game.ErrSetItemInUse:      msg.SetErrItemInUse,
	}
	for sentinel, t := range text {
		if errors.Is(err, sentinel) {
			return replyEmbedPrivate(s, i, &discordgo.MessageEmbed{
				Author:      embedAuthor(i, msg.RoomErrorHeader),
				Description: t,
				Color:       colorError,
			})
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

// roomViewEmbed builds the embed for viewing one room, with the room picture inside it.
func roomViewEmbed(i *discordgo.InteractionCreate, look game.RoomLook, grid bool) (*discordgo.MessageEmbed, []embedFile) {
	galihList := make([]msg.RoomGalihPiece, 0, len(look.Galih))
	for _, g := range look.Galih {
		galihList = append(galihList, msg.RoomGalihPiece{Name: g.Name, Main: g.Main, X: g.X, Y: g.Y})
	}
	pieces := make([]msg.RoomPiece, 0, len(look.Items))
	for _, p := range look.Items {
		pieces = append(pieces, msg.RoomPiece{Name: p.Name, X: p.X, Y: p.Y, W: p.W, D: p.D})
	}
	hung := make([]msg.RoomHungPiece, 0, len(look.Decor))
	for _, d := range look.Decor {
		hung = append(hung, msg.RoomHungPiece{Name: d.Name, Wall: d.Wall, X: d.X, Y: d.Y})
	}

	fields := []*discordgo.MessageEmbedField{
		{Name: msg.RoomFieldFloor, Value: look.FloorName, Inline: true},
		{Name: msg.RoomFieldWall, Value: look.WallName, Inline: true},
		{Name: msg.RoomFieldFree, Value: fmt.Sprintf("%d", look.FreeTiles), Inline: true},
	}
	if gl := msg.RoomGalihList(galihList); gl != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldGalih, Value: gl})
	}
	fields = append(fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldFurniture, Value: msg.RoomPiecesList(pieces)})
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.RoomEmbedHeader(look.Room+1, look.Rooms)),
		Description: msg.RoomOwnerLine(look.Owner),
		Color:       colorRoom,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.RoomViewFooter},
	}
	if len(hung) > 0 {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  msg.RoomFieldDecor,
			Value: msg.RoomDecorList(hung),
		})
	}
	if settled := msg.RoomSettled(collectedText(look.Settled)); settled != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  msg.RoomFieldSettled,
			Value: settled,
		})
	}
	appendUnlockedField(embed, look.Unlocked)
	if grid {
		embed.Footer = &discordgo.MessageEmbedFooter{Text: msg.RoomGridLegend}
	}

	var files []embedFile
	if f, ok := attachImage(embed, "room.png", look.Picture); ok {
		files = append(files, f)
	} else {
		embed.Description += "\n" + msg.GalihNoPicture
	}
	return embed, files
}

// roomHouseEmbed builds the Tatsu-style embed for /room house, showing the joined isometric house inside the embed.
func roomHouseEmbed(i *discordgo.InteractionCreate, h game.HouseLook) (*discordgo.MessageEmbed, []embedFile) {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.RoomHouseHeader),
		Title:       msg.RoomHouseTitle,
		Description: msg.RoomHouseDescriptionText(h.Owner, h.Rooms, player.MaxRooms),
		Color:       colorRoom,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.RoomHouseFooter},
	}
	if settled := msg.RoomSettled(collectedText(h.Settled)); settled != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  msg.RoomFieldSettled,
			Value: settled,
		})
	}
	appendUnlockedField(embed, h.Unlocked)
	var files []embedFile
	if f, ok := attachImage(embed, "room.png", h.Picture); ok {
		files = append(files, f)
	} else {
		embed.Description += "\n" + msg.GalihNoPicture
	}
	return embed, files
}

// roomActionEmbed builds the private embed for a decorating action (place, move, pickup, hang, unhang, floor, wall),
// attaching both the updated room image and a thumbnail of the item touched.
func (r *Router) roomActionEmbed(i *discordgo.InteractionCreate, desc string, res game.RoomResult) (*discordgo.MessageEmbed, []embedFile) {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.RoomDecorHeader),
		Description: desc,
		Color:       colorRoom,
	}
	if settled := msg.RoomSettled(collectedText(res.Settled)); settled != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  msg.RoomFieldSettled,
			Value: settled,
		})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if f, ok := attachImage(embed, "room.png", res.Picture); ok {
		files = append(files, f)
	} else {
		embed.Description += "\n" + msg.GalihNoPicture
	}
	if res.Item != "" && r.deps.Game != nil {
		if f, ok := attachThumb(embed, "item.png", r.deps.Game.ItemPreview(res.Item)); ok {
			files = append(files, f)
		}
	}
	return embed, files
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
		embed *discordgo.MessageEmbed
		files []embedFile
		rows  []discordgo.MessageComponent
		err   error
	)
	if b.House {
		var h game.HouseLook
		if h, err = r.deps.Game.House(viewer, b.Owner); err == nil {
			embed, files = roomHouseEmbed(i, h)
			rows = roomButtons(h.Owner, onHouse, h.Rooms, false)
		}
	} else {
		var look game.RoomLook
		if look, err = r.deps.Game.Look(viewer, b.Owner, b.Room, b.Grid); err == nil {
			embed, files = roomViewEmbed(i, look, b.Grid)
			rows = roomButtons(look.Owner, look.Room, look.Rooms, b.Grid)
		}
	}
	if err != nil {
		if e := roomFailure(s, i, viewer, "button", err); e != nil {
			log.Error("could not look at the room", "err", e)
		}
		return
	}
	if err := updateEmbed(s, i, embed, files, rows); err != nil {
		log.Error("could not update the message", "err", err)
	}
}
