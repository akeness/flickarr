package metadata

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type DiscoverItem struct {
	TMDBID           int      `json:"tmdbId"`
	IMDbID           string   `json:"imdbId,omitempty"`
	MediaType        string   `json:"mediaType"`
	Title            string   `json:"title"`
	Year             int      `json:"year,omitempty"`
	PosterURL        string   `json:"posterUrl,omitempty"`
	BackdropURL      string   `json:"backdropUrl,omitempty"`
	Overview         string   `json:"overview,omitempty"`
	Rating           float64  `json:"rating,omitempty"`
	ReleaseDate      string   `json:"releaseDate,omitempty"`
	OriginalLanguage string   `json:"originalLanguage,omitempty"`
	OriginCountries  []string `json:"originCountries,omitempty"`
	Genres           []string `json:"genres,omitempty"`
	Source           string   `json:"source"`
}

type OpenListMeta struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	Description string `json:"description,omitempty"`
	MediaType   string `json:"mediaType"`
	JSONURL     string `json:"jsonUrl"`
}

type DiscoverParams struct {
	Type      string // all | movie | tv | anime | documentary
	Country   string // US | KR | JP | GB | FR | IN | ...
	Language  string // en | ja | ko | ...
	Genre     string // Action | Sci-Fi | Thriller | ...
	YearFrom  string
	YearTo    string
	MinRating string
	Sort      string // popular | rating | newest
	Page      int
	Limit     int
}

type SmartIntent struct {
	RawQuery  string         `json:"rawQuery"`
	Mode      string         `json:"mode"` // search | discover | imdb | tmdb
	CleanTerm string         `json:"cleanTerm,omitempty"`
	IMDbID    string         `json:"imdbId,omitempty"`
	TMDBID    int            `json:"tmdbId,omitempty"`
	Filters   DiscoverParams `json:"filters"`
}

type cacheEntry struct {
	exp   time.Time
	items []DiscoverItem
}

type listsCacheEntry struct {
	exp   time.Time
	lists []OpenListMeta
}

type Client struct {
	FlickLedgerURL string
	TMDBApiKey     string
	http           *http.Client
	mu             sync.RWMutex
	cache          map[string]cacheEntry
	listsCache     listsCacheEntry
}

func NewClient(flURL, tmdbKey string) *Client {
	return &Client{
		FlickLedgerURL: strings.TrimRight(flURL, "/"),
		TMDBApiKey:     strings.TrimSpace(tmdbKey),
		http:           &http.Client{Timeout: 12 * time.Second},
		cache:          make(map[string]cacheEntry),
	}
}

