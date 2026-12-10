package msg

import (
	"fmt"
	"strings"
)

// Texts for Item Sets (/room sets, /room applyset) and set completion notices (Indonesian).
const (
	RoomSetsDescription       = "Lihat daftar set item, progres koleksi, dan klaim hadiah set"
	RoomApplySetDescription   = "Terapkan seluruh set item yang sudah lengkap ke salah satu kamar"
	RoomApplySetOption        = "Set item yang ingin diterapkan"
	SetEmbedHeader            = "Set Item"
	SetErrorHeader            = "Set Item"
	SetApplyHeader            = "Terapkan Set"
	SetFieldUnlocked          = "Set Item Lengkap!"
	SetUnlockedHint           = "Klaim hadiahnya di `/room sets` dan pasang ke kamar lewat `/room applyset`."
	SetFieldBadge             = "Set"
	SetButtonClaimAll         = "Klaim Semua"
	SetSelectPlaceholder      = "Klaim hadiah set satu per satu..."
	SetFooter                 = "Set lengkap begitu semua item dimiliki · Pasang ke kamar lewat /room applyset."
	SetFooterAllClaimed       = "Semua hadiah set sudah diklaim! Pasang kapan saja lewat /room applyset."
	SetStatusReadyBanner      = "Ada **%d** hadiah set siap diklaim di `/room sets`."
	SetErrUnknown             = "Set item itu tidak ditemukan."
	SetErrIncomplete          = "Set item ini belum lengkap. Cek item yang masih kurang di `/room sets`."
	SetErrAlreadyClaimed      = "Hadiah untuk set item ini sudah kamu klaim."
	SetErrNoneClaimable       = "Belum ada hadiah set yang siap diklaim saat ini."
	SetErrItemInUse           = "Salah satu furnitur atau hiasan dari set ini sedang terpasang di kamar lain dan tidak ada salinan cadangan. Angkat dulu item tersebut dari kamar lain."
)

// SetStatusReadyLine returns the /galih status banner when completed sets have unclaimed rewards.
func SetStatusReadyLine(ready int) string {
	if ready <= 0 {
		return ""
	}
	return fmt.Sprintf(SetStatusReadyBanner, ready)
}

// SetUnlockedField formats the "Set Item Lengkap!" embed field value.
func SetUnlockedField(list []AchUnlockedLine) string {
	if len(list) == 0 {
		return ""
	}
	var b strings.Builder
	for _, u := range list {
		fmt.Fprintf(&b, "• **%s** — hadiah: %s\n", escape(u.Name), AchRewardSummary(u.Reward))
	}
	b.WriteString(SetUnlockedHint)
	return b.String()
}

// SetClaimAllLabel returns the label for the Claim All button on /room sets.
func SetClaimAllLabel(ready int) string {
	if ready > 0 {
		return fmt.Sprintf("%s (%d)", SetButtonClaimAll, ready)
	}
	return SetButtonClaimAll
}

// SetClaimNotice builds the confirmation banner shown at the top of /room sets after claiming.
func SetClaimNotice(names []string, total AchRewardShown) string {
	summary := AchRewardSummary(total)
	if len(names) == 1 {
		return fmt.Sprintf("Hadiah set diklaim (**%s**): **%s**.", escape(names[0]), summary)
	}
	return fmt.Sprintf("**%d hadiah set** diklaim! Didapat: **%s**.", len(names), summary)
}

// SetItemShown is one item line inside a /room sets embed field.
type SetItemShown struct {
	Name  string
	Owned bool
}

// SetSummaryDesc renders the top description of /room sets.
func SetSummaryDesc(notice string, completed, total, ready int) string {
	var b strings.Builder
	if notice != "" {
		b.WriteString(notice)
		b.WriteString("\n\n")
	}
	fmt.Fprintf(&b, "Set lengkap: **%d/%d**", completed, total)
	if ready > 0 {
		fmt.Fprintf(&b, " · Siap diklaim: **%d**", ready)
	}
	return b.String()
}

// SetFieldName renders the title of one set field in /room sets.
func SetFieldName(name string, owned, total, state int) string {
	switch state {
	case 1:
		return fmt.Sprintf("%s · [Siap Klaim] (%d/%d)", name, owned, total)
	case 2:
		return fmt.Sprintf("%s · [Selesai] (%d/%d)", name, owned, total)
	default:
		return fmt.Sprintf("%s · %d/%d", name, owned, total)
	}
}

// SetFieldValue renders the owned/missing checklist and reward line for one set.
func SetFieldValue(items []SetItemShown, state int, reward AchRewardShown) string {
	parts := make([]string, 0, len(items))
	for _, it := range items {
		if it.Owned {
			parts = append(parts, "**[Ada]** "+escape(it.Name))
		} else {
			parts = append(parts, "[Belum] "+escape(it.Name))
		}
	}
	var b strings.Builder
	b.WriteString(strings.Join(parts, " · "))
	switch state {
	case 1:
		fmt.Fprintf(&b, "\nHadiah: **%s** *(siap diklaim)*", AchRewardSummary(reward))
	case 2:
		b.WriteString("\nHadiah sudah diklaim · Bisa dipasang lewat `/room applyset`.")
	default:
		fmt.Fprintf(&b, "\nHadiah: %s", AchRewardSummary(reward))
	}
	return b.String()
}

// RoomSetApplied builds the confirmation description after /room applyset succeeds.
func RoomSetApplied(setName string, room, pickedUp, placed, decor, movedGalih int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Set **%s** diterapkan ke **kamar %d**!", escape(setName), room+1)
	var notes []string
	if pickedUp > 0 {
		notes = append(notes, fmt.Sprintf("%d item lama diangkat ke tas", pickedUp))
	}
	if placed > 0 {
		notes = append(notes, fmt.Sprintf("%d furnitur dipasang", placed))
	}
	if decor > 0 {
		notes = append(notes, fmt.Sprintf("%d hiasan dinding digantung", decor))
	}
	if len(notes) > 0 {
		b.WriteString("\n" + strings.Join(notes, " · ") + ".")
	}
	if movedGalih > 0 {
		fmt.Fprintf(&b, "\n%d Galih di kamar ini digeser ke petak kosong terdekat agar tidak bertabrakan.", movedGalih)
	}
	return b.String()
}
