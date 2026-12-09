package msg

import (
	"fmt"
	"strings"
	"time"

	"github.com/Nadif243/fancord-bot/internal/wib"
)

// The texts of the Galih game's daily loop (Indonesian). The numbers in them come from the game; the wording is a working draft.
// The views below are plain copies of what the game returns, so this package knows nothing about the game itself.

const (
	GalihStatusDescription     = "Lihat koin, Galih, dan hadiah yang bisa diambil"
	GalihDailyDescription      = "Ambil hadiah harian (ganti hari pukul 00.00 WIB)"
	GalihWeeklyDescription     = "Ambil hadiah mingguan (ganti pekan Senin pukul 00.00 WIB)"
	GalihCareDescription       = "Beri makan semua Galih-mu"
	GalihTrainDescription      = "Latih salah satu stat Galih"
	GalihTrainStatDescription  = "Stat yang dilatih"
	GalihTrainHeavyDescription = "Latihan berat: butuh beberapa jam, hasilnya lebih besar"
	GalihTrainSlotDescription  = "Galih yang dilatih (1 sampai 3); kosong = Galih pertama"
	GalihMainDescription       = "Pilih Galih utama (slot 1, selalu ada di rumah)"
	GalihMainSlotDescription   = "Slot Galih yang dijadikan utama (1 sampai 3)"
	GalihPlaceDescription      = "Taruh atau pindahkan Galih ke petak di salah satu kamar"
	GalihPlaceSlotDescription  = "Slot Galih yang ditaruh (1 sampai 3)"
	GalihPickupDescription     = "Angkat Galih dari kamar (selain Galih utama)"
	GalihPickupSlotDescription = "Slot Galih yang diangkat (2 atau 3)"
	GalihNotStarted            = "Kamu belum mulai bermain. Pakai /galih start dulu."
	GalihBadInput              = "Pilihan itu tidak dikenal. Pilih salah satu dari daftar."
	GalihNotYourMenu           = "Menu ini milik pemain lain. Jalankan perintahmu sendiri."
	galihFoodGone              = "Makananmu habis, jadi Galih hanya minum air. Ambil hadiah harian atau mingguan untuk dapat makanan lagi."
	GalihDailyAlreadyTail      = "Kembali lagi setelah pukul 00.00 WIB."
	GalihWeeklyAlreadyTail     = "Pekan baru mulai Senin pukul 00.00 WIB."
	GalihCareAllUsed           = "Perawatan hari ini sudah habis. Coba lagi setelah pukul 00.00 WIB."
	GalihTrainLimit            = "Latihan instan hari ini sudah habis. Coba lagi setelah pukul 00.00 WIB, atau mulai latihan berat (heavy)."
	DevClockDescription        = "Atur waktu game untuk uji coba (khusus dev)"
	DevClockForwardDescription = "Majukan waktu game"
	DevClockDaysDescription    = "Berapa hari"
	DevClockHoursDescription   = "Berapa jam"
	DevClockResetDescription   = "Kembalikan waktu game ke waktu asli"
	DevClockShowDescription    = "Lihat waktu game sekarang"
	DevClockNeedAmount         = "Isi days atau hours (atau keduanya)."
	DevClockBadForward         = "Waktu game hanya bisa dimajukan 1 menit sampai 400 hari sekali jalan, dan paling banyak 400 hari dari jam asli."
	DevClockResetDone          = "Waktu game kembali ke waktu asli. Pemain yang sudah mengambil hadiah pada hari yang dimajukan harus menunggu sampai tanggal asli menyusul."
	devClockWarning            = "Ini waktu game untuk semua pemain; pakai hanya di bot uji coba."

	// Embed titles, labels, and footers for /galih.
	GalihStartHeader     = "Selamat Datang"
	GalihStartTitle      = "Petualangan Galih Dimulai!"
	GalihStartFooter     = "Mulai dengan /galih status, /galih daily, dan /room view."
	GalihStatusHeader    = "Status Galih"
	GalihStatusFooter    = "Pakai /galih daily, /galih care, /galih train, /galih place, atau /galih main."
	GalihDailyHeader     = "Hadiah Harian"
	GalihWeeklyHeader    = "Hadiah Mingguan"
	GalihCareHeader      = "Rawat Galih"
	GalihTrainHeader     = "Latihan Galih"
	GalihMainHeader      = "Galih Utama"
	GalihPlaceHeader     = "Posisi Galih"
	GalihErrorHeader     = "Galih"
	GalihFieldCoins      = "Koin"
	GalihFieldFrags      = "Fragmen"
	GalihFieldStreak     = "Streak"
	GalihFieldClaims     = "Harian / Mingguan"
	GalihFieldCare       = "Rawat"
	GalihFieldTrain      = "Latihan Instan"
	GalihFieldFoods      = "Makanan"
	GalihFieldExtracts   = "Esensi"
	GalihFieldReward     = "Hadiah"
	GalihFieldCareResult = "Hasil Perawatan"
	GalihFieldStat       = "Stat"
	GalihFieldUntil      = "Selesai"
	GalihFieldLeft       = "Sisa Hari Ini"
)

