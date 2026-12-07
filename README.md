# FlickArr.

**Unified, single-container Movies & TV automation, release scoring, and request engine** — built in **Go + SQLite (WAL) + React/Vite** as the open-source self-hosted companion to [FlickLedger](https://flickledger.com).

> Replaces the multi-container Radarr + Sonarr + Overseerr sprawl with **one ~25 MB Docker container** (~35 MB RAM idle), a crisp Swiss-Editorial light/dark UI, real-time SSE updates, and built-in explainable TRaSH-inspired quality profiles.

---

## Key Features (v0.1 Community Edition)

- **Unified Movies + TV Library:** One search bar, one library, one quality profile engine — no split apps or duplicate configs.
- **Explainable 1-Click Quality Profiles:** Ships with 5 modern presets (`Balanced 1080p`, `Compact HEVC / AV1`, `4K HDR / Dolby Vision`, `4K Remux Archival`, `Anime Dual-Audio 1080p`) plus an interactive **Release Parser & Scorer Lab** that explains *why* every release won or was rejected.
- **Zero-Config Discovery via FlickLedger Open API:** Browse Trending Movies, Trending TV, Most Watched, Country Cinema, and Search right out of the box (optional TMDB API key supported).
- **Built-in Request Portal:** Approve or decline community requests with 1-click auto-monitoring.
- **Standard Ecosystem Integrations:**
  - **Indexers:** Torznab / Newznab / Prowlarr XML search
  - **Download Clients:** qBittorrent & SABnzbd (queue monitoring + 1-click grab)
  - **Media Servers:** Jellyfin, Plex, & Emby instant library refresh
  - **Storage:** Atomic hardlink-first disk organizer (`os.Link` with safe atomic copy fallback)
- **Single Static Binary:** Pure-Go SQLite (`modernc.org/sqlite`, `CGO_ENABLED=0`) + embedded React/Vite SPA (`//go:embed`).

---

## Quick Start (Docker Compose)

```bash
git clone https://github.com/akeness/flickarr.git
cd flickarr
docker compose up -d
```

Open **`http://localhost:8686`** — no external database or API keys required to start browsing and configuring.

---

## Build From Source

```bash
# 1. Build embedded React/Vite UI
cd web && npm install && npm run build && cd ..

# 2. Run tests & compile static Go binary
CGO_ENABLED=0 go test -v ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o flickarr ./cmd/flickarr
./flickarr
```

---

## Architecture

```
flickarr/
├── cmd/flickarr/           # Entrypoint & graceful HTTP server
├── internal/
│   ├── api/                # REST + SSE API & embedded SPA handler
│   ├── config/             # Environment config
│   ├── db/                 # Pure-Go SQLite (WAL) schema & repositories
│   ├── downloader/         # qBittorrent & SABnzbd client adapters
│   ├── events/             # Real-time Server-Sent Events (SSE) broker
│   ├── indexer/            # Torznab / Newznab XML search & scoring
│   ├── metadata/           # FlickLedger Open Lists + Search + TMDB client
│   ├── parser/             # Release name parser & explainable quality scorer
│   └── scanner/            # Disk scanner, atomic hardlinker, Jellyfin/Plex refresh
└── web/                    # Swiss-Editorial React 19 + Vite + Lucide SPA
```

---

## Legal & Community Notice

FlickArr is a self-hosted media library automation, metadata, and organization tool. It does **not** include, link to, or endorse any unauthorized content sources or trackers. Users are solely responsible for configuring their own lawful indexers, media servers, and storage.

## License

MIT © [Mark Gagalac](https://markgagalac.com/) & FlickArr Contributors · Website: [flickarr.com](https://flickarr.com) · Catalog: [flickledger.com](https://flickledger.com)
