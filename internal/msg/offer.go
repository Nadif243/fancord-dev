package msg

import (
	"fmt"
	"strings"
)

// The texts of the waiting Galih and of stat extraction (Indonesian). The wording is a working draft.

const (
	GalihOfferDescription   = "Lihat Galih baru yang menunggu keputusanmu"
	GalihSwapDescription    = "Masukkan Galih baru ke tim, menggantikan salah satu Galihmu"
	GalihSwapSlotOption     = "Slot Galih yang diganti"
	GalihConfirmOption      = "Setuju meski ada yang hilang atau berbayar"
	GalihScrapDescription   = "Ubah Galih baru jadi fragmen"
	GalihExtractDescription = "Ambil semua latihan satu Galih jadi esensi (berbayar mahal)"
	GalihExtractSlotOption  = "Slot Galih yang diekstrak"
	GalihApplyDescription   = "Pakai esensi ke satu Galih"
	GalihApplyItemOption    = "Nomor esensi"
	GalihApplySlotOption    = "Slot Galih yang diberi (kosong = 1)"

	OfferNone             = "Tidak ada Galih baru yang menunggu keputusanmu."
	ExtractNothing        = "Galih itu belum punya poin latihan untuk diekstrak."
	ExtractBusy           = "Galih itu sedang latihan berat. Tunggu sampai selesai."
	ExtractTooMany        = "Kamu sudah menyimpan terlalu banyak esensi. Pakai dulu dengan /galih apply."
	ExtractNotEnoughCoins = "Koinmu belum cukup untuk mengekstrak."
	ExtractNoItem         = "Esensi dengan nomor itu tidak ada. Lihat daftarnya di /galih status."
	ExtractNoRoom         = "Tidak ada poin dari esensi itu yang muat di Galih itu. Naikkan afeksinya dulu supaya batas latihannya naik."

	// Embed titles, labels, and button copy.
	OfferEmbedHeader        = "Galih Baru"
	SwapAskHeader           = "Konfirmasi Tukar"
	SwapDoneHeader          = "Galih Ditukar"
	ScrapDoneHeader         = "Galih Jadi Fragmen"
	ExtractAskHeader        = "Konfirmasi Ekstrak"
	ExtractDoneHeader       = "Ekstraksi Berhasil"
	ApplyDoneHeader         = "Esensi Dipakai"
	OfferCancelledHeader    = "Dibatalkan"
	OfferCancelledText      = "Aksi dibatalkan. Tidak ada yang berubah."
	OfferFieldBaseStats     = "Stat Dasar"
	OfferFieldScrapValue    = "Jika Dilepas"
	OfferFieldTeam          = "Timmu Sekarang"
	OfferFieldLost          = "Akan Hilang"
	OfferFieldExtractStats  = "Latihan Diambil"
	OfferFieldExtractPrice  = "Biaya Ekstrak"
	OfferFieldExtractItem   = "Esensi"
	OfferFieldCoinsLeft     = "Sisa Koin"
	OfferFieldFragsGained   = "Fragmen Didapat"
	OfferFieldFragsTotal    = "Total Fragmen"
	OfferFieldAppliedMoved  = "Poin Masuk"
	OfferFieldAppliedStatus = "Status Esensi"
	OfferFieldAppliedCap    = "Batas Latihan"
	OfferItemUsedUp         = "Habis terpakai"
	OfferButtonCancel       = "Batal"
	OfferButtonConfirmSwap  = "Konfirmasi Tukar"
)

// StatPart is one stat with a number of points.
type StatPart struct {
	Label  string
	Points int
}

// plusList is "HP +5, POW +3"; parts with no points are left out and an empty list is "-".
func plusList(ps []StatPart) string {
	var out []string
	for _, p := range ps {
		if p.Points != 0 {
			out = append(out, fmt.Sprintf("%s +%d", p.Label, p.Points))
		}
	}
	if len(out) == 0 {
		return "-"
	}
	return strings.Join(out, ", ")
}

// valueList is "HP 4 · POW 4 · DEF 3 · SPD 3".
func valueList(ps []StatPart) string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, fmt.Sprintf("%s %d", p.Label, p.Points))
	}
	return strings.Join(out, " · ")
}

// OfferPlusList formats positive stat deltas for embed fields.
func OfferPlusList(ps []StatPart) string { return plusList(ps) }

// OfferValueList formats base stats for embed fields.
func OfferValueList(ps []StatPart) string { return valueList(ps) }

