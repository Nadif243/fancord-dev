package msg

import (
	"fmt"
	"strconv"
	"strings"
)

// Texts for /room inventory (Indonesian).
const (
	RoomInventoryDescription = "Lihat semua koleksi furnitur, hiasan dinding, lantai, dan dinding yang kamu punya"
	InvEmbedHeader           = "Inventori Rumah"
	InvErrorHeader           = "Inventori Rumah"
	InvSelectPlaceholder     = "Pilih item untuk lihat pratinjau..."
	InvFooter                = "Gunakan tombol kategori untuk berpindah · Pilih item di menu untuk lihat pratinjau gambar."
	InvPreviewField          = "Pratinjau Item"
)

// InvTabTitle returns the Indonesian title of one housing inventory tab.
func InvTabTitle(tab string) string {
	switch tab {
	case "furniture":
		return "Furnitur"
	case "decor":
		return "Hiasan Dinding"
	case "floor":
		return "Lantai"
	case "wall":
		return "Dinding"
	}
	return tab
}

// InvTabButtonLabel formats a compact button label with owned/total counts.
func InvTabButtonLabel(tab string, owned, total int) string {
	short := InvTabTitle(tab)
	if tab == "decor" {
		short = "Hiasan"
	}
	return fmt.Sprintf("%s (%d/%d)", short, owned, total)
}

// InvItemShown is one housing item formatted for /room inventory.
type InvItemShown struct {
	Name      string
	Rare      bool
	Set       string
	Starter   bool
	IsStyle   bool
	W, D      int
	Owned     int
	Placed    int
	Free      int
	UsedRooms []int
}

// InvPageDesc renders the summary and item list for one tab of /room inventory.
func InvPageDesc(tab string, ownedAll, totalAll, tabOwned, tabTotal int, items []InvItemShown) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Koleksi rumah: **%d/%d** jenis · %s: **%d/%d**\n\n", ownedAll, totalAll, InvTabTitle(tab), tabOwned, tabTotal)
	if len(items) == 0 {
		fmt.Fprintf(&b, "Belum punya %s. Dapatkan dari `/shop view` atau `/gacha pull`.", strings.ToLower(InvTabTitle(tab)))
		return b.String()
	}
	for _, it := range items {
		fmt.Fprintf(&b, "• **%s**", escape(it.Name))
		if it.Rare {
			b.WriteString(" *(langka)*")
		}
		if it.IsStyle {
			if len(it.UsedRooms) > 0 {
				nums := make([]string, len(it.UsedRooms))
				for i, r := range it.UsedRooms {
					nums[i] = strconv.Itoa(r)
				}
				fmt.Fprintf(&b, " · dipakai di Kamar %s", strings.Join(nums, ", "))
			} else if it.Starter {
				b.WriteString(" · starter")
			}
		} else {
			switch {
			case it.Placed == 0:
				fmt.Fprintf(&b, " · ×%d (bebas)", it.Owned)
			case it.Free == 0:
				fmt.Fprintf(&b, " · ×%d (terpasang semua)", it.Owned)
			default:
				fmt.Fprintf(&b, " · ×%d (%d bebas, %d terpasang)", it.Owned, it.Free, it.Placed)
			}
			if it.W > 0 && it.D > 0 {
				fmt.Fprintf(&b, " · %d×%d", it.W, it.D)
			}
		}
		if it.Set != "" {
			fmt.Fprintf(&b, " · Set: **%s**", escape(it.Set))
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// InvOptionSummary formats the short subtitle inside the item preview dropdown.
func InvOptionSummary(it InvItemShown) string {
	var parts []string
	if it.Rare {
		parts = append(parts, "Langka")
	}
	if !it.IsStyle {
		parts = append(parts, fmt.Sprintf("×%d (%d bebas)", it.Owned, it.Free))
		if it.W > 0 && it.D > 0 {
			parts = append(parts, fmt.Sprintf("%d×%d", it.W, it.D))
		}
	} else if len(it.UsedRooms) > 0 {
		nums := make([]string, len(it.UsedRooms))
		for i, r := range it.UsedRooms {
			nums[i] = strconv.Itoa(r)
		}
		parts = append(parts, "Dipakai di Kamar "+strings.Join(nums, ", "))
	} else {
		parts = append(parts, "Tersedia untuk semua kamar")
	}
	if it.Set != "" {
		parts = append(parts, "Set "+it.Set)
	}
	return strings.Join(parts, " · ")
}

// InvPreviewDetail formats the compact detail line shown alongside the selected item's preview image.
func InvPreviewDetail(it InvItemShown) string {
	s := "**" + escape(it.Name) + "**"
	if it.Rare {
		s += " *(langka)*"
	}
	if summary := InvOptionSummary(it); summary != "" {
		s += " — " + summary
	}
	return s
}
