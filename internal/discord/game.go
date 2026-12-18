package discord

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/Nadif243/fancord-bot/internal/catalog"
	"github.com/Nadif243/fancord-bot/internal/game"
	"github.com/Nadif243/fancord-bot/internal/msg"
	"github.com/Nadif243/fancord-bot/internal/player"
)

// GameService is what the game commands need from the game. *game.Service satisfies it.
// A nil GameService in Deps means the game is off, and /galih is not even offered.
type GameService interface {
	FirstGalihChoices() []game.Choice
	Start(userID, variant string) (game.Started, error)
	Status(userID string) (game.StatusView, error)
	Daily(userID string) (game.DailyResult, error)
	Weekly(userID string) (game.WeeklyResult, error)
	Care(userID string) (game.CareResult, error)
	Train(userID string, slot int, stat string, heavy bool) (game.TrainResult, error)
	PlaceGalih(userID string, slot, roomIdx, x, y int) (game.RoomResult, error)
	PickUpGalih(userID string, slot int) (game.RoomResult, error)
	SetMainGalih(userID string, slot int) (game.MainGalihResult, error)

	// the rooms (see rooms.go in the game package); index is the room counted from 0
	Look(viewer, owner string, index int, withGrid bool) (game.RoomLook, error)
	House(viewer, owner string) (game.HouseLook, error)
	Place(userID string, index int, item string, x, y int, facing string) (game.RoomResult, error)
	Move(userID string, index int, fromX, fromY, toX, toY int, facing string) (game.RoomResult, error)
	Rotate(userID string, index int, x, y int) (game.RoomResult, error)
	PickUp(userID string, index int, x, y int) (game.RoomResult, error)
	SetStyle(userID string, index int, kind catalog.Kind, id string) (game.RoomResult, error)
	Hang(userID string, index int, item, wall string, x, y int) (game.RoomResult, error)
	Unhang(userID string, index int, wall string, x, y int) (game.RoomResult, error)
	Unplaced(userID string, kind catalog.Kind) ([]game.OwnedItem, error)
	Styles(userID string, kind catalog.Kind) ([]game.OwnedItem, error)

	// the shop (see shop.go in the game package)
	Shop(userID string) (game.ShopView, error)
	ForSale(userID string) ([]game.ShopEntry, error)
	Buy(userID, item string, count int) (game.BuyResult, error)
	UnlockRoom(userID string) (game.UnlockResult, error)

	// the waiting Galih and stat extraction (see offer.go in the game package); slots count from 0, extracted-stat items from 1
	Offer(userID string) (game.OfferView, error)
	Swap(userID string, slot int, confirm bool) (game.SwapResult, error)
	Scrap(userID string) (game.ScrapResult, error)
	Extract(userID string, slot int, confirm bool) (game.ExtractResult, error)
	Apply(userID string, item, slot int) (game.ApplyResult, error)

	// the gacha (see gacha.go in the game package)
	Gacha(userID string) (game.GachaView, error)
	Pull(userID, pay string) (game.PullResult, error)
	Craft(userID string, count int) (game.CraftResult, error)

	// item and shop previews (see preview.go in the game package)
	ItemPreview(id string) []byte
	ShopShelf(v game.ShopView) []byte

	// stream tie-in rewards (see streams.go in the game package)
	StreamInfo() game.StreamRewardInfo
	ResetStreamReward(kind, videoID, title, url, group string) (game.StreamReward, error)
	ClaimStreamReward(userID, kind, videoID string) (game.StreamClaimResult, error)

	// achievements (see achievements.go in the game package)
	Achievements(userID string) (game.AchievementsView, error)
	ClaimAchievement(userID, id string) (game.AchievementClaimResult, error)
	ClaimAllAchievements(userID string) (game.AchievementClaimResult, error)

	// item sets (see sets.go in the game package)
	SetChoices() []game.Choice
	Sets(userID string) (game.SetsView, error)
	ClaimSet(userID, setID string) (game.AchievementClaimResult, error)
	ClaimAllSets(userID string) (game.AchievementClaimResult, error)
	ApplySet(userID, setID string, roomIdx int) (game.ApplySetResult, error)

	// housing inventory (see inventory.go in the game package)
	Inventory(userID string) (game.InventoryView, error)

	// admin tools (see admin.go in the game package)
	Inspect(userID string) (game.InspectView, error)
	AdminItems() []game.Choice
	AdminGive(userID string, req game.AdminDelta) (game.AdminDeltaResult, error)
	AdminTake(userID string, req game.AdminDelta) (game.AdminDeltaResult, error)
	AdminRepair(userID, action string, streak int) (game.AdminRepairResult, error)

	// seasonal events (see events.go in the game package)
	Event(userID string) (game.EventView, error)
	EventForSale(userID string) ([]game.EventShopEntry, error)
	EventClaimChoices() (eventName string, claimOpen bool, choices []game.Choice)
	ClaimEvent(userID, setID string) (game.EventClaimResult, error)
	BuyEvent(userID, item string, count int) (game.EventBuyResult, error)
	EventShelf(v game.EventView) []byte
}

