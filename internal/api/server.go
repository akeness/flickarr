package api

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/akeness/flickarr/internal/config"
	"github.com/akeness/flickarr/internal/db"
	"github.com/akeness/flickarr/internal/detect"
	"github.com/akeness/flickarr/internal/downloader"
	"github.com/akeness/flickarr/internal/events"
	"github.com/akeness/flickarr/internal/indexer"
	"github.com/akeness/flickarr/internal/metadata"
	"github.com/akeness/flickarr/internal/migrate"
	"github.com/akeness/flickarr/internal/parser"
	"github.com/akeness/flickarr/internal/scanner"
	"github.com/akeness/flickarr/internal/storage"
	"github.com/akeness/flickarr/internal/subtitles"
	"github.com/akeness/flickarr/internal/updater"
	"github.com/akeness/flickarr/web"
)

type Server struct {
	Cfg   config.Config
	Store *db.Store
	Meta  *metadata.Client
	Bus   *events.Bus
	mux   *http.ServeMux
}

func NewServer(cfg config.Config, store *db.Store, meta *metadata.Client, bus *events.Bus) *Server {
	s := &Server{
		Cfg:   cfg,
		Store: store,
		Meta:  meta,
		Bus:   bus,
		mux:   http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	s.withAuth(s.mux).ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("/api/health", s.handleHealth)
	s.mux.HandleFunc("/api/events", s.handleSSE)
	s.mux.HandleFunc("/api/dashboard", s.handleDashboard)

	// Built-In Auth, Family Accounts & Security
	s.mux.HandleFunc("/api/auth/me", s.handleAuthMe)
	s.mux.HandleFunc("/api/auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("/api/auth/logout", s.handleAuthLogout)
	s.mux.HandleFunc("/api/auth/password", s.handleAuthPassword)
	s.mux.HandleFunc("/api/settings/auth", s.handleAuthSettings)
	s.mux.HandleFunc("/api/users", s.handleUsers)
	s.mux.HandleFunc("/api/users/", s.handleUserItem)

	// First-Class Storage Targets (Local, Mount, Cloudflare R2, B2, S3, WebDAV, SFTP, .strm Offload)
	s.mux.HandleFunc("/api/storage", s.handleStorage)
	s.mux.HandleFunc("/api/storage/test", s.handleStorageTest)
	s.mux.HandleFunc("/api/storage/create-bucket", s.handleStorageCreateBucket)
	s.mux.HandleFunc("/api/storage/browse", s.handleStorageBrowse)
	s.mux.HandleFunc("/api/storage/detect", s.handleStorageDetect)
	s.mux.HandleFunc("/api/storage/import-rclone", s.handleStorageImportRclone)
	s.mux.HandleFunc("/api/storage/offload", s.handleStorageOffload)
	s.mux.HandleFunc("/api/storage/", s.handleStorageItem)

	// Discover, Open Lists & Smart Search (powered natively by FlickLedger Open API + optional TMDB)
	s.mux.HandleFunc("/api/open-lists", s.handleOpenLists)
	s.mux.HandleFunc("/api/discover", s.handleDiscover)
	s.mux.HandleFunc("/api/search", s.handleSearch)
	s.mux.HandleFunc("/api/smart-search", s.handleSmartSearch)

	// Unified Movies + TV + Anime Library & Shelves
	s.mux.HandleFunc("/api/library", s.handleLibrary)
	s.mux.HandleFunc("/api/library/clear", s.handleLibraryClear)
	s.mux.HandleFunc("/api/library/", s.handleLibraryItem)
	s.mux.HandleFunc("/api/shelves", s.handleShelves)
	s.mux.HandleFunc("/api/shelves/match", s.handleShelfMatch)
	s.mux.HandleFunc("/api/shelves/", s.handleShelfItem)

	// Built-In Subtitles Engine & Ad/Credit Cleaner
	s.mux.HandleFunc("/api/settings/subtitles", s.handleSubtitleSettings)
	s.mux.HandleFunc("/api/subtitles/clean", s.handleSubtitleClean)
	s.mux.HandleFunc("/api/subtitles/search", s.handleSubtitleSearch)
	s.mux.HandleFunc("/api/subtitles/download", s.handleSubtitleDownload)
	s.mux.HandleFunc("/api/subtitles/clean-library", s.handleSubtitleCleanLibrary)

	// Editable Quality Profiles, Release Rules & Explainable Parser/Scorer
	s.mux.HandleFunc("/api/profiles", s.handleProfiles)
	s.mux.HandleFunc("/api/profiles/", s.handleProfileItem)
	s.mux.HandleFunc("/api/rules", s.handleRules)
	s.mux.HandleFunc("/api/settings/naming", s.handleNaming)
	s.mux.HandleFunc("/api/parse-test", s.handleParseTest)
	s.mux.HandleFunc("/api/releases/search", s.handleReleaseSearch)
	s.mux.HandleFunc("/api/releases/grab", s.handleReleaseGrab)

	// Auto-Detect Local Services, In-App Updates/Rollback, DB Backups & Radarr/Sonarr Migration
	s.mux.HandleFunc("/api/system/detect", s.handleDetect)
	s.mux.HandleFunc("/api/system/updates", s.handleUpdates)
	s.mux.HandleFunc("/api/system/update", s.handleApplyUpdate)
	s.mux.HandleFunc("/api/system/backup", s.handleCreateBackup)
	s.mux.HandleFunc("/api/system/backups/", s.handleDownloadBackup)
	s.mux.HandleFunc("/api/migrate/arr", s.handleMigrateArr)

	// Live Queue & Disk Scanner
	s.mux.HandleFunc("/api/queue", s.handleQueue)
	s.mux.HandleFunc("/api/scan", s.handleScan)

	// Built-in Requests Portal
	s.mux.HandleFunc("/api/requests", s.handleRequests)
	s.mux.HandleFunc("/api/requests/", s.handleRequestAction)

	// Lists & Watch Orders Sync
	s.mux.HandleFunc("/api/lists", s.handleLists)
	s.mux.HandleFunc("/api/lists/", s.handleListAction)

	// Integrations: Indexers, Download Clients, Root Folders, Media Servers
	s.mux.HandleFunc("/api/indexers", s.handleIndexers)
	s.mux.HandleFunc("/api/indexers/", s.handleIndexerItem)
	s.mux.HandleFunc("/api/clients", s.handleClients)
	s.mux.HandleFunc("/api/clients/", s.handleClientItem)
	s.mux.HandleFunc("/api/roots", s.handleRoots)
	s.mux.HandleFunc("/api/roots/", s.handleRootItem)
	s.mux.HandleFunc("/api/servers", s.handleServers)
	s.mux.HandleFunc("/api/servers/", s.handleServerItem)

	// Embedded React/Vite SPA with full URL history fallback
	distFS, _ := fs.Sub(web.DistFS, "dist")
	fileServer := http.FileServer(http.FS(distFS))
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, 404, map[string]any{"error": "not found"})
			return
		}
		clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if clean != "" {
			if f, err := distFS.Open(clean); err == nil {
				_ = f.Close()
				if strings.HasPrefix(clean, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		indexBytes, err := fs.ReadFile(distFS, "index.html")
		if err != nil {
			http.Error(w, "Web UI not built", 503)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(indexBytes)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"ok":                true,
		"service":           "flickarr",
		"version":           s.Cfg.Version,
		"flickLedgerUrl":    s.Cfg.FlickLedgerURL,
		"tmdbConfigured":    s.Cfg.TMDBApiKey != "",
		"autoDetectEnabled": !s.Cfg.DisableAutoDetect,
		"stats":             s.Store.Stats(),
	})
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsub := s.Bus.Subscribe()
	defer unsub()

	_, _ = fmt.Fprintf(w, "data: {\"type\":\"connected\",\"ts\":%d}\n\n", time.Now().UnixMilli())
	flusher.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		case <-ticker.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"ok":                true,
		"version":           s.Cfg.Version,
		"flickLedgerUrl":    s.Cfg.FlickLedgerURL,
		"autoDetectEnabled": !s.Cfg.DisableAutoDetect,
		"stats":             s.Store.Stats(),
		"activity":          s.Store.ListActivity(20),
		"recentLibrary":     s.Store.ListLibrary("", "", ""),
		"queue":             downloader.FetchAllQueues(s.Store.ListDownloadClients()),
		"requests":          s.Store.ListRequests(),
		"shelves":           s.Store.ListShelves(),
		"storageTargets":    storage.EnrichDiskUsage(s.Store.ListStorageTargets(false)),
	})
}

