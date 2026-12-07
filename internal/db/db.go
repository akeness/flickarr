package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/akeness/flickarr/internal/parser"
	"github.com/akeness/flickarr/internal/subtitles"
	_ "modernc.org/sqlite"
)

type Store struct {
	DB *sql.DB
}

type LibraryItem struct {
	ID              int64   `json:"id"`
	MediaType       string  `json:"mediaType"` // movie | tv
	TMDBID          int     `json:"tmdbId"`
	IMDbID          string  `json:"imdbId,omitempty"`
	Title           string  `json:"title"`
	Year            int     `json:"year,omitempty"`
	PosterURL       string  `json:"posterUrl,omitempty"`
	BackdropURL     string  `json:"backdropUrl,omitempty"`
	Overview        string  `json:"overview,omitempty"`
	Rating          float64 `json:"rating,omitempty"`
	Status          string  `json:"status"` // wanted | downloading | available | upgrading
	Monitored       bool    `json:"monitored"`
	QualityProfile  string  `json:"qualityProfile"`
	ShelfSlug       string  `json:"shelfSlug,omitempty"`
	OriginCountry   string  `json:"originCountry,omitempty"`
	Genres          string  `json:"genres,omitempty"`
	MaxSizeGB       float64 `json:"maxSizeGb,omitempty"`
	RootFolder      string  `json:"rootFolder,omitempty"`
	FilePath        string  `json:"filePath,omitempty"`
	FileQuality     string  `json:"fileQuality,omitempty"`
	FileSizeBytes   int64   `json:"fileSizeBytes,omitempty"`
	ReleaseDate     string  `json:"releaseDate,omitempty"`
	AddedAt         int64   `json:"addedAt"`
	UpdatedAt       int64   `json:"updatedAt"`
}

type Shelf struct {
	ID               int64  `json:"id"`
	Slug             string `json:"slug"`
	Name             string `json:"name"`
	MediaType        string `json:"mediaType"` // all | movie | tv
	OriginCountries  string `json:"originCountries,omitempty"` // CSV e.g. "JP" or "KR"
	OriginalLanguage string `json:"originalLanguage,omitempty"` // e.g. "ja", "ko"
	Genres           string `json:"genres,omitempty"` // CSV e.g. "Animation"
	RootPath         string `json:"rootPath"`
	QualityProfile   string `json:"qualityProfile"`
	DownloadCategory string `json:"downloadCategory"`
	Priority         int    `json:"priority"`
	Enabled          bool   `json:"enabled"`
}

type NamingSettings struct {
	MovieFolderTemplate  string `json:"movieFolderTemplate"`
	MovieFileTemplate    string `json:"movieFileTemplate"`
	SeriesFolderTemplate string `json:"seriesFolderTemplate"`
	EpisodeFileTemplate  string `json:"episodeFileTemplate"`
	PreferHardlinks      bool   `json:"preferHardlinks"`
	RssSyncMinutes       int    `json:"rssSyncMinutes"`
	ListSyncHours        int    `json:"listSyncHours"`
}

type Indexer struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Protocol  string `json:"protocol"` // torznab | newznab
	URL       string `json:"url"`
	APIKey    string `json:"apiKey,omitempty"`
	Enabled   bool   `json:"enabled"`
	Priority  int    `json:"priority"`
	CreatedAt int64  `json:"createdAt"`
}

type DownloadClient struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // qbittorrent | sabnzbd | transmission
	URL       string `json:"url"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	APIKey    string `json:"apiKey,omitempty"`
	Category  string `json:"category"`
	Enabled   bool   `json:"enabled"`
	CreatedAt int64  `json:"createdAt"`
}

type ListSubscription struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Provider       string `json:"provider"` // flickledger | rss | json
	URL            string `json:"url"`
	MediaType      string `json:"mediaType"` // auto | movie | tv
	QualityProfile string `json:"qualityProfile"`
	AutoMonitor    bool   `json:"autoMonitor"`
	Enabled        bool   `json:"enabled"`
	LastSyncedAt   int64  `json:"lastSyncedAt,omitempty"`
	ItemCount      int    `json:"itemCount"`
}

type MediaRequest struct {
	ID             int64  `json:"id"`
	MediaType      string `json:"mediaType"`
	TMDBID         int    `json:"tmdbId"`
	Title          string `json:"title"`
	Year           int    `json:"year,omitempty"`
	PosterURL      string `json:"posterUrl,omitempty"`
	RequestedBy    string `json:"requestedBy"`
	QualityProfile string `json:"qualityProfile"`
	ShelfSlug      string `json:"shelfSlug,omitempty"`
	Status         string `json:"status"` // pending | approved | available | declined
	CreatedAt      int64  `json:"createdAt"`
}

type MediaServer struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"` // jellyfin | plex | emby
	URL     string `json:"url"`
	APIKey  string `json:"apiKey,omitempty"`
	Enabled bool   `json:"enabled"`
}

type RootFolder struct {
	ID        int64  `json:"id"`
	MediaType string `json:"mediaType"` // movie | tv | all
	Path      string `json:"path"`
	Hardlink  bool   `json:"hardlink"`
}

type ActivityRow struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"` // grab | scan | list_sync | request | import | system
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	CreatedAt int64  `json:"createdAt"`
}