// StatLabel is the name of a stat as players see it.
func StatLabel(stat string) string {
	switch stat {
	case "health":
		return "HP"
	case "power":
		return "POW"
	case "guard":
		return "DEF"
	case "speed":
		return "SPD"
	}
	return stat
}

// GalihNoSuchGalih is the answer to a Galih slot the player does not have.
func GalihNoSuchGalih(slot int) string { return fmt.Sprintf("Kamu belum punya Galih ke-%d.", slot) }

// Collected is a heavy training that finished and was collected when the player opened the game.
type Collected struct {
	Galih  string
	Stat   string
	Gained int
	Coins  int
}

// collected is the lines about finished heavy trainings, with a blank line after them, or "" when there are none.
func collected(list []Collected) string {
	var b strings.Builder
	for _, c := range list {
		b.WriteString("Latihan berat selesai: **" + escape(c.Galih) + "**, " + StatLabel(c.Stat))
		if c.Gained > 0 {
			fmt.Fprintf(&b, " +%d", c.Gained)
		} else {
			b.WriteString(" sudah di batas, tidak ada tambahan")
		}
		fmt.Fprintf(&b, ". +%d koin.\n", c.Coins)
	}
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	return b.String()
}

// discordStamp is a Discord time that shows in each reader's own timezone: "dalam 3 jam" and the clock time.
func discordStamp(t time.Time) string { return fmt.Sprintf("<t:%d:R> (<t:%d:t>)", t.Unix(), t.Unix()) }

// ---- status ----

type StatusStat struct {
	Label         string
	Base, Trained int
}

type StatusGalih struct {
	Slot            int // from 0
	Main            bool
	Name            string
	Room            int // 1-based room number, or 0 when not placed in any room
	X, Y            int
	Level, Progress int
	Need            int // 0 at the top level
	Stats           []StatusStat
	Cap             int
	Training        string    // the stat being trained heavily; empty when none
	Until           time.Time // when that training ends
}

type StatusFood struct {
	Name  string
	Count int
}

type Status struct {
	Coins, Fragments int
	Streak           int
	DailyReady       bool
	WeeklyReady      bool
	CareLeft         int
	TrainLeft        int
	Galih            []StatusGalih
	Foods            []StatusFood
	Offer            string       // the display name of a Galih waiting for a decision ("" when none)
	Extracts         [][]StatPart // the points left in each extracted-stat item
}

func ready(b bool) string {
	if b {
		return "siap diambil"
	}
	return "sudah diambil"
}

