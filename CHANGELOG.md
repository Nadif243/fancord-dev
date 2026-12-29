# Changelog

All notable changes to **fancord-bot** are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [1.1.2] - 2026-12-29
Fixes waiting rooms being silently swallowed as "ended" and DNS failures during host resolver outages.

### Fixed
- **Fresh Waiting Rooms Recorded as `ended` (`internal/broadcast`, `internal/poller`, `internal/youtube`):**
  - YouTube can briefly return a newly created waiting room as `liveBroadcastContent: "none"` with no times at all (`liveStreamingDetails` present but empty); it was treated as an `Ended` stream, recorded into `history.json` as `ended` with zero start/end (dropping it from weekly recaps), removed from Fast-Watch tracking, and cached in the delta scan so it was not re-read until the next 30-minute full sync.
  - Added `Stream.Unconfirmed()` (`Ended` with neither start nor end time and not an upload). The poller now skips such answers: it does not mark them seen, record or announce them, keeps the previous tracked state, and leaves RSS IDs pending with a 30-second retry (capped at 30 minutes). `InspectActivityIDs`, delta scans and full syncs flag unconfirmed IDs and re-read them via `videos.list` about once a minute for up to 30 minutes instead of trusting the cached record, so the real `upcoming`/`live` state is announced as soon as YouTube settles it.
  - `history.File.Record` now lets a proper `upcoming`/`live` report replace a placeholder `ended` entry that has zero start and end times; real ended entries still never downgrade.
- **DNS Outages (`docker-compose.yml`):** Configured `dns: 8.8.8.8 / 1.1.1.1` on the bot service so Docker does not forward container lookups through the host's local DNS proxy (VPN/proxy tools), whose intermittent failures were failing the Discord gateway, YouTube polling and X relay at the same time (`lookup ... on 127.0.0.1:53: server misbehaving`).

## [1.1.1] - 2026-12-21
Fixes daily YouTube Data API quota exhaustion caused by retry loops and aggressive baseline polling.

### Fixed
- **YouTube Quota Exhaustion Guard:** Added `ErrQuotaExceeded` detection on YouTube API HTTP `403` (`quotaExceeded` / `dailyLimitExceeded`) responses, pausing outgoing YouTube API calls until the next daily quota reset (`00:02` Pacific Time / ~`15:02` WIB) and suppressing repeated 15-second warning log floods.
- **RSS & `/live` Inspect Loops (`internal/poller`, `internal/youtube`):**
  - Marked inspected RSS video IDs in `seenIDs` even when `videos.list` returns empty (e.g. private, deleted, or cross-channel videos), queued failed inspections in `rssPending` with a 5-minute retry backoff, and cached prior `UUSH` checks (`shortsChecked`) so non-Short uploads do not repeatedly trigger extra Shorts-playlist lookups.
  - Deduplicated `FetchRSSIDs` against the previous feed ID list when YouTube returns `200 OK` with unchanged entries despite missing `304 Not Modified`.
  - Added a 3-minute per-ID cooldown (`liveHintCooldown`) on `/channel/<id>/live` detections when `videos.list` shows a stream is already `Ended` or non-live, preventing stale YouTube CDN HTML from looping API calls.
- **Collab Review Quota Backoff (`internal/outside`):** Increased lookup/recheck retry backoff from `5m` to `30m` when YouTube daily quota is exhausted.

### Changed
- **YouTube Polling & Fast-Watch Tuning (`internal/config`, `internal/poller`):**
  - Restored `YOUTUBE_POLL_SECONDS` (`45 → 120`) and `COMMUNITY_POLL_SECONDS` (`90 → 300`) defaults since zero-quota RSS + `/live` hints already cover sub-minute public detection, reducing idle baseline usage from ~5,376 units/day to **~2,016 units/day**.
  - Tuned adaptive fast-detection cadences (`fullSyncEvery`: `15m → 30m`, `fastWatchTick`: `10s → 20s`, `liveWatchEvery`: `20s → 45s`, `rssPollEvery`: `15s → 20s`, `livePageEvery`: `20s → 25s`), throttled zero-`StartAt` upcoming checks to `2m`, and limited delta `videos.list` refreshes (`activeIDs`) to live streams and waiting rooms within a 1-hour horizon.



## [1.1.0] - 2026-12-20