// GameClock is the staff clock of the game (see game.Clock). A nil GameClock in Deps means /devclock is not offered.
type GameClock interface {
	Now() time.Time
	Offset() time.Duration
	Forward(d time.Duration) (time.Time, error)
	Reset()
}

// publicAnswers lists which /galih commands answer in front of everybody when they did something. Cooldown/already-done notices and refusals stay private.
// To change who sees what, change this one list.
var publicAnswers = map[string]bool{"status": true, "daily": true, "weekly": true, "care": true, "train": true, "main": true, "place": true, "pickup": true}

// addGame registers /galih. Its choices are read from the game once, here, so a new Galih in the catalog shows up after the next start of the bot.
func (r *Router) addGame(g GameService) {
	var choices []*discordgo.ApplicationCommandOptionChoice
	for _, c := range g.FirstGalihChoices() {
		choices = append(choices, &discordgo.ApplicationCommandOptionChoice{Name: shortChoice(c.Title), Value: c.ID})
	}
	sub := func(name, description string, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: description, Options: options}
	}
	var stats []*discordgo.ApplicationCommandOptionChoice
	for _, name := range catalog.StatNames {
		stats = append(stats, &discordgo.ApplicationCommandOptionChoice{Name: msg.StatLabel(name), Value: name})
	}
	minSlot := 1.0
	r.add(&discordgo.ApplicationCommand{
		Name:        "galih",
		Description: msg.GalihDescription,
		Options: []*discordgo.ApplicationCommandOption{
			sub("start", msg.GalihStartDescription, &discordgo.ApplicationCommandOption{
				Type: discordgo.ApplicationCommandOptionString, Name: "variant", Description: msg.GalihVariantDescription,
				Required: true, Choices: choices[:min(len(choices), 25)], // Discord allows at most 25 choices
			}),
			sub("status", msg.GalihStatusDescription),
			sub("daily", msg.GalihDailyDescription),
			sub("weekly", msg.GalihWeeklyDescription),
			sub("care", msg.GalihCareDescription),
			sub("offer", msg.GalihOfferDescription),
			sub("swap", msg.GalihSwapDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "galih", Description: msg.GalihSwapSlotOption, Required: true, MinValue: &minSlot, MaxValue: float64(player.MaxGalih)},
			),
			sub("scrap", msg.GalihScrapDescription),
			sub("extract", msg.GalihExtractDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "galih", Description: msg.GalihExtractSlotOption, Required: true, MinValue: &minSlot, MaxValue: float64(player.MaxGalih)},
			),
			sub("apply", msg.GalihApplyDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "item", Description: msg.GalihApplyItemOption, Required: true, MinValue: &minSlot, MaxValue: float64(player.MaxExtracts)},
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "galih", Description: msg.GalihApplySlotOption, MinValue: &minSlot, MaxValue: float64(player.MaxGalih)},
			),
			sub("train", msg.GalihTrainDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "stat", Description: msg.GalihTrainStatDescription, Required: true, Choices: stats},
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionBoolean, Name: "heavy", Description: msg.GalihTrainHeavyDescription},
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "galih", Description: msg.GalihTrainSlotDescription, MinValue: &minSlot, MaxValue: float64(player.MaxGalih)},
			),
			sub("main", msg.GalihMainDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "galih", Description: msg.GalihMainSlotDescription, Required: true, MinValue: &minSlot, MaxValue: float64(player.MaxGalih)},
			),
			sub("place", msg.GalihPlaceDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "galih", Description: msg.GalihPlaceSlotDescription, Required: true, MinValue: &minSlot, MaxValue: float64(player.MaxGalih)},
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "x", Description: msg.RoomXOption, Required: true, MinValue: &minSlot, MaxValue: float64(player.Grid)},
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "y", Description: msg.RoomYOption, Required: true, MinValue: &minSlot, MaxValue: float64(player.Grid)},
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "room", Description: msg.RoomRoomOption, MinValue: &minSlot, MaxValue: float64(player.MaxRooms)},
			),
			sub("pickup", msg.GalihPickupDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "galih", Description: msg.GalihPickupSlotDescription, Required: true, MinValue: &minSlot, MaxValue: float64(player.MaxGalih)},
			),
			sub("achievements", msg.GalihAchievementsDescription),
		},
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

