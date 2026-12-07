package metadata

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type DiscoverItem struct {
	TMDBID      int     `json:"tmdbId"`
	IMDbID      string  `json:"imdbId,omitempty"`
	MediaType   string  `json:"mediaType"`
	Title       string  `json:"title"`
	Year        int     `json:"year,omitempty"`
	PosterURL   string  `json:"posterUrl,omitempty"`
	BackdropURL string  `json:"backdropUrl,omitempty"`
	Overview    string  `json:"overview,omitempty"`
	Rating      float64 `json:"rating,omitempty"`
	ReleaseDate string  `json:"releaseDate,omitempty"`
	Source      string  `json:"source"`
}

type cacheEntry struct {
	exp   time.Time
	items []DiscoverItem
}

type Client struct {
	FlickLedgerURL string
	TMDBApiKey     string
	http           *http.Client
	mu             sync.RWMutex
	cache          map[string]cacheEntry
}

func NewClient(flURL, tmdbKey string) *Client {
	return &Client{
		FlickLedgerURL: strings.TrimRight(flURL, "/"),
		TMDBApiKey:     strings.TrimSpace(tmdbKey),
		http:           &http.Client{Timeout: 12 * time.Second},
		cache:          make(map[string]cacheEntry),
	}
}

func (c *Client) FetchFlickLedgerList(slug string, limit int) ([]DiscoverItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 36
	}
	u := fmt.Sprintf("%s/api/lists/%s.json?limit=%d", c.FlickLedgerURL, url.PathEscape(slug), limit)
	return c.FetchListURL(u, "auto")
}

func (c *Client) FetchListURL(rawURL, defaultType string) ([]DiscoverItem, error) {
	c.mu.RLock()
	if hit, ok := c.cache[rawURL]; ok && time.Now().Before(hit.exp) {
		c.mu.RUnlock()
		return hit.items, nil
	}
	c.mu.RUnlock()

	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "FlickArr/0.1 (+https://github.com/akeness/flickarr)")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("upstream list returned %d", resp.StatusCode)
	}

	var raw any
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	var arr []any
	switch v := raw.(type) {
	case []any:
		arr = v
	case map[string]any:
		if items, ok := v["items"].([]any); ok {
			arr = items
		} else if results, ok := v["results"].([]any); ok {
			arr = results
		}
	}

	out := make([]DiscoverItem, 0, len(arr))
	for _, entry := range arr {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		tid := intVal(m["tmdb_id"], intVal(m["tmdbId"], intVal(m["id"], 0)))
		title := strVal(m["title"], strVal(m["name"], ""))
		if tid <= 0 || title == "" {
			continue
		}
		mt := strings.ToLower(strVal(m["media_type"], strVal(m["mediaType"], defaultType)))
		if mt != "tv" && mt != "movie" {
			if strings.Contains(strings.ToLower(rawURL), "-tv") {
				mt = "tv"
			} else {
				mt = "movie"
			}
		}
		poster := strVal(m["poster_url"], strVal(m["posterUrl"], ""))
		if poster == "" {
			if pp := strVal(m["poster_path"], ""); pp != "" {
				poster = "https://image.tmdb.org/t/p/w342" + pp
			}
		}
		yr := intVal(m["release_year"], intVal(m["year"], 0))
		rd := strVal(m["release_date"], strVal(m["first_air_date"], ""))
		if yr == 0 && len(rd) >= 4 {
			yr, _ = strconv.Atoi(rd[:4])
		}
		rt := floatVal(m["imdb_rating"], floatVal(m["rating"], floatVal(m["vote_average"], 0)))
		if rt == 0 {
			if rMap, ok := m["ratings"].(map[string]any); ok {
				rt = floatVal(rMap["imdb"], floatVal(rMap["tmdb"], 0))
			}
		}
		out = append(out, DiscoverItem{
			TMDBID:      tid,
			IMDbID:      strVal(m["imdb_id"], strVal(m["imdbId"], "")),
			MediaType:   mt,
			Title:       title,
			Year:        yr,
			PosterURL:   poster,
			Overview:    strVal(m["overview"], ""),
			Rating:      rt,
			ReleaseDate: rd,
			Source:      "flickledger",
		})
	}

	c.mu.Lock()
	c.cache[rawURL] = cacheEntry{exp: time.Now().Add(15 * time.Minute), items: out}
	c.mu.Unlock()
	return out, nil
}

func (c *Client) Search(query string) ([]DiscoverItem, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []DiscoverItem{}, nil
	}
	// Prefer FlickLedger live search endpoint (works out of the box with zero API keys!)
	flURL := fmt.Sprintf("%s/api/search?q=%s", c.FlickLedgerURL, url.QueryEscape(q))
	if items, err := c.FetchListURL(flURL, "auto"); err == nil && len(items) > 0 {
		return items, nil
	}
	// Optional direct TMDB fallback if user configured TMDB API key
	if c.TMDBApiKey != "" {
		u := fmt.Sprintf("https://api.themoviedb.org/3/search/multi?api_key=%s&query=%s", url.QueryEscape(c.TMDBApiKey), url.QueryEscape(q))
		return c.FetchListURL(u, "auto")
	}
	return []DiscoverItem{}, nil
}

func strVal(v any, def string) string {
	if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s)
	}
	return def
}

func intVal(v any, def int) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil {
			return n
		}
	}
	return def
}

func floatVal(v any, def float64) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return f
		}
	}
	return def
}
