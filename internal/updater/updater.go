package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/akeness/flickarr/internal/db"
)

const RepoSlug = "akeness/flickarr"

type ReleaseInfo struct {
	Tag          string `json:"tag"`
	Version      string `json:"version"`
	Name         string `json:"name"`
	PublishedAt  string `json:"publishedAt"`
	HTMLURL      string `json:"htmlUrl"`
	Notes        string `json:"notes,omitempty"`
	HasBinary    bool   `json:"hasBinary"`
	BinaryURL    string `json:"binaryUrl,omitempty"`
	ChecksumsURL string `json:"checksumsUrl,omitempty"`
	DockerImage  string `json:"dockerImage"`
}

type BackupFile struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
	CreatedAt int64  `json:"createdAt"`
}

type Status struct {
	CurrentVersion   string        `json:"currentVersion"`
	LatestVersion    string        `json:"latestVersion,omitempty"`
	UpdateAvailable  bool          `json:"updateAvailable"`
	InstallMode      string        `json:"installMode"` // native | docker
	Arch             string        `json:"arch"`
	CanSelfUpdate    bool          `json:"canSelfUpdate"`
	Disabled         bool          `json:"disabled"`
	DisableReason    string        `json:"disableReason,omitempty"`
	ExecutablePath   string        `json:"executablePath,omitempty"`
	HasRollback      bool          `json:"hasRollback"`
	RollbackVersion  string        `json:"rollbackVersion,omitempty"`
	Releases         []ReleaseInfo `json:"releases"`
	Backups          []BackupFile  `json:"backups"`
}

var (
	cacheMu  sync.RWMutex
	cacheExp time.Time
	cached   []ReleaseInfo
)

func IsDocker() bool {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	return false
}

func assetName() string {
	return fmt.Sprintf("flickarr-%s-%s", runtime.GOOS, runtime.GOARCH)
}

func exePath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}

func isDirWritable(dir string) bool {
	tmp := filepath.Join(dir, fmt.Sprintf(".flickarr-wtest-%d", time.Now().UnixNano()))
	f, err := os.Create(tmp)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(tmp)
	return true
}

func FetchReleases(force bool) ([]ReleaseInfo, error) {
	cacheMu.RLock()
	if !force && len(cached) > 0 && time.Now().Before(cacheExp) {
		out := cached
		cacheMu.RUnlock()
		return out, nil
	}
	cacheMu.RUnlock()

	hc := &http.Client{Timeout: 12 * time.Second}
	req, err := http.NewRequest("GET", fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=12", RepoSlug), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "FlickArr-Updater/0.2")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("GitHub releases API returned HTTP %d", resp.StatusCode)
	}

	var raw []struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		PublishedAt string `json:"published_at"`
		HTMLURL     string `json:"html_url"`
		Body        string `json:"body"`
		Draft       bool   `json:"draft"`
		Assets      []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	wantAsset := assetName()
	out := make([]ReleaseInfo, 0, len(raw))
	for _, r := range raw {
		if r.Draft || r.TagName == "" {
			continue
		}
		ver := strings.TrimPrefix(r.TagName, "v")
		info := ReleaseInfo{
			Tag:         r.TagName,
			Version:     ver,
			Name:        r.Name,
			PublishedAt: r.PublishedAt,
			HTMLURL:     r.HTMLURL,
			Notes:       strings.TrimSpace(r.Body),
			DockerImage: fmt.Sprintf("ghcr.io/%s:%s", RepoSlug, ver),
		}
		for _, a := range r.Assets {
			if a.Name == wantAsset {
				info.HasBinary = true
				info.BinaryURL = a.BrowserDownloadURL
			} else if a.Name == "SHA256SUMS" {
				info.ChecksumsURL = a.BrowserDownloadURL
			}
		}
		out = append(out, info)
	}

	cacheMu.Lock()
	cached = out
	cacheExp = time.Now().Add(10 * time.Minute)
	cacheMu.Unlock()
	return out, nil
}

