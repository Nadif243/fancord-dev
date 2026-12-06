package msg

import (
	"fmt"
	"strings"
)

// The texts of the waiting Galih and of stat extraction (Indonesian). The wording is a working draft.

const (
	GalihOfferDescription   = "Lihat Galih menang yang menunggu keputusanmu"
	GalihSwapDescription    = "Masukkan Galih yang menunggu ke tim, menggantikan salah satu Galihmu"
	GalihSwapSlotOption     = "Slot Galih yang diganti"
	GalihConfirmOption      = "Setuju meski ada yang hilang atau berbayar"
	GalihScrapDescription   = "Ubah Galih yang menunggu jadi pecahan"
	GalihExtractDescription = "Ambil semua latihan satu Galih jadi item ekstrak (berbayar mahal)"
	GalihExtractSlotOption  = "Slot Galih yang diekstrak"
	GalihApplyDescription   = "Pakai item ekstrak ke satu Galih"
	GalihApplyItemOption    = "Nomor item ekstrak"
	GalihApplySlotOption    = "Slot Galih yang diberi (kosong = 1)"

	OfferNone             = "Tidak ada Galih yang menunggu keputusanmu."
	ExtractNothing        = "Galih itu belum punya poin latihan untuk diekstrak."
	ExtractBusy           = "Galih itu sedang latihan berat. Tunggu sampai selesai."
	ExtractTooMany        = "Kamu sudah menyimpan terlalu banyak item ekstrak. Pakai dulu dengan /galih apply."
	ExtractNotEnoughCoins = "Koinmu belum cukup untuk mengekstrak."
	ExtractNoItem         = "Item ekstrak dengan nomor itu tidak ada. Lihat daftarnya di /galih status."
	ExtractNoRoom         = "Tidak ada poin dari item itu yang muat di Galih itu. Naikkan ikatannya dulu supaya batas latihannya naik."
)

// StatPart is one stat with a number of points.
type StatPart struct {
	Label  string
	Points int
}

// plusList is "Kekuatan +5, Kecepatan +3"; parts with no points are left out and an empty list is "-".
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

// valueList is "Kesehatan 8 · Kekuatan 6".
func valueList(ps []StatPart) string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, fmt.Sprintf("%s %d", p.Label, p.Points))
	}
	return strings.Join(out, " · ")
}

// OfferSlotShown is one team place with what a swap would throw away there.
type OfferSlotShown struct {
	Slot      int // counts from 0
	Name      string
	Trained   []StatPart
	BondLevel int
	Training  string // the label of a heavy training under way
}

// lost says what the Galih in a slot would lose: "latihan Kekuatan +5, ikatan Lv 2, dan latihan berat".
func (o OfferSlotShown) lost() string {
	var parts []string
	if t := plusList(o.Trained); t != "-" {
		parts = append(parts, "latihan "+t)
	}
	if o.BondLevel > 0 {
		parts = append(parts, fmt.Sprintf("ikatan Lv %d", o.BondLevel))
	}
	if o.Training != "" {
		parts = append(parts, "latihan berat "+o.Training+" yang sedang jalan")
	}
	if len(parts) == 0 {
		return "ikatannya"
	}
	return strings.Join(parts, ", ")
}

// OfferShown is the waiting Galih.
type OfferShown struct {
	Name      string
	Rare      bool
	Base      []StatPart
	Slots     []OfferSlotShown
	Fragments int
	Price     int
}

// GalihOffer is what /galih offer shows.
func GalihOffer(o OfferShown, done []Collected) string {
	var b strings.Builder
	b.WriteString("Galih **" + escape(o.Name) + "**")
	if o.Rare {
		b.WriteString(shopRarityRare)
	}
	b.WriteString(" menunggu keputusanmu.\n")
	fmt.Fprintf(&b, "Kemampuan dasar: %s\n\nTimmu sekarang:\n", valueList(o.Base))
	for _, s := range o.Slots {
		fmt.Fprintf(&b, "%d. %s", s.Slot+1, escape(s.Name))
		if s.BondLevel > 0 || plusList(s.Trained) != "-" || s.Training != "" {
			b.WriteString(" — akan hilang: " + s.lost())
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "\n/galih swap galih:<slot> — masukkan **%s** ke tim, menggantikan Galih di slot itu. Galih lama hilang bersama latihan dan ikatannya.\n", escape(o.Name))
	fmt.Fprintf(&b, "/galih scrap — ubah **%s** jadi %d pecahan.\n", escape(o.Name), o.Fragments)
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

// GalihSwapAsk is the warning when the swap has not been agreed to yet.
func GalihSwapAsk(r SwapShown, done []Collected) string {
	return collected(done) + fmt.Sprintf(
		"Galih **%s** di slot %d akan hilang untuk selamanya, bersama %s.\nKalau kamu mau menyimpan latihannya, ekstrak dulu dengan /galih extract galih:%d (%d koin).\nKalau tetap mau menukar, jalankan lagi dengan confirm:true.",
		escape(r.Out), r.Slot+1, r.Lost.lost(), r.Slot+1, r.Price)
}

// GalihSwapped is the answer to a swap that was done.
func GalihSwapped(r SwapShown, done []Collected) string {
	return collected(done) + fmt.Sprintf("**%s** bergabung di slot %d, menggantikan **%s**.", escape(r.In), r.Slot+1, escape(r.Out))
}

// GalihScrapped is the answer to turning the waiting Galih into fragments.
func GalihScrapped(name string, fragments, total int, done []Collected) string {
	return collected(done) + fmt.Sprintf("**%s** diubah jadi %d pecahan (total %d).", escape(name), fragments, total)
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

// GalihExtractAsk is what an extraction would take and cost, before the player has agreed.
func GalihExtractAsk(r ExtractShown, done []Collected) string {
	return collected(done) + fmt.Sprintf(
		"Mengekstrak **%s** (slot %d) mengambil semua latihannya (%s) jadi satu item ekstrak, dan harganya %d koin. Latihan Galih itu kembali ke 0; ikatannya tetap.\nItem ekstrak bisa dipakai ke Galih mana pun dengan /galih apply. Kalau setuju, jalankan lagi dengan confirm:true.",
		escape(r.Name), r.Slot+1, plusList(r.Stats), r.Price)
}

// GalihExtracted is the answer to an extraction that was done.
func GalihExtracted(r ExtractShown, done []Collected) string {
	return collected(done) + fmt.Sprintf("Latihan **%s** diekstrak jadi item ekstrak nomor %d (%s). Sisa koinmu %d. Pakai dengan /galih apply item:%d.",
		escape(r.Name), r.Index, plusList(r.Stats), r.Coins, r.Index)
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

// GalihApplied is the answer to using an extracted-stat item.
func GalihApplied(r ApplyShown, done []Collected) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Item ekstrak %d dipakai ke **%s**: %s.\n", r.Item, escape(r.Name), plusList(r.Moved))
	if r.UsedUp {
		b.WriteString("Item itu habis terpakai.")
	} else {
		fmt.Fprintf(&b, "Yang belum muat (batas latihan +%d) tetap di item: %s.", r.Cap, plusList(r.Left))
	}
	return collected(done) + b.String()
}