// galihErrorEmbed builds a consistent private rust-red error embed for /galih refusals.
func galihErrorEmbed(i *discordgo.InteractionCreate, text string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GalihErrorHeader),
		Description: text,
		Color:       colorError,
	}
}

// inGameChannel checks that a command was used in the game channel. When it was not, the answer ("set up the channel" or "go to #channel") has already been sent, and ok is false.
func (r *Router) inGameChannel(s *discordgo.Session, i *discordgo.InteractionCreate) (ok bool, err error) {
	switch ch := r.gameChannel(); {
	case ch == "":
		return false, replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihNoChannel))
	case i.ChannelID != ch:
		return false, replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihWrongChannel(ch)))
	}
	return true, nil
}

// handleGalih is every /galih command. Each first checks that it was used in the game channel, then does its part.
func (r *Router) handleGalih(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	if ok, err := r.inGameChannel(s, i); !ok {
		return err
	}
	opts := i.ApplicationCommandData().Options
	if len(opts) == 0 {
		return replyPrivate(s, i, msg.CommandFailed)
	}
	switch opts[0].Name {
	case "start":
		return r.handleGalihStart(s, i, optValue(opts[0].Options, "variant"))
	case "status":
		return r.handleGalihStatus(s, i)
	case "daily":
		return r.handleGalihDaily(s, i)
	case "weekly":
		return r.handleGalihWeekly(s, i)
	case "care":
		return r.handleGalihCare(s, i)
	case "train":
		return r.handleGalihTrain(s, i, opts[0].Options)
	case "main":
		return r.handleGalihMain(s, i, opts[0].Options)
	case "place":
		return r.handleGalihPlace(s, i, opts[0].Options)
	case "pickup":
		return r.handleGalihPickup(s, i, opts[0].Options)
	case "achievements":
		return r.handleGalihAchievements(s, i)
	case "offer", "swap", "scrap", "extract", "apply":
		return r.handleGalihOffer(s, i, opts[0].Name, opts[0].Options)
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
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihUnknown))
	case errors.Is(err, player.ErrCorrupt):
		_ = replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihSaveDamage))
		return fmt.Errorf("galih start for %s: %w", user, err)
	case errors.Is(err, player.ErrTooNew):
		_ = replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihTooNew))
		return fmt.Errorf("galih start for %s: %w", user, err)
	case err != nil:
		_ = replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihSaveFailed))
		return fmt.Errorf("galih start for %s: %w", user, err)
	case !started.Created:
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihAlready(started.GalihName)))
	}
	embed, files := r.galihStartEmbed(i, started)
	return replyEmbed(s, i, embed, false, files, nil)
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

// ---- the daily loop ----

// galihSayEmbed answers a /galih command with an embed: public only when the command is on the public list and it really did something.
func galihSayEmbed(s *discordgo.Session, i *discordgo.InteractionCreate, command string, happened bool, embed *discordgo.MessageEmbed, files []embedFile) error {
	private := !(happened && publicAnswers[command])
	return replyEmbed(s, i, embed, private, files, nil)
}

