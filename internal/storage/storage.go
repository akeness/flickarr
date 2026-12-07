package storage

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/akeness/flickarr/internal/db"
)

type TestResult struct {
	OK         bool     `json:"ok"`
	Message    string   `json:"message"`
	LatencyMs  int64    `json:"latencyMs"`
	Buckets    []string `json:"buckets,omitempty"`
	FreeBytes  int64    `json:"freeBytes,omitempty"`
	TotalBytes int64    `json:"totalBytes,omitempty"`
	Endpoint   string   `json:"endpoint,omitempty"`
}

type DirEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
}

type DetectedMount struct {
	Path       string `json:"path"`
	FSType     string `json:"fsType"`
	Provider   string `json:"provider"` // local | mount
	FreeBytes  int64  `json:"freeBytes"`
	TotalBytes int64  `json:"totalBytes"`
}

type DetectedRcloneRemote struct {
	Name     string `json:"name"`
	Type     string `json:"type"`     // s3 | webdav | sftp
	Provider string `json:"provider"` // r2 | b2 | s3 | webdav | sftp
	Endpoint string `json:"endpoint,omitempty"`
	Region   string `json:"region,omitempty"`
	Source   string `json:"source"`
}

type DetectResult struct {
	Mounts        []DetectedMount        `json:"mounts"`
	RcloneRemotes []DetectedRcloneRemote `json:"rcloneRemotes"`
}

type OffloadResult struct {
	RemoteURL    string `json:"remoteUrl"`
	ObjectKey    string `json:"objectKey"`
	StrmPath     string `json:"strmPath,omitempty"`
	BytesSent    int64  `json:"bytesSent"`
	LocalDeleted bool   `json:"localDeleted"`
}

// EnrichDiskUsage fills FreeBytes/TotalBytes on local and mount targets.
func EnrichDiskUsage(targets []db.StorageTarget) []db.StorageTarget {
	for i := range targets {
		if targets[i].Provider == "local" || targets[i].Provider == "mount" {
			targets[i].FreeBytes, targets[i].TotalBytes = DiskUsage(targets[i].Path)
		}
	}
	return targets
}

