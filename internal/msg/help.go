package msg

import (
	"fmt"
	"strings"
)

// Texts for the public paginated /help command (Indonesian).
const (
	HelpDescription     = "Lihat daftar perintah bot berdasarkan kategori"
	HelpPageOption      = "Langsung buka kategori tertentu (opsional)"
	HelpEmbedHeader     = "Panduan Perintah"
	HelpFooterPublic    = "Tekan tombol di bawah untuk berpindah kategori."
	HelpFooterStaff     = "Tab Staff & Admin hanya tampil di channel staff."
	HelpGameChannelHint = "Semua perintah game Galih, kamar, toko, dan gacha dipakai di <#%s>."
)

// HelpPageTitle returns the Indonesian display title for each /help tab.
func HelpPageTitle(page string) string {
	switch page {
	case "galih":
		return "Galih & Harian"
	case "room":
		return "Kamar & Dekorasi"
	case "shop":
		return "Toko & Gacha"
	case "community":
		return "Komunitas"
	case "staff":
		return "Staff & Admin"
	}
	return page
}

// HelpPageSection is one titled block of command lines inside a /help embed.
type HelpPageSection struct {
	Heading string
	Lines   []string
}

// HelpGalihSections lists /galih daily loop, team, achievements, and offer/extract commands.
func HelpGalihSections() []HelpPageSection {
	return []HelpPageSection{
		{
			Heading: "Mulai & Harian",
			Lines: []string{
				"`/galih start` — Mulai bermain dan pilih Galih pertamamu",
				"`/galih status` — Lihat koin, fragmen, streak, makanan, dan tim Galih",
				"`/galih daily` — Ambil hadiah harian dan jaga streak (ganti hari 00.00 WIB)",
				"`/galih weekly` — Ambil hadiah mingguan (ganti pekan Senin 00.00 WIB)",
				"`/galih care` — Rawat dan beri makan semua Galih untuk naikkan Afeksi",
				"`/galih train` — Latih stat Galih (instan 3×/hari atau latihan berat 6 jam)",
				"`/galih achievements` — Lihat progres pencapaian dan klaim hadiahnya",
			},
		},
		{
			Heading: "Tim, Galih Baru & Esensi",
			Lines: []string{
				"`/galih main` — Pilih Galih utama (slot 1, selalu tampil di rumah)",
				"`/galih place` / `/galih pickup` — Taruh atau angkat Galih dari kamar",
				"`/galih offer` / `swap` / `scrap` — Kelola Galih Baru saat tim sudah penuh",
				"`/galih extract` / `apply` — Ekstrak stat latihan jadi Esensi dan pasang ke Galih lain",
			},
		},
	}
}

// HelpRoomSections lists /room viewing, decorating, and item set commands.
func HelpRoomSections() []HelpPageSection {
	return []HelpPageSection{
		{
			Heading: "Lihat Kamar & Rumah",
			Lines: []string{
				"`/room view` — Lihat kamar milikmu atau pemain lain (opsi `grid` tampilkan koordinat)",
				"`/room house` — Lihat semua kamar sekaligus dalam satu gambar rumah",
			},
		},
		{
			Heading: "Dekorasi Lantai & Dinding",
			Lines: []string{
				"`/room place` — Taruh furnitur dari tas ke petak lantai 4×4",
				"`/room move` / `rotate` — Pindahkan atau putar arah hadap furnitur",
				"`/room pickup` — Angkat furnitur atau Galih non-utama dari lantai",
				"`/room hang` / `unhang` — Gantung atau lepas hiasan di dinding kiri/kanan",
				"`/room floor` / `wall` — Ganti gaya lantai dan dinding kamar",
			},
		},
		{
			Heading: "Set Item & Inventori",
			Lines: []string{
				"`/room inventory` — Lihat semua koleksi furnitur, hiasan dinding, lantai, dan dinding beserta pratinjaunya",
				"`/room sets` — Lihat progres koleksi set item dan klaim hadiah set",
				"`/room applyset` — Terapkan satu set lengkap langsung ke kamar",
			},
		},
	}
}