Adds the full **Galih Game (Stage 1)** inside `#game`, public `/help`, `/glaze`, and major latency/quota optimizations for YouTube stream detection and the X (Twitter) relay. Fully backward-compatible with existing `v1.0.0` `data/` files and settings.

### Added

#### Galih Game — Core Loop & Team
- **Onboarding & Atomic Saves:** Added `/galih start` to choose a starter Galih, receive a starter room and free furniture piece, and persist per-player atomic JSON saves under `data/galih/players/` with automated daily backups (`data/galih/backups/`, 14-day retention).
- **Daily Loop (`/galih`):** Added `/galih status`, `/galih daily` (40 Koin + streak bonus up to +40 Koin, 4-day grace, 2 Berry), `/galih weekly` (200 Koin + 7 Berry), `/galih care` (Round 1 feeds best owned food or water fallback; Round 2 free play round granting +2 Koin / +2 Afeksi with no food consumed), and `/galih train` (3 instant trainings/day + 6-hour heavy training up to `min(100, 5 + 2 × BondLv)`).
- **Explicit Galih Placement & Main Slot:** Added `/galih main`, `/galih place`, and `/galih pickup`. The Main Galih (slot 1) always remains in the house; 2nd and 3rd Galih can be placed in any unlocked room or kept off-room (`Tidak di kamar`) while still participating in `/galih care` and `/galih train`.
- **Waiting Galih & Stat Extraction:** Added `/galih offer`, `/galih swap`, `/galih scrap`, `/galih extract`, and `/galih apply` with interactive owner-locked confirmation buttons. Players can swap or scrap a Galih pulled at 3/3 team capacity, or extract trained stats into `Esensi` (4,000 Koin) to apply to another Galih.

#### Isometric Rooms, Assets & Inventory
- **Embedded Pixel-Art Renderer:** Built an embedded (`go:embed`) isometric room renderer supporting 4×4 floor grids, 4×2 left/right back walls, optional coordinate grid overlays, joined 4-room house renders (`KAMAR 1`–`KAMAR 4`), item preview cards, and 3×3 composite shop shelves.
- **Stage 1 Asset Catalog (74 Live Items):** Added 10 Galih variants (5 common, 5 rare), 16 floor styles, 11 wall styles, 18 furniture pieces, 14 wall decor pieces, (with 7 among floor, wall, furniture, and wall decor are `Spesial` event items), 4 food tiers (`Berry`, `Dango`, `Fish Cake`, `Bamboo`), and `Kristal` pull tokens. Added `cmd/galihcheck` (`-launch` strict mode) to validate palette, footprints, and sprites.
- **Room Decoration (`/room`):** Added `/room view`, `/room house`, `/room place`, `/room move`, `/room rotate` (left/right facing assets), `/room pickup`, `/room hang`, `/room unhang`, `/room floor`, and `/room wall`, with interactive room-picker buttons.
- **Housing Inventory (`/room inventory`):** Added a 4-tab inventory viewer (`Furnitur`, `Hiasan`, `Lantai`, `Dinding`) showing owned/free/placed counts, equipped room numbers, rarity, set membership, and an interactive dropdown to inspect full-size pixel-art item previews.

#### Shop, Gacha, Achievements & Item Sets
- **Daily Rotating Shop (`/shop`):** Added `/shop view` (composite shelf PNG + interactive detail/buy menus), `/shop buy`, and `/shop room` (unlock Rooms 2–4 at `1,000 / 2,000 / 4,000` Koin). Rotates 5 deterministic daily items per WIB day alongside all 4 always-available foods.
- **Gacha Machine (`/gacha`):** Added `/gacha info`, `/gacha pull` (`100` Koin or `1 Kristal`), and `/gacha craft` (`10 Fragmen → 1 Kristal`), with stepped rare rates (`5%` pulls 1–10, `10%` pulls 11–32, hard pity at `33`) and a `25%` Rare Galih split.
- **Achievements (`/galih achievements`):** Added 28 achievements across 3 categories (`Harian & Kunjungan`, `Latihan & Gacha`, `Koleksi & Rumah`) covering 5-tier daily streak (`max_streak`), 5-tier daily-unique room visits, 5-tier collective training stats, 5-tier gacha pulls, Galih collections, 4 rooms, and all 4 housing catalog types—with one-time unlock banners, retroactive save sync, and manual single/Claim All UI. Permanent catalog-collector achievements exclude `Spesial` seasonal items so time-limited events never lock permanent completion.
- **Item Sets & Room Presets (`/room sets`, `/room applyset`):** Tagged 42 items across 7 thematic sets (`Kamar Santai`, `Sakura`, `Ryokan`, `Dojo Samurai`, `Bengkel Kuningan`, `Mesin Uap`, `Natal  2026`) with owned-to-complete tracking, one-time set completion rewards, curated one-click room presets (relocating colliding Galih automatically and guarding items placed in other rooms), and inline `Set` badges on Shop and Gacha embeds. With `Special` seasonal sets remain visible in /room sets even when uncompleted.
- **Seasonal Events (`/event`) & Natal 2026:** Added a data-driven seasonal event system (`/event view`, `/event shop`, `/event claim`, `/event buy`) with interactive owner-locked info/shop switching, special-rarity `"S"` preview cards/shelves, per-event purchase caps (`1` for floor/wall styles, `3` for furniture/wall decor), and one-time free set claims supporting future multi-set choices. Configured the launch **Natal 2026** event (`2026-12-20` to `2027-01-04` WIB, free claim window `2026-12-25`–`2027-01-01` WIB, `120` Koin per item, set preset reward `200 Koin + 2 Kristal`).