// OfferSlotShown is one team place with what a swap would throw away there.
type OfferSlotShown struct {
	Slot      int // counts from 0
	Name      string
	Trained   []StatPart
	BondLevel int
	Training  string // the label of a heavy training under way
}

// lost says what the Galih in a slot would lose: "latihan POW +5, afeksi Lv 2, latihan berat SPD yang sedang jalan".
func (o OfferSlotShown) lost() string {
	var parts []string
	if t := plusList(o.Trained); t != "-" {
		parts = append(parts, "latihan "+t)
	}
	if o.BondLevel > 0 {
		parts = append(parts, fmt.Sprintf("afeksi Lv %d", o.BondLevel))
	}
	if o.Training != "" {
		parts = append(parts, "latihan berat "+o.Training+" yang sedang jalan")
	}
	if len(parts) == 0 {
		return "afeksinya"
	}
	return strings.Join(parts, ", ")
}

// LostSummary returns what swapping out this slot would lose.
func (o OfferSlotShown) LostSummary() string { return o.lost() }

// OfferShown is the waiting Galih.
type OfferShown struct {
	Name      string
	Rare      bool
	Base      []StatPart
	Slots     []OfferSlotShown
	Fragments int
	Price     int
}

// OfferTitle builds the embed title for a waiting Galih.
func OfferTitle(name string, rare bool) string {
	if rare {
		return name + " · Langka"
	}
	return name
}