// GalihStatus is the private status screen.
func GalihStatus(st Status, done []Collected) string {
	var b strings.Builder
	b.WriteString(collected(done))
	b.WriteString("**Status Galih**\n")
	fmt.Fprintf(&b, "Koin: %d · Fragmen: %d\n", st.Coins, st.Fragments)
	if st.Streak > 0 {
		fmt.Fprintf(&b, "Streak: %d hari\n", st.Streak)
	} else {
		b.WriteString("Streak: belum ada\n")
	}
	fmt.Fprintf(&b, "Hadiah harian: %s · Hadiah mingguan: %s\n", ready(st.DailyReady), ready(st.WeeklyReady))
	fmt.Fprintf(&b, "Perawatan tersisa: %dx · Latihan instan tersisa: %dx\n", st.CareLeft, st.TrainLeft)
	for _, g := range st.Galih {
		b.WriteString("\n")
		tag := ""
		if g.Main {
			tag = " [Utama]"
		}
		fmt.Fprintf(&b, "**%d. %s%s** · afeksi %s · %s\n", g.Slot+1, escape(g.Name), tag, bondText(g.Level, g.Progress, g.Need), galihLocationText(g.Room, g.X, g.Y))
		parts := make([]string, 0, len(g.Stats))
		for _, s := range g.Stats {
			p := fmt.Sprintf("%s %d", s.Label, s.Base+s.Trained)
			if s.Trained > 0 {
				p += fmt.Sprintf(" (+%d)", s.Trained)
			}
			parts = append(parts, p)
		}
		b.WriteString(strings.Join(parts, " · ") + "\n")
		fmt.Fprintf(&b, "Batas latihan tiap stat: +%d\n", g.Cap)
		if g.Training != "" {
			fmt.Fprintf(&b, "Latihan berat: **%s**, selesai %s\n", g.Training, discordStamp(g.Until))
		}
	}
	if st.Offer != "" {
		fmt.Fprintf(&b, "\nGalih baru **%s** menunggu keputusanmu (/galih offer).\n", escape(st.Offer))
	}
	// the foods go last; the extracted-stat items get what is left, so the screen never passes Discord's limit
	var foods strings.Builder
	foods.WriteString("\n")
	if len(st.Foods) == 0 {
		foods.WriteString("**Makanan:** belum punya")
	} else {
		items := make([]string, 0, len(st.Foods))
		for _, f := range st.Foods {
			items = append(items, fmt.Sprintf("%d× %s", f.Count, escape(f.Name)))
		}
		foods.WriteString("**Makanan:** " + strings.Join(items, ", "))
	}
	b.WriteString(extractLines(st.Extracts, statusTextLimit-len([]rune(b.String()))-len([]rune(foods.String()))))
	b.WriteString(foods.String())
	return b.String()
}

// statusTextLimit is how long the status screen may get; Discord stops at 2000 characters, so some room is left for the finished-training notes.
const statusTextLimit = 1900

// extractLines lists the extracted-stat items that fit in room characters, and says how many are left out. The numbers stay the same, so a hidden item can still be used.
func extractLines(items [][]StatPart, room int) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n")
	shown := 0
	for n, e := range items {
		line := fmt.Sprintf("Esensi #%d: %s\n", n+1, plusList(e))
		// keep room for the "left out" line
		if len([]rune(b.String()))+len([]rune(line))+extractMoreRoom > room {
			break
		}
		b.WriteString(line)
		shown++
	}
	if shown < len(items) {
		fmt.Fprintf(&b, "…dan %d esensi lainnya (nomor %d–%d, tetap bisa dipakai).\n", len(items)-shown, shown+1, len(items))
	}
	return b.String()
}

// extractMoreRoom is the room kept for the line that says items were left out.
const extractMoreRoom = 80

// bondText is "Lv 3 (12/50)", or "Lv 50 (maks)" at the top.
func bondText(level, progress, need int) string {
	if need == 0 {
		return fmt.Sprintf("Lv %d (maks)", level)
	}
	return fmt.Sprintf("Lv %d (%d/%d)", level, progress, need)
}

// ---- daily and weekly ----

type Reward struct {
	Claimed    bool
	Streak     int // daily only
	StreakLost bool
	Coins      int
	FoodName   string
	FoodCount  int
}

func rewardText(r Reward) string {
	s := fmt.Sprintf("+%d koin", r.Coins)
	if r.FoodName != "" && r.FoodCount > 0 {
		s += fmt.Sprintf(", +%d %s", r.FoodCount, escape(r.FoodName))
	}
	return s
}

