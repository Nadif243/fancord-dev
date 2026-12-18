package msg

import (
	"fmt"
	"strings"
)

// Indonesian UI copy for /event (seasonal events, free set claims, and limited-time Event Shop).

const (
	EventDescription      = "Event musiman: klaim hadiah set gratis dan Toko Event"
	EventViewDescription  = "Lihat info event aktif, jadwal klaim, dan Toko Event"
	EventShopDescription  = "Buka Toko Event dan lihat semua barang spesial yang dijual"
	EventClaimDescription = "Klaim hadiah set gratis dari event yang sedang aktif"
	EventClaimSetOption   = "Set hadiah yang dipilih (wajib jika ada lebih dari 1 pilihan)"
	EventBuyDescription   = "Beli barang spesial dari Toko Event"
	EventBuyItemOption    = "Barang Toko Event yang dibeli"
	EventBuyCountOption   = "Jumlah pembelian (kosong = 1)"

	EventHeader       = "Event Musiman"
	EventShopHeader   = "Toko Event"
	EventDetailHeader = "Detail Barang Event"
	EventClaimHeader  = "Hadiah Event Diklaim!"
	EventBoughtHeader = "Pembelian Toko Event Berhasil"
	EventErrorHeader  = "Event"

	EventFieldSchedule    = "Jadwal Event (WIB)"
	EventFieldClaimStatus = "Hadiah Set Gratis"
	EventFieldClaimSets   = "Pilihan Set Hadiah"
	EventFieldShop        = "Dagangan Event"
	EventFieldLimit       = "Batas Event"

	EventSpecialBadge    = "Spesial"
	EventStockUnlimited  = "Tanpa batas"
	EventStockSoldOut    = "Batas tercapai"
	EventStockOwnedStyle = "Sudah dimiliki"
	EventButtonShop      = "Buka Toko Event"
	EventButtonInfo      = "Info & Klaim Event"
	EventButtonBackShop  = "Kembali ke Toko Event"
	EventButtonClaim     = "Klaim Set Gratis"
	EventSelectItemHint  = "Pilih barang spesial untuk pratinjau & beli..."
	EventSelectSetHint   = "Pilih set untuk diklaim gratis..."

	EventNoActive          = "Saat ini belum ada event musiman yang aktif."
	EventClaimNotOpenErr   = "Klaim set gratis belum dibuka untuk event ini."
	EventClaimClosedErr    = "Masa klaim gratis sudah berakhir untuk event ini."
	EventAlreadyClaimedErr = "Kamu sudah mengklaim hadiah set untuk event ini."
	EventUnknownSetErr     = "Set itu tidak tersedia di event ini."
	EventNotForSaleErr     = "Barang itu tidak dijual di Toko Event saat ini."
	EventSoldOutErr        = "Batas pembelian barang event tersebut sudah habis."

	EventInfoFooter   = "Barang Spesial hanya hadir selama event (atau event serupa di masa depan)."
	EventShopFooter   = "Pilih barang di menu bawah untuk melihat pratinjau dan membeli."
	EventDetailFooter = "Gunakan tombol di bawah untuk membeli, atau pilih barang lain dari menu."
)

// EventInactiveDesc formats the message shown when no seasonal event is active right now.
func EventInactiveDesc(nextName, nextStart string) string {
	if nextName == "" {
		return EventNoActive
	}
	return fmt.Sprintf("%s\nEvent berikutnya: **%s** mulai **%s** pukul 00.00 WIB.", EventNoActive, escape(nextName), nextStart)
}

// EventScheduleText summarizes the active shop and free claim windows in WIB dates.
func EventScheduleText(start, claimStart, claimEnd, lastDay, end string) string {
	return fmt.Sprintf(
		"Toko Event: **%s** — **%s** (tutup **%s** pukul 00.00 WIB)\nKlaim Gratis: mulai **%s** (tutup **%s** pukul 00.00 WIB)",
		start, lastDay, end, claimStart, claimEnd,
	)
}

// EventClaimStatusText summarizes the player's claim state on /event view.
func EventClaimStatusText(claimOpen, claimClosed bool, claimStart, claimEnd, claimedSetName string, setCount int) string {
	if claimedSetName != "" {
		return fmt.Sprintf("Sudah diklaim: **%s** (1 set per event).", escape(claimedSetName))
	}
	if claimClosed {
		return fmt.Sprintf("Masa klaim gratis sudah berakhir (**%s** pukul 00.00 WIB).", claimEnd)
	}
	if !claimOpen {
		return fmt.Sprintf("Belum dibuka — mulai **%s** pukul 00.00 WIB.", claimStart)
	}
	if setCount > 1 {
		return fmt.Sprintf("Terbuka hingga **%s** pukul 00.00 WIB! Pilih **1** dari %d set di bawah untuk diklaim gratis.", claimEnd, setCount)
	}
	return fmt.Sprintf("Terbuka hingga **%s** pukul 00.00 WIB! Tekan tombol di bawah atau pakai `/event claim`.", claimEnd)
}