// TestTarget verifies connectivity, credentials, and live disk/bucket status for any storage target.
func TestTarget(t db.StorageTarget) TestResult {
	start := time.Now()
	switch strings.ToLower(t.Provider) {
	case "local", "mount":
		p := strings.TrimSpace(t.Path)
		if p == "" {
			return TestResult{OK: false, Message: "Path is required"}
		}
		st, err := os.Stat(p)
		lat := time.Since(start).Milliseconds()
		if err != nil {
			return TestResult{OK: false, Message: fmt.Sprintf("Path unreachable: %v", err), LatencyMs: lat}
		}
		if !st.IsDir() {
			return TestResult{OK: false, Message: "Path exists but is not a directory", LatencyMs: lat}
		}
		free, total := DiskUsage(p)
		writable := "read-only"
		probe := filepath.Join(p, fmt.Sprintf(".flickarr-write-test-%d", time.Now().UnixNano()))
		if f, err := os.Create(probe); err == nil {
			_ = f.Close()
			_ = os.Remove(probe)
			writable = "read/write verified"
		}
		return TestResult{
			OK:         true,
			Message:    fmt.Sprintf("Directory ready (%s)", writable),
			LatencyMs:  lat,
			FreeBytes:  free,
			TotalBytes: total,
		}

	case "r2", "b2", "s3":
		ep := ResolveS3Endpoint(t.Provider, t.Endpoint, t.AccountID, t.Region)
		reg := ResolveS3Region(t.Provider, t.Region)
		if ep == "" {
			return TestResult{OK: false, Message: "Account ID or S3 Endpoint URL is required"}
		}
		buckets, lat, listErr := ListBuckets(ep, reg, t.AccessKey, t.SecretKey)
		if listErr == nil {
			msg := fmt.Sprintf("Connected — found %d bucket(s)", len(buckets))
			if t.Bucket != "" {
				if lat2, err := HeadBucket(ep, reg, t.AccessKey, t.SecretKey, t.Bucket); err == nil {
					msg = fmt.Sprintf("Connected to bucket \"%s\" (%d total buckets)", t.Bucket, len(buckets))
					lat = lat2
				}
			}
			return TestResult{OK: true, Message: msg, LatencyMs: lat, Buckets: buckets, Endpoint: ep}
		}
		// Bucket-scoped R2 tokens cannot call ListBuckets on / — fall back to HeadBucket!
		if t.Bucket != "" {
			if lat2, err := HeadBucket(ep, reg, t.AccessKey, t.SecretKey, t.Bucket); err == nil {
				return TestResult{
					OK:        true,
					Message:   fmt.Sprintf("Connected to bucket \"%s\" (bucket-scoped token)", t.Bucket),
					LatencyMs: lat2,
					Buckets:   []string{t.Bucket},
					Endpoint:  ep,
				}
			}
		}
		return TestResult{OK: false, Message: listErr.Error(), LatencyMs: lat, Endpoint: ep}

	case "webdav":
		u := strings.TrimSpace(t.Endpoint)
		if u == "" {
			return TestResult{OK: false, Message: "WebDAV URL is required (e.g. https://u123456.your-storagebox.de)"}
		}
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			u = "https://" + u
		}
		if t.Path != "" && t.Path != "/" {
			u = strings.TrimRight(u, "/") + "/" + strings.TrimLeft(t.Path, "/")
		}
		req, err := http.NewRequest("PROPFIND", u, nil)
		if err != nil {
			return TestResult{OK: false, Message: err.Error()}
		}
		req.Header.Set("Depth", "0")
		if t.Username != "" {
			req.SetBasicAuth(t.Username, t.Password)
		}
		hc := &http.Client{Timeout: 10 * time.Second}
		resp, err := hc.Do(req)
		lat := time.Since(start).Milliseconds()
		if err != nil {
			return TestResult{OK: false, Message: err.Error(), LatencyMs: lat}
		}
		defer resp.Body.Close()
		if resp.StatusCode == 207 || resp.StatusCode == 200 {
			return TestResult{OK: true, Message: fmt.Sprintf("WebDAV connected (HTTP %d)", resp.StatusCode), LatencyMs: lat, Endpoint: u}
		}
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return TestResult{OK: false, Message: fmt.Sprintf("WebDAV auth rejected (HTTP %d)", resp.StatusCode), LatencyMs: lat}
		}
		return TestResult{OK: false, Message: fmt.Sprintf("WebDAV returned HTTP %d", resp.StatusCode), LatencyMs: lat}

	case "sftp":
		host := strings.TrimSpace(t.Endpoint)
		if host == "" {
			return TestResult{OK: false, Message: "SFTP host is required (e.g. 141.94.99.61:22)"}
		}
		if !strings.Contains(host, ":") {
			host += ":22"
		}
		conn, err := net.DialTimeout("tcp", host, 6*time.Second)
		lat := time.Since(start).Milliseconds()
		if err != nil {
			return TestResult{OK: false, Message: fmt.Sprintf("SSH unreachable: %v", err), LatencyMs: lat}
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
		banner, _ := bufio.NewReader(conn).ReadString('\n')
		banner = strings.TrimSpace(banner)
		if !strings.HasPrefix(banner, "SSH-") {
			return TestResult{OK: false, Message: "Port reachable but no SSH banner detected", LatencyMs: lat}
		}
		return TestResult{OK: true, Message: fmt.Sprintf("SSH reachable (%s)", banner), LatencyMs: lat, Endpoint: host}
	}
	return TestResult{OK: false, Message: "Unsupported storage provider: " + t.Provider}
}

// BrowseDir lists child directories for the visual server folder picker.
func BrowseDir(dir string) ([]DirEntry, string, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "/"
	}
	clean := filepath.Clean(dir)
	entries, err := os.ReadDir(clean)
	if err != nil {
		return nil, clean, err
	}
	out := make([]DirEntry, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		out = append(out, DirEntry{
			Name:  e.Name(),
			Path:  filepath.Join(clean, e.Name()),
			IsDir: true,
		})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, clean, nil
}