// GalihDaily is the answer to the daily reward: public when claimed, private when it was already taken.
func GalihDaily(r Reward, done []Collected) string {
	if !r.Claimed {
		s := "Hadiah harian hari ini sudah kamu ambil."
		if r.Streak > 0 {
			s += fmt.Sprintf(" Streak: %d hari.", r.Streak)
		}
		return collected(done) + s + " " + GalihDailyAlreadyTail
	}
	s := "Hadiah harian diambil! " + rewardText(r) + fmt.Sprintf(". Streak: %d hari.", r.Streak)
	if r.StreakLost {
		s += " Streak sebelumnya putus, jadi mulai lagi dari 1."
	}
	return collected(done) + s
}

// GalihWeekly is the answer to the weekly reward.
func GalihWeekly(r Reward, done []Collected) string {
	if !r.Claimed {
		return collected(done) + "Hadiah mingguan minggu ini sudah kamu ambil. " + GalihWeeklyAlreadyTail
	}
	return collected(done) + "Hadiah mingguan diambil! " + rewardText(r) + "."
}

// ---- care ----

type CareOne struct {
	Galih        string
	Food         string // empty: only water
	Points       int
	LevelsGained int
	Decayed      int
	Level        int
	Progress     int
	Need         int
}

type Care struct {
	Done       bool
	FreeRound  bool // true when the round did not consume food (free interaction round)
	Round      int
	RoundsLeft int
	Coins      int
	Galih      []CareOne
}

// GalihCare is the answer to "care": public when done, private when the day's rounds are used up.
func GalihCare(c Care, done []Collected) string {
	if !c.Done {
		return collected(done) + GalihCareAllUsed
	}
	var b strings.Builder
	b.WriteString(collected(done))
	fmt.Fprintf(&b, "**Perawatan ke-%d**: +%d koin. Sisa hari ini: %dx.\n", c.Round, c.Coins, c.RoundsLeft)
	water := false
	for _, g := range c.Galih {
		switch {
		case c.FreeRound:
			fmt.Fprintf(&b, "• **%s** diajak main", escape(g.Galih))
		case g.Food == "":
			water = true
			fmt.Fprintf(&b, "• **%s** hanya minum air", escape(g.Galih))
		default:
			fmt.Fprintf(&b, "• **%s** makan %s", escape(g.Galih), escape(g.Food))
		}
		fmt.Fprintf(&b, " (+%d afeksi) · %s", g.Points, bondText(g.Level, g.Progress, g.Need))
		if g.LevelsGained > 0 {
			b.WriteString(" · naik level!")
		}
		if g.Decayed > 0 {
			fmt.Fprintf(&b, " · -%d afeksi karena terlalu lama hanya minum air", g.Decayed)
		}
		b.WriteString("\n")
	}
	if water {
		b.WriteString(galihFoodGone)
	}
	return strings.TrimRight(b.String(), "\n")
}

// ---- train ----

// TrainKind says what happened to a training request.
type TrainKind int

const (
	TrainTrained TrainKind = iota
	TrainHeavyStarted
	TrainBusy
	TrainAtCap
	TrainLimit
)

type Train struct {
	Kind   TrainKind
	Galih  string
	Stat   string
	Gained int
	Value  int
	Cap    int
	Coins  int
	Until  time.Time
	Left   int
}

// GalihTrain is the answer to a training request. Only a training that happened is public.
func GalihTrain(t Train, done []Collected) string {
	stat := StatLabel(t.Stat)
	name := "**" + escape(t.Galih) + "**"
	var s string
	switch t.Kind {
	case TrainTrained:
		s = fmt.Sprintf("%s berlatih **%s**: +%d (sekarang %d dari batas %d). +%d koin. Latihan instan tersisa hari ini: %dx.", name, stat, t.Gained, t.Value, t.Cap, t.Coins, t.Left)
	case TrainHeavyStarted:
		s = fmt.Sprintf("%s mulai latihan berat **%s**, selesai %s. Hasilnya kamu terima otomatis saat membuka game lagi (misalnya lewat /galih status).", name, stat, discordStamp(t.Until))
	case TrainBusy:
		s = fmt.Sprintf("%s masih menjalani latihan berat, selesai %s. Tunggu sampai selesai dulu.", name, discordStamp(t.Until))
	case TrainAtCap:
		s = fmt.Sprintf("%s sudah di batas latihan untuk **%s** (%d dari %d). Naikkan afeksinya lewat /galih care supaya batasnya naik.", name, stat, t.Value, t.Cap)
	case TrainLimit:
		s = GalihTrainLimit
	}
	return collected(done) + s
}

