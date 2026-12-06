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

	// the rooms (see rooms.go in the game package); index is the room counted from 0
	Look(viewer, owner string, index int, withGrid bool) (game.RoomLook, error)
	House(viewer, owner string) (game.HouseLook, error)
	Place(userID string, index int, item string, x, y int) (game.RoomResult, error)
	Move(userID string, index int, fromX, fromY, toX, toY int) (game.RoomResult, error)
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
}

// GameClock is the staff clock of the game (see game.Clock). A nil GameClock in Deps means /devclock is not offered.
type GameClock interface {
	Now() time.Time
	Offset() time.Duration
	Forward(d time.Duration) (time.Time, error)
	Reset()
}

// publicAnswers lists which /galih commands answer in front of everybody when they did something. Everything else, and every refusal, is seen only by the player.
// To change who sees what, change this one list.
var publicAnswers = map[string]bool{"daily": true, "weekly": true, "care": true, "train": true}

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
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionBoolean, Name: "confirm", Description: msg.GalihConfirmOption},
			),
			sub("scrap", msg.GalihScrapDescription),
			sub("extract", msg.GalihExtractDescription,
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: "galih", Description: msg.GalihExtractSlotOption, Required: true, MinValue: &minSlot, MaxValue: float64(player.MaxGalih)},
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionBoolean, Name: "confirm", Description: msg.GalihConfirmOption},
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

// inGameChannel checks that a command was used in the game channel. When it was not, the answer ("set up the channel" or "go to #channel") has already been sent, and ok is false.
func (r *Router) inGameChannel(s *discordgo.Session, i *discordgo.InteractionCreate) (ok bool, err error) {
	switch ch := r.gameChannel(); {
	case ch == "":
		return false, replyPrivate(s, i, msg.GalihNoChannel)
	case i.ChannelID != ch:
		return false, replyPrivate(s, i, msg.GalihWrongChannel(ch))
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

// ---- the daily loop ----

// galihSay answers a /galih command: in front of everybody only when the command is on the public list and it really did something.
func galihSay(s *discordgo.Session, i *discordgo.InteractionCreate, command string, happened bool, text string) error {
	if happened && publicAnswers[command] {
		return reply(s, i, text)
	}
	return replyPrivate(s, i, text)
}

// galihFailure answers a game error with the right private text. slot is the Galih the player asked for, counted from 1 (0 when the command has none). It returns an error to log only when something is really wrong (a damaged or unsaveable record), not for things the player can fix.
func galihFailure(s *discordgo.Session, i *discordgo.InteractionCreate, user, what string, slot int, err error) error {
	switch {
	case errors.Is(err, game.ErrNotStarted):
		return replyPrivate(s, i, msg.GalihNotStarted)
	case errors.Is(err, game.ErrNoSuchGalih) && slot > 0:
		return replyPrivate(s, i, msg.GalihNoSuchGalih(slot))
	case errors.Is(err, game.ErrBadInput):
		return replyPrivate(s, i, msg.GalihBadInput)
	case errors.Is(err, player.ErrCorrupt):
		_ = replyPrivate(s, i, msg.GalihSaveDamage)
	case errors.Is(err, player.ErrTooNew):
		_ = replyPrivate(s, i, msg.GalihTooNew)
	default:
		_ = replyPrivate(s, i, msg.GalihSaveFailed)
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
	return galihSay(s, i, "status", true, msg.GalihStatus(statusText(v), collectedText(v.Settled)))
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
	reward := msg.Reward{Claimed: res.Claimed, Streak: res.Streak, StreakLost: res.StreakLost, Coins: res.Coins, FoodName: res.FoodName, FoodCount: res.FoodCount}
	return galihSay(s, i, "daily", res.Claimed, msg.GalihDaily(reward, collectedText(res.Settled)))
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
	reward := msg.Reward{Claimed: res.Claimed, Coins: res.Coins, FoodName: res.FoodName, FoodCount: res.FoodCount}
	return galihSay(s, i, "weekly", res.Claimed, msg.GalihWeekly(reward, collectedText(res.Settled)))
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
	return galihSay(s, i, "care", res.Done, msg.GalihCare(careText(res), collectedText(res.Settled)))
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
		return replyPrivate(s, i, msg.GalihBadInput)
	}
	res, err := r.deps.Game.Train(user, slot-1, stat, heavy)
	if err != nil {
		return galihFailure(s, i, user, "train", slot, err)
	}
	happened := res.Outcome == game.Trained || res.Outcome == game.HeavyStarted
	return galihSay(s, i, "train", happened, msg.GalihTrain(trainText(res), collectedText(res.Settled)))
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
		out := msg.StatusGalih{Slot: g.Slot, Name: g.Name, Level: g.Level, Progress: g.Progress, Need: g.Need, Cap: g.Cap}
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
	c := msg.Care{Done: res.Done, Round: res.Round, RoundsLeft: res.RoundsLeft, Coins: res.Coins}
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