// DetectLocalStorage discovers mounted Linux drives/rclone mounts and local rclone.conf remotes (never returning secrets).
func DetectLocalStorage() DetectResult {
	res := DetectResult{Mounts: []DetectedMount{}, RcloneRemotes: []DetectedRcloneRemote{}}

	// 1. Parse /proc/mounts for real local disks & network/rclone mounts
	if f, err := os.Open("/proc/mounts"); err == nil {
		defer f.Close()
		seen := map[string]bool{}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 3 {
				continue
			}
			mp, fst := fields[1], fields[2]
			if seen[mp] || strings.HasPrefix(mp, "/proc") || strings.HasPrefix(mp, "/sys") ||
				strings.HasPrefix(mp, "/dev") || strings.HasPrefix(mp, "/run") ||
				strings.HasPrefix(mp, "/boot") || strings.HasPrefix(mp, "/snap") ||
				strings.HasPrefix(mp, "/var/lib/docker") {
				continue
			}
			prov := ""
			switch {
			case fst == "ext4" || fst == "xfs" || fst == "btrfs" || fst == "zfs":
				prov = "local"
			case strings.HasPrefix(fst, "nfs") || fst == "cifs" || fst == "smb3" || strings.Contains(fst, "rclone") || strings.Contains(fst, "sshfs") || strings.HasPrefix(fst, "fuse."):
				prov = "mount"
			}
			if prov == "" {
				continue
			}
			free, total := DiskUsage(mp)
			if total <= 0 {
				continue
			}
			seen[mp] = true
			res.Mounts = append(res.Mounts, DetectedMount{
				Path:       mp,
				FSType:     fst,
				Provider:   prov,
				FreeBytes:  free,
				TotalBytes: total,
			})
		}
	}

	// 2. Scan common rclone.conf paths (metadata only — secrets stay server-side)
	for _, r := range parseRcloneConfFiles() {
		res.RcloneRemotes = append(res.RcloneRemotes, DetectedRcloneRemote{
			Name:     r.Name,
			Type:     r.Type,
			Provider: r.Provider,
			Endpoint: r.Endpoint,
			Region:   r.Region,
			Source:   r.Source,
		})
	}
	return res
}

type rcloneFullRemote struct {
	Name      string
	Type      string
	Provider  string
	Endpoint  string
	Region    string
	AccessKey string
	SecretKey string
	Username  string
	Password  string
	Source    string
}

func parseRcloneConfFiles() []rcloneFullRemote {
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, ".config", "rclone", "rclone.conf"),
		"/root/.config/rclone/rclone.conf",
		"/etc/rclone.conf",
	}
	seenPaths := map[string]bool{}
	seenNames := map[string]bool{}
	var out []rcloneFullRemote
	for _, p := range candidates {
		if p == "" || seenPaths[p] {
			continue
		}
		seenPaths[p] = true
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		var cur *rcloneFullRemote
		flush := func() {
			if cur == nil || cur.Name == "" || seenNames[cur.Name] {
				return
			}
			prov := ""
			switch strings.ToLower(cur.Type) {
			case "s3":
				if strings.Contains(strings.ToLower(cur.Provider), "cloudflare") || strings.Contains(strings.ToLower(cur.Endpoint), "r2.cloudflarestorage.com") {
					prov = "r2"
				} else if strings.Contains(strings.ToLower(cur.Provider), "backblaze") || strings.Contains(strings.ToLower(cur.Endpoint), "backblazeb2.com") {
					prov = "b2"
				} else {
					prov = "s3"
				}
			case "b2":
				prov = "b2"
			case "webdav":
				prov = "webdav"
			case "sftp":
				prov = "sftp"
			}
			if prov != "" {
				cur.Provider = prov
				seenNames[cur.Name] = true
				out = append(out, *cur)
			}
		}
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
				continue
			}
			if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
				flush()
				cur = &rcloneFullRemote{Name: strings.TrimSpace(line[1 : len(line)-1]), Source: p}
				continue
			}
			if cur != nil && strings.Contains(line, "=") {
				kv := strings.SplitN(line, "=", 2)
				k := strings.ToLower(strings.TrimSpace(kv[0]))
				v := strings.TrimSpace(kv[1])
				switch k {
				case "type":
					cur.Type = v
				case "provider":
					cur.Provider = v
				case "endpoint", "url", "host":
					cur.Endpoint = v
				case "region":
					cur.Region = v
				case "access_key_id":
					cur.AccessKey = v
				case "secret_access_key":
					cur.SecretKey = v
				case "user":
					cur.Username = v
				case "pass":
					cur.Password = v
				}
			}
		}
		flush()
		_ = f.Close()
	}
	return out
}

// ImportRcloneRemote converts a named local rclone.conf remote into a StorageTarget without exposing secrets to the browser.
func ImportRcloneRemote(name, bucket, publicURL, localStrmDir string) (db.StorageTarget, error) {
	for _, r := range parseRcloneConfFiles() {
		if strings.EqualFold(r.Name, strings.TrimSpace(name)) {
			mode := "cloud_strm"
			if publicURL == "" {
				mode = "cloud_mirror"
			}
			return db.StorageTarget{
				Name:         fmt.Sprintf("%s (%s)", r.Name, strings.ToUpper(r.Provider)),
				Provider:     r.Provider,
				Mode:         mode,
				Endpoint:     r.Endpoint,
				Region:       r.Region,
				Bucket:       strings.TrimSpace(bucket),
				AccessKey:    r.AccessKey,
				SecretKey:    r.SecretKey,
				Username:     r.Username,
				Password:     r.Password,
				PublicURL:    strings.TrimSpace(publicURL),
				LocalStrmDir: strings.TrimSpace(localStrmDir),
			}, nil
		}
	}
	return db.StorageTarget{}, fmt.Errorf("rclone remote %q not found", name)
}