// ---- staff clock ----

// loopDuration writes a length of time in days, hours and minutes ("1 hari 2 jam"); zero is "0 menit".
func loopDuration(d time.Duration) string {
	m := int(d / time.Minute)
	var parts []string
	if days := m / (24 * 60); days > 0 {
		parts = append(parts, fmt.Sprintf("%d hari", days))
	}
	if h := m / 60 % 24; h > 0 {
		parts = append(parts, fmt.Sprintf("%d jam", h))
	}
	if mm := m % 60; mm > 0 {
		parts = append(parts, fmt.Sprintf("%d menit", mm))
	}
	if len(parts) == 0 {
		return "0 menit"
	}
	return strings.Join(parts, " ")
}

var weekdays = [...]string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}

// gameTime is a moment in WIB, such as "Sen 2026-12-07 10:00 WIB".
func gameTime(t time.Time) string {
	t = t.In(wib.Zone)
	return weekdays[t.Weekday()] + " " + t.Format("2006-01-02 15:04") + " WIB"
}

// DevClockNow answers /devclock show.
func DevClockNow(now time.Time, offset time.Duration) string {
	if offset == 0 {
		return "Jam game: **" + gameTime(now) + "** (sama dengan jam asli)."
	}
	return "Jam game: **" + gameTime(now) + "** (maju " + loopDuration(offset) + " dari jam asli). " + devClockWarning
}

// DevClockMoved answers /devclock forward.
func DevClockMoved(by time.Duration, now time.Time) string {
	return "Jam game maju " + loopDuration(by) + ". Sekarang: **" + gameTime(now) + "**. " + devClockWarning
}

// ---- embed helpers ----

// GalihDiscordStamp formats a Discord relative + clock timestamp for embed fields.
func GalihDiscordStamp(t time.Time) string { return discordStamp(t) }

// GalihStatusOfferBanner is the alert shown at the top of /galih status when a Galih waits for a decision.
func GalihStatusOfferBanner(offer string) string {
	return fmt.Sprintf("Galih baru **%s** menunggu keputusanmu di `/galih offer`.", escape(offer))
}

// GalihStreakText formats the streak count for an inline status field.
func GalihStreakText(streak int) string {
	if streak > 0 {
		return fmt.Sprintf("%d hari", streak)
	}
	return "Belum ada"
}

// GalihClaimsText formats daily and weekly claim readiness for an inline status field.
func GalihClaimsText(dailyReady, weeklyReady bool) string {
	short := func(b bool) string {
		if b {
			return "Siap"
		}
		return "Sudah"
	}
	return short(dailyReady) + " / " + short(weeklyReady)
}

// galihLocationText formats where a Galih stands ("Kamar 1 (3,3)") or "Tidak di kamar" when off-house.
func galihLocationText(room, x, y int) string {
	if room <= 0 {
		return "Tidak di kamar"
	}
	return fmt.Sprintf("Kamar %d (%d,%d)", room, x, y)
}

// GalihSlotFieldName is the field title for one Galih in /galih status.
func GalihSlotFieldName(g StatusGalih) string {
	if g.Main {
		return fmt.Sprintf("%d. %s [Utama] · Afeksi %s", g.Slot+1, g.Name, bondText(g.Level, g.Progress, g.Need))
	}
	return fmt.Sprintf("%d. %s · Afeksi %s", g.Slot+1, g.Name, bondText(g.Level, g.Progress, g.Need))
}

