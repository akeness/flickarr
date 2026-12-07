# FlickArr

**One lightweight binary for Movies, TV, Anime, Subtitles, Requests & Explainable Quality Scoring.**

[![CI](https://github.com/akeness/flickarr/actions/workflows/ci.yml/badge.svg)](https://github.com/akeness/flickarr/actions/workflows/ci.yml)
[![Release](https://github.com/akeness/flickarr/actions/workflows/release.yml/badge.svg)](https://github.com/akeness/flickarr/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Buy Me a Coffee](https://img.shields.io/badge/Buy%20Me%20a%20Coffee-Support-1d4fd8.svg)](https://buymeacoffee.com/markgagalac)

FlickArr collapses the sprawling **Radarr + Sonarr + Overseerr + Bazarr** stack into a single **~28 MB Docker container** (or **~11 MB static Linux binary**) using **~3 MB idle RAM** — built in **Go 1.24 + pure-Go SQLite (WAL) + React 19**, with native global discovery powered by [FlickLedger](https://flickledger.com/).

- **Website & Live Parser Lab:** [https://flickarr.com/](https://flickarr.com/)
- **Complete Operator Docs:** [https://flickarr.com/docs/](https://flickarr.com/docs/)
- **Live Interactive Demo:** [https://demo.flickarr.com/](https://demo.flickarr.com/)
- **Releases & Static Binaries:** [GitHub Releases](https://github.com/akeness/flickarr/releases)

---

## FlickArr vs. Legacy *arr Stack

| Capability | FlickArr (`v0.4.0`) | Legacy Stack (Radarr + Sonarr + Overseerr + Bazarr) |
| --- | --- | --- |
| **Containers / Processes** | **1** (~11 MB binary / ~28 MB Docker) | 4–6 containers (.NET + Node + Python) |
| **Idle Memory** | **~3 MB RAM** | 1.5–3.0 GB RAM |
| **Library Separation** | Priority-ordered **Shelves** (Anime, Pixar, K-Drama, 4K) | Duplicate Radarr/Sonarr instances |
| **Subtitles & Ad Scrubbing** | Built-in OpenSubtitles + SubDL + **Ad/Credit/HI Cleaner** | Separate Bazarr container + manual path mapping |
| **Quality & Direct Play** | **6 editable presets** (incl. Direct Play 1080p) + GB/MB caps | Manual TRaSH JSON copy-paste per app |
| **Discovery & Requests** | Built-in **26 FlickLedger Lists**, 250ms search & Requests | Separate Overseerr / Jellyseerr + API keys |
| **Updates & Rollback** | **1-click SHA-256 update**, instant rollback & SQLite snapshots | Manual container pulls & external backup scripts |

---

## Key Features (`v0.4.0`)

- **Unified Movies, TV & Anime Library + Shelves:** Separate **Anime** (*Naruto*, *One Piece*), **Animated Films** (*Toy Story*, *Pixar*), **Korean Cinema**, **K-Drama**, **4K Showcase**, **Documentaries**, and **Movies/TV** cleanly in one app via priority-ordered Shelves — plus safe DB-only **Clear Shelf** / **Start Fresh** resets that never touch your media files on disk.
- **1-Click Radarr & Sonarr Migration:** Non-destructive read-only preview & full library + root folder import from Radarr v3 and Sonarr v3 (auto-routing Sonarr `anime` series straight into the `Anime` shelf, with zero-key server-side localhost auth).
- **Built-In Subtitles & Ad/Credit Cleaner:** Hash-first exact-sync hunting via **OpenSubtitles.com** and **SubDL**, 16 global languages + Forced toggle, Jellyfin/Plex sidecar naming (`Title.en.srt`), optional sidecar pruning, and an automatic **ad/credit/URL/HI scrubber** with a live preview sandbox and batch library cleaner.
- **Editable Quality Profiles & File Size Guardrails:** 6 built-in presets including **Direct Play 1080p (H.264)** (~99% zero-transcode Jellyfin/Plex playback), **Balanced 1080p**, **Compact HEVC / AV1**, **4K HDR/DV**, **4K Remux**, and **Anime Dual-Audio** — with Min/Max Movie GB, Episode MB, and Season Pack GB caps.
- **Global Release Rules:** Enforce minimum seeders, blocked keywords/groups (`CAM`, `KORSUB`, `HC`), required keywords, preferred release groups (`+bonus`), and grab delay timers with rule-by-rule score transparency.
- **Global Discover & 250ms Live Search (`Ctrl+K`):** 26 dynamic FlickLedger Open Lists (*IMDb Top 150 Movies/TV*, *Global Blockbusters*, *Now Playing*, *Upcoming*, *Popular Anime*, *Korean Cinema*, *K-Drama*) + faceted Country/Genre/Year/Rating filters + natural search (`korean thriller 2020+ 7.5+`, `tt6751668`).
- **Auto-Detect Local Services:** 1-click parallel scan of `localhost`, Docker host/DNS, and LAN UDP for Jellyfin, Emby, Plex, qBittorrent, SABnzbd, Prowlarr, Jackett, Radarr & Sonarr with live latency checks.
- **First-Class Local & Cloud Storage Targets (`v0.4.0`):** Configure where media lives right up front with a Guided Provider Wizard for **Cloudflare R2** (\$0 egress, live bucket picker & `.strm` Direct Play), **Backblaze B2**, **Hetzner Storage Box / WebDAV**, **Wasabi / MinIO / AWS S3**, **SFTP**, **Local Disk** (folder browser + live GB bars), and **Network / `rclone` Mounts** — plus 1-click server-side import from local `rclone.conf`.
- **Built-In Admin Login, Family Accounts & Proxy SSO (`v0.4.0`):** Fresh installs start with a protected default admin login (`admin` / `flickarr`, changeable in **Settings → Security & Users**), optional **Family / Request-Only** accounts (with per-user Auto-Approve), rotatable `X-Api-Key`, and optional Cloudflare Access / Reverse Proxy SSO header trust.
- **Accurate Real-Time SSE Progress Bars & Live ETA (`v0.3.3`):** Live `done / total`, `%`, current item/file name, and estimated time remaining (`~Xs left`) across Radarr/Sonarr imports (batched SQLite transactions), Library/Shelf clears, Batch `.srt` cleaning, and Cloud R2/S3 uploads.
- **Modern Glass Modals & Clean Operator UX:** Custom frosted-glass confirmation modals (zero native browser `confirm`/`alert` popups), floating dismissible toasts, full-width non-compressed API key fields, and password-manager-clean Settings inputs.
- **In-App Updates, Version Switcher, Instant Rollback & SQLite Snapshots:** Native Linux installs support SHA-256 verified 1-click upgrades, downgrades, instant `flickarr.prev` rollback, and automatic `VACUUM INTO` DB backups right from **Settings → System**.

---

## Quick Start (Docker Compose)

```yaml
services:
  flickarr:
    image: ghcr.io/akeness/flickarr:latest
    container_name: flickarr
    restart: unless-stopped
    ports:
      - "8686:8686"
    environment:
      - TZ=UTC
      - FLICKARR_PORT=8686
      - FLICKARR_DATA_DIR=/config
      - FLICKARR_FLICKLEDGER_URL=https://flickledger.com
    volumes:
      - ./config:/config
      - ./media:/media
```

```bash
docker compose up -d
# Open http://localhost:8686
```

## Quick Start (Native Linux Static Binary)

```bash
mkdir -p /opt/flickarr/bin /opt/flickarr/data
curl -fsSL https://github.com/akeness/flickarr/releases/latest/download/flickarr-linux-amd64 \
  -o /opt/flickarr/bin/flickarr
chmod 755 /opt/flickarr/bin/flickarr
FLICKARR_DATA_DIR=/opt/flickarr/data /opt/flickarr/bin/flickarr
```

Full operator documentation (systemd setup, environment variables, Radarr/Sonarr migration, Jellyfin Direct Play guide, Shelves, Subtitles, Rollback, and REST/SSE API) is available at **[https://flickarr.com/docs/](https://flickarr.com/docs/)**.

---

## Legal Notice

FlickArr is strictly a self-hosted media library organizer, metadata tracker, subtitle manager, and automation client. It ships **zero** content sources, trackers, or copyrighted media. Users are solely responsible for configuring their own lawful sources and indexers.

## Support the Project

FlickArr is 100% free and MIT open-source with zero paywalls. If it saved you hours of config or gigabytes of RAM, you can [Buy Me a Coffee](https://buymeacoffee.com/markgagalac) to help support server costs and development.

## License

MIT — created by [Mark Gagalac](https://markgagalac.com/).
