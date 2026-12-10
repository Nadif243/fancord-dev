package msg

import (
	"fmt"
	"strings"
)

// Texts for the Galih achievement system and /galih achievements (Indonesian).
const (
	GalihAchievementsDescription = "Lihat progres pencapaian dan klaim hadiahnya"

	AchEmbedHeader        = "Pencapaian"
	AchErrorHeader        = "Pencapaian"
	AchFieldUnlocked      = "Pencapaian Baru!"
	AchUnlockedHint       = "Klaim hadiahnya di `/galih achievements`."
	AchButtonClaimAll     = "Klaim Semua"
	AchSelectPlaceholder  = "Klaim pencapaian satu per satu..."
	AchFooter             = "Gunakan tombol kategori untuk berpindah halaman · Klaim semua atau pilih satu per satu."
	AchFooterDone         = "Semua pencapaian sudah selesai dan diklaim!"
	AchErrUnknown         = "Pencapaian itu tidak ditemukan."
	AchErrLocked          = "Pencapaian ini belum terbuka."
	AchErrAlreadyClaimed  = "Hadiah pencapaian ini sudah kamu klaim."
	AchErrNoneClaimable   = "Belum ada pencapaian yang siap diklaim saat ini."
	AchStatusReadyBanner  = "Ada **%d** pencapaian siap diklaim di `/galih achievements`."
)

// AchCategoryTitle returns the Indonesian tab/page title for an achievement category key.
func AchCategoryTitle(cat string) string {
	switch cat {
	case "harian":
		return "Harian & Kunjungan"
	case "latihan":
		return "Latihan & Gacha"
	case "koleksi":
		return "Koleksi & Rumah"
	}
	return cat
}

// AchCategoryButtonLabel appends "(N)" when a category has claimable achievements.
func AchCategoryButtonLabel(cat string, ready int) string {
	title := AchCategoryTitle(cat)
	if ready > 0 {
		return fmt.Sprintf("%s (%d)", title, ready)
	}
	return title
}

// AchClaimAllLabel returns the label for the Claim All button.
func AchClaimAllLabel(ready int) string {
	if ready > 0 {
		return fmt.Sprintf("%s (%d)", AchButtonClaimAll, ready)
	}
	return AchButtonClaimAll
}

// AchRewardShown is a plain display copy of an achievement's reward.
type AchRewardShown struct {
	Coins     int
	Fragments int
	Tickets   int
	Foods     []StatusFood
}

// AchRewardSummary formats a reward as "+60 koin, +2 Dango".
func AchRewardSummary(r AchRewardShown) string {
	var parts []string
	if r.Coins > 0 {
		parts = append(parts, fmt.Sprintf("+%d koin", r.Coins))
	}
	if r.Fragments > 0 {
		parts = append(parts, fmt.Sprintf("+%d fragmen", r.Fragments))
	}
	if r.Tickets > 0 {
		parts = append(parts, fmt.Sprintf("+%d kristal", r.Tickets))
	}
	for _, f := range r.Foods {
		if f.Count > 0 && f.Name != "" {
			parts = append(parts, fmt.Sprintf("+%d %s", f.Count, escape(f.Name)))
		}
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ", ")
}

// AchUnlockedLine is one newly unlocked achievement for an embed notification field.
type AchUnlockedLine struct {
	Name   string
	Reward AchRewardShown
}

// AchUnlockedField formats the "Pencapaian Baru!" embed field value.
func AchUnlockedField(list []AchUnlockedLine) string {
	if len(list) == 0 {
		return ""
	}
	var b strings.Builder
	for _, u := range list {
		fmt.Fprintf(&b, "• **%s** — hadiah: %s\n", escape(u.Name), AchRewardSummary(u.Reward))
	}
	b.WriteString(AchUnlockedHint)
	return b.String()
}

// AchEntryShown is one achievement line inside /galih achievements.
type AchEntryShown struct {
	Name     string
	Desc     string
	Progress int
	Target   int
	State    int // 0 locked, 1 ready, 2 claimed
	Reward   AchRewardShown
}

// AchStatusReadyLine returns the status banner when unclaimed achievements are waiting.
func AchStatusReadyLine(ready int) string {
	if ready <= 0 {
		return ""
	}
	return fmt.Sprintf(AchStatusReadyBanner, ready)
}

// AchClaimNotice builds the confirmation banner shown at the top of /galih achievements after claiming.
func AchClaimNotice(names []string, total AchRewardShown) string {
	summary := AchRewardSummary(total)
	if len(names) == 1 {
		return fmt.Sprintf("Hadiah diklaim (**%s**): **%s**.", escape(names[0]), summary)
	}
	return fmt.Sprintf("**%d pencapaian** diklaim! Didapat: **%s**.", len(names), summary)
}

// AchPageDesc renders the summary line and all entries for one category page of /galih achievements.
func AchPageDesc(notice string, completed, total, ready int, entries []AchEntryShown) string {
	var b strings.Builder
	if notice != "" {
		b.WriteString(notice)
		b.WriteString("\n\n")
	}
	fmt.Fprintf(&b, "Selesai: **%d/%d**", completed, total)
	if ready > 0 {
		fmt.Fprintf(&b, " · Siap diklaim: **%d**", ready)
	}
	b.WriteString("\n\n")
	for _, e := range entries {
		switch e.State {
		case 1:
			fmt.Fprintf(&b, "**[Siap]** **%s** — %s (%d/%d)\n", escape(e.Name), escape(e.Desc), e.Progress, e.Target)
			fmt.Fprintf(&b, "└ Hadiah: **%s**\n", AchRewardSummary(e.Reward))
		case 2:
			fmt.Fprintf(&b, "[Diklaim] **%s** — %s (%d/%d)\n", escape(e.Name), escape(e.Desc), e.Progress, e.Target)
		default:
			fmt.Fprintf(&b, "[%d/%d] **%s** — %s\n", e.Progress, e.Target, escape(e.Name), escape(e.Desc))
			fmt.Fprintf(&b, "└ Hadiah: %s\n", AchRewardSummary(e.Reward))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