#### Stream Tie-In, Community & Help
- **Stream & Collab Rewards in `#game`:** Wired YouTube live/ended transitions and Sunday weekly-recap special collabs (`CHAER1Sé`, `YuuGuRe`) to post quiet, no-ping embeds in `#game` with persistent claim buttons (`data/galih/streams.json`): weighted `5–10` Afeksi + `1–5` Fragmen on normal streams, and `+150 Koin, +1 Kristal, +2 Dango` on confirmed special collabs.
- **Public Paginated `/help`:** Added `/help [page]` across 4 public categories (`Galih & Harian`, `Kamar & Dekorasi`, `Toko & Gacha`, `Komunitas`), plus a 5th `Staff & Admin` page visible exclusively in `#staff`.
- **Community Commands:** Added `/glaze` and `/glazeboard` with `GLAZE_PROTECTED_USERS` support.

#### Staff, Admin & Dev Tooling
- **Two-Tier `/galihadmin` (`#staff` and `#game`, ephemeral responses + audit logs):**
  - *Server Admins (`Manage Server` / `Administrator`) & Devs:* `inspect` (read-only save overview) and `backup` (refreshes disk backup and attaches `galih-backup-YYYY-MM-DD.zip`).
  - *Bot Developers only (`GAME_DEV_USERS`):* `give`, `take` (clamps currency at 0 and protects placed items/equipped styles), and `repair` (`clear_offer`, `clear_claims`, `set_streak`).
- **Dev Tools:** Added `/devroom`, `/devclock` (gated by `GAME_DEV_CLOCK`), and `/devstream collab` simulation.

### Changed
- **Public Gameplay Embeds:** Migrated `/galih`, `/room`, `/shop`, and `/gacha` to palette-matched public embeds in `#game` (keeping refusals, cooldowns, and no-ops private, with interactive menus locked to the command owner).
- **Indonesian Terminology & Display Names:** Standardized UI wording (`Fragmen`, `Kristal`, `Pity`, `Umum/Langka/Spesial`, `Stat`, `Afeksi`, `Rawat`, `Esensi`, `Galih Baru`, `Kamar`) and added display names for all 67 catalog items.
- **Default Polling Intervals:** Lowered `YOUTUBE_POLL_SECONDS` (`120 → 45`), `COMMUNITY_POLL_SECONDS` (`300 → 90`), `X_POLL_SECONDS` (`300 → 90`), and `minXPollSeconds` (`60 → 30`).

### Performance
- **YouTube Stream Detection:**
  - Added lean delta discovery scans cutting idle quota from 5–6 units down to **2 units** (`UU` + `UUMV`, **1 unit** for the community channel), with a 15-minute periodic full sync (~5,000–6,000 / 10,000 daily quota total).
  - Added adaptive **Fast-Watch** polling imminent `Upcoming` streams (`T−5m` to `T+45m`) every **10s** and active `Live` streams every **20s** via a single 1-unit `videos.list` batch, reducing live/ended detection lag from ~3 minutes to ~10–20 seconds.
  - Added zero-quota **15s Atom RSS** (`ETag`/`If-Modified-Since` `304`) and **20s `/channel/<id>/live`** wakeup hints, always verified through the official `videos.list` API before announcing.
