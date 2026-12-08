package msg

import (
	"fmt"
	"strings"
)

// The texts of /room (Indonesian). A working draft, like the rest of the game's wording.

const (
	RoomDescription       = "Atur dan lihat kamar Galih"
	RoomViewDescription   = "Lihat kamar, milikmu atau milik orang lain"
	RoomViewUserOption    = "Pemilik kamar; kosong = kamarmu"
	RoomRoomOption        = "Nomor kamar (1 sampai 4); kosong = kamar pertama"
	RoomViewGridOption    = "Tulis nomor (x,y) di setiap petak lantai"
	RoomPlaceDescription  = "Taruh furnitur dari koleksimu di lantai"
	RoomItemOption        = "Furnitur yang ditaruh"
	RoomXOption           = "Petak x (1 sampai 4, makin besar makin ke arah dinding kanan)"
	RoomYOption           = "Petak y (1 sampai 4, makin besar makin ke arah dinding kiri)"
	RoomMoveDescription   = "Pindahkan furnitur ke petak lain"
	RoomFromXOption       = "Petak x salah satu bagian furnitur yang dipindah"
	RoomFromYOption       = "Petak y salah satu bagian furnitur yang dipindah"
	RoomToXOption         = "Petak x tujuan (sudut belakang furnitur)"
	RoomToYOption         = "Petak y tujuan (sudut belakang furnitur)"
	RoomPickupDescription = "Ambil furnitur atau Galih (non-utama) dari lantai"
	RoomRotateDescription = "Putar arah hadap furnitur di lantai (kiri atau kanan)"
	RoomFacingOption      = "Arah hadap furnitur (kosong = kiri / tetap)"
	RoomFacingLeftChoice  = "Hadap kiri"
	RoomFacingRightChoice = "Hadap kanan"
	RoomBadFacing         = "Pilih arah hadap kiri atau kanan."
	RoomFloorDescription  = "Ganti lantai kamar"
	RoomWallDescription   = "Ganti dinding kamar"
	RoomStyleOption       = "Pilihan yang kamu punya"
	RoomHangDescription   = "Gantung hiasan dinding dari koleksimu"
	RoomDecorOption       = "Hiasan dinding yang digantung"
	RoomWallOption        = "Dinding: kiri atau kanan"
	RoomWallLeftChoice    = "Dinding kiri"
	RoomWallRightChoice   = "Dinding kanan"
	RoomColumnOption      = "Kolom (1 sampai 4, mulai dari sudut belakang)"
	RoomRowOption         = "Baris (1 sampai 2, 1 = paling atas)"
	RoomUnhangDescription = "Lepas hiasan dari dinding (tetap jadi milikmu)"
	RoomHouseDescription  = "Lihat semua kamar sekaligus"
	RoomButtonHouse       = "Rumah"
	RoomHouseHeader       = "Memilih Kamar"
	RoomHouseTitle        = "Pilih Kamar!"
	RoomDecorHeader       = "Dekorasi Kamar"
	RoomErrorHeader       = "Kamar"
	RoomFieldFloor        = "Lantai"
	RoomFieldWall         = "Dinding"
	RoomFieldFree         = "Petak Kosong"
	RoomFieldGalih        = "Galih"
	RoomFieldFurniture    = "Furnitur"
	RoomFieldDecor        = "Hiasan Dinding"
	RoomFieldSettled      = "Latihan Selesai"
	RoomViewFooter        = "Gunakan tombol di bawah untuk berpindah kamar atau melihat seluruh rumah."
	RoomHouseFooter       = "Tekan tombol di bawah untuk membuka salah satu kamar."
	RoomGridLegend        = "Angka lantai: x,y (x ke dinding kanan, y ke dinding kiri). Dinding: K = kiri, N = kanan, lalu kolom,baris."
	RoomNoSuchRoom        = "Kamar itu belum ada."
	RoomNotFurniture      = "Itu bukan furnitur."
	RoomNotOwned          = "Kamu tidak punya barang itu yang masih bebas. Yang sudah terpasang harus diambil dulu."
	RoomNotDecor          = "Itu bukan hiasan dinding."
	RoomOffWall           = "Hiasan itu tidak muat di sana: seluruhnya harus berada di dalam dinding (4 kolom, 2 baris)."
	RoomWallBlocked       = "Sudah ada hiasan lain di sana."
	RoomNothingHung       = "Tidak ada hiasan di kolom dan baris itu."
	RoomNoSuchWall        = "Pilih dinding kiri atau kanan."
	RoomOutOfRoom         = "Furnitur itu tidak muat di sana: seluruhnya harus berada di dalam lantai 4x4."
	RoomBlocked           = "Sudah ada furnitur lain di sana."
	RoomGalihThere        = "Sudah ada Galih berdiri di petak itu."
	RoomMainGalihRequired = "Galih utama tidak bisa diangkat dari rumah. Pindahkan ke kamar lain lewat /galih place, atau ganti Galih utama dulu lewat /galih main."
	RoomNothingThere      = "Tidak ada furnitur atau Galih di petak itu."
	RoomNotAStyle         = "Itu bukan lantai atau dinding."
	RoomStyleNotOwned     = "Kamu belum punya pilihan itu."
	RoomNoSuchPlayer      = "Orang itu belum mulai bermain game Galih."
	roomGridLegend        = "Angka di lantai adalah x,y: x makin besar ke arah dinding kanan, y makin besar ke arah dinding kiri. Di dinding, K = kiri dan N = kanan, lalu kolom,baris (kolom 1 di sudut belakang, baris 1 paling atas)."
	roomPlacedUnchanged   = "sudah ada di sana."
	roomStyleUnchanged    = "Kamar itu sudah memakainya."
	roomListLimit         = 12 // how many pieces a room's text lists before it says "dan lainnya"
)

