package scanner

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/akeness/flickarr/internal/db"
	"github.com/akeness/flickarr/internal/parser"
)

var videoExts = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true, ".mov": true, ".m4v": true, ".webm": true, ".ts": true,
}

type ScannedFile struct {
	Path      string               `json:"path"`
	SizeBytes int64                `json:"sizeBytes"`
	Parsed    parser.ParsedRelease `json:"parsed"`
}

func ScanRoot(root string) ([]ScannedFile, error) {
	out := []ScannedFile{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if !videoExts[ext] {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() < 10*1024*1024 { // ignore tiny <10MB samples
			return nil
		}
		out = append(out, ScannedFile{
			Path:      p,
			SizeBytes: info.Size(),
			Parsed:    parser.Parse(d.Name()),
		})
		return nil
	})
	return out, err
}

// ImportFile links (atomic hardlink when possible) or copies a media file cleanly into a destination folder.
func ImportFile(src, dst string, preferHardlink bool) (string, error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if preferHardlink {
		if err := os.Link(src, dst); err == nil {
			return "hardlink", nil
		}
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	_ = out.Close()
	if err := os.Rename(tmp, dst); err != nil {
		return "", err
	}
	return "copy", nil
}

// NotifyMediaServers pings configured Jellyfin / Emby / Plex servers to refresh their library immediately.
func NotifyMediaServers(servers []db.MediaServer) int {
	hc := &http.Client{Timeout: 8 * time.Second}
	notified := 0
	for _, s := range servers {
		if !s.Enabled || strings.TrimSpace(s.URL) == "" {
			continue
		}
		base := strings.TrimRight(s.URL, "/")
		var req *http.Request
		switch strings.ToLower(s.Kind) {
		case "jellyfin", "emby":
			req, _ = http.NewRequest("POST", base+"/Library/Refresh", nil)
			if s.APIKey != "" {
				req.Header.Set("X-Emby-Token", s.APIKey)
			}
		case "plex":
			req, _ = http.NewRequest("GET", fmt.Sprintf("%s/library/sections/all/refresh?X-Plex-Token=%s", base, s.APIKey), nil)
		}
		if req != nil {
			if resp, err := hc.Do(req); err == nil {
				_ = resp.Body.Close()
				if resp.StatusCode < 400 {
					notified++
				}
			}
		}
	}
	return notified
}

// TestMediaServer verifies connectivity to a configured Jellyfin, Emby, or Plex server.
func TestMediaServer(s db.MediaServer) error {
	hc := &http.Client{Timeout: 8 * time.Second}
	base := strings.TrimRight(strings.TrimSpace(s.URL), "/")
	if base == "" {
		return fmt.Errorf("server url is empty")
	}
	var req *http.Request
	switch strings.ToLower(s.Kind) {
	case "jellyfin", "emby":
		if s.APIKey != "" {
			req, _ = http.NewRequest("GET", base+"/System/Info", nil)
			req.Header.Set("X-Emby-Token", s.APIKey)
		} else {
			req, _ = http.NewRequest("GET", base+"/System/Info/Public", nil)
		}
	case "plex":
		u := base + "/identity"
		if s.APIKey != "" {
			u = fmt.Sprintf("%s/library/sections?X-Plex-Token=%s", base, s.APIKey)
		}
		req, _ = http.NewRequest("GET", u, nil)
	default:
		return fmt.Errorf("unsupported media server kind %q", s.Kind)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("%s returned HTTP %d", s.Kind, resp.StatusCode)
	}
	return nil
}