func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)", path)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	s := &Store{DB: conn}
	if err := s.migrate(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS library_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		media_type TEXT NOT NULL,
		tmdb_id INTEGER NOT NULL,
		imdb_id TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL,
		year INTEGER NOT NULL DEFAULT 0,
		poster_url TEXT NOT NULL DEFAULT '',
		backdrop_url TEXT NOT NULL DEFAULT '',
		overview TEXT NOT NULL DEFAULT '',
		rating REAL NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'wanted',
		monitored INTEGER NOT NULL DEFAULT 1,
		quality_profile TEXT NOT NULL DEFAULT 'balanced-1080p',
		shelf_slug TEXT NOT NULL DEFAULT '',
		origin_country TEXT NOT NULL DEFAULT '',
		genres TEXT NOT NULL DEFAULT '',
		max_size_gb REAL NOT NULL DEFAULT 0,
		root_folder TEXT NOT NULL DEFAULT '',
		file_path TEXT NOT NULL DEFAULT '',
		file_quality TEXT NOT NULL DEFAULT '',
		file_size_bytes INTEGER NOT NULL DEFAULT 0,
		release_date TEXT NOT NULL DEFAULT '',
		added_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		UNIQUE(media_type, tmdb_id)
	);
	CREATE INDEX IF NOT EXISTS idx_lib_status ON library_items(status, updated_at DESC);

	CREATE TABLE IF NOT EXISTS quality_profiles (
		slug TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		config_json TEXT NOT NULL,
		updated_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS release_rules (
		scope TEXT PRIMARY KEY,
		config_json TEXT NOT NULL,
		updated_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS shelves (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		slug TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		media_type TEXT NOT NULL DEFAULT 'all',
		origin_countries TEXT NOT NULL DEFAULT '',
		original_language TEXT NOT NULL DEFAULT '',
		genres TEXT NOT NULL DEFAULT '',
		root_path TEXT NOT NULL DEFAULT '/media',
		quality_profile TEXT NOT NULL DEFAULT 'balanced-1080p',
		download_category TEXT NOT NULL DEFAULT 'flickarr',
		priority INTEGER NOT NULL DEFAULT 50,
		enabled INTEGER NOT NULL DEFAULT 1
	);

	CREATE TABLE IF NOT EXISTS app_settings (
		key TEXT PRIMARY KEY,
		value_json TEXT NOT NULL,
		updated_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS indexers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		protocol TEXT NOT NULL DEFAULT 'torznab',
		url TEXT NOT NULL,
		api_key TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL DEFAULT 1,
		priority INTEGER NOT NULL DEFAULT 25,
		created_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS download_clients (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'qbittorrent',
		url TEXT NOT NULL,
		username TEXT NOT NULL DEFAULT '',
		password TEXT NOT NULL DEFAULT '',
		api_key TEXT NOT NULL DEFAULT '',
		category TEXT NOT NULL DEFAULT 'flickarr',
		enabled INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS list_subscriptions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		provider TEXT NOT NULL DEFAULT 'flickledger',
		url TEXT NOT NULL UNIQUE,
		media_type TEXT NOT NULL DEFAULT 'auto',
		quality_profile TEXT NOT NULL DEFAULT 'balanced-1080p',
		auto_monitor INTEGER NOT NULL DEFAULT 1,
		enabled INTEGER NOT NULL DEFAULT 1,
		last_synced_at INTEGER NOT NULL DEFAULT 0,
		item_count INTEGER NOT NULL DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS requests (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		media_type TEXT NOT NULL,
		tmdb_id INTEGER NOT NULL,
		title TEXT NOT NULL,
		year INTEGER NOT NULL DEFAULT 0,
		poster_url TEXT NOT NULL DEFAULT '',
		requested_by TEXT NOT NULL DEFAULT 'local',
		quality_profile TEXT NOT NULL DEFAULT 'balanced-1080p',
		shelf_slug TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'pending',
		created_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS media_servers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'jellyfin',
		url TEXT NOT NULL,
		api_key TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL DEFAULT 1
	);

	CREATE TABLE IF NOT EXISTS root_folders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		media_type TEXT NOT NULL DEFAULT 'all',
		path TEXT NOT NULL UNIQUE,
		hardlink INTEGER NOT NULL DEFAULT 1
	);

	CREATE TABLE IF NOT EXISTS activity_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		kind TEXT NOT NULL,
		title TEXT NOT NULL,
		detail TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_act_created ON activity_log(created_at DESC);
	`
	if _, err := s.DB.Exec(schema); err != nil {
		return err
	}

	// Safe column upgrades for existing v0.1 databases
	alters := []string{
		`ALTER TABLE library_items ADD COLUMN shelf_slug TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE library_items ADD COLUMN origin_country TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE library_items ADD COLUMN genres TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE library_items ADD COLUMN max_size_gb REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE requests ADD COLUMN shelf_slug TEXT NOT NULL DEFAULT ''`,
	}
	for _, stmt := range alters {
		_, _ = s.DB.Exec(stmt)
	}

	// Seed default Quality Profiles
	now := time.Now().UnixMilli()
	for _, prof := range parser.DefaultProfiles() {
		raw, _ := json.Marshal(prof)
		_, _ = s.DB.Exec(
			`INSERT OR IGNORE INTO quality_profiles (slug, name, description, config_json, updated_at) VALUES (?, ?, ?, ?, ?)`,
			prof.Slug, prof.Name, prof.Description, string(raw), now,
		)
	}

	// Seed global Release Rules
	defRulesRaw, _ := json.Marshal(parser.DefaultRules())
	_, _ = s.DB.Exec(
		`INSERT OR IGNORE INTO release_rules (scope, config_json, updated_at) VALUES ('global', ?, ?)`,
		string(defRulesRaw), now,
	)

	// Seed universal global default Shelves (Movies, TV Shows, Anime)
	defaultShelves := []Shelf{
		{Slug: "anime", Name: "Anime", MediaType: "all", OriginCountries: "JP", OriginalLanguage: "ja", Genres: "Animation", RootPath: "/media/anime", QualityProfile: "anime-dual-audio", DownloadCategory: "flickarr-anime", Priority: 10, Enabled: true},
		{Slug: "movies", Name: "Movies", MediaType: "movie", RootPath: "/media/movies", QualityProfile: "balanced-1080p", DownloadCategory: "flickarr-movies", Priority: 90, Enabled: true},
		{Slug: "tv", Name: "TV Shows", MediaType: "tv", RootPath: "/media/tv", QualityProfile: "balanced-1080p", DownloadCategory: "flickarr-tv", Priority: 95, Enabled: true},
	}
	for _, sh := range defaultShelves {
		_, _ = s.DB.Exec(
			`INSERT OR IGNORE INTO shelves (slug, name, media_type, origin_countries, original_language, genres, root_path, quality_profile, download_category, priority, enabled) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`,
			sh.Slug, sh.Name, sh.MediaType, sh.OriginCountries, sh.OriginalLanguage, sh.Genres, sh.RootPath, sh.QualityProfile, sh.DownloadCategory, sh.Priority,
		)
	}

	// Seed default global FlickLedger Open List subscriptions (replace any old regional default cleanly)
	_, _ = s.DB.Exec(`DELETE FROM list_subscriptions WHERE url = 'https://flickledger.com/api/lists/philippines-movies.json' AND enabled = 0 AND last_synced_at = 0`)
	defaultLists := []struct{ Name, URL, MT string }{
		{"FlickLedger · Trending Movies", "https://flickledger.com/api/lists/trending-movies.json?format=full", "movie"},
		{"FlickLedger · Trending TV", "https://flickledger.com/api/lists/trending-tv.json?format=full", "tv"},
		{"FlickLedger · Global Blockbuster Movies", "https://flickledger.com/api/lists/blockbuster-movies.json?format=full", "movie"},
		{"FlickLedger · IMDb Top 150 Movies", "https://flickledger.com/api/lists/imdb-top-150-movies.json?format=full&limit=150", "movie"},
		{"FlickLedger · Popular Anime Series", "https://flickledger.com/api/lists/popular-anime.json?format=full", "tv"},
	}
	for _, dl := range defaultLists {
		_, _ = s.DB.Exec(
			`INSERT OR IGNORE INTO list_subscriptions (name, provider, url, media_type, quality_profile, auto_monitor, enabled) VALUES (?, 'flickledger', ?, ?, 'balanced-1080p', 1, 0)`,
			dl.Name, dl.URL, dl.MT,
		)
	}
	return s.migrateAuthAndStorage()
}

func (s *Store) LogActivity(kind, title, detail string) {
	_, _ = s.DB.Exec(
		`INSERT INTO activity_log (kind, title, detail, created_at) VALUES (?, ?, ?, ?)`,
		kind, title, detail, time.Now().UnixMilli(),
	)
}

func (s *Store) ListActivity(limit int) []ActivityRow {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.DB.Query(`SELECT id, kind, title, detail, created_at FROM activity_log ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return []ActivityRow{}
	}
	defer rows.Close()
	out := []ActivityRow{}
	for rows.Next() {
		var r ActivityRow
		if rows.Scan(&r.ID, &r.Kind, &r.Title, &r.Detail, &r.CreatedAt) == nil {
			out = append(out, r)
		}
	}
	return out
}

func (s *Store) ListLibrary(mediaType, status, shelf string) []LibraryItem {
	q := `SELECT id, media_type, tmdb_id, imdb_id, title, year, poster_url, backdrop_url, overview, rating, status, monitored, quality_profile, shelf_slug, origin_country, genres, max_size_gb, root_folder, file_path, file_quality, file_size_bytes, release_date, added_at, updated_at FROM library_items WHERE 1=1`
	args := []any{}
	if mediaType == "movie" || mediaType == "tv" {
		q += ` AND media_type = ?`
		args = append(args, mediaType)
	}
	if status != "" && status != "all" {
		q += ` AND status = ?`
		args = append(args, status)
	}
	if shelf != "" && shelf != "all" {
		q += ` AND shelf_slug = ?`
		args = append(args, shelf)
	}
	q += ` ORDER BY updated_at DESC LIMIT 500`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return []LibraryItem{}
	}
	defer rows.Close()
	out := []LibraryItem{}
	for rows.Next() {
		var it LibraryItem
		var mon int
		if rows.Scan(&it.ID, &it.MediaType, &it.TMDBID, &it.IMDbID, &it.Title, &it.Year, &it.PosterURL, &it.BackdropURL, &it.Overview, &it.Rating, &it.Status, &mon, &it.QualityProfile, &it.ShelfSlug, &it.OriginCountry, &it.Genres, &it.MaxSizeGB, &it.RootFolder, &it.FilePath, &it.FileQuality, &it.FileSizeBytes, &it.ReleaseDate, &it.AddedAt, &it.UpdatedAt) == nil {
			it.Monitored = mon == 1
			if it.ShelfSlug == "" {
				if it.MediaType == "tv" {
					it.ShelfSlug = "tv"
				} else {
					it.ShelfSlug = "movies"
				}
			}
			out = append(out, it)
		}
	}
	return out
}