// galihFailure answers a game error with a private error embed. slot is the Galih the player asked for, counted from 1 (0 when the command has none).
// It returns an error to log only when something is really wrong (a damaged or unsaveable record), not for things the player can fix.
func galihFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, slot int, err error) error {
	switch {
	case errors.Is(err, game.ErrNotStarted):
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihNotStarted))
	case errors.Is(err, game.ErrNoSuchGalih) && slot > 0:
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihNoSuchGalih(slot)))
	case errors.Is(err, game.ErrNoSuchRoom):
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.RoomNoSuchRoom))
	case errors.Is(err, game.ErrOutOfRoom):
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.RoomOutOfRoom))
	case errors.Is(err, game.ErrBlocked):
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.RoomBlocked))
	case errors.Is(err, game.ErrGalihThere):
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.RoomGalihThere))
	case errors.Is(err, game.ErrMainGalihRequired):
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.RoomMainGalihRequired))
	case errors.Is(err, game.ErrBadInput):
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihBadInput))
	case errors.Is(err, player.ErrCorrupt):
		_ = replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihSaveDamage))
	case errors.Is(err, player.ErrTooNew):
		_ = replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihTooNew))
	default:
		_ = replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihSaveFailed))
	}
	return fmt.Errorf("galih %s for %s: %w", what, user, err)
}

// galihUser is who ran the command; "" (not inside a server) is answered here and the handler stops.
func galihUser(s *discordgo.Session, i *discordgo.InteractionCreate) (string, bool) {
	user := userKey(i)
	if user == "" {
		_ = replyPrivate(s, i, msg.CommandFailed)
		return "", false
	}
	return user, true
}

func (r *Router) handleGalihStatus(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	v, err := r.deps.Game.Status(user)
	if err != nil {
		return galihFailure(s, i, user, "status", 0, err)
	}
	embed, files := r.galihStatusEmbed(i, v)
	return galihSayEmbed(s, i, "status", true, embed, files)
}

func (r *Router) handleGalihDaily(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	res, err := r.deps.Game.Daily(user)
	if err != nil {
		return galihFailure(s, i, user, "daily", 0, err)
	}
	embed, files := r.galihDailyEmbed(i, res)
	return galihSayEmbed(s, i, "daily", res.Claimed, embed, files)
}

func (r *Router) handleGalihWeekly(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	res, err := r.deps.Game.Weekly(user)
	if err != nil {
		return galihFailure(s, i, user, "weekly", 0, err)
	}
	embed, files := r.galihWeeklyEmbed(i, res)
	return galihSayEmbed(s, i, "weekly", res.Claimed, embed, files)
}

func (r *Router) handleGalihCare(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	res, err := r.deps.Game.Care(user)
	if err != nil {
		return galihFailure(s, i, user, "care", 0, err)
	}
	embed, files := r.galihCareEmbed(i, res)
	return galihSayEmbed(s, i, "care", res.Done, embed, files)
}

func (r *Router) handleGalihTrain(s *discordgo.Session, i *discordgo.InteractionCreate, opts []*discordgo.ApplicationCommandInteractionDataOption) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	stat, heavy, slot := optValue(opts, "stat"), false, 1 // the Galih defaults to the first one
	for _, o := range opts {
		switch o.Name {
		case "heavy":
			heavy, _ = o.Value.(bool)
		case "galih":
			slot = intOption(o)
		}
	}
	if slot < 1 {
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihBadInput))
	}
	res, err := r.deps.Game.Train(user, slot-1, stat, heavy)
	if err != nil {
		return galihFailure(s, i, user, "train", slot, err)
	}
	happened := res.Outcome == game.Trained || res.Outcome == game.HeavyStarted
	embed, files := r.galihTrainEmbed(i, res)
	return galihSayEmbed(s, i, "train", happened, embed, files)
}

func (r *Router) handleGalihMain(s *discordgo.Session, i *discordgo.InteractionCreate, opts []*discordgo.ApplicationCommandInteractionDataOption) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	slot := intArg(opts, "galih")
	if slot < 1 {
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihBadInput))
	}
	res, err := r.deps.Game.SetMainGalih(user, slot-1)
	if err != nil {
		return galihFailure(s, i, user, "main", slot, err)
	}
	embed, files := r.galihMainEmbed(i, res)
	return galihSayEmbed(s, i, "main", res.Changed, embed, files)
}

