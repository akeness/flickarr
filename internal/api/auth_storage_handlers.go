package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/akeness/flickarr/internal/auth"
	"github.com/akeness/flickarr/internal/db"
	"github.com/akeness/flickarr/internal/events"
	"github.com/akeness/flickarr/internal/storage"
)

const sessionCookieName = "flickarr_session"

type ctxKeyUser struct{}

func currentUser(r *http.Request) *auth.User {
	if u, ok := r.Context().Value(ctxKeyUser{}).(*auth.User); ok {
		return u
	}
	return nil
}

func (s *Server) resolveRequestUser(r *http.Request) *auth.User {
	if s.Cfg.DisableAuth {
		return &auth.User{
			ID:          1,
			Username:    "demo",
			DisplayName: "Demo Admin",
			Role:        "admin",
			AutoApprove: true,
		}
	}
	// 1. Session cookie
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		if u := s.Store.GetSessionUser(c.Value); u != nil {
			return u
		}
	}
	// 2. X-Api-Key header or ?apikey= query param (for scripts / automation)
	cfg := s.Store.GetAuthSettings()
	if apiKey := strings.TrimSpace(r.Header.Get("X-Api-Key")); apiKey != "" && cfg.APIKey != "" {
		if subtle.ConstantTimeCompare([]byte(apiKey), []byte(cfg.APIKey)) == 1 {
			if adm := s.Store.GetFirstAdmin(); adm != nil {
				return adm
			}
		}
	}
	// 3. Trusted reverse proxy / Cloudflare Access SSO header (only when explicitly enabled)
	if cfg.TrustProxyHeader && cfg.ProxyHeaderName != "" {
		if hdrVal := strings.TrimSpace(r.Header.Get(cfg.ProxyHeaderName)); hdrVal != "" {
			if existing := s.Store.GetUserByUsername(hdrVal); existing != nil {
				return existing
			}
			// Match prefix before @ for email headers like Cf-Access-Authenticated-User-Email
			if at := strings.Index(hdrVal, "@"); at > 0 {
				if existing := s.Store.GetUserByUsername(hdrVal[:at]); existing != nil {
					return existing
				}
			}
			if adm := s.Store.GetFirstAdmin(); adm != nil {
				cp := *adm
				cp.DisplayName = hdrVal
				return &cp
			}
		}
	}
	return nil
}

func isPublicAPIPath(p string) bool {
	return p == "/api/health" || p == "/api/auth/me" || p == "/api/auth/login" || p == "/api/auth/logout"
}

func isMemberAllowed(method, p string) bool {
	if p == "/api/auth/password" && method == "POST" {
		return true
	}
	if p == "/api/requests" && (method == "GET" || method == "POST") {
		return true
	}
	if method == "GET" {
		switch p {
		case "/api/events", "/api/dashboard", "/api/open-lists", "/api/discover", "/api/search",
			"/api/smart-search", "/api/shelves", "/api/shelves/match", "/api/profiles", "/api/library":
			return true
		}
	}
	return false
}

func (s *Server) withAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		u := s.resolveRequestUser(r)
		if u != nil {
			r = r.WithContext(context.WithValue(r.Context(), ctxKeyUser{}, u))
		}
		if isPublicAPIPath(p) {
			next.ServeHTTP(w, r)
			return
		}
		if u == nil {
			writeJSON(w, 401, map[string]any{"ok": false, "error": "authentication required"})
			return
		}
		if u.Role != "admin" && !isMemberAllowed(r.Method, p) {
			writeJSON(w, 403, map[string]any{"ok": false, "error": "admin access required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	isHTTPS := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS,
		MaxAge:   maxAge,
	})
}