func (s *Store) UpsertLibraryItem(it LibraryItem) (LibraryItem, error) {
	now := time.Now().UnixMilli()
	if it.MediaType != "tv" {
		it.MediaType = "movie"
	}
	if it.ShelfSlug == "" {
		matched := s.MatchShelf(it.MediaType, splitCSV(it.OriginCountry), "", splitCSV(it.Genres))
		it.ShelfSlug = matched.Slug
		if it.QualityProfile == "" {
			it.QualityProfile = matched.QualityProfile
		}
		if it.RootFolder == "" {
			it.RootFolder = matched.RootPath
		}
	}
	if it.QualityProfile == "" {
		it.QualityProfile = "balanced-1080p"
	}
	if it.Status == "" {
		it.Status = "wanted"
	}
	mon := 0
	if it.Monitored {
		mon = 1
	}
	_, err := s.DB.Exec(`
		INSERT INTO library_items (media_type, tmdb_id, imdb_id, title, year, poster_url, backdrop_url, overview, rating, status, monitored, quality_profile, shelf_slug, origin_country, genres, max_size_gb, root_folder, file_path, file_quality, file_size_bytes, release_date, added_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(media_type, tmdb_id) DO UPDATE SET
			title = COALESCE(NULLIF(excluded.title, ''), library_items.title),
			year = CASE WHEN excluded.year > 0 THEN excluded.year ELSE library_items.year END,
			poster_url = COALESCE(NULLIF(excluded.poster_url, ''), library_items.poster_url),
			overview = COALESCE(NULLIF(excluded.overview, ''), library_items.overview),
			rating = CASE WHEN excluded.rating > 0 THEN excluded.rating ELSE library_items.rating END,
			monitored = excluded.monitored,
			quality_profile = excluded.quality_profile,
			shelf_slug = COALESCE(NULLIF(excluded.shelf_slug, ''), library_items.shelf_slug),
			origin_country = COALESCE(NULLIF(excluded.origin_country, ''), library_items.origin_country),
			genres = COALESCE(NULLIF(excluded.genres, ''), library_items.genres),
			max_size_gb = CASE WHEN excluded.max_size_gb > 0 THEN excluded.max_size_gb ELSE library_items.max_size_gb END,
			root_folder = COALESCE(NULLIF(excluded.root_folder, ''), library_items.root_folder),
			status = CASE WHEN library_items.file_path != '' THEN 'available' ELSE excluded.status END,
			updated_at = excluded.updated_at
	`, it.MediaType, it.TMDBID, it.IMDbID, it.Title, it.Year, it.PosterURL, it.BackdropURL, it.Overview, it.Rating, it.Status, mon, it.QualityProfile, it.ShelfSlug, it.OriginCountry, it.Genres, it.MaxSizeGB, it.RootFolder, it.FilePath, it.FileQuality, it.FileSizeBytes, it.ReleaseDate, now, now)
	if err != nil {
		return it, err
	}
	var got LibraryItem
	var m int
	_ = s.DB.QueryRow(`SELECT id, media_type, tmdb_id, imdb_id, title, year, poster_url, backdrop_url, overview, rating, status, monitored, quality_profile, shelf_slug, origin_country, genres, max_size_gb, root_folder, file_path, file_quality, file_size_bytes, release_date, added_at, updated_at FROM library_items WHERE media_type=? AND tmdb_id=?`, it.MediaType, it.TMDBID).
		Scan(&got.ID, &got.MediaType, &got.TMDBID, &got.IMDbID, &got.Title, &got.Year, &got.PosterURL, &got.BackdropURL, &got.Overview, &got.Rating, &got.Status, &m, &got.QualityProfile, &got.ShelfSlug, &got.OriginCountry, &got.Genres, &got.MaxSizeGB, &got.RootFolder, &got.FilePath, &got.FileQuality, &got.FileSizeBytes, &got.ReleaseDate, &got.AddedAt, &got.UpdatedAt)
	got.Monitored = m == 1
	return got, nil
}