func (s *Server) handleOpenLists(w http.ResponseWriter, r *http.Request) {
	lists, err := s.Meta.FetchOpenLists()
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error(), "lists": []any{}})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "lists": lists})
}

func (s *Server) handleDiscover(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	slug := strings.TrimSpace(q.Get("list"))
	mediaType := strings.TrimSpace(q.Get("type"))
	country := strings.TrimSpace(q.Get("country"))
	genre := strings.TrimSpace(q.Get("genre"))
	yearFrom := strings.TrimSpace(q.Get("yearFrom"))
	yearTo := strings.TrimSpace(q.Get("yearTo"))
	minRating := strings.TrimSpace(q.Get("minRating"))
	sortBy := strings.TrimSpace(q.Get("sort"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 150 {
		limit = 40
	}

	// Use faceted discovery when any facet is active or no curated list slug is chosen
	useFaceted := (mediaType != "" && mediaType != "all") || country != "" || genre != "" || yearFrom != "" || yearTo != "" || minRating != "" || sortBy != "" || slug == "faceted"
	if useFaceted && (slug == "" || slug == "faceted") {
		items, err := s.Meta.DiscoverFaceted(metadata.DiscoverParams{
			Type:      mediaType,
			Country:   country,
			Genre:     genre,
			YearFrom:  yearFrom,
			YearTo:    yearTo,
			MinRating: minRating,
			Sort:      sortBy,
			Limit:     limit,
		})
		if err != nil {
			writeJSON(w, 502, map[string]any{"ok": false, "error": err.Error(), "items": []any{}})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "mode": "faceted", "items": items})
		return
	}

	if slug == "" {
		slug = "trending-movies"
	}
	items, err := s.Meta.FetchFlickLedgerList(slug, limit)
	if err != nil {
		writeJSON(w, 502, map[string]any{"ok": false, "error": err.Error(), "items": []any{}})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "mode": "list", "list": slug, "items": items})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, err := s.Meta.Search(q)
	if err != nil {
		writeJSON(w, 502, map[string]any{"ok": false, "error": err.Error(), "items": []any{}})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "query": q, "items": items})
}

