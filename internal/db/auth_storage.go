package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/akeness/flickarr/internal/auth"
)

// StorageTarget represents a first-class Local, Network Mount, or Cloud (R2/B2/S3/WebDAV/SFTP) media destination.
type StorageTarget struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	Provider     string `json:"provider"`               // local | mount | r2 | b2 | s3 | webdav | sftp
	Mode         string `json:"mode"`                   // direct | cloud_strm | cloud_mirror
	Path         string `json:"path,omitempty"`         // local path, mount path, or remote SFTP/WebDAV folder
	Endpoint     string `json:"endpoint,omitempty"`     // S3 / R2 / B2 / WebDAV URL or SFTP host:port
	Region       string `json:"region,omitempty"`       // auto | us-east-1 | etc.
	AccountID    string `json:"accountId,omitempty"`    // Cloudflare R2 Account ID
	Bucket       string `json:"bucket,omitempty"`       // S3 / R2 / B2 bucket name
	Prefix       string `json:"prefix,omitempty"`       // optional key prefix e.g. movies/
	AccessKey    string `json:"accessKey,omitempty"`    // S3 / R2 / B2 access key ID
	SecretKey    string `json:"secretKey,omitempty"`    // masked in public API responses
	Username     string `json:"username,omitempty"`     // WebDAV / SFTP username
	Password     string `json:"password,omitempty"`     // masked in public API responses
	PublicURL    string `json:"publicUrl,omitempty"`    // CDN/custom domain for .strm playback
	LocalStrmDir string `json:"localStrmDir,omitempty"` // local folder where .strm + .srt files live
	HasSecret    bool   `json:"hasSecret,omitempty"`    // indicates secretKey or password is saved
	IsDefault    bool   `json:"isDefault"`
	FreeBytes    int64  `json:"freeBytes,omitempty"`
	TotalBytes   int64  `json:"totalBytes,omitempty"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

func (s *Store) migrateAuthAndStorage() error {
	ddl := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		display_name TEXT NOT NULL DEFAULT '',
		password_hash TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'member',
		auto_approve INTEGER NOT NULL DEFAULT 0,
		must_change_password INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		last_login_at INTEGER NOT NULL DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS sessions (
		token TEXT PRIMARY KEY,
		user_id INTEGER NOT NULL,
		user_agent TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL,
		FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
	);
	CREATE INDEX IF NOT EXISTS idx_sessions_exp ON sessions(expires_at);

	CREATE TABLE IF NOT EXISTS storage_targets (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		slug TEXT NOT NULL UNIQUE,
		provider TEXT NOT NULL DEFAULT 'local',
		mode TEXT NOT NULL DEFAULT 'direct',
		path TEXT NOT NULL DEFAULT '',
		endpoint TEXT NOT NULL DEFAULT '',
		region TEXT NOT NULL DEFAULT '',
		account_id TEXT NOT NULL DEFAULT '',
		bucket TEXT NOT NULL DEFAULT '',
		prefix TEXT NOT NULL DEFAULT '',
		access_key TEXT NOT NULL DEFAULT '',
		secret_key TEXT NOT NULL DEFAULT '',
		username TEXT NOT NULL DEFAULT '',
		password TEXT NOT NULL DEFAULT '',
		public_url TEXT NOT NULL DEFAULT '',
		local_strm_dir TEXT NOT NULL DEFAULT '',
		is_default INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	`
	if _, err := s.DB.Exec(ddl); err != nil {
		return err
	}

	// Safe shelf upgrade columns to link Shelves -> Storage Targets
	_, _ = s.DB.Exec(`ALTER TABLE shelves ADD COLUMN storage_target_id INTEGER NOT NULL DEFAULT 0`)
	_, _ = s.DB.Exec(`ALTER TABLE shelves ADD COLUMN storage_subpath TEXT NOT NULL DEFAULT ''`)

	// Seed default admin account on fresh install (admin / flickarr, must_change_password=1)
	var userCnt int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&userCnt)
	if userCnt == 0 {
		if h, err := auth.HashPassword(auth.DefaultAdminPass); err == nil {
			now := time.Now().UnixMilli()
			_, _ = s.DB.Exec(`
				INSERT INTO users (username, display_name, password_hash, role, auto_approve, must_change_password, created_at)
				VALUES (?, ?, ?, 'admin', 1, 1, ?)
			`, auth.DefaultAdminUser, "Administrator", h, now)
		}
	}

	// Seed default auth settings (with generated API key) if missing
	var authRaw string
	if err := s.DB.QueryRow(`SELECT value_json FROM app_settings WHERE key = 'auth'`).Scan(&authRaw); err != nil {
		def := auth.DefaultAuthSettings()
		b, _ := json.Marshal(def)
		_, _ = s.DB.Exec(`INSERT OR IGNORE INTO app_settings (key, value_json, updated_at) VALUES ('auth', ?, ?)`, string(b), time.Now().UnixMilli())
	}

	// Auto-seed storage_targets from existing root_folders on upgrade so Storage is immediately populated
	var stCnt int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM storage_targets`).Scan(&stCnt)
	if stCnt == 0 {
		rfs := s.ListRootFolders()
		now := time.Now().UnixMilli()
		for i, rf := range rfs {
			slug := sanitizeSlug(fmt.Sprintf("local-%d-%s", i+1, rf.MediaType))
			name := fmt.Sprintf("Local Storage (%s)", rf.Path)
			isDef := 0
			if i == 0 {
				isDef = 1
			}
			_, _ = s.DB.Exec(`
				INSERT OR IGNORE INTO storage_targets (name, slug, provider, mode, path, is_default, created_at, updated_at)
				VALUES (?, ?, 'local', 'direct', ?, ?, ?, ?)
			`, name, slug, rf.Path, isDef, now, now)
		}
	}
	return nil
}

// --- Users & Sessions ---

func (s *Store) ListUsers() []auth.User {
	rows, err := s.DB.Query(`SELECT id, username, display_name, role, auto_approve, must_change_password, created_at, last_login_at FROM users ORDER BY CASE WHEN role='admin' THEN 0 ELSE 1 END, id ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []auth.User{}
	for rows.Next() {
		var u auth.User
		var aa, mc int
		if rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &aa, &mc, &u.CreatedAt, &u.LastLoginAt) == nil {
			u.AutoApprove = aa == 1
			u.MustChangePassword = mc == 1
			out = append(out, u)
		}
	}
	return out
}