// --- Auth & User Management Endpoints ---

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	writeJSON(w, 200, map[string]any{
		"ok":                    true,
		"authenticated":         u != nil,
		"authDisabled":          s.Cfg.DisableAuth,
		"defaultPasswordActive": !s.Cfg.DisableAuth && s.Store.HasDefaultAdminPassword(),
		"user":                  u,
		"version":               s.Cfg.Version,
	})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	u, err := s.Store.AuthenticateUser(body.Username, body.Password)
	if err != nil {
		writeJSON(w, 401, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	tok, err := s.Store.CreateSession(u.ID, r.UserAgent(), 30*24*time.Hour)
	if err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "error": "session creation failed"})
		return
	}
	setSessionCookie(w, r, tok, 30*24*3600)
	writeJSON(w, 200, map[string]any{"ok": true, "user": u})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		s.Store.DeleteSession(c.Value)
	}
	setSessionCookie(w, r, "", -1)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAuthPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	u := currentUser(r)
	if u == nil || s.Cfg.DisableAuth {
		writeJSON(w, 400, map[string]any{"error": "auth disabled on demo instance"})
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
		NewUsername     string `json:"newUsername"`
		DisplayName     string `json:"displayName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	if _, err := s.Store.AuthenticateUser(u.Username, body.CurrentPassword); err != nil {
		writeJSON(w, 401, map[string]any{"ok": false, "error": "current password is incorrect"})
		return
	}
	if strings.TrimSpace(body.NewPassword) != "" {
		if err := s.Store.UpdateUserPassword(u.ID, body.NewPassword); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	if strings.TrimSpace(body.NewUsername) != "" || strings.TrimSpace(body.DisplayName) != "" {
		un := strings.TrimSpace(body.NewUsername)
		if un == "" {
			un = u.Username
		}
		dn := strings.TrimSpace(body.DisplayName)
		if dn == "" {
			dn = u.DisplayName
		}
		if err := s.Store.UpdateUserProfile(u.ID, un, dn, u.Role, u.AutoApprove); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	s.Store.LogActivity("system", "Account Updated", "Updated credentials for "+u.Username)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAuthSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{
			"ok":           true,
			"authDisabled": s.Cfg.DisableAuth,
			"settings":     s.Store.GetAuthSettings(),
		})
	case "PUT", "POST":
		var body struct {
			TrustProxyHeader bool   `json:"trustProxyHeader"`
			ProxyHeaderName  string `json:"proxyHeaderName"`
			RotateAPIKey     bool   `json:"rotateApiKey"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		cur := s.Store.GetAuthSettings()
		cur.TrustProxyHeader = body.TrustProxyHeader
		if strings.TrimSpace(body.ProxyHeaderName) != "" {
			cur.ProxyHeaderName = strings.TrimSpace(body.ProxyHeaderName)
		}
		if body.RotateAPIKey {
			cur.APIKey = auth.RandomToken(20)
		}
		saved, err := s.Store.SaveAuthSettings(cur)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "settings": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, 200, map[string]any{"ok": true, "users": s.Store.ListUsers()})
	case "POST":
		var body struct {
			Username    string `json:"username"`
			DisplayName string `json:"displayName"`
			Password    string `json:"password"`
			Role        string `json:"role"`
			AutoApprove bool   `json:"autoApprove"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		created, err := s.Store.CreateUser(body.Username, body.DisplayName, body.Password, body.Role, body.AutoApprove)
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		s.Store.LogActivity("system", "User Created", fmt.Sprintf("%s (%s)", created.Username, created.Role))
		writeJSON(w, 200, map[string]any{"ok": true, "user": created})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleUserItem(w http.ResponseWriter, r *http.Request) {
	idStr := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/users/"), "/")[0]
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]any{"error": "invalid user id"})
		return
	}
	switch r.Method {
	case "DELETE":
		if err := s.Store.DeleteUser(id); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		s.Store.LogActivity("system", "User Removed", fmt.Sprintf("Removed user #%d", id))
		writeJSON(w, 200, map[string]any{"ok": true})
	case "PATCH", "PUT":
		var body struct {
			Username    string `json:"username"`
			DisplayName string `json:"displayName"`
			Role        string `json:"role"`
			AutoApprove bool   `json:"autoApprove"`
			NewPassword string `json:"newPassword"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		if body.Username != "" {
			if err := s.Store.UpdateUserProfile(id, body.Username, body.DisplayName, body.Role, body.AutoApprove); err != nil {
				writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
		if strings.TrimSpace(body.NewPassword) != "" {
			if err := s.Store.UpdateUserPassword(id, body.NewPassword); err != nil {
				writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

// --- First-Class Storage Targets (Local, Mount, R2, B2, S3, WebDAV, SFTP, rclone.conf, .strm Offload) ---

func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		items := storage.EnrichDiskUsage(s.Store.ListStorageTargets(false))
		writeJSON(w, 200, map[string]any{"ok": true, "items": items})
	case "POST", "PUT":
		var body db.StorageTarget
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]any{"error": "invalid json"})
			return
		}
		if body.Provider == "r2" || body.Provider == "b2" || body.Provider == "s3" {
			body.Endpoint = storage.ResolveS3Endpoint(body.Provider, body.Endpoint, body.AccountID, body.Region)
			body.Region = storage.ResolveS3Region(body.Provider, body.Region)
		}
		saved, err := s.Store.SaveStorageTarget(body)
		if err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		s.Store.LogActivity("system", "Storage Saved: "+saved.Name, strings.ToUpper(saved.Provider)+" · "+saved.Mode)
		s.Bus.Publish("storage_updated", "Saved storage "+saved.Name, saved)
		writeJSON(w, 200, map[string]any{"ok": true, "item": saved})
	default:
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleStorageItem(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/storage/"), "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, map[string]any{"error": "invalid storage id"})
		return
	}
	if len(parts) > 1 && parts[1] == "test" && r.Method == "POST" {
		t, err := s.Store.GetStorageTarget(id, true)
		if err != nil {
			writeJSON(w, 404, map[string]any{"ok": false, "error": "storage target not found"})
			return
		}
		res := storage.TestTarget(t)
		writeJSON(w, 200, map[string]any{"ok": res.OK, "result": res})
		return
	}
	if r.Method == "DELETE" {
		_ = s.Store.DeleteStorageTarget(id)
		s.Bus.Publish("storage_updated", "Removed storage target", map[string]any{"id": id})
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	writeJSON(w, 405, map[string]any{"error": "method not allowed"})
}

func (s *Server) handleStorageTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var body db.StorageTarget
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	// If editing an existing target and secret left blank, pull stored secret server-side
	if body.ID > 0 {
		if existing, err := s.Store.GetStorageTarget(body.ID, true); err == nil {
			if body.SecretKey == "" {
				body.SecretKey = existing.SecretKey
			}
			if body.Password == "" {
				body.Password = existing.Password
			}
		}
	}
	res := storage.TestTarget(body)
	writeJSON(w, 200, map[string]any{"ok": res.OK, "result": res})
}