func GetStatus(currentVersion, dataDir string, disabled bool, forceRefresh bool) Status {
	docker := IsDocker()
	mode := "native"
	if docker {
		mode = "docker"
	}
	exe := exePath()
	prevPath := exe + ".prev"
	hasRollback := false
	rollbackVer := ""
	if exe != "" {
		if _, err := os.Stat(prevPath); err == nil {
			hasRollback = true
			if b, err := os.ReadFile(exe + ".prev.version"); err == nil {
				rollbackVer = strings.TrimSpace(string(b))
			}
		}
	}

	canSelf := false
	reason := ""
	if disabled {
		reason = "In-app updates are disabled on this instance (FLICKARR_DISABLE_SELFUPDATE=true)."
	} else if docker {
		reason = "Running inside Docker — use the 1-click version-pin command below to update or roll back your container safely."
	} else if exe == "" || !isDirWritable(filepath.Dir(exe)) {
		reason = fmt.Sprintf("Binary directory %s is not writable by the current service user.", filepath.Dir(exe))
	} else {
		canSelf = true
	}

	releases, _ := FetchReleases(forceRefresh)
	latest := ""
	updAvail := false
	curClean := strings.TrimPrefix(strings.TrimSpace(currentVersion), "v")
	if len(releases) > 0 {
		latest = releases[0].Version
		if latest != "" && latest != curClean {
			updAvail = true
		}
	}

	return Status{
		CurrentVersion:  curClean,
		LatestVersion:   latest,
		UpdateAvailable: updAvail,
		InstallMode:     mode,
		Arch:            runtime.GOOS + "/" + runtime.GOARCH,
		CanSelfUpdate:   canSelf,
		Disabled:        disabled,
		DisableReason:   reason,
		ExecutablePath:  exe,
		HasRollback:     hasRollback,
		RollbackVersion: rollbackVer,
		Releases:        releases,
		Backups:         ListBackups(dataDir),
	}
}

func CreateDBBackup(store *db.Store, dataDir, version, label string) (BackupFile, error) {
	bdir := filepath.Join(dataDir, "backups")
	if err := os.MkdirAll(bdir, 0o755); err != nil {
		return BackupFile{}, err
	}
	ts := time.Now().UTC().Format("20060102-150405")
	ver := strings.TrimPrefix(version, "v")
	if label == "" {
		label = "manual"
	}
	name := fmt.Sprintf("flickarr-v%s-%s-%s.db", ver, label, ts)
	dst := filepath.Join(bdir, name)
	// SQLite online atomic backup using VACUUM INTO
	safeDst := strings.ReplaceAll(dst, "'", "''")
	if _, err := store.DB.Exec(fmt.Sprintf("VACUUM INTO '%s'", safeDst)); err != nil {
		return BackupFile{}, err
	}
	st, _ := os.Stat(dst)
	var sz int64
	if st != nil {
		sz = st.Size()
	}
	return BackupFile{Name: name, SizeBytes: sz, CreatedAt: time.Now().UnixMilli()}, nil
}