func (s *Store) AuthenticateUser(username, password string) (*auth.User, error) {
	uname := strings.ToLower(strings.TrimSpace(username))
	var u auth.User
	var hash string
	var aa, mc int
	err := s.DB.QueryRow(`SELECT id, username, display_name, password_hash, role, auto_approve, must_change_password, created_at, last_login_at FROM users WHERE LOWER(username) = ?`, uname).
		Scan(&u.ID, &u.Username, &u.DisplayName, &hash, &u.Role, &aa, &mc, &u.CreatedAt, &u.LastLoginAt)
	if err != nil {
		return nil, fmt.Errorf("invalid username or password")
	}
	if !auth.VerifyPassword(hash, password) {
		return nil, fmt.Errorf("invalid username or password")
	}
	u.AutoApprove = aa == 1
	u.MustChangePassword = mc == 1
	now := time.Now().UnixMilli()
	_, _ = s.DB.Exec(`UPDATE users SET last_login_at = ? WHERE id = ?`, now, u.ID)
	u.LastLoginAt = now
	return &u, nil
}

func (s *Store) GetFirstAdmin() *auth.User {
	var u auth.User
	var aa, mc int
	err := s.DB.QueryRow(`SELECT id, username, display_name, role, auto_approve, must_change_password, created_at, last_login_at FROM users WHERE role = 'admin' ORDER BY id ASC LIMIT 1`).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &aa, &mc, &u.CreatedAt, &u.LastLoginAt)
	if err != nil {
		return nil
	}
	u.AutoApprove = aa == 1
	u.MustChangePassword = mc == 1
	return &u
}