func (s *Store) DeleteLibraryItem(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM library_items WHERE id = ?`, id)
	return err
}

func (s *Store) ClearLibrary(shelfSlug string) (int64, error) {
	return s.ClearLibraryWithProgress(shelfSlug, nil)
}

func (s *Store) ClearLibraryWithProgress(shelfSlug string, onProgress func(done, total int)) (int64, error) {
	var total int
	if shelfSlug != "" && shelfSlug != "all" {
		_ = s.DB.QueryRow(`SELECT COUNT(*) FROM library_items WHERE shelf_slug = ?`, shelfSlug).Scan(&total)
	} else {
		_ = s.DB.QueryRow(`SELECT COUNT(*) FROM library_items`).Scan(&total)
	}
	if onProgress != nil {
		onProgress(0, total)
	}
	if total == 0 {
		return 0, nil
	}
	// Fast single shot for small libraries; chunked batches for large libraries so UI gets accurate progress & ETA.
	if total <= 60 {
		var res sql.Result
		var err error
		if shelfSlug != "" && shelfSlug != "all" {
			res, err = s.DB.Exec(`DELETE FROM library_items WHERE shelf_slug = ?`, shelfSlug)
		} else {
			res, err = s.DB.Exec(`DELETE FROM library_items`)
		}
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		if onProgress != nil {
			onProgress(int(n), total)
		}
		return n, nil
	}

	const batchSize = 50
	var deleted int64
	for {
		var res sql.Result
		var err error
		if shelfSlug != "" && shelfSlug != "all" {
			res, err = s.DB.Exec(`DELETE FROM library_items WHERE id IN (SELECT id FROM library_items WHERE shelf_slug = ? LIMIT ?)`, shelfSlug, batchSize)
		} else {
			res, err = s.DB.Exec(`DELETE FROM library_items WHERE id IN (SELECT id FROM library_items LIMIT ?)`, batchSize)
		}
		if err != nil {
			return deleted, err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			break
		}
		deleted += n
		if onProgress != nil {
			d := int(deleted)
			if d > total {
				d = total
			}
			onProgress(d, total)
		}
	}
	return deleted, nil
}

// BulkUpsertLibraryItems inserts/updates many library items in chunked SQLite transactions,
// making large Radarr/Sonarr imports dramatically faster while reporting exact per-batch progress.
func (s *Store) BulkUpsertLibraryItems(items []LibraryItem, onProgress func(done, total int, current string)) (int, error) {
	total := len(items)
	if total == 0 {
		return 0, nil
	}
	if onProgress != nil {
		onProgress(0, total, items[0].Title)
	}
	const batchSize = 25
	now := time.Now().UnixMilli()
	imported := 0
	const upsertSQL = `
		INSERT INTO library_items (media_type, tmdb_id, imdb_id, title, year, poster_url, backdrop_url, overview, rating, status, monitored, quality_profile, shelf_slug, origin_country, genres, max_size_gb, root_folder, file_path, file_quality, file_size_bytes, release_date, added_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(media_type, tmdb_id) DO UPDATE SET
			title = COALESCE(NULLIF(excluded.title, ''), library_items.title),
			year = CASE WHEN excluded.year > 0 THEN excluded.year ELSE library_items.year END,
			poster_url = COALESCE(NULLIF(excluded.poster_url, ''), library_items.poster_url),
			overview = COALESCE(NULLIF(excluded.overview, ''), library_items.overview),
			rating = CASE WHEN excluded.rating > 0 THEN excluded.rating ELSE library_items.rating END,
			monitored = excluded.monitored,
			quality_profile = excluded.quality_profile,
			shelf_slug = COALESCE(NULLIF(excluded.shelf_slug, ''), library_items.shelf_slug),
			origin_country = COALESCE(NULLIF(excluded.origin_country, ''), library_items.origin_country),
			genres = COALESCE(NULLIF(excluded.genres, ''), library_items.genres),
			max_size_gb = CASE WHEN excluded.max_size_gb > 0 THEN excluded.max_size_gb ELSE library_items.max_size_gb END,
			root_folder = COALESCE(NULLIF(excluded.root_folder, ''), library_items.root_folder),
			status = CASE WHEN library_items.file_path != '' THEN 'available' ELSE excluded.status END,
			updated_at = excluded.updated_at
	`
	for start := 0; start < total; start += batchSize {
		end := start + batchSize
		if end > total {
			end = total
		}
		tx, err := s.DB.Begin()
		if err != nil {
			return imported, err
		}
		stmt, err := tx.Prepare(upsertSQL)
		if err != nil {
			_ = tx.Rollback()
			return imported, err
		}
		lastTitle := ""
		for _, it := range items[start:end] {
			if it.MediaType != "tv" {
				it.MediaType = "movie"
			}
			if it.QualityProfile == "" {
				it.QualityProfile = "balanced-1080p"
			}
			if it.Status == "" {
				it.Status = "wanted"
			}
			mon := 0
			if it.Monitored {
				mon = 1
			}
			if _, err := stmt.Exec(
				it.MediaType, it.TMDBID, it.IMDbID, it.Title, it.Year, it.PosterURL, it.BackdropURL,
				it.Overview, it.Rating, it.Status, mon, it.QualityProfile, it.ShelfSlug, it.OriginCountry,
				it.Genres, it.MaxSizeGB, it.RootFolder, it.FilePath, it.FileQuality, it.FileSizeBytes,
				it.ReleaseDate, now, now,
			); err == nil {
				imported++
				lastTitle = it.Title
			}
		}
		_ = stmt.Close()
		if err := tx.Commit(); err != nil {
			return imported, err
		}
		if onProgress != nil {
			onProgress(end, total, lastTitle)
		}
	}
	return imported, nil
}

func (s *Store) ToggleMonitored(id int64, monitored bool) error {
	m := 0
	if monitored {
		m = 1
	}
	_, err := s.DB.Exec(`UPDATE library_items SET monitored = ?, updated_at = ? WHERE id = ?`, m, time.Now().UnixMilli(), id)
	return err
}

func (s *Store) ListQualityProfiles() []parser.ProfileWeights {
	rows, err := s.DB.Query(`SELECT config_json FROM quality_profiles ORDER BY slug ASC`)
	if err != nil {
		return parser.DefaultProfiles()
	}
	defer rows.Close()
	out := []parser.ProfileWeights{}
	for rows.Next() {
		var raw string
		if rows.Scan(&raw) == nil {
			var p parser.ProfileWeights
			if json.Unmarshal([]byte(raw), &p) == nil {
				out = append(out, p)
			}
		}
	}
	if len(out) == 0 {
		return parser.DefaultProfiles()
	}
	return out
}

func (s *Store) GetQualityProfile(slug string) parser.ProfileWeights {
	var raw string
	if err := s.DB.QueryRow(`SELECT config_json FROM quality_profiles WHERE slug = ?`, slug).Scan(&raw); err == nil {
		var p parser.ProfileWeights
		if json.Unmarshal([]byte(raw), &p) == nil {
			return p
		}
	}
	return parser.DefaultProfiles()[0]
}

func (s *Store) SaveQualityProfile(p parser.ProfileWeights) (parser.ProfileWeights, error) {
	p.Slug = slugifySimple(p.Slug)
	if p.Slug == "" {
		p.Slug = slugifySimple(p.Name)
	}
	if p.Slug == "" || strings.TrimSpace(p.Name) == "" {
		return p, fmt.Errorf("profile name and slug required")
	}
	if p.Resolution == nil {
		p.Resolution = map[string]int{"1080p": 800, "2160p": 350, "720p": 250, "480p": -300}
	}
	if p.Source == nil {
		p.Source = map[string]int{"WEB-DL": 500, "BluRay": 550, "REMUX": 300, "WEBRip": 300, "HDTV": 150, "CAM": -2000}
	}
	if p.Codec == nil {
		p.Codec = map[string]int{"HEVC": 160, "AV1": 140, "H264": 120}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return p, err
	}
	_, err = s.DB.Exec(`
		INSERT INTO quality_profiles (slug, name, description, config_json, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(slug) DO UPDATE SET name=excluded.name, description=excluded.description, config_json=excluded.config_json, updated_at=excluded.updated_at
	`, p.Slug, p.Name, p.Description, string(raw), time.Now().UnixMilli())
	return p, err
}

func (s *Store) DeleteQualityProfile(slug string) error {
	_, err := s.DB.Exec(`DELETE FROM quality_profiles WHERE slug = ?`, slug)
	return err
}

func (s *Store) GetReleaseRules(scope string) parser.ReleaseRules {
	if scope == "" {
		scope = "global"
	}
	var raw string
	if err := s.DB.QueryRow(`SELECT config_json FROM release_rules WHERE scope = ?`, scope).Scan(&raw); err == nil {
		var r parser.ReleaseRules
		if json.Unmarshal([]byte(raw), &r) == nil {
			if r.Scope == "" {
				r.Scope = scope
			}
			return r
		}
	}
	if scope != "global" {
		return s.GetReleaseRules("global")
	}
	return parser.DefaultRules()
}

func (s *Store) SaveReleaseRules(r parser.ReleaseRules) (parser.ReleaseRules, error) {
	if strings.TrimSpace(r.Scope) == "" {
		r.Scope = "global"
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return r, err
	}
	_, err = s.DB.Exec(`
		INSERT INTO release_rules (scope, config_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(scope) DO UPDATE SET config_json=excluded.config_json, updated_at=excluded.updated_at
	`, r.Scope, string(raw), time.Now().UnixMilli())
	return r, err
}

func (s *Store) ListShelves() []Shelf {
	rows, err := s.DB.Query(`SELECT id, slug, name, media_type, origin_countries, original_language, genres, root_path, quality_profile, download_category, priority, enabled FROM shelves ORDER BY priority ASC, id ASC`)
	if err != nil {
		return []Shelf{}
	}
	defer rows.Close()
	out := []Shelf{}
	for rows.Next() {
		var sh Shelf
		var en int
		if rows.Scan(&sh.ID, &sh.Slug, &sh.Name, &sh.MediaType, &sh.OriginCountries, &sh.OriginalLanguage, &sh.Genres, &sh.RootPath, &sh.QualityProfile, &sh.DownloadCategory, &sh.Priority, &en) == nil {
			sh.Enabled = en == 1
			out = append(out, sh)
		}
	}
	return out
}

func (s *Store) SaveShelf(sh Shelf) (Shelf, error) {
	sh.Slug = slugifySimple(sh.Slug)
	if sh.Slug == "" {
		sh.Slug = slugifySimple(sh.Name)
	}
	if sh.Slug == "" || strings.TrimSpace(sh.Name) == "" {
		return sh, fmt.Errorf("shelf name and slug required")
	}
	if sh.MediaType == "" {
		sh.MediaType = "all"
	}
	if sh.RootPath == "" {
		sh.RootPath = "/media/" + sh.Slug
	}
	if sh.QualityProfile == "" {
		sh.QualityProfile = "balanced-1080p"
	}
	if sh.DownloadCategory == "" {
		sh.DownloadCategory = "flickarr-" + sh.Slug
	}
	if sh.Priority == 0 {
		sh.Priority = 40
	}
	en := 1
	if !sh.Enabled && sh.ID > 0 {
		en = 0
	}
	_, err := s.DB.Exec(`
		INSERT INTO shelves (slug, name, media_type, origin_countries, original_language, genres, root_path, quality_profile, download_category, priority, enabled)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(slug) DO UPDATE SET
			name=excluded.name, media_type=excluded.media_type, origin_countries=excluded.origin_countries,
			original_language=excluded.original_language, genres=excluded.genres, root_path=excluded.root_path,
			quality_profile=excluded.quality_profile, download_category=excluded.download_category,
			priority=excluded.priority, enabled=excluded.enabled
	`, sh.Slug, sh.Name, sh.MediaType, strings.ToUpper(strings.TrimSpace(sh.OriginCountries)), strings.ToLower(strings.TrimSpace(sh.OriginalLanguage)), strings.TrimSpace(sh.Genres), sh.RootPath, sh.QualityProfile, sh.DownloadCategory, sh.Priority, en)
	if err != nil {
		return sh, err
	}
	for _, item := range s.ListShelves() {
		if item.Slug == sh.Slug {
			return item, nil
		}
	}
	return sh, nil
}

func (s *Store) DeleteShelf(slug string) error {
	_, err := s.DB.Exec(`DELETE FROM shelves WHERE slug = ?`, slug)
	return err
}

// MatchShelf picks the highest-priority enabled Shelf matching a title's type, country, language, and genres.
func (s *Store) MatchShelf(mediaType string, countries []string, origLang string, genres []string) Shelf {
	shelves := s.ListShelves()
	mt := strings.ToLower(strings.TrimSpace(mediaType))
	if mt != "tv" {
		mt = "movie"
	}
	cSet := map[string]bool{}
	for _, c := range countries {
		cSet[strings.ToUpper(strings.TrimSpace(c))] = true
	}
	gSet := map[string]bool{}
	for _, g := range genres {
		gSet[strings.ToLower(strings.TrimSpace(g))] = true
	}
	lang := strings.ToLower(strings.TrimSpace(origLang))

	for _, sh := range shelves {
		if !sh.Enabled {
			continue
		}
		if sh.MediaType != "all" && sh.MediaType != mt {
			continue
		}
		wantCountries := splitCSV(sh.OriginCountries)
		wantLang := strings.ToLower(strings.TrimSpace(sh.OriginalLanguage))
		wantGenres := splitCSV(sh.Genres)

		// Specific country/language match
		if len(wantCountries) > 0 || wantLang != "" {
			countryOK := false
			for _, wc := range wantCountries {
				if cSet[strings.ToUpper(wc)] {
					countryOK = true
					break
				}
			}
			langOK := wantLang != "" && lang == wantLang
			if !countryOK && !langOK {
				continue
			}
		}
		if len(wantGenres) > 0 {
			genreOK := false
			for _, wg := range wantGenres {
				if gSet[strings.ToLower(wg)] {
					genreOK = true
					break
				}
			}
			if !genreOK {
				continue
			}
		}
		return sh
	}
	if mt == "tv" {
		return Shelf{Slug: "tv", Name: "TV Shows", MediaType: "tv", RootPath: "/media/tv", QualityProfile: "balanced-1080p", DownloadCategory: "flickarr-tv"}
	}
	return Shelf{Slug: "movies", Name: "Movies", MediaType: "movie", RootPath: "/media/movies", QualityProfile: "balanced-1080p", DownloadCategory: "flickarr-movies"}
}

func (s *Store) GetNamingSettings() NamingSettings {
	def := NamingSettings{
		MovieFolderTemplate:  "{Title} ({Year})",
		MovieFileTemplate:    "{Title} ({Year}) - {Quality} {Codec}",
		SeriesFolderTemplate: "{Series} ({Year})/Season {Season:02d}",
		EpisodeFileTemplate:  "{Series} - S{Season:02d}E{Episode:02d} - {Quality}",
		PreferHardlinks:      true,
		RssSyncMinutes:       15,
		ListSyncHours:        6,
	}
	var raw string
	if err := s.DB.QueryRow(`SELECT value_json FROM app_settings WHERE key = 'naming'`).Scan(&raw); err == nil {
		_ = json.Unmarshal([]byte(raw), &def)
	}
	return def
}

func (s *Store) SaveNamingSettings(n NamingSettings) (NamingSettings, error) {
	raw, err := json.Marshal(n)
	if err != nil {
		return n, err
	}
	_, err = s.DB.Exec(`
		INSERT INTO app_settings (key, value_json, updated_at) VALUES ('naming', ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at
	`, string(raw), time.Now().UnixMilli())
	return n, err
}

func (s *Store) GetSubtitleSettings() subtitles.Settings {
	def := subtitles.DefaultSettings()
	var raw string
	if err := s.DB.QueryRow(`SELECT value_json FROM app_settings WHERE key = 'subtitles'`).Scan(&raw); err == nil {
		_ = json.Unmarshal([]byte(raw), &def)
	}
	return def
}

func (s *Store) SaveSubtitleSettings(cfg subtitles.Settings) (subtitles.Settings, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return cfg, err
	}
	_, err = s.DB.Exec(`
		INSERT INTO app_settings (key, value_json, updated_at) VALUES ('subtitles', ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at
	`, string(raw), time.Now().UnixMilli())
	return cfg, err
}

func (s *Store) ListIndexers() []Indexer {
	rows, err := s.DB.Query(`SELECT id, name, protocol, url, api_key, enabled, priority, created_at FROM indexers ORDER BY priority ASC, id ASC`)
	if err != nil {
		return []Indexer{}
	}
	defer rows.Close()
	out := []Indexer{}
	for rows.Next() {
		var x Indexer
		var en int
		if rows.Scan(&x.ID, &x.Name, &x.Protocol, &x.URL, &x.APIKey, &en, &x.Priority, &x.CreatedAt) == nil {
			x.Enabled = en == 1
			out = append(out, x)
		}
	}
	return out
}

func (s *Store) AddIndexer(x Indexer) (Indexer, error) {
	if x.Protocol == "" {
		x.Protocol = "torznab"
	}
	if x.Priority == 0 {
		x.Priority = 25
	}
	x.CreatedAt = time.Now().UnixMilli()
	en := 1
	res, err := s.DB.Exec(`INSERT INTO indexers (name, protocol, url, api_key, enabled, priority, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		x.Name, x.Protocol, x.URL, x.APIKey, en, x.Priority, x.CreatedAt)
	if err != nil {
		return x, err
	}
	x.ID, _ = res.LastInsertId()
	x.Enabled = true
	return x, nil
}

func (s *Store) DeleteIndexer(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM indexers WHERE id = ?`, id)
	return err
}

func (s *Store) ListDownloadClients() []DownloadClient {
	rows, err := s.DB.Query(`SELECT id, name, kind, url, username, password, api_key, category, enabled, created_at FROM download_clients ORDER BY id ASC`)
	if err != nil {
		return []DownloadClient{}
	}
	defer rows.Close()
	out := []DownloadClient{}
	for rows.Next() {
		var c DownloadClient
		var en int
		if rows.Scan(&c.ID, &c.Name, &c.Kind, &c.URL, &c.Username, &c.Password, &c.APIKey, &c.Category, &en, &c.CreatedAt) == nil {
			c.Enabled = en == 1
			out = append(out, c)
		}
	}
	return out
}

func (s *Store) AddDownloadClient(c DownloadClient) (DownloadClient, error) {
	if c.Kind == "" {
		c.Kind = "qbittorrent"
	}
	if c.Category == "" {
		c.Category = "flickarr"
	}
	c.CreatedAt = time.Now().UnixMilli()
	res, err := s.DB.Exec(`INSERT INTO download_clients (name, kind, url, username, password, api_key, category, enabled, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?)`,
		c.Name, c.Kind, c.URL, c.Username, c.Password, c.APIKey, c.Category, c.CreatedAt)
	if err != nil {
		return c, err
	}
	c.ID, _ = res.LastInsertId()
	c.Enabled = true
	return c, nil
}

func (s *Store) DeleteDownloadClient(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM download_clients WHERE id = ?`, id)
	return err
}

func (s *Store) ListSubscriptions() []ListSubscription {
	rows, err := s.DB.Query(`SELECT id, name, provider, url, media_type, quality_profile, auto_monitor, enabled, last_synced_at, item_count FROM list_subscriptions ORDER BY id ASC`)
	if err != nil {
		return []ListSubscription{}
	}
	defer rows.Close()
	out := []ListSubscription{}
	for rows.Next() {
		var l ListSubscription
		var am, en int
		if rows.Scan(&l.ID, &l.Name, &l.Provider, &l.URL, &l.MediaType, &l.QualityProfile, &am, &en, &l.LastSyncedAt, &l.ItemCount) == nil {
			l.AutoMonitor = am == 1
			l.Enabled = en == 1
			out = append(out, l)
		}
	}
	return out
}

func (s *Store) AddSubscription(l ListSubscription) (ListSubscription, error) {
	if l.Provider == "" {
		l.Provider = "flickledger"
	}
	if l.MediaType == "" {
		l.MediaType = "auto"
	}
	if l.QualityProfile == "" {
		l.QualityProfile = "balanced-1080p"
	}
	res, err := s.DB.Exec(`INSERT INTO list_subscriptions (name, provider, url, media_type, quality_profile, auto_monitor, enabled) VALUES (?, ?, ?, ?, ?, 1, 1)`,
		l.Name, l.Provider, l.URL, l.MediaType, l.QualityProfile)
	if err != nil {
		return l, err
	}
	l.ID, _ = res.LastInsertId()
	l.AutoMonitor = true
	l.Enabled = true
	return l, nil
}

func (s *Store) MarkSubscriptionSynced(id int64, count int) {
	_, _ = s.DB.Exec(`UPDATE list_subscriptions SET last_synced_at = ?, item_count = ?, enabled = 1 WHERE id = ?`, time.Now().UnixMilli(), count, id)
}

func (s *Store) DeleteSubscription(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM list_subscriptions WHERE id = ?`, id)
	return err
}

func (s *Store) ListRequests() []MediaRequest {
	rows, err := s.DB.Query(`SELECT id, media_type, tmdb_id, title, year, poster_url, requested_by, quality_profile, shelf_slug, status, created_at FROM requests ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		return []MediaRequest{}
	}
	defer rows.Close()
	out := []MediaRequest{}
	for rows.Next() {
		var r MediaRequest
		if rows.Scan(&r.ID, &r.MediaType, &r.TMDBID, &r.Title, &r.Year, &r.PosterURL, &r.RequestedBy, &r.QualityProfile, &r.ShelfSlug, &r.Status, &r.CreatedAt) == nil {
			out = append(out, r)
		}
	}
	return out
}

func (s *Store) AddRequest(r MediaRequest) (MediaRequest, error) {
	if r.RequestedBy == "" {
		r.RequestedBy = "member"
	}
	if r.QualityProfile == "" {
		r.QualityProfile = "balanced-1080p"
	}
	if r.Status == "" {
		r.Status = "pending"
	}
	r.CreatedAt = time.Now().UnixMilli()
	res, err := s.DB.Exec(`INSERT INTO requests (media_type, tmdb_id, title, year, poster_url, requested_by, quality_profile, shelf_slug, status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.MediaType, r.TMDBID, r.Title, r.Year, r.PosterURL, r.RequestedBy, r.QualityProfile, r.ShelfSlug, r.Status, r.CreatedAt)
	if err != nil {
		return r, err
	}
	r.ID, _ = res.LastInsertId()
	return r, nil
}

func (s *Store) UpdateRequestStatus(id int64, status string) error {
	_, err := s.DB.Exec(`UPDATE requests SET status = ? WHERE id = ?`, status, id)
	return err
}

func (s *Store) ListRootFolders() []RootFolder {
	rows, err := s.DB.Query(`SELECT id, media_type, path, hardlink FROM root_folders ORDER BY id ASC`)
	if err != nil {
		return []RootFolder{}
	}
	defer rows.Close()
	out := []RootFolder{}
	for rows.Next() {
		var r RootFolder
		var hl int
		if rows.Scan(&r.ID, &r.MediaType, &r.Path, &hl) == nil {
			r.Hardlink = hl == 1
			out = append(out, r)
		}
	}
	return out
}

func (s *Store) AddRootFolder(r RootFolder) (RootFolder, error) {
	if r.MediaType == "" {
		r.MediaType = "all"
	}
	hl := 1
	if !r.Hardlink {
		hl = 0
	}
	res, err := s.DB.Exec(`INSERT INTO root_folders (media_type, path, hardlink) VALUES (?, ?, ?)`, r.MediaType, r.Path, hl)
	if err != nil {
		return r, err
	}
	r.ID, _ = res.LastInsertId()
	return r, nil
}

func (s *Store) DeleteRootFolder(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM root_folders WHERE id = ?`, id)
	return err
}

func (s *Store) ListMediaServers() []MediaServer {
	rows, err := s.DB.Query(`SELECT id, name, kind, url, api_key, enabled FROM media_servers ORDER BY id ASC`)
	if err != nil {
		return []MediaServer{}
	}
	defer rows.Close()
	out := []MediaServer{}
	for rows.Next() {
		var m MediaServer
		var en int
		if rows.Scan(&m.ID, &m.Name, &m.Kind, &m.URL, &m.APIKey, &en) == nil {
			m.Enabled = en == 1
			out = append(out, m)
		}
	}
	return out
}

func (s *Store) AddMediaServer(m MediaServer) (MediaServer, error) {
	if m.Kind == "" {
		m.Kind = "jellyfin"
	}
	res, err := s.DB.Exec(`INSERT INTO media_servers (name, kind, url, api_key, enabled) VALUES (?, ?, ?, ?, 1)`, m.Name, m.Kind, m.URL, m.APIKey)
	if err != nil {
		return m, err
	}
	m.ID, _ = res.LastInsertId()
	m.Enabled = true
	return m, nil
}

func (s *Store) DeleteMediaServer(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM media_servers WHERE id = ?`, id)
	return err
}

func (s *Store) Stats() map[string]int {
	get := func(q string) int {
		var n int
		_ = s.DB.QueryRow(q).Scan(&n)
		return n
	}
	return map[string]int{
		"movies":          get(`SELECT COUNT(*) FROM library_items WHERE media_type='movie'`),
		"tv":              get(`SELECT COUNT(*) FROM library_items WHERE media_type='tv'`),
		"available":       get(`SELECT COUNT(*) FROM library_items WHERE status='available'`),
		"wanted":          get(`SELECT COUNT(*) FROM library_items WHERE status='wanted' AND monitored=1`),
		"pendingRequests": get(`SELECT COUNT(*) FROM requests WHERE status='pending'`),
		"indexers":        get(`SELECT COUNT(*) FROM indexers WHERE enabled=1`),
		"clients":         get(`SELECT COUNT(*) FROM download_clients WHERE enabled=1`),
		"lists":           get(`SELECT COUNT(*) FROM list_subscriptions WHERE enabled=1`),
		"shelves":         get(`SELECT COUNT(*) FROM shelves WHERE enabled=1`),
	}
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func slugifySimple(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteRune('-')
			prevDash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}
