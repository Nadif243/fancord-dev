package msg

import (
	"fmt"
	"strings"
)

// The texts of the gacha (Indonesian). The numbers in them come from the game; the wording is a working draft.

const (
	GachaDescription      = "Tarik hadiah: dekorasi, furnitur, dan Galih baru"
	GachaInfoDescription  = "Lihat biaya, peluang, dan isi gacha"
	GachaPullDescription  = "Tarik satu kali"
	GachaPayOption        = "Cara bayar (kosong = tiket kalau ada, kalau tidak koin)"
	GachaPayCoins         = "koin"
	GachaPayTicket        = "tiket"
	GachaCraftDescription = "Tukar pecahan jadi tiket tarik"
	GachaCraftOption      = "Berapa tiket (kosong = 1)"
	GachaOfferPending     = "Ada Galih menang yang masih menunggu keputusanmu. Selesaikan dulu dengan /galih offer sebelum menarik lagi."
	GachaNoTicket         = "Kamu belum punya tiket tarik."
	GachaNotEnoughCoins   = "Koinmu belum cukup untuk menarik."
	GachaNotEnoughFrags   = "Pecahanmu belum cukup."
	GachaEmpty            = "Gacha sedang kosong. Coba lagi nanti."
	gachaMore             = "dan %d lainnya"
	gachaHave             = " (punya)"

	// Embed titles, labels, and copy.
	GachaInfoHeader    = "Mesin Gacha"
	GachaPullHeader    = "Hasil Gacha"
	GachaCraftHeader   = "Tukar Tiket"
	GachaErrorHeader   = "Gacha"
	GachaFieldCoins    = "Koin"
	GachaFieldTickets  = "Tiket"
	GachaFieldFrags    = "Pecahan"
	GachaFieldPity     = "Jaminan Langka"
	GachaFieldRare     = "Isi Gacha — Langka"
	GachaFieldCommon   = "Isi Gacha — Biasa"
	GachaFieldKind     = "Jenis"
	GachaFieldRarity   = "Kelangkaan"
	GachaFieldPaid     = "Bayar"
	GachaFieldFragLeft = "Sisa Pecahan"
	GachaRarityCommon  = "Biasa"
	GachaRarityRare    = "Langka"
	GachaRarityForced  = "Langka (Jaminan)"
)

// Outcomes of a pull, as the text needs to tell them apart.
const (
	PullNew       = "new"
	PullTeam      = "team"
	PullOffer     = "offer"
	PullDuplicate = "duplicate"
)

// GachaPoolLine is one thing the gacha can give.
type GachaPoolLine struct {
	Name string
	Have bool
}

// GachaShown is everything /gacha info shows.
type GachaShown struct {
	PullCost, Coins, Tickets, Fragments, CraftCost int
	RarePercent, PityAfter, UntilRare, Pulls       int
	DupCommon, DupRare                             int
	Offer                                          string
	Rare, Common                                   []GachaPoolLine
}

// poolList joins pool lines with commas, stopping before the text gets longer than limit characters.
func poolList(lines []GachaPoolLine, limit int) string {
	if len(lines) == 0 {
		return "-"
	}
	var b strings.Builder
	for n, l := range lines {
		part := escape(l.Name)
		if l.Have {
			part += gachaHave
		}
		if b.Len() > 0 {
			part = ", " + part
		}
		if b.Len()+len(part) > limit {
			fmt.Fprintf(&b, ", "+gachaMore, len(lines)-n)
			return b.String()
		}
		b.WriteString(part)
	}
	return b.String()
}

// GachaPoolField formats a rarity pool list to safely fit inside a Discord embed field.
func GachaPoolField(lines []GachaPoolLine) string {
	return poolList(lines, 900)
}

// GachaInfoDesc builds the description of the /gacha info embed.
func GachaInfoDesc(v GachaShown) string {
	var b strings.Builder
	if v.Offer != "" {
		fmt.Fprintf(&b, "Galih **%s** masih menunggu keputusanmu (`/galih offer`). Kamu belum bisa menarik lagi sampai selesai.\n\n", escape(v.Offer))
	}
	fmt.Fprintf(&b, "Biaya tarik: **%d koin** atau **1 tiket** · Peluang langka: **%d%%**\n", v.PullCost, v.RarePercent)
	fmt.Fprintf(&b, "Jaminan: tarikan ke-**%d** tanpa barang langka pasti langka.\n", v.PityAfter)
	fmt.Fprintf(&b, "Duplikat Galih/gaya jadi pecahan (**+%d** biasa, **+%d** langka). **%d pecahan** = 1 tiket (`/gacha craft`).", v.DupCommon, v.DupRare, v.CraftCost)
	return b.String()
}

// GachaInfoFooter builds the footer line of /gacha info.
func GachaInfoFooter(pulls int) string {
	return fmt.Sprintf("Total tarikan: %d · Pakai /gacha pull untuk menarik atau /gacha craft untuk tukar tiket.", pulls)
}

// GachaPityText formats how many pulls remain until the next guaranteed rare.
func GachaPityText(untilRare int) string {
	return fmt.Sprintf("%d tarikan lagi", untilRare)
}

