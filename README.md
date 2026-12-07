# FlickArr

**One lightweight binary for Movies, TV, Anime, Subtitles, Requests & Explainable Quality Scoring.**

[![CI](https://github.com/akeness/flickarr/actions/workflows/ci.yml/badge.svg)](https://github.com/akeness/flickarr/actions/workflows/ci.yml)
[![Release](https://github.com/akeness/flickarr/actions/workflows/release.yml/badge.svg)](https://github.com/akeness/flickarr/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

FlickArr collapses the sprawling **Radarr + Sonarr + Overseerr + Bazarr** stack into a single **~28 MB Docker container** (or **~11 MB static Linux binary**) using **~3 MB idle RAM** — built in **Go 1.24 + pure-Go SQLite (WAL) + React 19**, with native global discovery powered by [FlickLedger](https://flickledger.com/).

- **Website & Live Parser Lab:** [https://flickarr.com/](https://flickarr.com/)
- **Complete Operator Docs:** [https://flickarr.com/docs/](https://flickarr.com/docs/)
- **Live Interactive Demo:** [https://demo.flickarr.com/](https://demo.flickarr.com/)
- **Releases & Static Binaries:** [GitHub Releases](https://github.com/akeness/flickarr/releases)

---

## Key Features (`v0.3.0`)

- **Unified Movies, TV & Anime Library + Shelves:** Separate **Anime** (*Naruto*, *One Piece*), **Animated Films** (*Toy Story*, *Pixar*), **Korean Cinema**, **K-Drama**, **4K Showcase**, **Documentaries**, and **Movies/TV** cleanly in one app via priority-ordered Shelves (each with its own root folder, quality profile, and download client category).
- **1-Click Radarr & Sonarr Migration:** Non-destructive read-only preview & full library + root folder import from Radarr v3 and Sonarr v3 (auto-routing Sonarr `anime` series into the `Anime` shelf).
- **Built-In Subtitles & Ad/Credit Cleaner:** Hash-first exact-sync hunting via **OpenSubtitles.com** and **SubDL**, 1-click language selection, Jellyfin/Plex sidecar naming (`Title.en.srt`), optional sidecar pruning, and an automatic **ad/credit/URL/HI scrubber** with a live preview sandbox and batch library cleaner.
- **Editable Quality Profiles & File Size Guardrails:** 6 built-in presets including **Direct Play 1080p (H.264)** (zero Jellyfin transcoding), **Balanced 1080p**, **Compact HEVC / AV1**, **4K HDR/DV**, **4K Remux**, and **Anime Dual-Audio** — with Min/Max Movie GB, Episode MB, and Season Pack GB caps.
- **Global Release Rules:** Enforce minimum seeders, blocked keywords/groups (`CAM`, `KORSUB`, `HC`), required keywords, preferred release groups (`+bonus`), and grab delay timers with rule-by-rule score transparency.
- **Global Discover & 250ms Live Search (`Ctrl+K`):** 26 dynamic FlickLedger Open Lists (*IMDb Top 150 Movies/TV*, *Global Blockbusters*, *Now Playing*, *Upcoming*, *Popular Anime*, *Korean Cinema*, *K-Drama*) + faceted Country/Genre/Year/Rating filters + natural search (`korean thriller 2020+ 7.5+`, `tt6751668`).
- **Auto-Detect Local Services:** 1-click scan of `localhost`, Docker host/DNS, and LAN UDP for Jellyfin, Emby, Plex, qBittorrent, SABnzbd, Prowlarr, Jackett, Radarr & Sonarr.
- **In-App Updates, Version Switcher, Instant Rollback & SQLite Snapshots:** Native installs support SHA-256 verified 1-click upgrades, downgrades, instant rollback, and automatic `VACUUM INTO` DB backups right from **Settings → System**.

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

Full documentation (systemd setup, environment variables, Radarr/Sonarr migration, Jellyfin Direct Play guide, Shelves, Subtitles, and REST/SSE API) is available at **[https://flickarr.com/docs/](https://flickarr.com/docs/)**.

---

## Legal Notice

FlickArr is strictly a self-hosted media library organizer, metadata tracker, subtitle manager, and automation client. It ships **zero** content sources, trackers, or copyrighted media. Users are solely responsible for configuring their own lawful sources and indexers.

## License

MIT — created by [Mark Gagalac](https://markgagalac.com/).