// HelpShopSections lists /shop, /gacha, and stream tie-in commands.
func HelpShopSections() []HelpPageSection {
	return []HelpPageSection{
		{
			Heading: "Toko Harian",
			Lines: []string{
				"`/shop view` — Lihat stok toko hari ini, makanan, dan harga kamar baru (menu interaktif)",
				"`/shop buy` — Beli furnitur, hiasan dinding, gaya, atau makanan",
				"`/shop room` — Buka kamar baru (maks 4 kamar)",
			},
		},
		{
			Heading: "Event Musiman",
			Lines: []string{
				"`/event view` — Lihat jadwal event aktif, klaim set gratis, dan tombol toko event",
				"`/event claim` — Klaim 1 set hadiah gratis event (setelah tanggal klaim dibuka)",
				"`/event shop` — Buka Toko Event beserta pratinjau barang spesial",
				"`/event buy` — Beli barang spesial dari Toko Event",
			},
		},
		{
			Heading: "Gacha & Stream",
			Lines: []string{
				"`/gacha info` — Lihat peluang langka, sisa pity, dan daftar isi pool",
				"`/gacha pull` — Tarik gacha pakai koin atau Kristal",
				"`/gacha craft` — Ubah Fragmen menjadi Kristal gacha",
				"Hadiah stream Yuura dan perayaan collab mingguan muncul sebagai tombol klaim di channel game.",
			},
		},
	}
}

// HelpCommunitySections lists general/community commands available across the server.
func HelpCommunitySections(hasGlaze bool) []HelpPageSection {
	lines := []string{
		"`/collablink` — Kirim link YouTube collab Yuura di channel lain untuk ditinjau staff",
		"`/rodok` / `/rodokboard` — Rodok member lain dan lihat papan peringkat",
	}
	if hasGlaze {
		lines = append(lines, "`/glaze` / `/glazeboard` — Glaze member lain dan lihat papan peringkat")
	}
	lines = append(lines,
		"`/ping` — Cek respons dan latensi bot",
		"`/help` — Tampilkan panduan perintah ini",
	)
	return []HelpPageSection{
		{
			Heading: "Perintah Komunitas & Umum",
			Lines:   lines,
		},
	}
}

// HelpStaffSections lists staff, admin, and dev commands (shown ONLY in #staff).
func HelpStaffSections(hasGame, hasRoles, hasClock bool) []HelpPageSection {
	var sections []HelpPageSection
	if hasGame {
		sections = append(sections, HelpPageSection{
			Heading: "Galih Admin (`/galihadmin` — di `#staff` atau `#game`)",
			Lines: []string{
				"`/galihadmin inspect` *(Admin & Dev)* — Lihat ringkasan save seorang pemain",
				"`/galihadmin backup` *(Admin & Dev)* — Buat backup harian & unduh ZIP save",
				"`/galihadmin give` / `take` *(Khusus Dev)* — Tambah atau ambil koin, fragmen, kristal, item",
				"`/galihadmin repair` *(Khusus Dev)* — Perbaiki `clear_offer`, `clear_claims`, atau `set_streak`",
			},
		})
	}
	serverLines := []string{
		"`/setup show|channel|role|reset` *(Manage Server)* — Atur channel dan role bot",
	}
	if hasRoles {
		serverLines = append(serverLines, "`/rolepanel show|add|remove|category|publish` *(Manage Server)* — Kelola panel role")
	}
	sections = append(sections, HelpPageSection{
		Heading: "Pengaturan Server",
		Lines:   serverLines,
	})

	devLines := []string{
		"`/collab` — Tambah atau hapus tag partner collab pada stream",
		"`/devcheck` — Cek daftar stream terbaru dari YouTube",
		"`/devrecap` / `/devremind` — Pratinjau rekap mingguan atau pengingat collab",
		"`/devstream` — Simulasi status stream atau hadiah collab ke channel game",
		"`/devroom` — Pratinjau gambar kamar uji coba",
	}
	if hasClock {
		devLines = append(devLines, "`/devclock show|forward|reset` — Atur jam game (khusus bot uji coba)")
	}
	sections = append(sections, HelpPageSection{
		Heading: "Stream, Collab & Dev (`#staff`)",
		Lines:   devLines,
	})
	return sections
}

// HelpBody joins a HelpPageSection's lines into a single embed field value.
func HelpBody(lines []string) string { return strings.Join(lines, "\n") }

// HelpGameNote returns the optional channel hint shown above game help pages.
func HelpGameNote(gameChannelID string) string {
	if gameChannelID == "" {
		return ""
	}
	return fmt.Sprintf(HelpGameChannelHint, gameChannelID)
}