func (s *Server) handleStorageCreateBucket(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var body db.StorageTarget
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	ep := storage.ResolveS3Endpoint(body.Provider, body.Endpoint, body.AccountID, body.Region)
	reg := storage.ResolveS3Region(body.Provider, body.Region)
	if err := storage.CreateBucket(ep, reg, body.AccessKey, body.SecretKey, body.Bucket); err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "bucket": strings.ToLower(strings.TrimSpace(body.Bucket))})
}

func (s *Server) handleStorageBrowse(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.DisableAutoDetect {
		writeJSON(w, 403, map[string]any{"ok": false, "error": "server filesystem browsing disabled on public demo"})
		return
	}
	dir := r.URL.Query().Get("path")
	entries, clean, err := storage.BrowseDir(dir)
	if err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	free, total := storage.DiskUsage(clean)
	writeJSON(w, 200, map[string]any{
		"ok":         true,
		"path":       clean,
		"entries":    entries,
		"freeBytes":  free,
		"totalBytes": total,
	})
}

func (s *Server) handleStorageDetect(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	if s.Cfg.DisableAutoDetect {
		writeJSON(w, 200, map[string]any{"ok": true, "disabled": true, "mounts": []any{}, "rcloneRemotes": []any{}})
		return
	}
	res := storage.DetectLocalStorage()
	writeJSON(w, 200, map[string]any{"ok": true, "mounts": res.Mounts, "rcloneRemotes": res.RcloneRemotes})
}

func (s *Server) handleStorageImportRclone(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	if s.Cfg.DisableAutoDetect {
		writeJSON(w, 403, map[string]any{"ok": false, "error": "rclone import disabled on public demo"})
		return
	}
	var body struct {
		RemoteName   string `json:"remoteName"`
		Bucket       string `json:"bucket"`
		PublicURL    string `json:"publicUrl"`
		LocalStrmDir string `json:"localStrmDir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	target, err := storage.ImportRcloneRemote(body.RemoteName, body.Bucket, body.PublicURL, body.LocalStrmDir)
	if err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	saved, err := s.Store.SaveStorageTarget(target)
	if err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.Store.LogActivity("system", "Imported rclone Remote", saved.Name)
	writeJSON(w, 200, map[string]any{"ok": true, "item": saved})
}

func (s *Server) handleStorageOffload(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		writeJSON(w, 405, map[string]any{"error": "method not allowed"})
		return
	}
	var body struct {
		TargetID    int64 `json:"targetId"`
		LibraryID   int64 `json:"libraryId"`
		DeleteLocal bool  `json:"deleteLocal"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid json"})
		return
	}
	target, err := s.Store.GetStorageTarget(body.TargetID, true)
	if err != nil {
		writeJSON(w, 404, map[string]any{"ok": false, "error": "storage target not found"})
		return
	}
	var item *db.LibraryItem
	for _, it := range s.Store.ListLibrary("", "", "") {
		if it.ID == body.LibraryID {
			cp := it
			item = &cp
			break
		}
	}
	if item == nil {
		writeJSON(w, 404, map[string]any{"ok": false, "error": "library item not found"})
		return
	}
	prog := events.NewProgressTracker(s.Bus, "offload", fmt.Sprintf("Uploading %s to %s", item.Title, target.Name))
	res, err := storage.OffloadToTarget(target, *item, body.DeleteLocal, func(sent, total int64) {
		sentMB := int(sent / (1024 * 1024))
		totalMB := int(total / (1024 * 1024))
		if totalMB < 1 {
			totalMB = 1
		}
		prog.Update(sentMB, totalMB, fmt.Sprintf("%d / %d MB → %s", sentMB, totalMB, target.Name))
	})
	if err != nil {
		prog.Finish(0, 0, err.Error())
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	prog.Finish(100, 100, "Uploaded to "+target.Name)
	s.Store.LogActivity("system", "Offloaded to Cloud: "+item.Title, fmt.Sprintf("%s → %s", target.Name, res.ObjectKey))
	writeJSON(w, 200, map[string]any{"ok": true, "result": res})
}