func (s *Store) GetUserByUsername(username string) *auth.User {
	var u auth.User
	var aa, mc int
	err := s.DB.QueryRow(`SELECT id, username, display_name, role, auto_approve, must_change_password, created_at, last_login_at FROM users WHERE LOWER(username) = ?`, strings.ToLower(strings.TrimSpace(username))).
		Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &aa, &mc, &u.CreatedAt, &u.LastLoginAt)
	if err != nil {
		return nil
	}
	u.AutoApprove = aa == 1
	u.MustChangePassword = mc == 1
	return &u
}

func (s *Store) CreateUser(username, displayName, password, role string, autoApprove bool) (auth.User, error) {
	uname := strings.ToLower(strings.TrimSpace(username))
	if len(uname) < 2 {
		return auth.User{}, fmt.Errorf("username must be at least 2 characters")
	}
	if role != "admin" {
		role = "member"
	}
	if strings.TrimSpace(displayName) == "" {
		displayName = uname
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return auth.User{}, err
	}
	aa := 0
	if autoApprove || role == "admin" {
		aa = 1
	}
	now := time.Now().UnixMilli()
	res, err := s.DB.Exec(`
		INSERT INTO users (username, display_name, password_hash, role, auto_approve, must_change_password, created_at)
		VALUES (?, ?, ?, ?, ?, 0, ?)
	`, uname, strings.TrimSpace(displayName), hash, role, aa, now)
	if err != nil {
		return auth.User{}, fmt.Errorf("username already exists")
	}
	id, _ := res.LastInsertId()
	return auth.User{
		ID:          id,
		Username:    uname,
		DisplayName: strings.TrimSpace(displayName),
		Role:        role,
		AutoApprove: aa == 1,
		CreatedAt:   now,
	}, nil
}