func (c *Client) FetchOpenLists() ([]OpenListMeta, error) {
	c.mu.RLock()
	if len(c.listsCache.lists) > 0 && time.Now().Before(c.listsCache.exp) {
		out := c.listsCache.lists
		c.mu.RUnlock()
		return out, nil
	}
	c.mu.RUnlock()

	u := fmt.Sprintf("%s/api/lists", c.FlickLedgerURL)
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "FlickArr/0.2 (+https://github.com/akeness/flickarr)")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("open lists returned %d", resp.StatusCode)
	}
	var payload struct {
		SystemLists []OpenListMeta `json:"systemLists"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.listsCache = listsCacheEntry{exp: time.Now().Add(30 * time.Minute), lists: payload.SystemLists}
	c.mu.Unlock()
	return payload.SystemLists, nil
}

func (c *Client) FetchFlickLedgerList(slug string, limit int) ([]DiscoverItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 40
	}
	u := fmt.Sprintf("%s/api/lists/%s.json?format=full&limit=%d", c.FlickLedgerURL, url.PathEscape(slug), limit)
	return c.FetchListURL(u, "auto")
}

func (c *Client) DiscoverFaceted(p DiscoverParams) ([]DiscoverItem, error) {
	if p.Limit <= 0 || p.Limit > 100 {
		p.Limit = 40
	}
	if p.Page <= 0 {
		p.Page = 1
	}

	// Map high-level Discover types (anime, documentary) onto FlickLedger's faceted API
	flType := strings.ToLower(strings.TrimSpace(p.Type))
	genre := strings.TrimSpace(p.Genre)
	lang := strings.TrimSpace(p.Language)
	country := strings.ToUpper(strings.TrimSpace(p.Country))

	switch flType {
	case "anime":
		flType = "all"
		if genre == "" {
			genre = "Animation"
		}
		if lang == "" && country == "" {
			lang = "ja"
		}
	case "documentary":
		flType = "movie"
		genre = "Documentary"
	case "movie", "tv":
	default:
		flType = "all"
	}

	q := url.Values{}
	q.Set("type", flType)
	q.Set("format", "full")
	q.Set("limit", strconv.Itoa(p.Limit))
	q.Set("page", strconv.Itoa(p.Page))
	if country != "" {
		q.Set("country", country)
	}
	if lang != "" {
		q.Set("language", lang)
	}
	if genre != "" {
		q.Set("genre", genre)
	}
	if p.YearFrom != "" {
		q.Set("yearFrom", p.YearFrom)
	}
	if p.YearTo != "" {
		q.Set("yearTo", p.YearTo)
	}
	if p.MinRating != "" {
		q.Set("minRating", p.MinRating)
	}
	if p.Sort != "" {
		q.Set("sort", p.Sort)
	}

	u := fmt.Sprintf("%s/api/discover.json?%s", c.FlickLedgerURL, q.Encode())
	return c.FetchListURL(u, flType)
}

func (c *Client) LookupIMDb(imdbID string) ([]DiscoverItem, error) {
	u := fmt.Sprintf("%s/api/v1/imdb/%s.json", c.FlickLedgerURL, url.PathEscape(imdbID))
	return c.FetchSingleURL(u)
}

func (c *Client) LookupTMDB(mediaType string, tmdbID int) ([]DiscoverItem, error) {
	if mediaType == "movie" || mediaType == "tv" {
		u := fmt.Sprintf("%s/api/v1/title/%s/%d.json", c.FlickLedgerURL, mediaType, tmdbID)
		return c.FetchSingleURL(u)
	}
	if items, err := c.FetchSingleURL(fmt.Sprintf("%s/api/v1/title/movie/%d.json", c.FlickLedgerURL, tmdbID)); err == nil && len(items) > 0 {
		return items, nil
	}
	return c.FetchSingleURL(fmt.Sprintf("%s/api/v1/title/tv/%d.json", c.FlickLedgerURL, tmdbID))
}

func (c *Client) FetchSingleURL(rawURL string) ([]DiscoverItem, error) {
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "FlickArr/0.2 (+https://github.com/akeness/flickarr)")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("upstream returned %d", resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return nil, err
	}
	it, ok := parseDiscoverMap(m, rawURL, "auto")
	if !ok {
		return []DiscoverItem{}, nil
	}
	return []DiscoverItem{it}, nil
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
	req.Header.Set("User-Agent", "FlickArr/0.2 (+https://github.com/akeness/flickarr)")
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
		if it, ok := parseDiscoverMap(m, rawURL, defaultType); ok {
			out = append(out, it)
		}
	}

	c.mu.Lock()
	c.cache[rawURL] = cacheEntry{exp: time.Now().Add(15 * time.Minute), items: out}
	c.mu.Unlock()
	return out, nil
}

func parseDiscoverMap(m map[string]any, rawURL, defaultType string) (DiscoverItem, bool) {
	tid := intVal(m["tmdb_id"], intVal(m["tmdbId"], intVal(m["id"], 0)))
	title := strVal(m["title"], strVal(m["name"], ""))
	if tid <= 0 || title == "" {
		return DiscoverItem{}, false
	}
	mt := strings.ToLower(strVal(m["media_type"], strVal(m["mediaType"], defaultType)))
	if mt != "tv" && mt != "movie" {
		if strings.Contains(strings.ToLower(rawURL), "-tv") || strings.Contains(strings.ToLower(rawURL), "kdrama") || strings.Contains(strings.ToLower(rawURL), "anime") {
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
	return DiscoverItem{
		TMDBID:           tid,
		IMDbID:           strVal(m["imdb_id"], strVal(m["imdbId"], "")),
		MediaType:        mt,
		Title:            title,
		Year:             yr,
		PosterURL:        poster,
		Overview:         strVal(m["overview"], ""),
		Rating:           rt,
		ReleaseDate:      rd,
		OriginalLanguage: strVal(m["original_language"], strVal(m["originalLanguage"], "")),
		OriginCountries:  strSliceVal(m["origin_countries"], m["originCountries"], m["origin_country"]),
		Genres:           strSliceVal(m["genres"], nil, nil),
		Source:           "flickledger",
	}, true
}

func (c *Client) Search(query string) ([]DiscoverItem, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []DiscoverItem{}, nil
	}
	flURL := fmt.Sprintf("%s/api/search?q=%s", c.FlickLedgerURL, url.QueryEscape(q))
	if items, err := c.FetchListURL(flURL, "auto"); err == nil && len(items) > 0 {
		return items, nil
	}
	if c.TMDBApiKey != "" {
		u := fmt.Sprintf("https://api.themoviedb.org/3/search/multi?api_key=%s&query=%s", url.QueryEscape(c.TMDBApiKey), url.QueryEscape(q))
		return c.FetchListURL(u, "auto")
	}
	return []DiscoverItem{}, nil
}

var (
	reIMDbID     = regexp.MustCompile(`(?i)\b(tt\d{6,10})\b`)
	reTMDBURL    = regexp.MustCompile(`(?i)(?:flickledger\.com|themoviedb\.org)/(movie|tv)/(\d+)`)
	reTMDBTag    = regexp.MustCompile(`(?i)\btmdb:(\d+)\b`)
	reRatingPlus = regexp.MustCompile(`\b([5-9](?:\.\d)?)\+`)
	reYearRange  = regexp.MustCompile(`\b(19\d{2}|20\d{2})\.\.(19\d{2}|20\d{2})\b`)
	reYearPlus   = regexp.MustCompile(`\b(19\d{2}|20\d{2})\+`)
)

// ParseSmartQuery turns natural-language / operator queries (e.g. "korean thriller 2022+ 8.0+",
// "anime 2024", "tt6751668", or pasted FlickLedger/TMDB/IMDb URLs) into structured intent.
func ParseSmartQuery(raw string) SmartIntent {
	q := strings.TrimSpace(raw)
	intent := SmartIntent{RawQuery: q, Mode: "search"}

	if m := reIMDbID.FindStringSubmatch(q); len(m) > 1 {
		intent.Mode = "imdb"
		intent.IMDbID = strings.ToLower(m[1])
		return intent
	}
	if m := reTMDBURL.FindStringSubmatch(q); len(m) > 2 {
		intent.Mode = "tmdb"
		intent.Filters.Type = strings.ToLower(m[1])
		intent.TMDBID, _ = strconv.Atoi(m[2])
		return intent
	}
	if m := reTMDBTag.FindStringSubmatch(q); len(m) > 1 {
		intent.Mode = "tmdb"
		intent.TMDBID, _ = strconv.Atoi(m[1])
		return intent
	}

	lower := strings.ToLower(q)
	filters := DiscoverParams{Type: "all", Sort: "popular", Limit: 36}
	hasFilter := false
	cleaned := lower

	if m := reRatingPlus.FindStringSubmatch(cleaned); len(m) > 1 {
		filters.MinRating = m[1]
		cleaned = strings.Replace(cleaned, m[0], " ", 1)
		hasFilter = true
	}
	if m := reYearRange.FindStringSubmatch(cleaned); len(m) > 2 {
		filters.YearFrom = m[1]
		filters.YearTo = m[2]
		cleaned = strings.Replace(cleaned, m[0], " ", 1)
		hasFilter = true
	} else if m := reYearPlus.FindStringSubmatch(cleaned); len(m) > 1 {
		filters.YearFrom = m[1]
		cleaned = strings.Replace(cleaned, m[0], " ", 1)
		hasFilter = true
	}

	countryMap := map[string]string{
		"korean": "KR", "korea": "KR", "kdrama": "KR", "k-drama": "KR",
		"japanese": "JP", "japan": "JP",
		"french": "FR", "france": "FR",
		"british": "GB", "uk": "GB",
		"spanish": "ES", "spain": "ES",
		"german": "DE", "germany": "DE",
		"indian": "IN", "india": "IN", "bollywood": "IN",
		"chinese": "CN", "hong kong": "HK", "thai": "TH",
		"filipino": "PH", "philippines": "PH",
		"italian": "IT", "brazilian": "BR", "swedish": "SE", "mexican": "MX",
	}
	for k, cc := range countryMap {
		if containsWord(cleaned, k) {
			filters.Country = cc
			if k == "kdrama" || k == "k-drama" {
				filters.Type = "tv"
			}
			cleaned = removeWord(cleaned, k)
			hasFilter = true
			break
		}
	}

	genreMap := map[string]string{
		"sci-fi": "Sci-Fi", "scifi": "Sci-Fi", "thriller": "Thriller", "horror": "Horror",
		"action": "Action", "comedy": "Comedy", "drama": "Drama", "crime": "Crime",
		"romance": "Romance", "mystery": "Mystery", "fantasy": "Fantasy",
		"documentary": "Documentary", "documentaries": "Documentary", "animation": "Animation",
		"family": "Family", "adventure": "Adventure", "war": "War", "history": "History",
	}
	for k, g := range genreMap {
		if containsWord(cleaned, k) {
			filters.Genre = g
			cleaned = removeWord(cleaned, k)
			hasFilter = true
			break
		}
	}

	if containsWord(cleaned, "anime") {
		filters.Type = "anime"
		cleaned = removeWord(cleaned, "anime")
		hasFilter = true
	} else if containsWord(cleaned, "movies") || containsWord(cleaned, "movie") || containsWord(cleaned, "films") || containsWord(cleaned, "cinema") {
		filters.Type = "movie"
		for _, w := range []string{"movies", "movie", "films", "cinema"} {
			cleaned = removeWord(cleaned, w)
		}
		hasFilter = true
	} else if containsWord(cleaned, "tv") || containsWord(cleaned, "series") || containsWord(cleaned, "shows") {
		filters.Type = "tv"
		for _, w := range []string{"tv", "series", "shows"} {
			cleaned = removeWord(cleaned, w)
		}
		hasFilter = true
	}

	if containsWord(cleaned, "top rated") || containsWord(cleaned, "best") {
		filters.Sort = "rating"
		cleaned = strings.ReplaceAll(cleaned, "top rated", " ")
		cleaned = removeWord(cleaned, "best")
		hasFilter = true
	} else if containsWord(cleaned, "newest") || containsWord(cleaned, "latest") || containsWord(cleaned, "new") {
		filters.Sort = "newest"
		for _, w := range []string{"newest", "latest", "new"} {
			cleaned = removeWord(cleaned, w)
		}
		hasFilter = true
	}

	rem := strings.TrimSpace(strings.Join(strings.Fields(cleaned), " "))
	// Standalone 4-digit year left after removing filter tokens (e.g. "anime 2024")
	if hasFilter && len(rem) == 4 && (strings.HasPrefix(rem, "19") || strings.HasPrefix(rem, "20")) {
		if _, err := strconv.Atoi(rem); err == nil {
			filters.YearFrom = rem
			filters.YearTo = rem
			rem = ""
		}
	}

	intent.Filters = filters
	intent.CleanTerm = rem
	if hasFilter && rem == "" {
		intent.Mode = "discover"
	}
	return intent
}

func containsWord(s, w string) bool {
	re, err := regexp.Compile(`(?i)(^|\s)` + regexp.QuoteMeta(w) + `($|\s)`)
	if err != nil {
		return false
	}
	return re.MatchString(s)
}

func removeWord(s, w string) string {
	re, err := regexp.Compile(`(?i)(^|\s)` + regexp.QuoteMeta(w) + `($|\s)`)
	if err != nil {
		return s
	}
	return re.ReplaceAllString(s, " ")
}

func strVal(v any, def string) string {
	if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s)
	}
	return def
}

func strSliceVal(vals ...any) []string {
	for _, v := range vals {
		arr, ok := v.([]any)
		if !ok || len(arr) == 0 {
			continue
		}
		out := make([]string, 0, len(arr))
		for _, x := range arr {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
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