// OfferTeamField formats the current team slots for the /galih offer embed.
func OfferTeamField(slots []OfferSlotShown) string {
	var b strings.Builder
	for _, s := range slots {
		fmt.Fprintf(&b, "**%d. %s**", s.Slot+1, escape(s.Name))
		if s.BondLevel > 0 || plusList(s.Trained) != "-" || s.Training != "" {
			b.WriteString(" — akan hilang: " + s.lost())
		} else {
			b.WriteString(" — aman ditukar")
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// OfferFooter explains extraction before swapping.
func OfferFooter(extractPrice int) string {
	return fmt.Sprintf("Pilih tombol di bawah untuk menukar atau melepas. Mau simpan latihan dulu? Pakai /galih extract (%d koin).", extractPrice)
}

// OfferScrapValue formats the fragment payout shown in the /galih offer embed field.
func OfferScrapValue(fragments int) string {
	return fmt.Sprintf("+%d fragmen", fragments)
}

// OfferButtonSwapLabel builds the button label for swapping into a slot (1-based).
func OfferButtonSwapLabel(slot int) string { return fmt.Sprintf("Tukar Slot %d", slot) }

// OfferButtonScrapLabel builds the button label for scrapping the waiting Galih.
func OfferButtonScrapLabel(fragments int) string {
	return fmt.Sprintf("Lepas (+%d fragmen)", fragments)
}

// OfferButtonConfirmExtractLabel builds the confirm button label for extraction.
func OfferButtonConfirmExtractLabel(price int) string {
	return fmt.Sprintf("Konfirmasi Ekstrak (%d koin)", price)
}

// GalihOffer is the plain-text view of /galih offer.
func GalihOffer(o OfferShown, done []Collected) string {
	var b strings.Builder
	b.WriteString("Galih baru **" + escape(o.Name) + "**")
	if o.Rare {
		b.WriteString(shopRarityRare)
	}
	b.WriteString(" menunggu keputusanmu.\n")
	fmt.Fprintf(&b, "Stat dasar: %s\n\nTimmu sekarang:\n", valueList(o.Base))
	for _, s := range o.Slots {
		fmt.Fprintf(&b, "%d. %s", s.Slot+1, escape(s.Name))
		if s.BondLevel > 0 || plusList(s.Trained) != "-" || s.Training != "" {
			b.WriteString(" — akan hilang: " + s.lost())
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "\n/galih swap galih:<slot> — masukkan **%s** ke tim, menggantikan Galih di slot itu. Galih lama hilang bersama latihan dan afeksinya.\n", escape(o.Name))
	fmt.Fprintf(&b, "/galih scrap — ubah **%s** jadi %d fragmen.\n", escape(o.Name), o.Fragments)
	fmt.Fprintf(&b, "Mau menyimpan latihan Galih lama? Ekstrak dulu dengan /galih extract (%d koin).", o.Price)
	return collected(done) + b.String()
}

// SwapShown is the answer to a swap.
type SwapShown struct {
	In, Out string
	Slot    int // counts from 0
	Lost    OfferSlotShown
	Price   int
}

// GalihSwapAskEmbedDesc is the button-confirmation prompt when a swap would lose bond or training.
func GalihSwapAskEmbedDesc(r SwapShown) string {
	return fmt.Sprintf(
		"Masukkan **%s** ke **slot %d**? Galih **%s** akan hilang untuk selamanya bersama **%s**.\nKalau mau menyimpan latihannya dulu, batal lalu jalankan `/galih extract galih:%d` (%d koin).",
		escape(r.In), r.Slot+1, escape(r.Out), r.Lost.lost(), r.Slot+1, r.Price)
}

// GalihSwapAsk is the plain-text warning when the swap has not been agreed to yet.
func GalihSwapAsk(r SwapShown, done []Collected) string {
	return collected(done) + fmt.Sprintf(
		"Galih **%s** di slot %d akan hilang untuk selamanya, bersama %s.\nKalau kamu mau menyimpan latihannya, ekstrak dulu dengan /galih extract galih:%d (%d koin).\nKalau tetap mau menukar, jalankan lagi dengan confirm:true.",
		escape(r.Out), r.Slot+1, r.Lost.lost(), r.Slot+1, r.Price)
}

// GalihSwapped is the answer to a swap that was done.
func GalihSwapped(r SwapShown, done []Collected) string {
	return collected(done) + fmt.Sprintf("**%s** bergabung di **slot %d**, menggantikan **%s**.", escape(r.In), r.Slot+1, escape(r.Out))
}

// GalihScrapped is the answer to turning the waiting Galih into fragments.
func GalihScrapped(name string, fragments, total int, done []Collected) string {
	return collected(done) + fmt.Sprintf("**%s** diubah jadi **+%d fragmen** (total **%d**).", escape(name), fragments, total)
}

// ExtractShown is the answer to an extraction.
type ExtractShown struct {
	Name  string
	Slot  int // counts from 0
	Stats []StatPart
	Price int
	Index int
	Coins int
}

// GalihExtractAskEmbedDesc is the button-confirmation prompt for extracting stats.
func GalihExtractAskEmbedDesc(r ExtractShown) string {
	return fmt.Sprintf(
		"Ekstrak semua latihan **%s** (slot %d) menjadi satu esensi?\nLatihan Galih ini kembali ke **0**; **afeksinya tetap**. Esensi bisa dipakai ke Galih mana pun dengan `/galih apply`.",
		escape(r.Name), r.Slot+1)
}

// GalihExtractAsk is the plain-text prompt before agreeing.
func GalihExtractAsk(r ExtractShown, done []Collected) string {
	return collected(done) + fmt.Sprintf(
		"Mengekstrak **%s** (slot %d) mengambil semua latihannya (%s) jadi satu esensi, dan harganya %d koin. Latihan Galih itu kembali ke 0; afeksinya tetap.\nEsensi bisa dipakai ke Galih mana pun dengan /galih apply. Kalau setuju, jalankan lagi dengan confirm:true.",
		escape(r.Name), r.Slot+1, plusList(r.Stats), r.Price)
}

// GalihExtracted is the answer to an extraction that was done.
func GalihExtracted(r ExtractShown, done []Collected) string {
	return collected(done) + fmt.Sprintf("Latihan **%s** diekstrak jadi **esensi #%d** (%s). Pakai dengan `/galih apply item:%d`.",
		escape(r.Name), r.Index, plusList(r.Stats), r.Index)
}

// ApplyShown is the answer to using an extracted-stat item.
type ApplyShown struct {
	Item    int
	Name    string
	Moved   []StatPart
	Left    []StatPart
	UsedUp  bool
	Trained []StatPart
	Cap     int
}

// GalihApplyStatusText describes what remains in an extract item after applying it.
func GalihApplyStatusText(r ApplyShown) string {
	if r.UsedUp {
		return OfferItemUsedUp
	}
	return "Sisa: " + plusList(r.Left)
}

// GalihApplied is the answer to using an extracted-stat item.
func GalihApplied(r ApplyShown, done []Collected) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Esensi **#%d** dipakai ke **%s**: **%s**.\n", r.Item, escape(r.Name), plusList(r.Moved))
	if r.UsedUp {
		b.WriteString("Esensi itu habis terpakai.")
	} else {
		fmt.Fprintf(&b, "Yang belum muat (batas latihan +%d) tetap tersimpan di esensi: %s.", r.Cap, plusList(r.Left))
	}
	return collected(done) + b.String()
}
