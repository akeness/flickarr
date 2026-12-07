package api

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/akeness/flickarr/internal/config"
	"github.com/akeness/flickarr/internal/db"
	"github.com/akeness/flickarr/internal/downloader"
	"github.com/akeness/flickarr/internal/events"
	"github.com/akeness/flickarr/internal/indexer"
	"github.com/akeness/flickarr/internal/metadata"
	"github.com/akeness/flickarr/internal/parser"
	"github.com/akeness/flickarr/internal/scanner"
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
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("/api/health", s.handleHealth)
	s.mux.HandleFunc("/api/events", s.handleSSE)
	s.mux.HandleFunc("/api/dashboard", s.handleDashboard)

	// Discover & Metadata (powered natively by FlickLedger Open API + optional TMDB)
	s.mux.HandleFunc("/api/discover", s.handleDiscover)
	s.mux.HandleFunc("/api/search", s.handleSearch)

	// Unified Movies + TV Library
	s.mux.HandleFunc("/api/library", s.handleLibrary)
	s.mux.HandleFunc("/api/library/", s.handleLibraryItem)

	// Explainable Release Parser & Interactive Torznab Search + Grab
	s.mux.HandleFunc("/api/profiles", s.handleProfiles)
	s.mux.HandleFunc("/api/parse-test", s.handleParseTest)
	s.mux.HandleFunc("/api/releases/search", s.handleReleaseSearch)
	s.mux.HandleFunc("/api/releases/grab", s.handleReleaseGrab)

	// Live Queue & Disk Scanner
	s.mux.HandleFunc("/api/queue", s.handleQueue)
	s.mux.HandleFunc("/api/scan", s.handleScan)

	// Built-in Requests Portal
	s.mux.HandleFunc("/api/requests", s.handleRequests)
	s.mux.HandleFunc("/api/requests/", s.handleRequestAction)

	// Lists & Watch Orders Sync
	s.mux.HandleFunc("/api/lists", s.handleLists)
	s.mux.HandleFunc("/api/lists/", s.handleListAction)

	// Settings: Indexers, Download Clients, Root Folders, Media Servers
	s.mux.HandleFunc("/api/indexers", s.handleIndexers)
	s.mux.HandleFunc("/api/indexers/", s.handleIndexerItem)
	s.mux.HandleFunc("/api/clients", s.handleClients)
	s.mux.HandleFunc("/api/clients/", s.handleClientItem)
	s.mux.HandleFunc("/api/roots", s.handleRoots)
	s.mux.HandleFunc("/api/roots/", s.handleRootItem)
	s.mux.HandleFunc("/api/servers", s.handleServers)
	s.mux.HandleFunc("/api/servers/", s.handleServerItem)

	// Embedded React/Vite SPA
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
		"ok":             true,
		"service":        "flickarr",
		"version":        s.Cfg.Version,
		"flickLedgerUrl": s.Cfg.FlickLedgerURL,
		"tmdbConfigured": s.Cfg.TMDBApiKey != "",
		"stats":          s.Store.Stats(),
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
		"ok":             true,
		"version":        s.Cfg.Version,
		"flickLedgerUrl": s.Cfg.FlickLedgerURL,
		"stats":          s.Store.Stats(),
		"activity":       s.Store.ListActivity(20),
		"recentLibrary":  s.Store.ListLibrary("", ""),
		"queue":          downloader.FetchAllQueues(s.Store.ListDownloadClients()),
		"requests":       s.Store.ListRequests(),
	})
}

func (s *Server) handleDiscover(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.URL.Query().Get("list"))
	if slug == "" {
		slug = "trending-movies"
	}
	items, err := s.Meta.FetchFlickLedgerList(slug, 36)
	if err != nil {
		writeJSON(w, 502, map[string]any{"ok": false, "error": err.Error(), "items": []any{}})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "list": slug, "items": items})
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

func (s *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		mt := r.URL.Query().Get("type")
		st := r.URL.Query().Get("status")
		writeJSON(w, 200, map[string]any{"ok": true, "items": s.Store.ListLibrary(mt, st)})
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
		s.Store.LogActivity("library", saved.Title, fmt.Sprintf("Added %s (%s)", strings.ToUpper(saved.MediaType), saved.QualityProfile))
		s.Bus.Publish("library_updated", "Added "+saved.Title, saved)
		writeJSON(w, 200, map[string]any{"ok": true, "item": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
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

func (s *Server) handleProfiles(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "profiles": s.Store.ListQualityProfiles()})
}

func (s *Server) handleParseTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Release string  `json:"release"`
		Profile string  `json:"profile"`
		SizeGB  float64 `json:"sizeGb"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	prof := s.Store.GetQualityProfile(body.Profile)
	scored := parser.Score(body.Release, int64(body.SizeGB*1024*1024*1024), prof)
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
	results := indexer.SearchAll(idxs, q, mt, prof)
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
			chosen = &clients[i]
			break
		}
	}
	if chosen == nil {
		writeJSON(w, 400, map[string]any{"error": "No enabled download client configured. Add qBittorrent or SABnzbd in Settings."})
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
		added := 0
		for i, it := range items {
			if i >= 20 { // cap 20 per manual sync to keep initial sync crisp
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
				QualityProfile: target.QualityProfile,
				Status:         "wanted",
				Monitored:      target.AutoMonitor,
			})
			if err == nil {
				added++
			}
		}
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
				if err := indexer.TestIndexer(idx); err != nil {
					writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
					return
				}
				writeJSON(w, 200, map[string]any{"ok": true})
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
				if err := downloader.TestClient(c); err != nil {
					writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
					return
				}
				writeJSON(w, 200, map[string]any{"ok": true})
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
	id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/servers/"), 10, 64)
	if r.Method == "DELETE" && id > 0 {
		_ = s.Store.DeleteMediaServer(id)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	writeJSON(w, 405, map[string]any{"error": "method not allowed"})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