func (s *Server) handleSmartSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, 200, map[string]any{"ok": true, "library": []any{}, "items": []any{}})
		return
	}
	intent := metadata.ParseSmartQuery(q)

	// 1. Instant local Library matches
	lower := strings.ToLower(q)
	libHits := []db.LibraryItem{}
	for _, it := range s.Store.ListLibrary("", "", "") {
		if strings.Contains(strings.ToLower(it.Title), lower) ||
			(intent.IMDbID != "" && strings.EqualFold(it.IMDbID, intent.IMDbID)) ||
			(intent.TMDBID > 0 && it.TMDBID == intent.TMDBID) {
			libHits = append(libHits, it)
			if len(libHits) >= 8 {
				break
			}
		}
	}

	// 2. Upstream catalog search/discover/ID lookup
	var items []metadata.DiscoverItem
	var err error
	switch intent.Mode {
	case "imdb":
		items, err = s.Meta.LookupIMDb(intent.IMDbID)
	case "tmdb":
		items, err = s.Meta.LookupTMDB(intent.Filters.Type, intent.TMDBID)
	case "discover":
		items, err = s.Meta.DiscoverFaceted(intent.Filters)
	default:
		term := q
		if intent.CleanTerm != "" {
			term = intent.CleanTerm
		}
		items, err = s.Meta.Search(term)
	}
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": true, "intent": intent, "library": libHits, "items": []any{}, "warning": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "intent": intent, "library": libHits, "items": items})
}