// OffloadToTarget uploads an on-disk media file to R2/B2/S3/WebDAV with byte progress and optionally creates a .strm file.
func OffloadToTarget(t db.StorageTarget, item db.LibraryItem, deleteLocal bool, onProgress func(sent, total int64)) (OffloadResult, error) {
	src := strings.TrimSpace(item.FilePath)
	if src == "" {
		return OffloadResult{}, fmt.Errorf("library item has no local filePath to upload")
	}
	st, err := os.Stat(src)
	if err != nil || st.IsDir() {
		return OffloadResult{}, fmt.Errorf("local media file not found: %s", src)
	}
	baseName := filepath.Base(src)
	prefix := strings.Trim(strings.TrimSpace(t.Prefix), "/")
	folder := "movies"
	if item.MediaType == "tv" {
		folder = "tv"
	}
	objectKey := path.Join(prefix, folder, baseName)

	switch strings.ToLower(t.Provider) {
	case "r2", "b2", "s3":
		ep := ResolveS3Endpoint(t.Provider, t.Endpoint, t.AccountID, t.Region)
		reg := ResolveS3Region(t.Provider, t.Region)
		if err := UploadFileS3(ep, reg, t.AccessKey, t.SecretKey, t.Bucket, objectKey, src, onProgress); err != nil {
			return OffloadResult{}, err
		}
	case "webdav":
		u := strings.TrimRight(strings.TrimSpace(t.Endpoint), "/") + "/" + encodeS3Path(objectKey)[1:]
		f, err := os.Open(src)
		if err != nil {
			return OffloadResult{}, err
		}
		defer f.Close()
		pr := &progressReader{r: f, total: st.Size(), onProgress: onProgress}
		req, err := http.NewRequest("PUT", u, pr)
		if err != nil {
			return OffloadResult{}, err
		}
		req.ContentLength = st.Size()
		if t.Username != "" {
			req.SetBasicAuth(t.Username, t.Password)
		}
		resp, err := (&http.Client{Timeout: 0}).Do(req)
		if err != nil {
			return OffloadResult{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return OffloadResult{}, fmt.Errorf("WebDAV upload failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
		}
	default:
		return OffloadResult{}, fmt.Errorf("cloud upload is supported for r2, b2, s3, and webdav targets")
	}

	remoteURL := BuildPublicURL(t, objectKey)
	res := OffloadResult{
		RemoteURL: remoteURL,
		ObjectKey: objectKey,
		BytesSent: st.Size(),
	}

	// Write Jellyfin/Emby .strm file if in cloud_strm mode and we have a stream URL
	if t.Mode == "cloud_strm" && remoteURL != "" {
		strmDir := strings.TrimSpace(t.LocalStrmDir)
		if strmDir == "" {
			strmDir = filepath.Dir(src)
		}
		_ = os.MkdirAll(strmDir, 0o755)
		ext := filepath.Ext(baseName)
		strmName := strings.TrimSuffix(baseName, ext) + ".strm"
		strmPath := filepath.Join(strmDir, strmName)
		if err := os.WriteFile(strmPath, []byte(remoteURL+"\n"), 0o644); err == nil {
			res.StrmPath = strmPath
		}
	}

	if deleteLocal && os.Remove(src) == nil {
		res.LocalDeleted = true
	}
	return res, nil
}

func BuildPublicURL(t db.StorageTarget, objectKey string) string {
	pub := strings.TrimRight(strings.TrimSpace(t.PublicURL), "/")
	if pub != "" {
		if !strings.HasPrefix(pub, "http://") && !strings.HasPrefix(pub, "https://") {
			pub = "https://" + pub
		}
		return pub + "/" + encodeS3Path(objectKey)[1:]
	}
	if ep := ResolveS3Endpoint(t.Provider, t.Endpoint, t.AccountID, t.Region); ep != "" && t.Bucket != "" {
		return strings.TrimRight(ep, "/") + "/" + url.PathEscape(t.Bucket) + "/" + encodeS3Path(objectKey)[1:]
	}
	return ""
}
