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
	GachaPayOption        = "Cara bayar (kosong = kristal kalau ada, kalau tidak koin)"
	GachaPayCoins         = "koin"
	GachaPayTicket        = "kristal"
	GachaCraftDescription = "Tukar fragmen jadi kristal"
	GachaCraftOption      = "Berapa kristal (kosong = 1)"
	GachaOfferPending     = "Ada Galih baru yang masih menunggu keputusanmu. Selesaikan dulu dengan /galih offer sebelum menarik lagi."
	GachaNoTicket         = "Kamu belum punya kristal."
	GachaNotEnoughCoins   = "Koinmu belum cukup untuk menarik."
	GachaNotEnoughFrags   = "Fragmenmu belum cukup."
	GachaEmpty            = "Gacha sedang kosong. Coba lagi nanti."
	gachaMore             = "dan %d lainnya"
	gachaHave             = " (punya)"

	// Embed titles, labels, and copy.
	GachaInfoHeader    = "Mesin Gacha"
	GachaPullHeader    = "Hasil Gacha"
	GachaCraftHeader   = "Tukar Kristal"
	GachaErrorHeader   = "Gacha"
	GachaFieldCoins    = "Koin"
	GachaFieldTickets  = "Kristal"
	GachaFieldFrags    = "Fragmen"
	GachaFieldPity     = "Pity"
	GachaFieldRare     = "Isi Gacha — Langka"
	GachaFieldCommon   = "Isi Gacha — Umum"
	GachaFieldKind     = "Jenis"
	GachaFieldRarity   = "Kelangkaan"
	GachaFieldPaid     = "Bayar"
	GachaFieldFragLeft = "Sisa Fragmen"
	GachaRarityCommon  = "Umum"
	GachaRarityRare    = "Langka"
	GachaRaritySpecial = "Spesial"
	GachaRarityForced  = "Langka (Pity)"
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

// GachaRateStep is one pity-range rare chance step shown in /gacha info.
type GachaRateStep struct {
	From, To, Percent int
}