- **X (Twitter) Relay:** Cut average tweet lag from ~2.5 min to ~45s at zero extra API cost (empty `since_id` checks are unbilled), added startup logging of `x-rate-limit-limit`/`remaining`, and added clean HTTP `429` pause-until-reset handling.
- **Game Renderer & Lookups:** Sped up `RenderRoom` **5.4×** (43.2ms → 8.0ms), 4-room `RenderHouse` **8.9×** (183.9ms → 20.6ms), and `RenderPreview` **3.7×** via `png.DefaultCompression` + `sync.Pool` buffers, precomputed palette shading, `sync.Once` room shells, direct pixel blitting, O(1) LRU + singleflight render cache (256 entries), cached daily shop stock, and single-pass unplaced lookups.

### Deployment Notes
- Set `GAME_DEV_USERS` in `.env` for `/galihadmin give`, `take`, and `repair`.
- Leave `GAME_DEV_CLOCK` unset/false in production.
- Configure the `#game` channel via `/setup channel` and ensure the bot has `View Channel`, `Send Messages`, and `Attach Files` permissions there.

---

## [1.0.0] - 2026-12-01

Core community bot for the **Yuura Yozakura** (Livium Project) fancord.

### Added
- **YouTube Stream & Upload Announcements:**
  - Tracks Yuura's channel via YouTube Data API v3 (`YOUTUBE_API_KEY`, `YOUTUBE_CHANNEL_ID`) and edits one message per stream across **waiting room → live → ended**, with separate optional ping roles (`ROLE_PING_UPCOMING`, `ROLE_PING_LIVE`, `ROLE_PING`) and mention safety.
  - Supports **members-only streams** (`UUMV` playlist), **premieres**, regular **videos**, and **Shorts** (`UUSH`), plus automatic cancellation of vanished waiting rooms and startup catch-up notes in `#ops`.
  - Optional secondary **community YouTube channel** announcer (`COMMUNITY_YOUTUBE_CHANNEL_ID`, `COMMUNITY_NAME`) with separate memory file and optional channel/role overrides.
- **Weekly Recap & Collab Pipeline:**
  - Automated **Sunday 20:00 WIB** weekly stream recap (waiting up to 3h if a stream is still live) and **Saturday 12:00 WIB** untagged-collab reminder.
  - Partner detection from `partners.csv` (individual partners, groups/duos, ignore words), manual tagging via `/collab` with autocomplete, and interactive nickname-disambiguation buttons for shared nicknames.
  - Outside-channel collab review queue from X links, `/collablink`, and an optional fan link channel (`CHANNEL_COLLAB_LINKS`, Message Content intent), with role-gated **Confirm / Ignore / Ignore channel** buttons (`ROLE_COLLAB_REVIEW`). Confirmed outside collabs are announced and included in the weekly recap.
- **X (Twitter) Relay & Translation:**
  - Polls her X account (`X_BEARER_TOKEN`, `X_USERNAME`) with billed-read tracking, monthly read cap (`X_MONTHLY_READ_CAP`), 80% ops warning, and hourly backoff on zero-credit (`402`) responses.
  - Posts Components V2 tweet cards (`TWEET_STYLE=card`) supporting photos, videos, reposts, quotes, and replies, with optional `ROLE_PING_TWEETS` pings and automatic **Gemini Japanese-to-Indonesian translation** (`GEMINI_API_KEY`, `GEMINI_MODEL`).
- **Role Panel & Community Features:**
  - Button-based self-assignable role panel (`/rolepanel show|add|remove|category|publish`) supporting single-choice and multi-choice groups, emoji stripping, and unsafe-permission role blocking.
  - `/rodok` and `/rodokboard` per-pair counter with cooldown/lockout spam protection and `ROLE_RODOK_PROTECTED` guard.
- **Operations, Live Setup & Packaging:**
  - Live runtime channel/role management via `/setup show|channel|role|reset` (`Manage Server`), persisting overrides to `data/settings.json`.
  - `/ping`, `#ops` heartbeat monitor, staff test commands (`/devstream`, `/devcheck`, `/devrecap`, `/devremind`), and Docker deployment support (`Dockerfile`, `docker-compose.yml`, `DOCKER.md`).

[1.1.2]: https://github.com/Nadif243/fancord-bot/compare/v1.1.1...v1.1.2
[1.1.1]: https://github.com/Nadif243/fancord-bot/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/Nadif243/fancord-bot/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/Nadif243/fancord-bot/releases/tag/v1.0.0