func ListBackups(dataDir string) []BackupFile {
	bdir := filepath.Join(dataDir, "backups")
	entries, err := os.ReadDir(bdir)
	if err != nil {
		return []BackupFile{}
	}
	out := []BackupFile{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupFile{
			Name:      e.Name(),
			SizeBytes: info.Size(),
			CreatedAt: info.ModTime().UnixMilli(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}

// ApplyVersion downloads the requested GitHub Release binary, verifies its SHA-256 checksum,
// creates a pre-upgrade DB snapshot + previous binary backup, and atomically swaps the binary.
func ApplyVersion(store *db.Store, dataDir, currentVersion, targetTag string) (string, BackupFile, error) {
	if IsDocker() {
		return "", BackupFile{}, fmt.Errorf("in-place binary update is only available for native installs; update Docker image tag instead")
	}
	exe := exePath()
	if exe == "" || !isDirWritable(filepath.Dir(exe)) {
		return "", BackupFile{}, fmt.Errorf("binary path %s is not writable", exe)
	}
	releases, err := FetchReleases(true)
	if err != nil {
		return "", BackupFile{}, err
	}

	want := strings.TrimPrefix(strings.TrimSpace(targetTag), "v")
	var chosen *ReleaseInfo
	for i := range releases {
		if want == "" || want == "latest" || releases[i].Version == want || releases[i].Tag == targetTag {
			chosen = &releases[i]
			break
		}
	}
	if chosen == nil {
		return "", BackupFile{}, fmt.Errorf("release %q not found on GitHub", targetTag)
	}
	if !chosen.HasBinary || chosen.BinaryURL == "" {
		return "", BackupFile{}, fmt.Errorf("release %s does not include a %s binary asset", chosen.Tag, assetName())
	}

	// 1. Pre-upgrade SQLite DB snapshot
	bak, err := CreateDBBackup(store, dataDir, currentVersion, "pre-"+chosen.Version)
	if err != nil {
		return "", BackupFile{}, fmt.Errorf("failed creating DB backup: %w", err)
	}

	// 2. Download binary to temp file in same directory (ensures atomic os.Rename)
	hc := &http.Client{Timeout: 90 * time.Second}
	tmpPath := exe + ".download"
	req, _ := http.NewRequest("GET", chosen.BinaryURL, nil)
	req.Header.Set("User-Agent", "FlickArr-Updater/0.2")
	resp, err := hc.Do(req)
	if err != nil {
		return "", bak, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", bak, fmt.Errorf("binary download returned HTTP %d", resp.StatusCode)
	}
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", bak, err
	}
	hasher := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, hasher), resp.Body); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return "", bak, err
	}
	_ = f.Close()
	gotSum := hex.EncodeToString(hasher.Sum(nil))

	// 3. Verify SHA-256 against SHA256SUMS if attached
	if chosen.ChecksumsURL != "" {
		sReq, _ := http.NewRequest("GET", chosen.ChecksumsURL, nil)
		sReq.Header.Set("User-Agent", "FlickArr-Updater/0.2")
		if sResp, err := hc.Do(sReq); err == nil {
			defer sResp.Body.Close()
			if sResp.StatusCode == 200 {
				body, _ := io.ReadAll(io.LimitReader(sResp.Body, 16384))
				expected := parseChecksum(string(body), assetName())
				if expected != "" && !strings.EqualFold(expected, gotSum) {
					_ = os.Remove(tmpPath)
					return "", bak, fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expected[:12], gotSum[:12])
				}
			}
		}
	}

	// 4. Preserve current binary for instant 1-click rollback
	prevPath := exe + ".prev"
	if err := copyFile(exe, prevPath, 0o755); err != nil {
		_ = os.Remove(tmpPath)
		return "", bak, fmt.Errorf("failed saving rollback binary: %w", err)
	}
	_ = os.WriteFile(exe+".prev.version", []byte(strings.TrimPrefix(currentVersion, "v")), 0o644)

	// 5. Atomic swap (Linux allows renaming over a running executable!)
	if err := os.Rename(tmpPath, exe); err != nil {
		_ = os.Remove(tmpPath)
		return "", bak, fmt.Errorf("failed replacing binary: %w", err)
	}
	return chosen.Version, bak, nil
}

// Rollback atomically swaps <exe>.prev back to <exe>.
func Rollback(store *db.Store, dataDir, currentVersion string) (string, BackupFile, error) {
	if IsDocker() {
		return "", BackupFile{}, fmt.Errorf("in-place rollback is only available for native installs")
	}
	exe := exePath()
	prevPath := exe + ".prev"
	if _, err := os.Stat(prevPath); err != nil {
		return "", BackupFile{}, fmt.Errorf("no previous version backup found")
	}
	bak, _ := CreateDBBackup(store, dataDir, currentVersion, "pre-rollback")

	prevVer := "previous"
	if b, err := os.ReadFile(exe + ".prev.version"); err == nil && strings.TrimSpace(string(b)) != "" {
		prevVer = strings.TrimSpace(string(b))
	}

	tmpCurrent := exe + ".swap"
	if err := copyFile(exe, tmpCurrent, 0o755); err != nil {
		return "", bak, err
	}
	if err := os.Rename(prevPath, exe); err != nil {
		_ = os.Remove(tmpCurrent)
		return "", bak, err
	}
	_ = os.Rename(tmpCurrent, prevPath)
	_ = os.WriteFile(exe+".prev.version", []byte(strings.TrimPrefix(currentVersion, "v")), 0o644)
	return prevVer, bak, nil
}

func parseChecksum(content, filename string) string {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == filename {
			return fields[0]
		}
	}
	return ""
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	_ = out.Close()
	return os.Rename(tmp, dst)
}