func (s *Store) UpdateUserPassword(userID int64, newPassword string) error {
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE users SET password_hash = ?, must_change_password = 0 WHERE id = ?`, hash, userID)
	return err
}

func (s *Store) UpdateUserProfile(userID int64, username, displayName, role string, autoApprove bool) error {
	uname := strings.ToLower(strings.TrimSpace(username))
	if len(uname) < 2 {
		return fmt.Errorf("username must be at least 2 characters")
	}
	if role != "admin" {
		role = "member"
	}
	aa := 0
	if autoApprove {
		aa = 1
	}
	_, err := s.DB.Exec(`UPDATE users SET username = ?, display_name = ?, role = ?, auto_approve = ? WHERE id = ?`, uname, strings.TrimSpace(displayName), role, aa, userID)
	return err
}

func (s *Store) DeleteUser(userID int64) error {
	// Prevent deleting the last remaining admin
	var role string
	if err := s.DB.QueryRow(`SELECT role FROM users WHERE id = ?`, userID).Scan(&role); err != nil {
		return err
	}
	if role == "admin" {
		var admins int
		_ = s.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&admins)
		if admins <= 1 {
			return fmt.Errorf("cannot delete the last admin account")
		}
	}
	_, _ = s.DB.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
	_, err := s.DB.Exec(`DELETE FROM users WHERE id = ?`, userID)
	return err
}

func (s *Store) CreateSession(userID int64, ua string, ttl time.Duration) (string, error) {
	tok := auth.RandomToken(32)
	now := time.Now().UnixMilli()
	exp := time.Now().Add(ttl).UnixMilli()
	_, _ = s.DB.Exec(`DELETE FROM sessions WHERE expires_at < ?`, now)
	_, err := s.DB.Exec(`INSERT INTO sessions (token, user_id, user_agent, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`, tok, userID, ua, now, exp)
	return tok, err
}

func (s *Store) GetSessionUser(token string) *auth.User {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	var u auth.User
	var aa, mc int
	var exp int64
	err := s.DB.QueryRow(`
		SELECT u.id, u.username, u.display_name, u.role, u.auto_approve, u.must_change_password, u.created_at, u.last_login_at, s.expires_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token = ?
	`, token).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &aa, &mc, &u.CreatedAt, &u.LastLoginAt, &exp)
	if err != nil || exp < time.Now().UnixMilli() {
		return nil
	}
	u.AutoApprove = aa == 1
	u.MustChangePassword = mc == 1
	return &u
}

func (s *Store) DeleteSession(token string) {
	if token != "" {
		_, _ = s.DB.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	}
}

func (s *Store) HasDefaultAdminPassword() bool {
	var mc int
	err := s.DB.QueryRow(`SELECT must_change_password FROM users WHERE role = 'admin' ORDER BY id ASC LIMIT 1`).Scan(&mc)
	return err == nil && mc == 1
}

func (s *Store) GetAuthSettings() auth.AuthSettings {
	def := auth.DefaultAuthSettings()
	var raw string
	if err := s.DB.QueryRow(`SELECT value_json FROM app_settings WHERE key = 'auth'`).Scan(&raw); err != nil {
		return def
	}
	var got auth.AuthSettings
	if json.Unmarshal([]byte(raw), &got) != nil {
		return def
	}
	if got.ProxyHeaderName == "" {
		got.ProxyHeaderName = def.ProxyHeaderName
	}
	if got.APIKey == "" {
		got.APIKey = def.APIKey
	}
	return got
}

func (s *Store) SaveAuthSettings(cfg auth.AuthSettings) (auth.AuthSettings, error) {
	if strings.TrimSpace(cfg.ProxyHeaderName) == "" {
		cfg.ProxyHeaderName = "Cf-Access-Authenticated-User-Email"
	}
	if strings.TrimSpace(cfg.APIKey) == "" {
		cfg.APIKey = auth.RandomToken(20)
	}
	b, _ := json.Marshal(cfg)
	_, err := s.DB.Exec(`
		INSERT INTO app_settings (key, value_json, updated_at) VALUES ('auth', ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at
	`, string(b), time.Now().UnixMilli())
	return cfg, err
}

// --- Storage Targets ---

func sanitizeSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = fmt.Sprintf("storage-%d", time.Now().Unix()%100000)
	}
	return out
}

func (s *Store) ListStorageTargets(includeSecrets bool) []StorageTarget {
	rows, err := s.DB.Query(`
		SELECT id, name, slug, provider, mode, path, endpoint, region, account_id, bucket, prefix,
		       access_key, secret_key, username, password, public_url, local_strm_dir, is_default, created_at, updated_at
		FROM storage_targets ORDER BY is_default DESC, id ASC
	`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []StorageTarget{}
	for rows.Next() {
		var t StorageTarget
		var isDef int
		if rows.Scan(&t.ID, &t.Name, &t.Slug, &t.Provider, &t.Mode, &t.Path, &t.Endpoint, &t.Region,
			&t.AccountID, &t.Bucket, &t.Prefix, &t.AccessKey, &t.SecretKey, &t.Username, &t.Password,
			&t.PublicURL, &t.LocalStrmDir, &isDef, &t.CreatedAt, &t.UpdatedAt) == nil {
			t.IsDefault = isDef == 1
			t.HasSecret = t.SecretKey != "" || t.Password != ""
			if !includeSecrets {
				t.SecretKey = ""
				t.Password = ""
			}
			out = append(out, t)
		}
	}
	return out
}

func (s *Store) GetStorageTarget(id int64, includeSecrets bool) (StorageTarget, error) {
	var t StorageTarget
	var isDef int
	err := s.DB.QueryRow(`
		SELECT id, name, slug, provider, mode, path, endpoint, region, account_id, bucket, prefix,
		       access_key, secret_key, username, password, public_url, local_strm_dir, is_default, created_at, updated_at
		FROM storage_targets WHERE id = ?
	`, id).Scan(&t.ID, &t.Name, &t.Slug, &t.Provider, &t.Mode, &t.Path, &t.Endpoint, &t.Region,
		&t.AccountID, &t.Bucket, &t.Prefix, &t.AccessKey, &t.SecretKey, &t.Username, &t.Password,
		&t.PublicURL, &t.LocalStrmDir, &isDef, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	t.IsDefault = isDef == 1
	t.HasSecret = t.SecretKey != "" || t.Password != ""
	if !includeSecrets {
		t.SecretKey = ""
		t.Password = ""
	}
	return t, nil
}

func (s *Store) SaveStorageTarget(t StorageTarget) (StorageTarget, error) {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		return t, fmt.Errorf("storage target name is required")
	}
	t.Provider = strings.ToLower(strings.TrimSpace(t.Provider))
	if t.Provider == "" {
		t.Provider = "local"
	}
	if t.Mode == "" {
		if t.Provider == "local" || t.Provider == "mount" {
			t.Mode = "direct"
		} else {
			t.Mode = "cloud_strm"
		}
	}
	if t.Slug == "" {
		t.Slug = sanitizeSlug(t.Name)
	}
	now := time.Now().UnixMilli()
	isDef := 0
	if t.IsDefault {
		isDef = 1
		_, _ = s.DB.Exec(`UPDATE storage_targets SET is_default = 0`)
	}

	if t.ID > 0 {
		// Preserve existing secrets if left blank during edit
		if existing, err := s.GetStorageTarget(t.ID, true); err == nil {
			if t.SecretKey == "" {
				t.SecretKey = existing.SecretKey
			}
			if t.Password == "" {
				t.Password = existing.Password
			}
		}
		_, err := s.DB.Exec(`
			UPDATE storage_targets SET name=?, provider=?, mode=?, path=?, endpoint=?, region=?, account_id=?, bucket=?, prefix=?,
			access_key=?, secret_key=?, username=?, password=?, public_url=?, local_strm_dir=?, is_default=?, updated_at=?
			WHERE id=?
		`, t.Name, t.Provider, t.Mode, t.Path, t.Endpoint, t.Region, t.AccountID, t.Bucket, t.Prefix,
			t.AccessKey, t.SecretKey, t.Username, t.Password, t.PublicURL, t.LocalStrmDir, isDef, now, t.ID)
		if err != nil {
			return t, err
		}
		return s.GetStorageTarget(t.ID, false)
	}

	// Ensure unique slug on create
	var exists int
	if s.DB.QueryRow(`SELECT COUNT(*) FROM storage_targets WHERE slug = ?`, t.Slug).Scan(&exists) == nil && exists > 0 {
		t.Slug = fmt.Sprintf("%s-%d", t.Slug, now%10000)
	}

	var res sql.Result
	res, err := s.DB.Exec(`
		INSERT INTO storage_targets (name, slug, provider, mode, path, endpoint, region, account_id, bucket, prefix,
		access_key, secret_key, username, password, public_url, local_strm_dir, is_default, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, t.Name, t.Slug, t.Provider, t.Mode, t.Path, t.Endpoint, t.Region, t.AccountID, t.Bucket, t.Prefix,
		t.AccessKey, t.SecretKey, t.Username, t.Password, t.PublicURL, t.LocalStrmDir, isDef, now, now)
	if err != nil {
		return t, err
	}
	id, _ := res.LastInsertId()
	// Also keep legacy root_folders synced if local/mount so scanner & subtitle cleaner pick it up automatically!
	if (t.Provider == "local" || t.Provider == "mount") && strings.TrimSpace(t.Path) != "" {
		_, _ = s.AddRootFolder(RootFolder{MediaType: "all", Path: strings.TrimSpace(t.Path), Hardlink: t.Provider == "local"})
	}
	if t.Mode == "cloud_strm" && strings.TrimSpace(t.LocalStrmDir) != "" {
		_, _ = s.AddRootFolder(RootFolder{MediaType: "all", Path: strings.TrimSpace(t.LocalStrmDir), Hardlink: true})
	}
	return s.GetStorageTarget(id, false)
}

func (s *Store) DeleteStorageTarget(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM storage_targets WHERE id = ?`, id)
	return err
}