// GachaShown is everything /gacha info shows.
type GachaShown struct {
	PullCost, Coins, Tickets, Fragments, CraftCost int
	RarePercent, RareGalihPercent                  int
	RareSteps                                      []GachaRateStep
	PityAfter, UntilRare, Pulls                    int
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

// gachaStepsSummary formats stepped rare rates like "5% (tarikan 1–10), 10% (11–32)".
func gachaStepsSummary(steps []GachaRateStep) string {
	parts := make([]string, 0, len(steps))
	for i, st := range steps {
		if i == 0 {
			parts = append(parts, fmt.Sprintf("**%d%%** (tarikan %d–%d)", st.Percent, st.From, st.To))
		} else {
			parts = append(parts, fmt.Sprintf("**%d%%** (%d–%d)", st.Percent, st.From, st.To))
		}
	}
	return strings.Join(parts, ", ")
}

// GachaInfoDesc builds the description of the /gacha info embed.
func GachaInfoDesc(v GachaShown) string {
	var b strings.Builder
	if v.Offer != "" {
		fmt.Fprintf(&b, "Galih baru **%s** masih menunggu keputusanmu (`/galih offer`). Kamu belum bisa menarik lagi sampai selesai.\n\n", escape(v.Offer))
	}
	fmt.Fprintf(&b, "Biaya tarik: **%d koin** atau **1 kristal** · Peluang langka sekarang: **%d%%**\n", v.PullCost, v.RarePercent)
	if len(v.RareSteps) > 0 {
		fmt.Fprintf(&b, "Peluang langka: %s · Pity ke-**%d** pasti langka.\n", gachaStepsSummary(v.RareSteps), v.PityAfter)
	} else {
		fmt.Fprintf(&b, "Pity: tarikan ke-**%d** tanpa barang langka pasti langka.\n", v.PityAfter)
	}
	if v.RareGalihPercent > 0 {
		fmt.Fprintf(&b, "Saat dapat langka: **%d%%** Galih langka, **%d%%** furnitur/dekorasi/gaya langka.\n", v.RareGalihPercent, 100-v.RareGalihPercent)
	}
	fmt.Fprintf(&b, "Duplikat Galih/gaya jadi fragmen (**+%d** umum, **+%d** langka). **%d fragmen** = 1 kristal (`/gacha craft`).", v.DupCommon, v.DupRare, v.CraftCost)
	return b.String()
}

// GachaInfoFooter builds the footer line of /gacha info.
func GachaInfoFooter(pulls int) string {
	return fmt.Sprintf("Total tarikan: %d · Pakai /gacha pull untuk menarik atau /gacha craft untuk tukar kristal.", pulls)
}

// GachaPityText formats how many pulls remain until the next guaranteed rare.
func GachaPityText(untilRare int) string {
	return fmt.Sprintf("%d tarikan lagi", untilRare)
}

// GachaInfo is the plain-text gacha window.
func GachaInfo(v GachaShown, done []Collected) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**Gacha** · %d koin · %d kristal · %d fragmen\n\n", v.Coins, v.Tickets, v.Fragments)
	fmt.Fprintf(&b, "Satu tarikan: %d koin atau 1 kristal. Peluang barang langka: %d%%.\n", v.PullCost, v.RarePercent)
	fmt.Fprintf(&b, "Kalau %d tarikan berturut-turut tidak langka, tarikan ke-%d pasti langka. Pity dalam %d tarikan lagi.\n", v.PityAfter-1, v.PityAfter, v.UntilRare)
	fmt.Fprintf(&b, "Dapat barang yang sudah kamu punya (Galih atau gaya lantai/dinding)? Jadi fragmen: umum +%d, langka +%d. %d fragmen = 1 kristal (/gacha craft).\n", v.DupCommon, v.DupRare, v.CraftCost)
	if v.Offer != "" {
		fmt.Fprintf(&b, "\nGalih baru **%s** menunggu keputusanmu (/galih offer); kamu belum bisa menarik lagi sampai itu selesai.\n", escape(v.Offer))
	}
	fmt.Fprintf(&b, "\nIsi gacha:\nLangka: %s\nUmum: %s", poolList(v.Rare, 500), poolList(v.Common, 700))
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
		return fmt.Sprintf("Kamu sudah punya ini — berubah jadi **+%d fragmen** (total **%d**).", r.Fragments, r.FragmentsTotal)
	default:
		return "Sudah masuk ke tasmu."
	}
}

// GachaPullPaidText formats how the pull was paid and what remains.
func GachaPullPaidText(r PullShown) string {
	if r.Ticket {
		return fmt.Sprintf("1 kristal (sisa %d)", r.Tickets)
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
		fmt.Fprintf(&b, "Kamu sudah punya ini, jadi +%d fragmen (total %d).\n", r.Fragments, r.FragmentsTotal)
	default:
		b.WriteString("Sudah masuk ke tasmu.\n")
	}
	if r.Ticket {
		fmt.Fprintf(&b, "Bayar: 1 kristal (sisa %d).", r.Tickets)
	} else {
		fmt.Fprintf(&b, "Bayar: %d koin (sisa %d).", r.Spent, r.Coins)
	}
	if r.Forced {
		b.WriteString(" Langka ini pasti dari pity.")
	} else {
		fmt.Fprintf(&b, " Pity dalam %d tarikan lagi.", r.UntilRare)
	}
	return collected(done) + b.String()
}

// GachaCrafted is the answer to crafting pull crystals.
func GachaCrafted(count, spent, fragments, tickets int, done []Collected) string {
	return collected(done) + fmt.Sprintf("Kamu menukar **%d fragmen** jadi **%d kristal**. Sisa fragmenmu **%d**, kristalmu **%d**.", spent, count, fragments, tickets)
}