func (s *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		mt := r.URL.Query().Get("type")
		st := r.URL.Query().Get("status")
		sh := r.URL.Query().Get("shelf")
		writeJSON(w, 200, map[string]any{"ok": true, "items": s.Store.ListLibrary(mt, st, sh)})
	case "POST":
		var body db.LibraryItem
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		if body.TMDBID <= 0 || strings.TrimSpace(body.Title) == "" {
			writeJSON(w, 400, map[string]any{"error": "tmdbId and title required"})
			return
		}
		body.Monitored = true
		saved, err := s.Store.UpsertLibraryItem(body)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		s.Store.LogActivity("library", saved.Title, fmt.Sprintf("Added to %s shelf (%s)", saved.ShelfSlug, saved.QualityProfile))
		s.Bus.Publish("library_updated", "Added "+saved.Title, saved)
		writeJSON(w, 200, map[string]any{"ok": true, "item": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleLibraryClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var body struct {
		Shelf string `json:"shelf"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	scope := "all library items"
	if body.Shelf != "" && body.Shelf != "all" {
		scope = "shelf " + body.Shelf
	}
	prog := events.NewProgressTracker(s.Bus, "clear", "Clearing "+scope)
	removed, err := s.Store.ClearLibraryWithProgress(body.Shelf, func(done, total int) {
		prog.Update(done, total, fmt.Sprintf("Removed %d of %d titles", done, total))
	})
	if err != nil {
		prog.Finish(0, 0, err.Error())
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	prog.Finish(int(removed), int(removed), fmt.Sprintf("Cleared %d tracked titles", removed))
	s.Store.LogActivity("library", "Cleared "+scope, fmt.Sprintf("Removed %d tracked items from DB (disk files untouched)", removed))
	s.Bus.Publish("library_updated", "Cleared library", map[string]any{"removed": removed})
	writeJSON(w, 200, map[string]any{"ok": true, "removed": removed})
}

func (s *Server) handleSubtitleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "settings": s.Store.GetSubtitleSettings()})
	case "PUT", "POST":
		var body subtitles.Settings
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		saved, err := s.Store.SaveSubtitleSettings(body)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		s.Store.LogActivity("system", "Subtitles Settings Saved", fmt.Sprintf("Languages: %s · Auto-clean ads: %v", strings.Join(saved.Languages, ", "), saved.AutoCleanAds))
		writeJSON(w, 200, map[string]any{"ok": true, "settings": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleSubtitleClean(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var body struct {
		Text                 string   `json:"text"`
		RemoveAds            bool     `json:"removeAds"`
		StripHI              bool     `json:"stripHi"`
		NormalizeUTF8        bool     `json:"normalizeUtf8"`
		CustomBlockedPhrases []string `json:"customBlockedPhrases"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	res := subtitles.Clean(body.Text, subtitles.CleanOptions{
		RemoveAds:            body.RemoveAds,
		StripHI:              body.StripHI,
		NormalizeUTF8:        body.NormalizeUTF8,
		CustomBlockedPhrases: body.CustomBlockedPhrases,
	})
	writeJSON(w, 200, map[string]any{"ok": true, "result": res})
}

func (s *Server) handleSubtitleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var req subtitles.SearchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	cfg := s.Store.GetSubtitleSettings()
	configured := strings.TrimSpace(cfg.OpenSubtitlesAPIKey) != "" || strings.TrimSpace(cfg.SubDLAPIKey) != ""
	results, notes := subtitles.Search(cfg, req)
	writeJSON(w, 200, map[string]any{
		"ok":                 true,
		"providersReady":     configured,
		"results":            results,
		"notes":              notes,
	})
}

func (s *Server) handleSubtitleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var body struct {
		Candidate subtitles.Candidate `json:"candidate"`
		VideoPath string              `json:"videoPath"`
		Title     string              `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	cfg := s.Store.GetSubtitleSettings()
	savedPath, cleaned, err := subtitles.DownloadAndSave(cfg, body.Candidate, body.VideoPath)
	if err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	label := body.Title
	if label == "" {
		label = body.Candidate.ReleaseName
	}
	s.Store.LogActivity("subtitles", "Subtitle Saved: "+label, fmt.Sprintf("%s (%s) · removed %d ad/credit cues", strings.ToUpper(body.Candidate.Language), body.Candidate.Provider, cleaned.RemovedCues))
	writeJSON(w, 200, map[string]any{
		"ok":        true,
		"savedPath": savedPath,
		"cleaned":   cleaned,
	})
}

func (s *Server) handleSubtitleCleanLibrary(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	cfg := s.Store.GetSubtitleSettings()
	roots := []string{}
	for _, rf := range s.Store.ListRootFolders() {
		roots = append(roots, rf.Path)
	}
	prog := events.NewProgressTracker(s.Bus, "subtitles", "Cleaning library subtitles")
	prog.Update(0, 0, "Scanning root folders for .srt files...")
	rep := subtitles.BatchCleanRootsWithProgress(cfg, roots, func(done, total int, detail string) {
		prog.Update(done, total, detail)
	})
	prog.Finish(rep.FilesScanned, rep.FilesScanned, fmt.Sprintf("Cleaned %d of %d .srt files", rep.FilesCleaned, rep.FilesScanned))
	s.Store.LogActivity("subtitles", "Library Subtitles Cleaned", fmt.Sprintf("Scanned %d .srt files · cleaned %d (%d cues removed) · pruned %d", rep.FilesScanned, rep.FilesCleaned, rep.CuesRemoved, rep.FilesPruned))
	writeJSON(w, 200, map[string]any{"ok": true, "report": rep})
}

func (s *Server) handleLibraryItem(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimPrefix(r.URL.Path, "/api/library/")
	id, err := strconv.ParseInt(strings.Split(idStr, "/")[0], 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]any{"error": "invalid id"})
		return
	}
	switch r.Method {
	case "DELETE":
		_ = s.Store.DeleteLibraryItem(id)
		s.Bus.Publish("library_updated", "Removed library item", map[string]any{"id": id})
		writeJSON(w, 200, map[string]any{"ok": true})
	case "PATCH":
		var body struct {
			Monitored bool `json:"monitored"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		_ = s.Store.ToggleMonitored(id, body.Monitored)
		s.Bus.Publish("library_updated", "Updated monitoring", map[string]any{"id": id, "monitored": body.Monitored})
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleShelves(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "shelves": s.Store.ListShelves()})
	case "POST", "PUT":
		var body db.Shelf
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		saved, err := s.Store.SaveShelf(body)
		if err != nil {
			writeJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		s.Store.LogActivity("system", "Shelf Saved: "+saved.Name, fmt.Sprintf("Root %s · Profile %s", saved.RootPath, saved.QualityProfile))
		writeJSON(w, 200, map[string]any{"ok": true, "shelf": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleShelfItem(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimPrefix(r.URL.Path, "/api/shelves/")
	if r.Method == "DELETE" && slug != "" {
		_ = s.Store.DeleteShelf(slug)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	writeJSON(w, 405, map[string]any{"error": "method not allowed"})
}

func (s *Server) handleShelfMatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MediaType        string   `json:"mediaType"`
		OriginCountries  []string `json:"originCountries"`
		OriginalLanguage string   `json:"originalLanguage"`
		Genres           []string `json:"genres"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	matched := s.Store.MatchShelf(body.MediaType, body.OriginCountries, body.OriginalLanguage, body.Genres)
	writeJSON(w, 200, map[string]any{"ok": true, "shelf": matched})
}

func (s *Server) handleProfiles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "profiles": s.Store.ListQualityProfiles()})
	case "POST", "PUT":
		var body parser.ProfileWeights
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		saved, err := s.Store.SaveQualityProfile(body)
		if err != nil {
			writeJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		s.Store.LogActivity("system", "Quality Profile Saved: "+saved.Name, fmt.Sprintf("Max %.0f GB movie · Min score %d", saved.MaxSizeGB, saved.MinScore))
		writeJSON(w, 200, map[string]any{"ok": true, "profile": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleProfileItem(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimPrefix(r.URL.Path, "/api/profiles/")
	if r.Method == "DELETE" && slug != "" {
		_ = s.Store.DeleteQualityProfile(slug)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	writeJSON(w, 405, map[string]any{"error": "method not allowed"})
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	if scope == "" {
		scope = "global"
	}
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "rules": s.Store.GetReleaseRules(scope)})
	case "PUT", "POST":
		var body parser.ReleaseRules
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		if body.Scope == "" {
			body.Scope = scope
		}
		saved, err := s.Store.SaveReleaseRules(body)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		s.Store.LogActivity("system", "Release Rules Updated", fmt.Sprintf("Min %d seeders · %d blocked · %d preferred groups", saved.MinSeeders, len(saved.BlockedKeywords), len(saved.PreferredGroups)))
		writeJSON(w, 200, map[string]any{"ok": true, "rules": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleNaming(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "naming": s.Store.GetNamingSettings()})
	case "PUT", "POST":
		var body db.NamingSettings
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		saved, err := s.Store.SaveNamingSettings(body)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "naming": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleDetect(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	if s.Cfg.DisableAutoDetect {
		writeJSON(w, 200, map[string]any{
			"ok":       false,
			"disabled": true,
			"message":  "Local service auto-detection is disabled on this public demo instance (FLICKARR_DISABLE_AUTODETECT=true). On self-hosted installs, this scans localhost, Docker bridge, and LAN UDP for Jellyfin, Plex, Emby, qBittorrent, SABnzbd, Prowlarr, Jackett, Radarr, and Sonarr.",
			"services": []any{},
		})
		return
	}
	started := time.Now()
	found := detect.Scan()
	writeJSON(w, 200, map[string]any{
		"ok":       true,
		"tookMs":   time.Since(started).Milliseconds(),
		"services": found,
	})
}

func (s *Server) handleMigrateArr(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var body migrate.Request
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	if s.Cfg.DisableAutoDetect && strings.TrimSpace(body.APIKey) == "" {
		writeJSON(w, 400, map[string]any{"ok": false, "error": "apiKey is required on public demo instances"})
		return
	}
	label := "Importing " + strings.Title(strings.ToLower(body.Kind)) + " library"
	if body.DryRun {
		label = "Previewing " + strings.Title(strings.ToLower(body.Kind)) + " library"
	}
	prog := events.NewProgressTracker(s.Bus, "migrate", label)
	sum, err := migrate.RunArrMigrationWithProgress(s.Store, body, func(stage string, done, total int, detail string) {
		prog.SetLabel(stage)
		prog.Update(done, total, detail)
	})
	if err != nil {
		prog.Finish(0, 0, err.Error())
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if !body.DryRun {
		prog.Finish(sum.Imported, sum.TotalFound, fmt.Sprintf("Imported %d titles", sum.Imported))
		s.Store.LogActivity("system", fmt.Sprintf("Migrated from %s", strings.Title(sum.Kind)), fmt.Sprintf("Imported %d titles (%d available, %d wanted) & %d root folders", sum.Imported, sum.AvailableCount, sum.WantedCount, sum.RootsImported))
		s.Bus.Publish("library_updated", "Migrated "+sum.Kind, sum)
	} else {
		prog.Finish(sum.TotalFound, sum.TotalFound, fmt.Sprintf("Found %d titles", sum.TotalFound))
	}
	writeJSON(w, 200, map[string]any{"ok": true, "summary": sum})
}

func (s *Server) handleUpdates(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("refresh") == "1"
	st := updater.GetStatus(s.Cfg.Version, s.Cfg.DataDir, s.Cfg.DisableSelfUpdate, force)
	writeJSON(w, 200, map[string]any{"ok": true, "status": st})
}

func (s *Server) handleApplyUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	if s.Cfg.DisableSelfUpdate {
		writeJSON(w, 403, map[string]any{"ok": false, "error": "In-app updates are disabled on this instance (FLICKARR_DISABLE_SELFUPDATE=true)."})
		return
	}
	var body struct {
		Action  string `json:"action"`  // update | rollback
		Version string `json:"version"` // tag or version e.g. v0.2.2
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}

	var targetVer string
	var bak updater.BackupFile
	var err error
	if strings.EqualFold(body.Action, "rollback") {
		targetVer, bak, err = updater.Rollback(s.Store, s.Cfg.DataDir, s.Cfg.Version)
	} else {
		targetVer, bak, err = updater.ApplyVersion(s.Store, s.Cfg.DataDir, s.Cfg.Version, body.Version)
	}
	if err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.Store.LogActivity("system", fmt.Sprintf("Switched FlickArr to v%s", targetVer), fmt.Sprintf("DB backup: %s · restarting service", bak.Name))
	writeJSON(w, 200, map[string]any{
		"ok":         true,
		"restarting": true,
		"version":    targetVer,
		"backup":     bak,
	})
	// Cleanly exit shortly after response flushes so systemd restarts the swapped binary
	go func() {
		time.Sleep(600 * time.Millisecond)
		os.Exit(0)
	}()
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	bak, err := updater.CreateDBBackup(s.Store, s.Cfg.DataDir, s.Cfg.Version, "manual")
	if err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.Store.LogActivity("system", "Database Backup Created", bak.Name)
	writeJSON(w, 200, map[string]any{"ok": true, "backup": bak})
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/api/system/backups/"))
	if name == "" || !strings.HasSuffix(name, ".db") || strings.Contains(name, "..") {
		writeJSON(w, 400, map[string]any{"error": "invalid backup name"})
		return
	}
	full := filepath.Join(s.Cfg.DataDir, "backups", name)
	if _, err := os.Stat(full); err != nil {
		writeJSON(w, 404, map[string]any{"error": "backup not found"})
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, full)
}

func (s *Server) handleParseTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Release string  `json:"release"`
		Profile string  `json:"profile"`
		SizeGB  float64 `json:"sizeGb"`
		Seeders int     `json:"seeders"`
	}
	body.Seeders = -1
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	prof := s.Store.GetQualityProfile(body.Profile)
	rules := s.Store.GetReleaseRules("global")
	scored := parser.ScoreWithRules(body.Release, int64(body.SizeGB*1024*1024*1024), body.Seeders, prof, rules)
	writeJSON(w, 200, map[string]any{"ok": true, "result": scored})
}

func (s *Server) handleReleaseSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	mt := strings.TrimSpace(r.URL.Query().Get("type"))
	profSlug := strings.TrimSpace(r.URL.Query().Get("profile"))
	if q == "" {
		writeJSON(w, 400, map[string]any{"error": "query q required"})
		return
	}
	idxs := s.Store.ListIndexers()
	prof := s.Store.GetQualityProfile(profSlug)
	rules := s.Store.GetReleaseRules("global")
	results := indexer.SearchAll(idxs, q, mt, prof, rules)
	writeJSON(w, 200, map[string]any{
		"ok":           true,
		"indexerCount": len(idxs),
		"profile":      prof.Name,
		"results":      results,
	})
}

func (s *Server) handleReleaseGrab(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var body struct {
		Title       string `json:"title"`
		DownloadURL string `json:"downloadUrl"`
		ClientID    int64  `json:"clientId"`
		Category    string `json:"category"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.DownloadURL == "" {
		writeJSON(w, 400, map[string]any{"error": "downloadUrl required"})
		return
	}
	clients := s.Store.ListDownloadClients()
	var chosen *db.DownloadClient
	for i := range clients {
		if !clients[i].Enabled {
			continue
		}
		if body.ClientID == 0 || clients[i].ID == body.ClientID {
			cp := clients[i]
			if strings.TrimSpace(body.Category) != "" {
				cp.Category = strings.TrimSpace(body.Category)
			}
			chosen = &cp
			break
		}
	}
	if chosen == nil {
		writeJSON(w, 400, map[string]any{"error": "No enabled download client configured. Add qBittorrent or SABnzbd in Settings -> Integrations."})
		return
	}
	if err := downloader.Grab(*chosen, body.DownloadURL); err != nil {
		writeJSON(w, 502, map[string]any{"error": err.Error()})
		return
	}
	s.Store.LogActivity("grab", body.Title, "Sent to "+chosen.Name)
	s.Bus.Publish("grab", "Grabbed "+body.Title, map[string]any{"title": body.Title, "client": chosen.Name})
	writeJSON(w, 200, map[string]any{"ok": true, "client": chosen.Name})
}

func (s *Server) handleQueue(w http.ResponseWriter, r *http.Request) {
	items := downloader.FetchAllQueues(s.Store.ListDownloadClients())
	writeJSON(w, 200, map[string]any{"ok": true, "items": items})
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	roots := s.Store.ListRootFolders()
	totalFiles := 0
	for _, rf := range roots {
		files, err := scanner.ScanRoot(rf.Path)
		if err != nil {
			continue
		}
		totalFiles += len(files)
	}
	notified := scanner.NotifyMediaServers(s.Store.ListMediaServers())
	s.Store.LogActivity("scan", "Library Scan Completed", fmt.Sprintf("Scanned %d root folder(s), found %d video file(s), notified %d media server(s)", len(roots), totalFiles, notified))
	s.Bus.Publish("scan_done", "Library scan finished", map[string]any{"files": totalFiles, "serversNotified": notified})
	writeJSON(w, 200, map[string]any{"ok": true, "roots": len(roots), "files": totalFiles, "serversNotified": notified})
}

func (s *Server) handleRequests(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "items": s.Store.ListRequests()})
	case "POST":
		var body db.MediaRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		if u := currentUser(r); u != nil {
			if strings.TrimSpace(body.RequestedBy) == "" || body.RequestedBy == "local" {
				if u.DisplayName != "" {
					body.RequestedBy = u.DisplayName
				} else {
					body.RequestedBy = u.Username
				}
			}
			// Auto-approve requests from trusted family accounts with autoApprove enabled
			if u.AutoApprove && body.Status == "" {
				body.Status = "approved"
				_, _ = s.Store.UpsertLibraryItem(db.LibraryItem{
					MediaType:      body.MediaType,
					TMDBID:         body.TMDBID,
					Title:          body.Title,
					Year:           body.Year,
					PosterURL:      body.PosterURL,
					QualityProfile: body.QualityProfile,
					ShelfSlug:      body.ShelfSlug,
					Status:         "wanted",
					Monitored:      true,
				})
			}
		}
		saved, err := s.Store.AddRequest(body)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		s.Store.LogActivity("request", saved.Title, "Requested by "+saved.RequestedBy)
		s.Bus.Publish("request_created", "New request: "+saved.Title, saved)
		writeJSON(w, 200, map[string]any{"ok": true, "item": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleRequestAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/requests/"), "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 || r.Method != "POST" {
		writeJSON(w, 400, map[string]any{"error": "invalid request"})
		return
	}
	var body struct {
		Action string `json:"action"` // approve | decline
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Action == "approve" {
		for _, req := range s.Store.ListRequests() {
			if req.ID == id {
				_, _ = s.Store.UpsertLibraryItem(db.LibraryItem{
					MediaType:      req.MediaType,
					TMDBID:         req.TMDBID,
					Title:          req.Title,
					Year:           req.Year,
					PosterURL:      req.PosterURL,
					QualityProfile: req.QualityProfile,
					ShelfSlug:      req.ShelfSlug,
					Status:         "wanted",
					Monitored:      true,
				})
				_ = s.Store.UpdateRequestStatus(id, "approved")
				s.Store.LogActivity("request", req.Title, "Approved & added to monitored library")
				s.Bus.Publish("request_updated", "Approved "+req.Title, map[string]any{"id": id, "status": "approved"})
				break
			}
		}
	} else {
		_ = s.Store.UpdateRequestStatus(id, "declined")
		s.Bus.Publish("request_updated", "Declined request", map[string]any{"id": id, "status": "declined"})
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleLists(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "items": s.Store.ListSubscriptions()})
	case "POST":
		var body db.ListSubscription
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.URL == "" {
			writeJSON(w, 400, map[string]any{"error": "name and url required"})
			return
		}
		saved, err := s.Store.AddSubscription(body)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "item": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleListAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/lists/"), "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]any{"error": "invalid id"})
		return
	}
	if r.Method == "DELETE" {
		_ = s.Store.DeleteSubscription(id)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	if r.Method == "POST" && len(parts) > 1 && parts[1] == "sync" {
		var target *db.ListSubscription
		for _, sub := range s.Store.ListSubscriptions() {
			if sub.ID == id {
				cp := sub
				target = &cp
				break
			}
		}
		if target == nil {
			writeJSON(w, 404, map[string]any{"error": "subscription not found"})
			return
		}
		items, err := s.Meta.FetchListURL(target.URL, target.MediaType)
		if err != nil {
			writeJSON(w, 502, map[string]any{"error": err.Error()})
			return
		}
		limit := len(items)
		if limit > 25 {
			limit = 25
		}
		prog := events.NewProgressTracker(s.Bus, "list_sync", "Syncing "+target.Name)
		prog.Update(0, limit, "")
		added := 0
		for i, it := range items {
			if i >= limit {
				break
			}
			_, err := s.Store.UpsertLibraryItem(db.LibraryItem{
				MediaType:      it.MediaType,
				TMDBID:         it.TMDBID,
				IMDbID:         it.IMDbID,
				Title:          it.Title,
				Year:           it.Year,
				PosterURL:      it.PosterURL,
				Overview:       it.Overview,
				Rating:         it.Rating,
				ReleaseDate:    it.ReleaseDate,
				OriginCountry:  strings.Join(it.OriginCountries, ","),
				Genres:         strings.Join(it.Genres, ","),
				QualityProfile: target.QualityProfile,
				Status:         "wanted",
				Monitored:      target.AutoMonitor,
			})
			if err == nil {
				added++
			}
			prog.Update(i+1, limit, it.Title)
		}
		prog.Finish(limit, limit, fmt.Sprintf("Synced %d titles", added))
		s.Store.MarkSubscriptionSynced(target.ID, len(items))
		s.Store.LogActivity("list_sync", target.Name, fmt.Sprintf("Synced %d titles (%d added/updated)", len(items), added))
		s.Bus.Publish("list_synced", "Synced "+target.Name, map[string]any{"id": target.ID, "synced": added})
		writeJSON(w, 200, map[string]any{"ok": true, "fetched": len(items), "added": added})
		return
	}
	writeJSON(w, 405, map[string]any{"error": "method not allowed"})
}

func (s *Server) handleIndexers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "items": s.Store.ListIndexers()})
	case "POST":
		var body db.Indexer
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name == "" || body.URL == "" {
			writeJSON(w, 400, map[string]any{"error": "name and url required"})
			return
		}
		saved, err := s.Store.AddIndexer(body)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "item": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleIndexerItem(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/indexers/"), "/")
	id, _ := strconv.ParseInt(parts[0], 10, 64)
	if r.Method == "DELETE" && id > 0 {
		_ = s.Store.DeleteIndexer(id)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	if r.Method == "POST" && len(parts) > 1 && parts[1] == "test" {
		for _, idx := range s.Store.ListIndexers() {
			if idx.ID == id {
				t0 := time.Now()
				if err := indexer.TestIndexer(idx); err != nil {
					writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error(), "latencyMs": time.Since(t0).Milliseconds()})
					return
				}
				writeJSON(w, 200, map[string]any{"ok": true, "latencyMs": time.Since(t0).Milliseconds()})
				return
			}
		}
	}
	writeJSON(w, 404, map[string]any{"error": "not found"})
}

func (s *Server) handleClients(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "items": s.Store.ListDownloadClients()})
	case "POST":
		var body db.DownloadClient
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name == "" || body.URL == "" {
			writeJSON(w, 400, map[string]any{"error": "name and url required"})
			return
		}
		saved, err := s.Store.AddDownloadClient(body)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "item": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleClientItem(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/clients/"), "/")
	id, _ := strconv.ParseInt(parts[0], 10, 64)
	if r.Method == "DELETE" && id > 0 {
		_ = s.Store.DeleteDownloadClient(id)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	if r.Method == "POST" && len(parts) > 1 && parts[1] == "test" {
		for _, c := range s.Store.ListDownloadClients() {
			if c.ID == id {
				t0 := time.Now()
				if err := downloader.TestClient(c); err != nil {
					writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error(), "latencyMs": time.Since(t0).Milliseconds()})
					return
				}
				writeJSON(w, 200, map[string]any{"ok": true, "latencyMs": time.Since(t0).Milliseconds()})
				return
			}
		}
	}
	writeJSON(w, 404, map[string]any{"error": "not found"})
}