// GachaInfo is the plain-text gacha window.
func GachaInfo(v GachaShown, done []Collected) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**Gacha** · %d koin · %d tiket · %d pecahan\n\n", v.Coins, v.Tickets, v.Fragments)
	fmt.Fprintf(&b, "Satu tarikan: %d koin atau 1 tiket. Peluang barang langka: %d%%.\n", v.PullCost, v.RarePercent)
	fmt.Fprintf(&b, "Kalau %d tarikan berturut-turut tidak langka, tarikan ke-%d pasti langka. Langka pasti dalam %d tarikan lagi.\n", v.PityAfter-1, v.PityAfter, v.UntilRare)
	fmt.Fprintf(&b, "Dapat barang yang sudah kamu punya (Galih atau gaya lantai/dinding)? Jadi pecahan: biasa +%d, langka +%d. %d pecahan = 1 tiket (/gacha craft).\n", v.DupCommon, v.DupRare, v.CraftCost)
	if v.Offer != "" {
		fmt.Fprintf(&b, "\nGalih **%s** menunggu keputusanmu (/galih offer); kamu belum bisa menarik lagi sampai itu selesai.\n", escape(v.Offer))
	}
	fmt.Fprintf(&b, "\nIsi gacha:\nLangka: %s\nBiasa: %s", poolList(v.Rare, 500), poolList(v.Common, 700))
	return collected(done) + b.String()
}

// PullShown is the result of one pull.
type PullShown struct {
	Name                      string
	Rare                      bool
	Outcome                   string // PullNew, PullTeam, PullOffer or PullDuplicate
	Slot                      int
	Fragments, FragmentsTotal int
	Forced                    bool
	Ticket                    bool
	Spent, Coins, Tickets     int
	UntilRare                 int
	Pulls                     int
}

// GachaPullTitle builds the bold embed title for a pull result.
func GachaPullTitle(name string, rare bool) string {
	if rare {
		return name + " — Langka!"
	}
	return name
}

// GachaPullOutcomeDesc explains what happened to the pulled item.
func GachaPullOutcomeDesc(r PullShown) string {
	switch r.Outcome {
	case PullTeam:
		return fmt.Sprintf("Galih baru bergabung di **slot %d** timmu.", r.Slot)
	case PullOffer:
		return "Timmu sudah penuh! Galih ini menunggu keputusanmu di `/galih offer`."
	case PullDuplicate:
		return fmt.Sprintf("Kamu sudah punya ini — berubah jadi **+%d pecahan** (total **%d**).", r.Fragments, r.FragmentsTotal)
	default:
		return "Sudah masuk ke tasmu."
	}
}

// GachaPullPaidText formats how the pull was paid and what remains.
func GachaPullPaidText(r PullShown) string {
	if r.Ticket {
		return fmt.Sprintf("1 tiket (sisa %d)", r.Tickets)
	}
	return fmt.Sprintf("%d koin (sisa %d)", r.Spent, r.Coins)
}

// GachaPullRarityText formats the rarity field value.
func GachaPullRarityText(rare, forced bool) string {
	if forced {
		return GachaRarityForced
	}
	if rare {
		return GachaRarityRare
	}
	return GachaRarityCommon
}

// GachaPullFooter builds the footer under a pull showcase embed.
func GachaPullFooter(pulls int, offer bool) string {
	if offer {
		return fmt.Sprintf("Tarikan ke-%d · Selesaikan /galih offer sebelum menarik lagi.", pulls)
	}
	return fmt.Sprintf("Tarikan ke-%d", pulls)
}

// GachaPulled is the plain-text answer to a pull.
func GachaPulled(r PullShown, done []Collected) string {
	var b strings.Builder
	b.WriteString("Hasil tarikan: **" + escape(r.Name) + "**")
	if r.Rare {
		b.WriteString(shopRarityRare)
	}
	b.WriteString("!\n")
	switch r.Outcome {
	case PullTeam:
		fmt.Fprintf(&b, "Galih baru bergabung di slot %d timmu.\n", r.Slot)
	case PullOffer:
		b.WriteString("Timmu sudah penuh, jadi Galih ini menunggu keputusanmu (/galih offer). Kamu belum bisa menarik lagi sampai itu selesai.\n")
	case PullDuplicate:
		fmt.Fprintf(&b, "Kamu sudah punya ini, jadi +%d pecahan (total %d).\n", r.Fragments, r.FragmentsTotal)
	default:
		b.WriteString("Sudah masuk ke tasmu.\n")
	}
	if r.Ticket {
		fmt.Fprintf(&b, "Bayar: 1 tiket (sisa %d).", r.Tickets)
	} else {
		fmt.Fprintf(&b, "Bayar: %d koin (sisa %d).", r.Spent, r.Coins)
	}
	if r.Forced {
		b.WriteString(" Langka ini pasti karena aturan keberuntungan.")
	} else {
		fmt.Fprintf(&b, " Langka pasti dalam %d tarikan lagi.", r.UntilRare)
	}
	return collected(done) + b.String()
}

// GachaCrafted is the answer to crafting tickets.
func GachaCrafted(count, spent, fragments, tickets int, done []Collected) string {
	return collected(done) + fmt.Sprintf("Kamu menukar **%d pecahan** jadi **%d tiket tarik**. Sisa pecahanmu **%d**, tiketmu **%d**.", spent, count, fragments, tickets)
}
