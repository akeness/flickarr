package downloader

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/akeness/flickarr/internal/db"
)

type QueueItem struct {
	ClientName string  `json:"clientName"`
	ClientKind string  `json:"clientKind"`
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	State      string  `json:"state"`
	Progress   float64 `json:"progress"` // 0..100
	SizeBytes  int64   `json:"sizeBytes"`
	SpeedBps   int64   `json:"speedBps"`
	ETASec     int64   `json:"etaSec"`
	Category   string  `json:"category,omitempty"`
}

func FetchAllQueues(clients []db.DownloadClient) []QueueItem {
	out := []QueueItem{}
	for _, c := range clients {
		if !c.Enabled || strings.TrimSpace(c.URL) == "" {
			continue
		}
		var items []QueueItem
		var err error
		switch strings.ToLower(c.Kind) {
		case "qbittorrent":
			items, err = fetchQbitQueue(c)
		case "sabnzbd":
			items, err = fetchSabQueue(c)
		}
		if err == nil {
			out = append(out, items...)
		}
	}
	return out
}

func Grab(c db.DownloadClient, downloadURL string) error {
	switch strings.ToLower(c.Kind) {
	case "qbittorrent":
		hc, err := qbitLogin(c)
		if err != nil {
			return err
		}
		base := strings.TrimRight(c.URL, "/")
		form := url.Values{}
		form.Set("urls", downloadURL)
		if c.Category != "" {
			form.Set("category", c.Category)
		}
		resp, err := hc.PostForm(base+"/api/v2/torrents/add", form)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("qBittorrent returned HTTP %d", resp.StatusCode)
		}
		return nil
	case "sabnzbd":
		base := strings.TrimRight(c.URL, "/")
		u := fmt.Sprintf("%s/api?mode=addurl&name=%s&cat=%s&apikey=%s&output=json",
			base, url.QueryEscape(downloadURL), url.QueryEscape(c.Category), url.QueryEscape(c.APIKey))
		hc := &http.Client{Timeout: 10 * time.Second}
		resp, err := hc.Get(u)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("SABnzbd returned HTTP %d", resp.StatusCode)
		}
		return nil
	default:
		return fmt.Errorf("unsupported client kind %q", c.Kind)
	}
}

func TestClient(c db.DownloadClient) error {
	switch strings.ToLower(c.Kind) {
	case "qbittorrent":
		hc, err := qbitLogin(c)
		if err != nil {
			return err
		}
		resp, err := hc.Get(strings.TrimRight(c.URL, "/") + "/api/v2/app/version")
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return nil
	case "sabnzbd":
		hc := &http.Client{Timeout: 8 * time.Second}
		u := fmt.Sprintf("%s/api?mode=version&apikey=%s&output=json", strings.TrimRight(c.URL, "/"), url.QueryEscape(c.APIKey))
		resp, err := hc.Get(u)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return nil
	default:
		return fmt.Errorf("unsupported client kind %q", c.Kind)
	}
}

func qbitLogin(c db.DownloadClient) (*http.Client, error) {
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Timeout: 10 * time.Second, Jar: jar}
	if c.Username == "" && c.Password == "" {
		return hc, nil
	}
	form := url.Values{}
	form.Set("username", c.Username)
	form.Set("password", c.Password)
	resp, err := hc.PostForm(strings.TrimRight(c.URL, "/")+"/api/v2/auth/login", form)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("qBittorrent login HTTP %d", resp.StatusCode)
	}
	return hc, nil
}

func fetchQbitQueue(c db.DownloadClient) ([]QueueItem, error) {
	hc, err := qbitLogin(c)
	if err != nil {
		return nil, err
	}
	u := strings.TrimRight(c.URL, "/") + "/api/v2/torrents/info"
	if c.Category != "" {
		u += "?category=" + url.QueryEscape(c.Category)
	}
	resp, err := hc.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var rows []struct {
		Hash     string  `json:"hash"`
		Name     string  `json:"name"`
		State    string  `json:"state"`
		Progress float64 `json:"progress"`
		Size     int64   `json:"size"`
		Dlspeed  int64   `json:"dlspeed"`
		Eta      int64   `json:"eta"`
		Category string  `json:"category"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}
	out := make([]QueueItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, QueueItem{
			ClientName: c.Name,
			ClientKind: "qbittorrent",
			ID:         r.Hash,
			Name:       r.Name,
			State:      r.State,
			Progress:   r.Progress * 100,
			SizeBytes:  r.Size,
			SpeedBps:   r.Dlspeed,
			ETASec:     r.Eta,
			Category:   r.Category,
		})
	}
	return out, nil
}

func fetchSabQueue(c db.DownloadClient) ([]QueueItem, error) {
	hc := &http.Client{Timeout: 10 * time.Second}
	u := fmt.Sprintf("%s/api?mode=queue&apikey=%s&output=json", strings.TrimRight(c.URL, "/"), url.QueryEscape(c.APIKey))
	resp, err := hc.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var doc struct {
		Queue struct {
			Slots []struct {
				NzoID      string `json:"nzo_id"`
				Filename   string `json:"filename"`
				Status     string `json:"status"`
				Percentage string `json:"percentage"`
				Cat        string `json:"cat"`
			} `json:"slots"`
		} `json:"queue"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}
	out := make([]QueueItem, 0, len(doc.Queue.Slots))
	for _, s := range doc.Queue.Slots {
		var pct float64
		_, _ = fmt.Sscanf(s.Percentage, "%f", &pct)
		out = append(out, QueueItem{
			ClientName: c.Name,
			ClientKind: "sabnzbd",
			ID:         s.NzoID,
			Name:       s.Filename,
			State:      s.Status,
			Progress:   pct,
			Category:   s.Cat,
		})
	}
	return out, nil
}
