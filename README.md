# fancord-bot

A Discord bot, written in Go, for the fancord of the VTuber **Yuura Yozakura** (Livium Project). It announces her streams and uploads, relays her X posts as cards (with a Japanese translation), posts a weekly stream recap with collab partners, hands out roles through a button panel, runs community counters, and hosts the **Galih Game** inside `#game`.

- Language: Go 1.27, [discordgo](https://github.com/bwmarrin/discordgo) v0.29
- Module: `github.com/Nadif243/fancord-bot`
- Runs in Docker (see [DOCKER.md](DOCKER.md)); everything it remembers lives in `data/`
- Player-facing messages are in Indonesian (`internal/msg`); ops/setup tools stay concise
- Release history: [CHANGELOG.md](CHANGELOG.md)

---

## What it does

### Galih Game
A cozy pet-raising and isometric room-decorating game tied to Yuura's server and streams, with all pixel-art assets embedded directly in the binary (`assets/`).

- **Stage 1 (Complete):**
  - Raise a team of up to 3 Galih, claim daily (with streak & 4-day grace) and weekly rewards, care for your team to raise **Afeksi** (unlocking higher stat caps), and train stats via instant or 6-hour heavy sessions. Trained points can be extracted into **Esensi** and moved to another Galih.
  - Unlock up to 4 isometric rooms (viewed individually or joined into one house image), decorate 4×4 floors and 4×2 back walls with rotatable furniture, wall decor, and floor/wall styles, place or pick up individual Galih, and browse everything you own with previews in `/room inventory`.
  - Spend Koin in the deterministic daily rotating shop (`/shop view`) or pull from the stepped-rate gacha (`/gacha`) using Koin or crafted **Kristal** (`Fragmen → Kristal`).
  - Track 28 achievements (`/galih achievements`) and 6 thematic item sets (`/room sets`) with one-time rewards and one-click curated room presets (`/room applyset`).
  - **Stream tie-in:** Quiet, no-ping notices in `#game` react when Yuura goes live and post claim buttons when streams end or when weekly recaps confirm special collabs (`CHAER1Sé`, `YuuGuRe`).
- **Stage 2 (Planned):**
  - Builds a lightweight RPG layer on top of Stage 1—putting your Galih team's trained stats, Afeksi progression, and collections to use in new playable adventures, while keeping existing Stage 1 saves intact.

### YouTube announcements
- Uses lean delta polling (`YOUTUBE_POLL_SECONDS`, default `45s`), an adaptive **10s–20s Fast-Watch** on imminent upcoming and active live streams, plus zero-quota Atom RSS (`15s`) and `/live` (`20s`) wakeup hints (always verified via the official YouTube Data API) to keep **one message per stream**, edited through **waiting room → live → ended**.
- Supports **members-only streams** (`UUMV`), **premieres**, new **videos**, and **Shorts** (published within 48 hours), with separate optional role pings.
- A waiting room that disappears from YouTube is marked as cancelled.
- Collabs on *other* channels (confirmed through the review flow) are announced the same way, with the channel name.
- After a restart it catches up on what happened while it was off and reports in the ops channel.

### The community's own YouTube channel (optional)
- A second, plainer channel: streams, premieres, videos and Shorts are announced with the channel's name in each message (lean delta polling, default `90s`, plus free RSS triggers).
- No history, no recap, no collab handling; keeps its own memory file.

### Weekly recap
- **Every Sunday 20:00 WIB**: a recap of the week's live streams (title, date, length) with collab partners. If a stream is still live at that time the recap waits up to 3 hours.
- **Saturday 12:00 WIB**: a reminder listing streams whose collab partners have not been checked yet, so staff can tag them with `/collab`.
- Videos, Shorts and premieres are recorded in history but left out of the recap.

### Collab partners & outside-channel review
- `partners.csv` lists partners, groups (teams), duos and words to ignore. Shared nicknames (for example "aya") trigger an interactive disambiguation prompt in the review channel.
- `/collab` lets staff add or remove partners on a stream by hand.
- YouTube links from her X posts, `/collablink`, and an optional fan link channel (`CHANNEL_COLLAB_LINKS`) are posted in the review channel with **Confirm / Ignore / Ignore channel** buttons. Confirmed collabs are announced and included in the weekly recap.

### X (Twitter) relay
- Relays her posts, replies, quotes and reposts as Components V2 **cards** (author, caption, photos or video, quoted post) with an optional ping role (`X_POLL_SECONDS`, default `90s`). Falls back to a plain link if Discord rejects a card.
- Captions written mostly in Japanese get a **Gemini translation** (Indonesian by default).
- Tracks billed reads against a monthly cap (empty `since_id` checks are unbilled), logs the tier's `x-rate-limit-limit` on startup, pauses cleanly on HTTP `429`, and warns ops at 80% budget.

### Role panel & community features
- Button-based role panel (`/rolepanel`), grouped as *pick any* or *pick one* embeds, refusing roles with dangerous server permissions.
- `/rodok` + `/rodokboard` and `/glaze` + `/glazeboard`: playful per-pair counters with cooldown/lockout limits and optional protected role/users.
- `/help`: public paginated command reference across all bot features, with the **Staff & Admin** page visible exclusively inside `#staff`.
- Heartbeat message in `#ops`, edited every minute with the running bot version.

---

## Slash commands

| Command | Who / Where | What it does |
|---|---|---|
| `/help [page]` | everyone (any channel) | Paginated command guide (Staff & Admin tab only visible in `#staff`) |
| `/ping` | everyone | Checks the bot is alive and shows latency |
| `/galih ...` | everyone (`#game`) | `start`, `status`, `daily`, `weekly`, `care`, `train`, `main`, `place`, `pickup`, `achievements`, `offer`, `swap`, `scrap`, `extract`, `apply` |
| `/room ...` | everyone (`#game`) | `view`, `house`, `place`, `move`, `rotate`, `pickup`, `hang`, `unhang`, `floor`, `wall`, `inventory`, `sets`, `applyset` |
| `/shop ...` | everyone (`#game`) | `view` (interactive shelf), `buy`, `room` |
| `/gacha ...` | everyone (`#game`) | `info`, `pull`, `craft` |
| `/collablink link` | everyone | Sends a YouTube link of a collab on another channel for review |
| `/rodok`, `/rodokboard` | everyone | Rodok someone and view leaderboards |
| `/glaze`, `/glazeboard` | everyone | Glaze someone and view leaderboards |
| `/galihadmin ...` | Admin / Dev (`#staff`, `#game`) | `inspect`, `backup` (Admin & Dev); `give`, `take`, `repair` (`GAME_DEV_USERS` only) |
| `/setup show\|channel\|role\|reset` | Manage Server | Changes the channels and roles the bot uses while running |
| `/rolepanel show\|add\|remove\|category\|publish` | Manage Server | Sets up and posts the role panel |
| `/collab stream add remove` | `#staff` | Tags who was in a stream (autocomplete for all three) |
| `/devstream`, `/devcheck`, `/devrecap`, `/devremind`, `/devroom` | `#staff` | Staff test tools (fake stream/collab, YouTube check, recap/reminder preview, room preview) |
| `/devclock show\|forward\|reset` | `#staff` (dev bot only) | Moves the game clock forward when `GAME_DEV_CLOCK=true` |

"Staff channel" (`#staff`) means the channel set as `staff` in `/setup` (`CHANNEL_TEST` by default).

---

## Setup

### 1. Discord
1. Developer Portal → New Application → Bot → **Reset Token** (`DISCORD_TOKEN`; never share it).
2. Invite the bot with `bot` and `applications.commands` scopes and permissions: **View Channel**, **Send Messages**, **Embed Links**, **Attach Files** (for `#game` room/shop renders and backups), **Manage Roles** (for the role panel), and **Add Reactions** in the fan link channel. Pinged roles must allow "anyone to @mention this role".
3. **Message Content intent**: only required if you use `CHANNEL_COLLAB_LINKS`. Enable it in Developer Portal (Bot → Privileged Gateway Intents) *before* setting that channel.
4. For the role panel, place the bot's role **above** the roles it hands out.
5. Turn on Developer Mode in Discord to copy channel, role, and user IDs.

### 2. Keys
- **YouTube Data API v3** key (Google Cloud Console) → `YOUTUBE_API_KEY`
- **X API** bearer token → `X_BEARER_TOKEN` (optional; off without it)
- **Gemini** key and model → `GEMINI_API_KEY`, `GEMINI_MODEL` (optional; off without them)

### 3. Configure
Copy `.env.example` to `.env` and fill it in. Only `DISCORD_TOKEN`, `DISCORD_APP_ID` and `CHANNEL_TEST` are required. `.env` is never committed.

### 4. Run
```bash
docker compose build --build-arg VERSION=1.1.0
docker compose up -d
docker compose logs -f
```
Without Docker: `go run ./cmd/bot`.
Validate game assets & catalog strictly before launching: `go run ./cmd/galihcheck -launch`.
`data/` holds everything the bot remembers; preserve it between rebuilds (see [DOCKER.md](DOCKER.md)).

---

## Configuration

`/setup` beats `.env` for channels and roles; `/setup reset` reverts to `.env`.

| Setting | Meaning | Default |
|---|---|---|
| `DISCORD_TOKEN`, `DISCORD_APP_ID`, `CHANNEL_TEST` | Required | |
| `CHANNEL_ANNOUNCE` | Stream and upload announcements | `CHANNEL_TEST` |
| `CHANNEL_OPS` | Heartbeat, alerts, "Back online" | `CHANNEL_TEST` |
| `CHANNEL_APPROVAL` | Collab review and nickname questions | `CHANNEL_TEST` |
| `CHANNEL_RECAP` | Weekly recap | `CHANNEL_ANNOUNCE` |
| `CHANNEL_REMINDER` | Saturday reminder | staff channel |
| `CHANNEL_TWEETS` | Relayed X posts | `CHANNEL_ANNOUNCE` |
| `CHANNEL_COLLAB_LINKS` | Fan channel for collab links (needs Message Content intent) | off |
| `ROLE_PING_LIVE`, `ROLE_PING_UPCOMING`, `ROLE_PING` | Roles pinged for streams; `ROLE_PING` covers both | no ping |
| `ROLE_PING_TWEETS` | Role pinged for each relayed post | no ping |
| `ROLE_COLLAB_REVIEW` | Who may press review and nickname buttons | Manage Server |
| `ROLE_RODOK_PROTECTED` | Role whose members cannot be rodok-ed | none |
| `GLAZE_PROTECTED_USERS` | Comma-separated user IDs that cannot be glazed | none |
| `GAME_DIR` | Folder for Galih player saves, stream rewards, and daily backups | `data/galih` |
| `GAME_DEV_USERS` | Comma-separated Discord user IDs allowed to run `/galihadmin give`, `take`, `repair` | none (disabled) |
| `GAME_DEV_CLOCK` | Enables `/devclock` for test bots (keep off in production) | `false` |
| `YOUTUBE_API_KEY`, `YOUTUBE_CHANNEL_ID` | Her channel (needs both) | off |
| `YOUTUBE_POLL_SECONDS` | Delta discovery cadence (30+) | `45` |
| `COMMUNITY_YOUTUBE_CHANNEL_ID`, `COMMUNITY_NAME` | Community channel (set both) | off |
| `CHANNEL_COMMUNITY`, `ROLE_PING_COMMUNITY` | Its own destination or role | same as hers |
| `COMMUNITY_POLL_SECONDS` | Delta discovery cadence (30+) | `90` |
| `X_BEARER_TOKEN`, `X_USERNAME` | Tweet relay and handle | off, `YozakuraYuura` |
| `X_POLL_SECONDS` | How often X is checked (30+) | `90` |
| `X_RELAY_TYPES` | `post,reply,quote,repost` | all four |
| `X_MONTHLY_READ_CAP` | Billed reads per month before pausing | `250` |
| `X_FAN_LOOKUP_CAP` | X posts per month read for fan links (0 = off) | `20` |
| `TWEET_STYLE` | `card` or `link` | `card` |
| `GEMINI_API_KEY`, `GEMINI_MODEL`, `TRANSLATE_TO` | Translation | off, `Indonesian` |
| `COLLAB_MENTION_WORDS`, `COLLAB_IGNORE_CHANNELS` | Video match words; ignored YouTube channel IDs | `yuura,yozakura`, none |
| `HEARTBEAT_SECONDS` | How often the heartbeat is edited (15+) | `60` |
| `*_FILE` | File path overrides | `data/...` |

---

## Data files

Everything is plain JSON in `data/`, written atomically (temp file + rename), so crashes never leave half-written files.

| Path | Holds |
|---|---|
| `data/state.json` | Announced message IDs, last recap/reminder, X read counts |
| `data/history.json` | Every stream, premiere, video and Short seen, with its `kind` |
| `data/collabs.json` | Partners tagged by hand with `/collab` |
| `data/which.json` | Shared-nickname questions and answers |
| `data/outside.json` | Outside-channel collab review decisions |
| `data/settings.json` | Runtime `/setup` overrides (including `#game`) |
| `data/roles.json` | Role panel groups, roles, emoji, message IDs |
| `data/rodok.json`, `data/glaze.json` | `/rodok` and `/glaze` counts |
| `data/community.json` | Announced items for the community YouTube channel |
| `data/galih/players/<id>.json` | Individual Galih player save files (one file per player) |
| `data/galih/backups/<day>/` | Automatic rolling daily backups (14 days kept) |
| `data/galih/streams.json` | Active claimable stream and weekly-recap collab rewards |
| `partners.csv` (project root) | Collab partner list, edited by hand |

### `partners.csv`
Header: `name,kind,also_matches,members`

- `kind`: `partner` (one person), `group` (a team: `members` lists its partners), `duo` (a team named alone in the recap), `ignore` (words that must never match).
- `also_matches`: other spellings, separated by `;`. Matching is whole-word and case-insensitive.
- Several partners may share a nickname; the bot asks in `#approval` which one is meant.
- A file with mistakes stops the bot at startup, listing every problem.

---

## Costs and quotas

- **YouTube** quota: 10,000 free units/day. Idle delta polls cost **2 units** for Yuura (`45s` ≈ 3,840/day) and **1 unit** for the community channel (`90s` ≈ 960/day), plus ~1,000/day for periodic full syncs and 10s–20s Fast-Watch during streams—roughly **5,000–6,000 units/day** total. RSS and `/live` hints cost 0 quota.
- **X** bills per post returned (~$0.005 each); empty `since_id` checks are unbilled. The default cap of 250 reads/month is ~$1.25.
- **Gemini** is only called for captions that are mostly Japanese.

---

## Project layout

```text
cmd/
  bot/main.go            wiring: reads config, builds all services, runs background jobs
  galihcheck/main.go     offline asset, palette, and catalog validator (-launch strict mode)
assets/                  embedded catalog.json, tuning.json, palette.txt, and pixel-art PNGs
internal/
  config/ settings/      .env validation and runtime /setup overrides
  store/ history/        bot state file and stream history
  youtube/ poller/       YouTube client (delta scan, RSS, /live hints) and adaptive poller
  broadcast/ catchup/    one-message stream announcer and restart catch-up report
  recap/                 Sunday weekly recap and Saturday collab reminder
  partners/ collabs/     partner list and manual stream collab tags
  which/ outside/        shared-nickname disambiguation and outside-channel collab review
  xapi/ relay/           X API client (with rate-limit tracking) and post relay loop
  tweetcard/ translate/  Components V2 cards and Japanese detection + Gemini translation
  rolepanel/ rodok/      role panel and /rodok + /glaze counters
  game/                  Galih rules: daily loop, rooms, shop, gacha, sets, achievements, streams, admin
  room/                  isometric pixel-art renderer, previews, shop shelves, LRU cache
  catalog/ tuning/       item catalog, balance numbers, and schema validation
  player/ saves/         per-player save schema, atomic store, and daily/ZIP backups
  assetcheck/            sprite dimension, palette, and catalog cross-checker
  discord/               slash commands, interactive components, and Discord adapters
  msg/                   all Indonesian copy and embed formatters
  ops/ wib/ atomicfile/  heartbeat, Asia/Jakarta time helpers, and safe file writes
```

---

## Status

- **v1.0.0** (stream/upload announcements, X relay, weekly recap, collab review, role panel, community counters) is live.
- **v1.1.0** (**Galih Game Stage 1**, `/help`, `/glaze`, and YouTube/X latency optimizations) is feature-complete and ready for soak testing ahead of live fancord launch. **Stage 2** (RPG layer) is planned next.