// RoomNoStanding tells somebody to leave room for the Galih.
func RoomNoStanding(tiles int) string {
	return fmt.Sprintf("Sisakan minimal %d petak kosong supaya Galih punya tempat berdiri.", tiles)
}

// RoomPiece is one piece of furniture in a room's text.
type RoomPiece struct {
	Name string
	X, Y int
	W, D int
}

// RoomHungPiece is one decoration on a wall of a room, in a room's text. Wall is "left" or "right"; X is its column and Y its row.
type RoomHungPiece struct {
	Name string
	Wall string
	X, Y int
}

// wallTag is how a wall is written next to its cells in the picture's grid: K (kiri) or N (kanan).
func wallTag(wall string) string {
	if wall == "right" {
		return "N"
	}
	return "K"
}

// RoomShown is what the picture of a room is about.
type RoomShown struct {
	Owner       string // the owner's Discord ID
	Mine        bool
	Room, Rooms int // Room counted from 0
	Floor, Wall string
	Pieces      []RoomPiece
	Hung        []RoomHungPiece
	FreeTiles   int
	Grid        bool
}

// RoomView is the text under a picture of a room.
func RoomView(r RoomShown, done []Collected) string {
	var b strings.Builder
	b.WriteString(collected(done))
	fmt.Fprintf(&b, "**Kamar %d dari %d** milik <@%s>\n", r.Room+1, r.Rooms, r.Owner)
	fmt.Fprintf(&b, "Lantai: %s · Dinding: %s · Petak kosong: %d\n", escape(r.Floor), escape(r.Wall), r.FreeTiles)
	if len(r.Pieces) == 0 {
		b.WriteString("Isi: kosong")
	} else {
		items := make([]string, 0, roomListLimit+1)
		for n, p := range r.Pieces {
			if n == roomListLimit {
				items = append(items, fmt.Sprintf("dan %d lainnya", len(r.Pieces)-roomListLimit))
				break
			}
			items = append(items, fmt.Sprintf("%s (%d,%d)", escape(p.Name), p.X, p.Y))
		}
		b.WriteString("Isi: " + strings.Join(items, ", "))
	}
	if len(r.Hung) > 0 {
		items := make([]string, 0, roomListLimit+1)
		for n, h := range r.Hung {
			if n == roomListLimit {
				items = append(items, fmt.Sprintf("dan %d lainnya", len(r.Hung)-roomListLimit))
				break
			}
			items = append(items, fmt.Sprintf("%s (%s%d,%d)", escape(h.Name), wallTag(h.Wall), h.X, h.Y))
		}
		b.WriteString("\nHiasan dinding: " + strings.Join(items, ", "))
	}
	if r.Grid {
		b.WriteString("\n" + roomGridLegend)
	}
	return b.String()
}

func inRoom(room int) string { return fmt.Sprintf("kamar %d", room+1) }

// RoomPlaced answers a piece put on the floor.
func RoomPlaced(name string, x, y, room int, done []Collected) string {
	return collected(done) + fmt.Sprintf("**%s** ditaruh di petak (%d,%d) di %s.", escape(name), x, y, inRoom(room))
}

// RoomMoved answers a piece moved; changed is false when it was already there.
func RoomMoved(name string, x, y, room int, changed bool, done []Collected) string {
	if !changed {
		return collected(done) + fmt.Sprintf("**%s** %s", escape(name), roomPlacedUnchanged)
	}
	return collected(done) + fmt.Sprintf("**%s** dipindah ke petak (%d,%d) di %s.", escape(name), x, y, inRoom(room))
}

// RoomPickedUp answers a piece taken off the floor.
func RoomPickedUp(name string, room int, done []Collected) string {
	return collected(done) + fmt.Sprintf("**%s** diambil dari %s. Masih jadi milikmu.", escape(name), inRoom(room))
}