func (r *Router) handleGalihPlace(s *discordgo.Session, i *discordgo.InteractionCreate, opts []*discordgo.ApplicationCommandInteractionDataOption) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	slot := intArg(opts, "galih")
	if slot < 1 {
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihBadInput))
	}
	res, err := r.deps.Game.PlaceGalih(user, slot-1, roomIndex(opts), intArg(opts, "x"), intArg(opts, "y"))
	if err != nil {
		return galihFailure(s, i, user, "place", slot, err)
	}
	embed, files := r.galihPlaceEmbed(i, msg.GalihPlaced(res.ItemName, res.X, res.Y, res.Room, res.Changed, nil), res)
	return galihSayEmbed(s, i, "place", res.Changed, embed, files)
}

func (r *Router) handleGalihPickup(s *discordgo.Session, i *discordgo.InteractionCreate, opts []*discordgo.ApplicationCommandInteractionDataOption) error {
	user, ok := galihUser(s, i)
	if !ok {
		return nil
	}
	slot := intArg(opts, "galih")
	if slot < 1 {
		return replyEmbedPrivate(s, i, galihErrorEmbed(i, msg.GalihBadInput))
	}
	res, err := r.deps.Game.PickUpGalih(user, slot-1)
	if err != nil {
		return galihFailure(s, i, user, "pickup", slot, err)
	}
	embed, files := r.galihPlaceEmbed(i, msg.GalihPickedUp(res.ItemName, res.Room, res.Changed, nil), res)
	return galihSayEmbed(s, i, "pickup", res.Changed, embed, files)
}

