package msg

import (
	"fmt"
	"strings"
)

// Texts for /galihadmin manager and developer tools (Indonesian).
const (
	AdminDescription        = "Alat admin & developer untuk game Galih"
	AdminInspectDescription = "Lihat ringkasan data save seorang pemain (admin & dev)"
	AdminBackupDescription  = "Buat backup save game sekarang dan unduh arsip ZIP (admin & dev)"
	AdminGiveDescription    = "Berikan koin, fragmen, kristal, atau item ke pemain (khusus dev)"
	AdminTakeDescription    = "Ambil koin, fragmen, kristal, atau item dari pemain (khusus dev)"
	AdminRepairDescription  = "Perbaiki status pemain yang tersangkut (khusus dev)"

	AdminUserOption      = "Pemain target"
	AdminCoinsOption     = "Jumlah koin"
	AdminFragsOption     = "Jumlah fragmen"
	AdminTicketsOption   = "Jumlah kristal"
	AdminItemOption      = "Item katalog (selain Galih)"
	AdminCountOption     = "Jumlah item (default 1)"
	AdminRepairActionOpt = "Jenis perbaikan"
	AdminStreakOption    = "Nilai streak baru (untuk action set_streak, 0-1000)"

	AdminRepairClearOfferChoice  = "Hapus Galih Baru yang nyangkut (clear_offer)"
	AdminRepairClearClaimsChoice = "Reset klaim harian/mingguan & batas hari ini (clear_claims)"
	AdminRepairSetStreakChoice   = "Atur angka streak harian (set_streak)"

	AdminHeaderInspect = "Inspeksi Pemain"
	AdminHeaderGive    = "Admin Give"
	AdminHeaderTake    = "Admin Take"
	AdminHeaderRepair  = "Admin Repair"
	AdminHeaderBackup  = "Backup Save Galih"
	AdminHeaderError   = "Galih Admin"

	AdminDenied          = "Perintah ini hanya untuk admin server (Manage Server / Administrator) atau developer bot."
	AdminDevOnly         = "Perintah ini khusus developer bot (`GAME_DEV_USERS`). Admin server hanya dapat memakai `inspect` dan `backup`."
	AdminNoBackupService = "Layanan backup tidak aktif."
	AdminNothingGiven    = "Isi minimal satu dari: `coins`, `fragments`, `tickets`, atau `item`."
	AdminBadItem         = "Item itu tidak dikenal atau tidak bisa diubah langsung lewat perintah ini."
	AdminItemPlaced      = "Tidak ada salinan bebas dari item itu yang bisa diambil (item sedang terpasang di kamar atau tidak dimiliki)."
	AdminBadRepair       = "Pilihan perbaikan tidak dikenal."
	AdminBadStreak       = "Nilai streak harus antara 0 sampai 1000."
	AdminTargetNotFound  = "Pemain itu belum memulai game Galih."
	AdminBackupTooBig    = "Backup harian sudah diperbarui di disk, tetapi file ZIP terlalu besar untuk dilampirkan langsung ke Discord."
)

// AdminWrongChannel explains which channels allow /galihadmin.
func AdminWrongChannel(devCh, gameCh string) string {
	switch {
	case devCh != "" && gameCh != "":
		return fmt.Sprintf("Perintah `/galihadmin` hanya bisa dipakai di <#%s> atau <#%s>.", devCh, gameCh)
	case devCh != "":
		return fmt.Sprintf("Perintah `/galihadmin` hanya bisa dipakai di <#%s>.", devCh)
	case gameCh != "":
		return fmt.Sprintf("Perintah `/galihadmin` hanya bisa dipakai di <#%s>.", gameCh)
	default:
		return "Channel staff atau game belum diatur."
	}
}

// AdminDeltaLines formats what was added or removed by give/take.
func AdminDeltaLines(plus bool, coins, frags, tickets int, itemName string, itemCount int) string {
	sign := "+"
	if !plus {
		sign = "-"
	}
	var parts []string
	if coins > 0 {
		parts = append(parts, fmt.Sprintf("%s%d koin", sign, coins))
	}
	if frags > 0 {
		parts = append(parts, fmt.Sprintf("%s%d fragmen", sign, frags))
	}
	if tickets > 0 {
		parts = append(parts, fmt.Sprintf("%s%d kristal", sign, tickets))
	}
	if itemName != "" && itemCount > 0 {
		parts = append(parts, fmt.Sprintf("%s%d %s", sign, itemCount, escape(itemName)))
	}
	if len(parts) == 0 {
		return "Tidak ada perubahan (saldo/item sudah 0)."
	}
	return strings.Join(parts, " · ")
}

// AdminRepairSummary describes what /galihadmin repair did.
func AdminRepairSummary(targetID, action, clearedOffer string, streakBefore, streakAfter int, changed bool) string {
	switch action {
	case "clear_offer":
		if !changed {
			return fmt.Sprintf("<@%s> tidak memiliki Galih Baru yang menunggu.", targetID)
		}
		return fmt.Sprintf("Galih Baru **%s** milik <@%s> telah dihapus.", escape(clearedOffer), targetID)
	case "clear_claims":
		if !changed {
			return fmt.Sprintf("Klaim harian/mingguan dan batas hari ini milik <@%s> sudah kosong.", targetID)
		}
		return fmt.Sprintf("Klaim harian, mingguan, dan batas hari ini milik <@%s> telah direset.", targetID)
	case "set_streak":
		return fmt.Sprintf("Streak milik <@%s> diubah dari **%d** menjadi **%d** hari.", targetID, streakBefore, streakAfter)
	}
	return "Selesai."
}

// AdminBackupSummary describes a completed manual backup.
func AdminBackupSummary(day string, players, sizeBytes int, attached bool) string {
	sizeKB := float64(sizeBytes) / 1024.0
	if attached {
		return fmt.Sprintf("Backup harian **%s** diperbarui di disk (**%d** pemain, %.1f KB) dan dilampirkan di bawah ini.", day, players, sizeKB)
	}
	return fmt.Sprintf("Backup harian **%s** diperbarui di disk (**%d** pemain, %.1f KB).\n%s", day, players, sizeKB, AdminBackupTooBig)
}