// GalihSlotFieldValue is the location, stats, training cap, and active heavy training line for one Galih in /galih status.
func GalihSlotFieldValue(g StatusGalih) string {
	parts := make([]string, 0, len(g.Stats))
	for _, s := range g.Stats {
		p := fmt.Sprintf("%s **%d**", s.Label, s.Base+s.Trained)
		if s.Trained > 0 {
			p += fmt.Sprintf(" (+%d)", s.Trained)
		}
		parts = append(parts, p)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Lokasi: **%s**\n", galihLocationText(g.Room, g.X, g.Y))
	b.WriteString(strings.Join(parts, " · "))
	fmt.Fprintf(&b, "\nBatas latihan: +%d per stat", g.Cap)
	if g.Training != "" {
		fmt.Fprintf(&b, "\nLatihan berat: **%s**, selesai %s", g.Training, discordStamp(g.Until))
	}
	return b.String()
}

// GalihPlaced answers /galih place; changed is false when the Galih was already on that tile.
func GalihPlaced(name string, x, y, room int, changed bool, done []Collected) string {
	if !changed {
		return collected(done) + fmt.Sprintf("**%s** sudah berada di petak (%d,%d) di kamar %d.", escape(name), x, y, room+1)
	}
	return collected(done) + fmt.Sprintf("**%s** ditaruh di petak (%d,%d) di kamar %d.", escape(name), x, y, room+1)
}

// GalihPickedUp answers /galih pickup or picking up a Galih with /room pickup; changed is false when it was already outside rooms.
func GalihPickedUp(name string, room int, changed bool, done []Collected) string {
	if !changed {
		return collected(done) + fmt.Sprintf("**%s** sedang tidak berada di kamar mana pun.", escape(name))
	}
	return collected(done) + fmt.Sprintf("**%s** diangkat dari kamar %d. Galih tetap ada di timmu.", escape(name), room+1)
}

// GalihMainSet answers /galih main.
func GalihMainSet(name, oldMain string, room, x, y int, tookSpot, changed bool, done []Collected) string {
	if !changed {
		return collected(done) + fmt.Sprintf("**%s** sudah menjadi Galih utama.", escape(name))
	}
	if tookSpot {
		return collected(done) + fmt.Sprintf("**%s** sekarang menjadi **Galih utama** (slot 1) dan menempati posisi **%s** di kamar %d petak (%d,%d).", escape(name), escape(oldMain), room+1, x, y)
	}
	return collected(done) + fmt.Sprintf("**%s** sekarang menjadi **Galih utama** (slot 1) di kamar %d petak (%d,%d).", escape(name), room+1, x, y)
}

// GalihFoodsField formats the player's food inventory for an embed field.
func GalihFoodsField(foods []StatusFood) string {
	if len(foods) == 0 {
		return "Belum punya"
	}
	items := make([]string, 0, len(foods))
	for _, f := range foods {
		items = append(items, fmt.Sprintf("%d× %s", f.Count, escape(f.Name)))
	}
	return strings.Join(items, " · ")
}

// GalihExtractsField formats extracted-stat items for an embed field, staying safely within Discord's 1024-char field limit.
func GalihExtractsField(items [][]StatPart) string {
	return strings.TrimSpace(extractLines(items, 950))
}

// GalihCareLines formats the per-Galih outcomes of one care round for an embed field, and reports whether any Galih ran out of food.
func GalihCareLines(c Care) (lines string, foodGone bool) {
	var b strings.Builder
	for _, g := range c.Galih {
		switch {
		case c.FreeRound:
			fmt.Fprintf(&b, "• **%s** diajak main", escape(g.Galih))
		case g.Food == "":
			foodGone = true
			fmt.Fprintf(&b, "• **%s** minum air", escape(g.Galih))
		default:
			fmt.Fprintf(&b, "• **%s** makan %s", escape(g.Galih), escape(g.Food))
		}
		fmt.Fprintf(&b, " (+%d) · %s", g.Points, bondText(g.Level, g.Progress, g.Need))
		if g.LevelsGained > 0 {
			b.WriteString(" · **naik level!**")
		}
		if g.Decayed > 0 {
			fmt.Fprintf(&b, " · -%d afeksi", g.Decayed)
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n"), foodGone
}

// GalihCareBanner is the short summary line above the care result fields.
func GalihCareBanner(round int, foodGone bool) string {
	s := fmt.Sprintf("Perawatan ke-%d selesai!", round)
	if foodGone {
		s += "\n" + galihFoodGone
	}
	return s
}