func (r *Router) galihMainEmbed(i *discordgo.InteractionCreate, res game.MainGalihResult) (*discordgo.MessageEmbed, []embedFile) {
	color := colorGalih
	if !res.Changed {
		color = colorWarn
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GalihMainHeader),
		Description: msg.GalihMainSet(res.Name, res.OldMainName, res.Room, res.X, res.Y, res.TookSpot, res.Changed, nil),
		Color:       color,
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if f, ok := attachImage(embed, "room.png", res.Picture); ok {
		files = append(files, f)
	}
	if r.deps.Game != nil && res.Variant != "" {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) galihPlaceEmbed(i *discordgo.InteractionCreate, desc string, res game.RoomResult) (*discordgo.MessageEmbed, []embedFile) {
	color := colorRoom
	if !res.Changed {
		color = colorWarn
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GalihPlaceHeader),
		Description: desc,
		Color:       color,
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if f, ok := attachImage(embed, "room.png", res.Picture); ok {
		files = append(files, f)
	}
	if r.deps.Game != nil && res.Item != "" {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Item)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

// ---- embed builders for /galih ----

func (r *Router) galihStartEmbed(i *discordgo.InteractionCreate, started game.Started) (*discordgo.MessageEmbed, []embedFile) {
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GalihStartHeader),
		Title:       msg.GalihStartTitle,
		Description: msg.GalihStarted(started.GalihName, started.ItemName),
		Color:       colorGalih,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.GalihStartFooter},
	}
	var files []embedFile
	if f, ok := attachImage(embed, "room.png", started.Picture); ok {
		files = append(files, f)
	} else {
		embed.Description += "\n" + msg.GalihNoPicture
	}
	if r.deps.Game != nil && len(started.Player.Galih) > 0 {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(started.Player.Galih[0].Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) galihStatusEmbed(i *discordgo.InteractionCreate, v game.StatusView) (*discordgo.MessageEmbed, []embedFile) {
	st := statusText(v)
	color := colorGalih
	desc := ""
	if st.Offer != "" {
		color = colorWarn
		desc = msg.GalihStatusOfferBanner(st.Offer)
	}
	if readyLine := msg.AchStatusReadyLine(v.UnclaimedAchievements); readyLine != "" {
		if desc != "" {
			desc += "\n"
		}
		desc += readyLine
	}
	if setLine := msg.SetStatusReadyLine(v.UnclaimedSets); setLine != "" {
		if desc != "" {
			desc += "\n"
		}
		desc += setLine
	}
	fields := []*discordgo.MessageEmbedField{
		{Name: msg.GalihFieldCoins, Value: fmt.Sprintf("%d", st.Coins), Inline: true},
		{Name: msg.GalihFieldFrags, Value: fmt.Sprintf("%d", st.Fragments), Inline: true},
		{Name: msg.GalihFieldStreak, Value: msg.GalihStreakText(st.Streak), Inline: true},
		{Name: msg.GalihFieldClaims, Value: msg.GalihClaimsText(st.DailyReady, st.WeeklyReady), Inline: true},
		{Name: msg.GalihFieldCare, Value: fmt.Sprintf("%dx", st.CareLeft), Inline: true},
		{Name: msg.GalihFieldTrain, Value: fmt.Sprintf("%dx", st.TrainLeft), Inline: true},
	}
	for _, g := range st.Galih {
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:  msg.GalihSlotFieldName(g),
			Value: msg.GalihSlotFieldValue(g),
		})
	}
	if ex := msg.GalihExtractsField(st.Extracts); ex != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.GalihFieldExtracts, Value: ex})
	}
	fields = append(fields, &discordgo.MessageEmbedField{
		Name:  msg.GalihFieldFoods,
		Value: msg.GalihFoodsField(st.Foods),
	})
	if s := msg.RoomSettled(collectedText(v.Settled)); s != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}

	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GalihStatusHeader),
		Description: desc,
		Color:       color,
		Fields:      fields,
		Footer:      &discordgo.MessageEmbedFooter{Text: msg.GalihStatusFooter},
	}
	appendUnlockedField(embed, v.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && len(v.Galih) > 0 {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(v.Galih[0].Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) galihDailyEmbed(i *discordgo.InteractionCreate, res game.DailyResult) (*discordgo.MessageEmbed, []embedFile) {
	reward := msg.Reward{Claimed: res.Claimed, Streak: res.Streak, StreakLost: res.StreakLost, Coins: res.Coins, FoodName: res.FoodName, FoodCount: res.FoodCount}
	color := colorGalih
	if !res.Claimed {
		color = colorWarn
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GalihDailyHeader),
		Description: msg.GalihDaily(reward, nil),
		Color:       color,
	}
	if res.Claimed {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.GalihFieldCoins, Value: fmt.Sprintf("+%d", res.Coins), Inline: true})
		if res.FoodName != "" && res.FoodCount > 0 {
			embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.GalihFieldFoods, Value: fmt.Sprintf("+%d %s", res.FoodCount, res.FoodName), Inline: true})
		}
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.GalihFieldStreak, Value: msg.GalihStreakText(res.Streak), Inline: true})
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && res.Claimed && res.Food != "" {
		if f, ok := attachThumb(embed, "food.png", r.deps.Game.ItemPreview(res.Food)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) galihWeeklyEmbed(i *discordgo.InteractionCreate, res game.WeeklyResult) (*discordgo.MessageEmbed, []embedFile) {
	reward := msg.Reward{Claimed: res.Claimed, Coins: res.Coins, FoodName: res.FoodName, FoodCount: res.FoodCount}
	color := colorGalih
	if !res.Claimed {
		color = colorWarn
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GalihWeeklyHeader),
		Description: msg.GalihWeekly(reward, nil),
		Color:       color,
	}
	if res.Claimed {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.GalihFieldCoins, Value: fmt.Sprintf("+%d", res.Coins), Inline: true})
		if res.FoodName != "" && res.FoodCount > 0 {
			embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.GalihFieldFoods, Value: fmt.Sprintf("+%d %s", res.FoodCount, res.FoodName), Inline: true})
		}
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && res.Claimed && res.Food != "" {
		if f, ok := attachThumb(embed, "food.png", r.deps.Game.ItemPreview(res.Food)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) galihCareEmbed(i *discordgo.InteractionCreate, res game.CareResult) (*discordgo.MessageEmbed, []embedFile) {
	c := careText(res)
	embed := &discordgo.MessageEmbed{
		Author: embedAuthor(i, msg.GalihCareHeader),
		Color:  colorGalih,
	}
	if !res.Done {
		embed.Color = colorWarn
		embed.Description = msg.GalihCareAllUsed
	} else {
		lines, foodGone := msg.GalihCareLines(c)
		embed.Description = msg.GalihCareBanner(res.Round, foodGone)
		embed.Fields = []*discordgo.MessageEmbedField{
			{Name: msg.GalihFieldReward, Value: fmt.Sprintf("+%d koin", res.Coins), Inline: true},
			{Name: msg.GalihFieldLeft, Value: fmt.Sprintf("%dx", res.RoundsLeft), Inline: true},
			{Name: msg.GalihFieldCareResult, Value: lines},
		}
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && res.Done && len(res.Galih) > 0 {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Galih[0].Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

func (r *Router) galihTrainEmbed(i *discordgo.InteractionCreate, res game.TrainResult) (*discordgo.MessageEmbed, []embedFile) {
	happened := res.Outcome == game.Trained || res.Outcome == game.HeavyStarted
	color := colorGalih
	if !happened {
		color = colorWarn
	}
	embed := &discordgo.MessageEmbed{
		Author:      embedAuthor(i, msg.GalihTrainHeader),
		Description: msg.GalihTrain(trainText(res), nil),
		Color:       color,
	}
	switch res.Outcome {
	case game.Trained:
		embed.Fields = []*discordgo.MessageEmbedField{
			{Name: msg.GalihFieldStat, Value: fmt.Sprintf("%s +%d (%d/%d)", msg.StatLabel(res.Stat), res.Gained, res.Value, res.Cap), Inline: true},
			{Name: msg.GalihFieldReward, Value: fmt.Sprintf("+%d koin", res.Coins), Inline: true},
			{Name: msg.GalihFieldTrain, Value: fmt.Sprintf("%dx tersisa", res.Left), Inline: true},
		}
	case game.HeavyStarted:
		embed.Fields = []*discordgo.MessageEmbedField{
			{Name: msg.GalihFieldStat, Value: msg.StatLabel(res.Stat), Inline: true},
			{Name: msg.GalihFieldUntil, Value: msg.GalihDiscordStamp(res.Until), Inline: true},
		}
	}
	if s := msg.RoomSettled(collectedText(res.Settled)); s != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: msg.RoomFieldSettled, Value: s})
	}
	appendUnlockedField(embed, res.Unlocked)
	var files []embedFile
	if r.deps.Game != nil && res.Slot >= 0 && res.Slot < len(res.Player.Galih) {
		if f, ok := attachThumb(embed, "galih.png", r.deps.Game.ItemPreview(res.Player.Galih[res.Slot].Variant)); ok {
			files = append(files, f)
		}
	}
	return embed, files
}

// intOption reads a whole-number option. A value that is not a number reads as 0 (the library's own reader would panic instead).
func intOption(o *discordgo.ApplicationCommandInteractionDataOption) int {
	f, _ := o.Value.(float64)
	return int(max(-10000, min(f, 10000))) // far beyond anything real; keeps a silly number from overflowing a duration
}

// ---- from the game's values to the texts' values ----

func collectedText(list []game.TrainDone) []msg.Collected {
	out := make([]msg.Collected, 0, len(list))
	for _, d := range list {
		out = append(out, msg.Collected{Galih: d.GalihName, Stat: d.Stat, Gained: d.Gained, Coins: d.Coins})
	}
	return out
}

func statusText(v game.StatusView) msg.Status {
	st := msg.Status{
		Coins: v.Coins, Fragments: v.Fragments, Streak: v.Streak, DailyReady: v.DailyReady, WeeklyReady: v.WeeklyReady,
		CareLeft: v.CareLeft, TrainLeft: v.TrainLeft, Offer: v.Offer,
	}
	for _, e := range v.Extracts {
		st.Extracts = append(st.Extracts, statParts(e))
	}
	for _, g := range v.Galih {
		out := msg.StatusGalih{Slot: g.Slot, Main: g.Main, Name: g.Name, Room: g.Room, X: g.X, Y: g.Y, Level: g.Level, Progress: g.Progress, Need: g.Need, Cap: g.Cap}
		for _, name := range catalog.StatNames {
			base, _ := g.Base.Get(name)
			trained, _ := g.Trained.Get(name)
			out.Stats = append(out.Stats, msg.StatusStat{Label: msg.StatLabel(name), Base: base, Trained: trained})
		}
		if g.Training != nil {
			out.Training, out.Until = msg.StatLabel(g.Training.Stat), g.Training.Until
		}
		st.Galih = append(st.Galih, out)
	}
	for _, f := range v.Foods {
		st.Foods = append(st.Foods, msg.StatusFood{Name: f.Name, Count: f.Count})
	}
	return st
}

func careText(res game.CareResult) msg.Care {
	c := msg.Care{Done: res.Done, FreeRound: res.FreeRound, Round: res.Round, RoundsLeft: res.RoundsLeft, Coins: res.Coins}
	for _, g := range res.Galih {
		c.Galih = append(c.Galih, msg.CareOne{
			Galih: g.GalihName, Food: g.FoodName, Points: g.Points, LevelsGained: g.LevelsGained, Decayed: g.Decayed,
			Level: g.Level, Progress: g.Progress, Need: g.Need,
		})
	}
	return c
}

func trainText(res game.TrainResult) msg.Train {
	kinds := map[game.TrainOutcome]msg.TrainKind{
		game.Trained: msg.TrainTrained, game.HeavyStarted: msg.TrainHeavyStarted, game.Busy: msg.TrainBusy,
		game.AtCap: msg.TrainAtCap, game.LimitReached: msg.TrainLimit,
	}
	return msg.Train{
		Kind: kinds[res.Outcome], Galih: res.GalihName, Stat: res.Stat, Gained: res.Gained, Value: res.Value, Cap: res.Cap,
		Coins: res.Coins, Until: res.Until, Left: res.Left,
	}
}

// ---- the staff clock ----

// addDevClock registers /devclock, which moves the game's clock so the team can test days and weeks without waiting.
func (r *Router) addDevClock() {
	sub := func(name, description string, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: description, Options: options}
	}
	zero, maxDays, maxHours := 0.0, float64(game.MaxForward/(24*time.Hour)), float64(game.MaxForward/time.Hour)
	r.add(&discordgo.ApplicationCommand{
		Name:        "devclock",
		Description: msg.DevClockDescription,
		Options: []*discordgo.ApplicationCommandOption{
			sub("forward", msg.DevClockForwardDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "days", Description: msg.DevClockDaysDescription, MinValue: &zero, MaxValue: maxDays},
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "hours", Description: msg.DevClockHoursDescription, MinValue: &zero, MaxValue: maxHours},
			),
			sub("reset", msg.DevClockResetDescription),
			sub("show", msg.DevClockShowDescription),
		},
	}, r.handleDevClock)
}