// RoomStyleSet answers a changed floor or wall.
func RoomStyleSet(isWall bool, name string, room int, changed bool, done []Collected) string {
	if !changed {
		return collected(done) + roomStyleUnchanged
	}
	what := "Lantai"
	if isWall {
		what = "Dinding"
	}
	return collected(done) + fmt.Sprintf("%s %s diganti jadi **%s**.", what, inRoom(room), escape(name))
}

// RoomHouse is the text under the picture of a whole house. open is how many rooms the owner has, total how many there can be.
func RoomHouse(owner string, open, total int, done []Collected) string {
	return collected(done) + fmt.Sprintf("**Seluruh rumah** milik <@%s>\nKamar yang sudah dibuka: %d dari %d. Kamar yang gelap belum dibuka.\nPilih kamar dengan tombol di bawah.", owner, open, total)
}

// RoomHung answers a decoration hung on a wall; x is its column and y its row.
func RoomHung(name, wall string, x, y, room int, done []Collected) string {
	side := "kiri"
	if wall == "right" {
		side = "kanan"
	}
	return collected(done) + fmt.Sprintf("**%s** digantung di dinding %s (kolom %d, baris %d) di %s.", escape(name), side, x, y, inRoom(room))
}

// RoomUnhung answers a decoration taken down.
func RoomUnhung(name string, room int, done []Collected) string {
	return collected(done) + fmt.Sprintf("**%s** dilepas dari dinding di %s. Masih jadi milikmu.", escape(name), inRoom(room))
}

// ---- embed helpers ----

// RoomEmbedHeader is the author label for a single-room embed.
func RoomEmbedHeader(room, total int) string {
	return fmt.Sprintf("Kamar %d/%d", room, total)
}

// RoomOwnerLine identifies whose room is shown (Discord resolves <@id> inside embed descriptions without pinging).
func RoomOwnerLine(owner string) string {
	return fmt.Sprintf("Milik <@%s>", owner)
}

// RoomGalihPiece is one Galih standing in a room, for /room view.
type RoomGalihPiece struct {
	Name string
	Main bool
	X, Y int
}

// RoomGalihList formats the Galih standing in a room for an embed field.
func RoomGalihList(list []RoomGalihPiece) string {
	if len(list) == 0 {
		return ""
	}
	items := make([]string, 0, len(list))
	for _, g := range list {
		tag := ""
		if g.Main {
			tag = " [Utama]"
		}
		items = append(items, fmt.Sprintf("%s%s `(%d,%d)`", escape(g.Name), tag, g.X, g.Y))
	}
	return strings.Join(items, " · ")
}

// RoomPiecesList formats the furniture placed in a room for an embed field.
func RoomPiecesList(pieces []RoomPiece) string {
	if len(pieces) == 0 {
		return "Kosong"
	}
	items := make([]string, 0, roomListLimit+1)
	for n, p := range pieces {
		if n == roomListLimit {
			items = append(items, fmt.Sprintf("dan %d lainnya", len(pieces)-roomListLimit))
			break
		}
		items = append(items, fmt.Sprintf("%s `(%d,%d)`", escape(p.Name), p.X, p.Y))
	}
	return strings.Join(items, " · ")
}

// RoomDecorList formats the wall decorations hung in a room for an embed field.
func RoomDecorList(hung []RoomHungPiece) string {
	if len(hung) == 0 {
		return ""
	}
	items := make([]string, 0, roomListLimit+1)
	for n, h := range hung {
		if n == roomListLimit {
			items = append(items, fmt.Sprintf("dan %d lainnya", len(hung)-roomListLimit))
			break
		}
		items = append(items, fmt.Sprintf("%s `(%s%d,%d)`", escape(h.Name), wallTag(h.Wall), h.X, h.Y))
	}
	return strings.Join(items, " · ")
}

// RoomHouseDescriptionText builds the Tatsu-style numbered room list inside the /room house embed.
func RoomHouseDescriptionText(owner string, open, total int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Rumah milik <@%s> · **%d/%d** kamar terbuka\n\n", owner, open, total)
	for n := 1; n <= open; n++ {
		fmt.Fprintf(&b, "**%d.** Kamar %d\n", n, n)
	}
	if open < total {
		b.WriteString("\nBuka kamar berikutnya di `/shop room`.")
	}
	return strings.TrimRight(b.String(), "\n")
}

// RoomRotated answers a piece rotated in place; facing is "left" or "right".
func RoomRotated(name, facing string, x, y, room int, done []Collected) string {
	dir := "kiri"
	if facing == "right" {
		dir = "kanan"
	}
	return collected(done) + fmt.Sprintf("**%s** di petak (%d,%d) diputar menghadap %s di %s.", escape(name), x, y, dir, inRoom(room))
}

// RoomSettled formats finished heavy trainings for a dedicated embed field, or "" when there are none.
func RoomSettled(done []Collected) string {
	return strings.TrimSpace(collected(done))
}