func (s *Server) handleRoots(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "items": s.Store.ListRootFolders()})
	case "POST":
		var body db.RootFolder
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Path == "" {
			writeJSON(w, 400, map[string]any{"error": "path required"})
			return
		}
		saved, err := s.Store.AddRootFolder(body)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "item": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleRootItem(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/roots/"), 10, 64)
	if r.Method == "DELETE" && id > 0 {
		_ = s.Store.DeleteRootFolder(id)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	writeJSON(w, 405, map[string]any{"error": "method not allowed"})
}

func (s *Server) handleServers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "items": s.Store.ListMediaServers()})
	case "POST":
		var body db.MediaServer
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name == "" || body.URL == "" {
			writeJSON(w, 400, map[string]any{"error": "name and url required"})
			return
		}
		saved, err := s.Store.AddMediaServer(body)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "item": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleServerItem(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/servers/"), "/")
	id, _ := strconv.ParseInt(parts[0], 10, 64)
	if r.Method == "DELETE" && id > 0 {
		_ = s.Store.DeleteMediaServer(id)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	if r.Method == "POST" && len(parts) > 1 && parts[1] == "test" {
		for _, srv := range s.Store.ListMediaServers() {
			if srv.ID == id {
				t0 := time.Now()
				if err := scanner.TestMediaServer(srv); err != nil {
					writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error(), "latencyMs": time.Since(t0).Milliseconds()})
					return
				}
				writeJSON(w, 200, map[string]any{"ok": true, "latencyMs": time.Since(t0).Milliseconds()})
				return
			}
		}
	}
	writeJSON(w, 404, map[string]any{"error": "not found"})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