// handleDevClock is /devclock. It works only in the staff channel.
func (r *Router) handleDevClock(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	if !r.inDevChannel(i) {
		return reply(s, i, msg.DevOnly)
	}
	clock := r.deps.GameClock
	opts := i.ApplicationCommandData().Options
	if clock == nil || len(opts) == 0 {
		return reply(s, i, msg.CommandFailed)
	}
	switch opts[0].Name {
	case "show":
		return reply(s, i, msg.DevClockNow(clock.Now(), clock.Offset()))
	case "reset":
		clock.Reset()
		return reply(s, i, msg.DevClockResetDone)
	case "forward":
		var by time.Duration
		for _, o := range opts[0].Options {
			switch o.Name {
			case "days":
				by += time.Duration(intOption(o)) * 24 * time.Hour
			case "hours":
				by += time.Duration(intOption(o)) * time.Hour
			}
		}
		if by == 0 {
			return reply(s, i, msg.DevClockNeedAmount)
		}
		now, err := clock.Forward(by)
		if errors.Is(err, game.ErrBadForward) {
			return reply(s, i, msg.DevClockBadForward)
		}
		if err != nil {
			_ = reply(s, i, msg.CommandFailed)
			return fmt.Errorf("move the game clock: %w", err)
		}
		return reply(s, i, msg.DevClockMoved(by, now))
	}
	return reply(s, i, msg.CommandFailed)
}
