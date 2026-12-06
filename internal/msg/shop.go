package msg

import (
	"fmt"
	"strings"
)

// The texts of the shop (Indonesian). The numbers in them come from the game; the wording is a working draft.

const (
	ShopDescription     = "Belanja barang, makanan, dan ruangan baru"
	ShopViewDescription = "Lihat dagangan hari ini"
	ShopBuyDescription  = "Beli barang dari toko"
	ShopItemOption      = "Barang yang dibeli (pilih dari daftar)"
	ShopCountOption     = "Jumlahnya (kosong = 1)"
	ShopRoomDescription = "Beli ruangan berikutnya"
	ShopNotForSale      = "Barang itu tidak dijual hari ini. Lihat dagangan dengan /shop view."
	ShopSoldOut         = "Jatahmu untuk barang itu hari ini sudah habis. Stok baru datang setelah pukul 00.00 WIB."
	ShopNotEnoughCoins  = "Koinmu belum cukup."
	ShopAlreadyHave     = "Kamu sudah punya gaya itu."
	ShopNoMoreRooms     = "Semua ruanganmu sudah terbuka."
	shopRotatingTitle   = "Dagangan hari ini (ganti tiap hari pukul 00.00 WIB, sama untuk semua orang):"
	shopRotatingEmpty   = "Hari ini tidak ada dagangan khusus."
	shopAlwaysTitle     = "Selalu ada:"
	shopAllRooms        = "Semua ruangan sudah terbuka."
	shopRarityRare      = " (langka)"
	shopMoreLines       = "…dan %d lainnya (tidak muat)"
	shopLineSoldOut     = "habis untuk hari ini"
	shopLineOwnedStyle  = "sudah kamu punya"
)

// ShopLine is one item for sale.
type ShopLine struct {
	Name    string
	Rare    bool
	Price   int
	Left    int // copies still buyable today; 0 none, -1 no limit
	Owned   int
	IsStyle bool // a floor or wall style: one is all anybody needs
}

// ShopShown is everything /shop view shows.
type ShopShown struct {
	Coins     int
	Rotating  []ShopLine
	Always    []ShopLine
	RoomHave  int
	RoomNext  int // the number of the room for sale; 0 when every room is unlocked
	RoomPrice int
}

func shopLine(l ShopLine) string {
	var b strings.Builder
	b.WriteString("- **" + escape(l.Name) + "**")
	if l.Rare {
		b.WriteString(shopRarityRare)
	}
	fmt.Fprintf(&b, " — %d koin", l.Price)
	switch {
	case l.Left == 0 && l.IsStyle && l.Owned > 0:
		b.WriteString(" · " + shopLineOwnedStyle)
	case l.Left == 0:
		b.WriteString(" · " + shopLineSoldOut)
	case l.Left > 0:
		fmt.Fprintf(&b, " · sisa %d hari ini", l.Left)
	}
	if l.Owned > 0 && !l.IsStyle {
		fmt.Fprintf(&b, " · kamu punya %d", l.Owned)
	}
	return b.String()
}

// shopTextLimit is how long the shop window may get; Discord stops at 2000 characters, and the footer and the finished-training notes are added after it.
const shopTextLimit = 1600

// writeShopLines adds the lines that still fit under the limit, then says how many were left out. A normal shop never reaches the limit;
// it only keeps a shop with many long names from being refused by Discord.
func writeShopLines(b *strings.Builder, lines []ShopLine) {
	for n, l := range lines {
		text := shopLine(l) + "\n"
		if b.Len()+len(text) > shopTextLimit {
			fmt.Fprintf(b, shopMoreLines+"\n", len(lines)-n)
			return
		}
		b.WriteString(text)
	}
}

// ShopView is the shop window.
func ShopView(v ShopShown, done []Collected) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**Toko** · kamu punya %d koin\n\n", v.Coins)
	b.WriteString(shopRotatingTitle + "\n")
	if len(v.Rotating) == 0 {
		b.WriteString(shopRotatingEmpty + "\n")
	}
	writeShopLines(&b, v.Rotating)
	if len(v.Always) > 0 {
		b.WriteString("\n" + shopAlwaysTitle + "\n")
		writeShopLines(&b, v.Always)
	}
	b.WriteString("\n")
	if v.RoomNext == 0 {
		b.WriteString(shopAllRooms)
	} else {
		fmt.Fprintf(&b, "Ruangan %d dijual %d koin (/shop room).", v.RoomNext, v.RoomPrice)
	}
	b.WriteString("\nBeli dengan /shop buy.")
	return collected(done) + b.String()
}

// ShopBought is the answer to a purchase. left is the copies still buyable today (-1: no limit).
func ShopBought(name string, count, spent, coins, left int, done []Collected) string {
	text := fmt.Sprintf("Kamu membeli **%s**", escape(name))
	if count > 1 {
		text += fmt.Sprintf(" ×%d", count)
	}
	text += fmt.Sprintf(" seharga %d koin. Sisa koinmu: %d.", spent, coins)
	switch {
	case left == 0:
		text += " Jatah hari ini habis."
	case left > 0:
		text += fmt.Sprintf(" Jatah hari ini tinggal %d.", left)
	}
	return collected(done) + text
}

// ShopRoomUnlocked is the answer to buying a room.
func ShopRoomUnlocked(room, spent, coins int, done []Collected) string {
	return collected(done) + fmt.Sprintf("Ruangan %d terbuka! Harganya %d koin, sisa koinmu %d. Isi dengan /room place dan /room hang.", room, spent, coins)
}