// EventSetPreviewLine formats one candidate reward set inside the Event Info embed.
func EventSetPreviewLine(name string, itemNames []string, ownedCount int) string {
	summary := strings.Join(itemNames, ", ")
	if summary == "" {
		summary = "-"
	}
	return fmt.Sprintf("**%s** (%d/%d dimiliki)\n%s", escape(name), ownedCount, len(itemNames), escape(summary))
}

// EventShopStockText summarizes remaining copies allowed per event for detail/receipt embeds.
func EventShopStockText(left, owned int, isStyle bool) string {
	switch {
	case left == 0 && isStyle && owned > 0:
		return EventStockOwnedStyle
	case left == 0:
		return EventStockSoldOut
	case left > 0:
		return fmt.Sprintf("Sisa %d di event ini", left)
	default:
		return EventStockUnlimited
	}
}

// EventShopNumberedLines formats Event Shop entries aligned with the shelf PNG slot numbers.
func EventShopNumberedLines(lines []ShopLine) string {
	if len(lines) == 0 {
		return "Belum ada barang yang dijual di event ini."
	}
	const fieldLimit = 950
	var b strings.Builder
	for n, l := range lines {
		var row strings.Builder
		fmt.Fprintf(&row, "**%d.** **%s** (%s) — %d koin", n+1, escape(l.Name), EventSpecialBadge, l.Price)
		switch {
		case l.Left == 0 && l.IsStyle && l.Owned > 0:
			row.WriteString(" · " + shopLineOwnedStyle)
		case l.Left == 0:
			row.WriteString(" · batas habis")
		case l.Left > 0:
			fmt.Fprintf(&row, " · sisa %d", l.Left)
		}
		if l.Owned > 0 && !l.IsStyle {
			fmt.Fprintf(&row, " · punya %d", l.Owned)
		}
		line := row.String()
		if b.Len() > 0 {
			line = "\n" + line
		}
		if b.Len()+len(line) > fieldLimit {
			fmt.Fprintf(&b, "\n"+shopMoreLines, len(lines)-n)
			return b.String()
		}
		b.WriteString(line)
	}
	return b.String()
}

// EventShopOptionSummary is the compact description under each item in the Event Shop dropdown.
func EventShopOptionSummary(l ShopLine) string {
	parts := []string{fmt.Sprintf("%d koin", l.Price)}
	switch {
	case l.Left == 0 && l.IsStyle && l.Owned > 0:
		parts = append(parts, shopLineOwnedStyle)
	case l.Left == 0:
		parts = append(parts, "batas habis")
	case l.Left > 0:
		parts = append(parts, fmt.Sprintf("sisa %d", l.Left))
	default:
		parts = append(parts, "spesial")
	}
	parts = append(parts, EventSpecialBadge)
	return strings.Join(parts, " · ")
}

// EventClaimedDesc formats the receipt text after claiming an event set.
func EventClaimedDesc(eventName, setName string, granted, skippedOwned []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Selamat! Kamu mengklaim set **%s** dari event **%s**.", escape(setName), escape(eventName))
	if len(granted) > 0 {
		fmt.Fprintf(&b, "\n\n**Diterima:** %s", escape(strings.Join(granted, ", ")))
	}
	if len(skippedOwned) > 0 {
		fmt.Fprintf(&b, "\n**Gaya sudah dimiliki (tidak digandakan):** %s", escape(strings.Join(skippedOwned, ", ")))
	}
	return b.String()
}

// EventBoughtDesc formats the receipt text after purchasing an item from the Event Shop.
func EventBoughtDesc(eventName, itemName string, count, spent, coinsLeft, left int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Membeli **%s ×%d** seharga **%d koin** dari Toko **%s**.\nSisa koinmu: **%d koin**.", escape(itemName), count, spent, escape(eventName), coinsLeft)
	if left == 0 {
		b.WriteString(" (Batas event item ini sudah tercapai.)")
	} else if left > 0 {
		fmt.Fprintf(&b, " (Masih bisa beli **%d** lagi selama event.)", left)
	}
	return b.String()
}
