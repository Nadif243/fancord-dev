package msg

import (
	"fmt"
	"strings"
)

// Texts for stream tie-in announcements and reward claims inside #game (Indonesian).
const (
	StreamLiveTitle       = "Yuura Sedang Live!"
	StreamLiveFooter      = "Semua Galih yang terdaftar ikut menonton · Hadiah bisa diklaim setelah stream selesai."
	StreamEndedTitle      = "Stream Selesai!"
	StreamButtonClaim     = "Klaim Hadiah"
	StreamButtonCollab    = "Klaim Hadiah Collab"
	StreamClaimHeader     = "Hadiah Stream"
	StreamCollabHeader    = "Hadiah Collab"
	StreamErrorHeader     = "Hadiah Stream"
	StreamFieldStream     = "Stream"
	StreamFieldReward     = "Hadiah"
	StreamFieldTeamBond   = "Afeksi Tim"
	StreamAlreadyClaimed  = "Kamu sudah mengklaim hadiah untuk stream ini."
	StreamExpired         = "Masa klaim hadiah untuk stream ini sudah berakhir."
	StreamNotFound        = "Hadiah stream ini tidak ditemukan atau sudah tidak berlaku."
	DevStreamCollabNotice = "Simulasi hadiah collab recap dikirim ke channel game."
)

// StreamLiveDesc builds the quiet #game notice when Yuura goes live.
func StreamLiveDesc(title, url string) string {
	var b strings.Builder
	b.WriteString("Semua Galih yang terdaftar ikut bersemangat menonton stream Yuura!")
	if title != "" {
		fmt.Fprintf(&b, "\n\n**%s**", escape(title))
	}
	if url != "" {
		fmt.Fprintf(&b, "\n%s", url)
	}
	return b.String()
}

// StreamEndedDesc builds the quiet #game notice when Yuura's stream finishes, inviting players to claim their random reward.
func StreamEndedDesc(title, url string, bondMin, bondMax, fragsMin, fragsMax int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Semua Galih yang terdaftar merasa terhibur setelah ikut menonton Yuura!\nKlaim hadiah acak **+%d–%d Afeksi** untuk semua Galih di timmu dan **+%d–%d Fragmen**.",
		bondMin, bondMax, fragsMin, fragsMax)
	if title != "" {
		fmt.Fprintf(&b, "\n\n**%s**", escape(title))
	}
	if url != "" {
		fmt.Fprintf(&b, "\n%s", url)
	}
	return b.String()
}

// StreamClaimFooter explains the claim button expiry window.
func StreamClaimFooter(claimDays int) string {
	return fmt.Sprintf("Tekan tombol di bawah untuk klaim · Berlaku %d hari (1× per pemain).", claimDays)
}

// StreamCollabTitle builds the celebratory title for a weekly-recap special collab post in #game.
func StreamCollabTitle(group string) string {
	return fmt.Sprintf("Perayaan Collab %s!", group)
}

// StreamCollabDesc builds the weekly-recap collab celebration message in #game.
func StreamCollabDesc(group, title, url string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Rekap pekan ini mencatat momen seru collab **%s**! Semua Galih yang terdaftar ikut bersorak merayakannya — klaim hadiah spesial untuk timmu!", escape(group))
	if title != "" {
		fmt.Fprintf(&b, "\n\n**%s**", escape(title))
	}
	if url != "" {
		fmt.Fprintf(&b, "\n%s", url)
	}
	return b.String()
}

// StreamCollabRewardSummary lists the collab celebration payout on the #game announcement embed.
func StreamCollabRewardSummary(coins, tickets int, foodName string, foodCount int) string {
	var parts []string
	if coins > 0 {
		parts = append(parts, fmt.Sprintf("**+%d** koin", coins))
	}
	if tickets > 0 {
		parts = append(parts, fmt.Sprintf("**+%d** kristal", tickets))
	}
	if foodName != "" && foodCount > 0 {
		parts = append(parts, fmt.Sprintf("**+%d** %s", foodCount, escape(foodName)))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " · ")
}

// StreamGalihLine is one Galih's bond gain from claiming a normal stream reward.
type StreamGalihLine struct {
	Name         string
	Points       int
	LevelsGained int
	Level        int
	Progress     int
	Need         int
}

// StreamClaimNormalDesc builds the player's claim confirmation text for a normal stream.
func StreamClaimNormalDesc(title string, bond, frags int) string {
	if title != "" {
		return fmt.Sprintf("Semua Galih-mu senang ikut menonton **%s**!\nDidapat: **+%d Afeksi** (tiap Galih) dan **+%d Fragmen**.", escape(title), bond, frags)
	}
	return fmt.Sprintf("Semua Galih-mu senang ikut menonton stream Yuura!\nDidapat: **+%d Afeksi** (tiap Galih) dan **+%d Fragmen**.", bond, frags)
}

// StreamClaimTeamLines formats per-Galih bond progress after claiming a normal stream reward.
func StreamClaimTeamLines(list []StreamGalihLine) string {
	var b strings.Builder
	for _, g := range list {
		fmt.Fprintf(&b, "• **%s** (+%d) · %s", escape(g.Name), g.Points, bondText(g.Level, g.Progress, g.Need))
		if g.LevelsGained > 0 {
			b.WriteString(" · **naik level!**")
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// StreamClaimCollabDesc builds the player's claim confirmation text for a weekly-recap collab reward.
func StreamClaimCollabDesc(group, title string) string {
	if title != "" {
		return fmt.Sprintf("Semua Galih-mu ikut bersorak merayakan collab **%s** (**%s**)!", escape(group), escape(title))
	}
	return fmt.Sprintf("Semua Galih-mu ikut bersorak merayakan collab **%s**!", escape(group))
}
