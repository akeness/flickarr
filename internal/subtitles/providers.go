package subtitles

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Settings struct {
	Languages            []string `json:"languages"` // e.g. ["en"]
	IncludeForced        bool     `json:"includeForced"`
	SkipIfPresent        bool     `json:"skipIfPresent"`
	PruneExtraSidecars   bool     `json:"pruneExtraSidecars"`
	AutoCleanAds         bool     `json:"autoCleanAds"`
	StripHI              bool     `json:"stripHi"`
	NormalizeUTF8        bool     `json:"normalizeUtf8"`
	PreferHI             bool     `json:"preferHi"`
	CustomBlockedPhrases []string `json:"customBlockedPhrases"`
	OpenSubtitlesAPIKey  string   `json:"openSubtitlesApiKey,omitempty"`
	SubDLAPIKey          string   `json:"subdlApiKey,omitempty"`
}

func DefaultSettings() Settings {
	return Settings{
		Languages:            []string{"en"},
		IncludeForced:        true,
		SkipIfPresent:        true,
		PruneExtraSidecars:   false,
		AutoCleanAds:         true,
		StripHI:              false,
		NormalizeUTF8:        true,
		PreferHI:             false,
		CustomBlockedPhrases: []string{},
	}
}

type Candidate struct {
	Provider        string `json:"provider"` // opensubtitles | subdl
	ID              string `json:"id"`
	Language        string `json:"language"`
	ReleaseName     string `json:"releaseName"`
	DownloadURL     string `json:"downloadUrl,omitempty"`
	FileID          int64  `json:"fileId,omitempty"`
	HashMatch       bool   `json:"hashMatch"`
	Forced          bool   `json:"forced"`
	HearingImpaired bool   `json:"hearingImpaired"`
	DownloadCount   int    `json:"downloadCount"`
	Score           int    `json:"score"`
}

type SearchRequest struct {
	Title    string `json:"title"`
	Year     int    `json:"year"`
	IMDbID   string `json:"imdbId"`
	FilePath string `json:"filePath"`
	Language string `json:"language"`
}

type BatchCleanReport struct {
	FilesScanned int `json:"filesScanned"`
	FilesCleaned int `json:"filesCleaned"`
	CuesRemoved  int `json:"cuesRemoved"`
	FilesPruned  int `json:"filesPruned"`
}

func Search(cfg Settings, req SearchRequest) ([]Candidate, []string) {
	lang := strings.ToLower(strings.TrimSpace(req.Language))
	if lang == "" {
		if len(cfg.Languages) > 0 {
			lang = cfg.Languages[0]
		} else {
			lang = "en"
		}
	}

	movieHash := ""
	if strings.TrimSpace(req.FilePath) != "" {
		if h, _, err := ComputeMovieHash(req.FilePath); err == nil {
			movieHash = h
		}
	}

	out := []Candidate{}
	notes := []string{}
	hc := &http.Client{Timeout: 12 * time.Second}

	if strings.TrimSpace(cfg.OpenSubtitlesAPIKey) != "" {
		res, err := searchOpenSubtitles(hc, cfg.OpenSubtitlesAPIKey, req, movieHash, lang)
		if err != nil {
			notes = append(notes, "OpenSubtitles: "+err.Error())
		} else {
			out = append(out, res...)
		}
	}
	if strings.TrimSpace(cfg.SubDLAPIKey) != "" {
		res, err := searchSubDL(hc, cfg.SubDLAPIKey, req, lang)
		if err != nil {
			notes = append(notes, "SubDL: "+err.Error())
		} else {
			out = append(out, res...)
		}
	}

	// Score candidates for best sync match
	fileBase := strings.ToLower(filepath.Base(req.FilePath))
	for i := range out {
		s := 100
		if out[i].HashMatch {
			s += 1000
		}
		rel := strings.ToLower(out[i].ReleaseName)
		if fileBase != "" {
			for _, tok := range []string{"web-dl", "bluray", "remux", "webrip", "hdtv", "2160p", "1080p", "720p", "hevc", "x265", "x264", "av1"} {
				if strings.Contains(fileBase, tok) && strings.Contains(rel, tok) {
					s += 90
				}
			}
		}
		if out[i].DownloadCount > 500 {
			s += 80
		} else if out[i].DownloadCount > 50 {
			s += 40
		}
		if out[i].HearingImpaired && !cfg.PreferHI {
			s -= 120
		}
		out[i].Score = s
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].DownloadCount > out[j].DownloadCount
	})
	return out, notes
}

func searchOpenSubtitles(hc *http.Client, apiKey string, req SearchRequest, movieHash, lang string) ([]Candidate, error) {
	q := url.Values{}
	q.Set("languages", lang)
	if movieHash != "" {
		q.Set("moviehash", movieHash)
	}
	if strings.HasPrefix(strings.ToLower(req.IMDbID), "tt") {
		q.Set("imdb_id", strings.TrimPrefix(strings.ToLower(req.IMDbID), "tt"))
	}
	if strings.TrimSpace(req.Title) != "" {
		q.Set("query", req.Title)
	}
	if req.Year > 1900 {
		q.Set("year", fmt.Sprintf("%d", req.Year))
	}
	u := "https://api.opensubtitles.com/api/v1/subtitles?" + q.Encode()
	r, _ := http.NewRequest("GET", u, nil)
	r.Header.Set("Api-Key", strings.TrimSpace(apiKey))
	r.Header.Set("User-Agent", "FlickArr v0.3")
	r.Header.Set("Accept", "application/json")
	resp, err := hc.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var doc struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				Language        string `json:"language"`
				Release         string `json:"release"`
				DownloadCount   int    `json:"download_count"`
				MovieHashMatch  bool   `json:"moviehash_match"`
				ForeignParts    bool   `json:"foreign_parts_only"`
				HearingImpaired bool   `json:"hearing_impaired"`
				Files           []struct {
					FileID   int64  `json:"file_id"`
					FileName string `json:"file_name"`
				} `json:"files"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, len(doc.Data))
	for _, d := range doc.Data {
		if len(d.Attributes.Files) == 0 {
			continue
		}
		rel := d.Attributes.Release
		if rel == "" {
			rel = d.Attributes.Files[0].FileName
		}
		out = append(out, Candidate{
			Provider:        "opensubtitles",
			ID:              d.ID,
			Language:        d.Attributes.Language,
			ReleaseName:     rel,
			FileID:          d.Attributes.Files[0].FileID,
			HashMatch:       d.Attributes.MovieHashMatch,
			Forced:          d.Attributes.ForeignParts,
			HearingImpaired: d.Attributes.HearingImpaired,
			DownloadCount:   d.Attributes.DownloadCount,
		})
	}
	return out, nil
}

func searchSubDL(hc *http.Client, apiKey string, req SearchRequest, lang string) ([]Candidate, error) {
	q := url.Values{}
	q.Set("api_key", strings.TrimSpace(apiKey))
	q.Set("languages", strings.ToUpper(lang))
	if strings.HasPrefix(strings.ToLower(req.IMDbID), "tt") {
		q.Set("imdb_id", req.IMDbID)
	} else if strings.TrimSpace(req.Title) != "" {
		q.Set("film_name", req.Title)
	}
	if req.Year > 1900 {
		q.Set("year", fmt.Sprintf("%d", req.Year))
	}
	u := "https://api.subdl.com/api/v1/subtitles?" + q.Encode()
	r, _ := http.NewRequest("GET", u, nil)
	r.Header.Set("User-Agent", "FlickArr v0.3")
	resp, err := hc.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var doc struct {
		Status    bool `json:"status"`
		Subtitles []struct {
			ReleaseName string `json:"release_name"`
			Name        string `json:"name"`
			Lang        string `json:"lang"`
			URL         string `json:"url"`
			HI          bool   `json:"hi"`
		} `json:"subtitles"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, len(doc.Subtitles))
	for i, s := range doc.Subtitles {
		if s.URL == "" {
			continue
		}
		dl := s.URL
		if strings.HasPrefix(dl, "/") {
			dl = "https://dl.subdl.com" + dl
		}
		rel := s.ReleaseName
		if rel == "" {
			rel = s.Name
		}
		out = append(out, Candidate{
			Provider:        "subdl",
			ID:              fmt.Sprintf("subdl-%d", i),
			Language:        strings.ToLower(lang),
			ReleaseName:     rel,
			DownloadURL:     dl,
			HearingImpaired: s.HI,
		})
	}
	return out, nil
}

// DownloadAndSave fetches a candidate subtitle, auto-cleans ads/credits/HI if enabled,
// and writes the Jellyfin/Plex sidecar .srt next to videoPath (if provided).
func DownloadAndSave(cfg Settings, cand Candidate, videoPath string) (string, CleanResult, error) {
	hc := &http.Client{Timeout: 20 * time.Second}
	dlURL := cand.DownloadURL

	if cand.Provider == "opensubtitles" && cand.FileID > 0 {
		body, _ := json.Marshal(map[string]any{"file_id": cand.FileID})
		req, _ := http.NewRequest("POST", "https://api.opensubtitles.com/api/v1/download", bytes.NewReader(body))
		req.Header.Set("Api-Key", strings.TrimSpace(cfg.OpenSubtitlesAPIKey))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "FlickArr v0.3")
		resp, err := hc.Do(req)
		if err != nil {
			return "", CleanResult{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return "", CleanResult{}, fmt.Errorf("OpenSubtitles download returned HTTP %d", resp.StatusCode)
		}
		var dlDoc struct {
			Link string `json:"link"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&dlDoc); err != nil || dlDoc.Link == "" {
			return "", CleanResult{}, fmt.Errorf("no download link returned by OpenSubtitles")
		}
		dlURL = dlDoc.Link
	}
	if dlURL == "" {
		return "", CleanResult{}, fmt.Errorf("missing subtitle download URL")
	}

	r, _ := http.NewRequest("GET", dlURL, nil)
	r.Header.Set("User-Agent", "FlickArr v0.3")
	resp, err := hc.Do(r)
	if err != nil {
		return "", CleanResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", CleanResult{}, fmt.Errorf("subtitle download returned HTTP %d", resp.StatusCode)
	}
	rawBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return "", CleanResult{}, err
	}
	rawText, err := extractSRTBytes(rawBytes)
	if err != nil {
		return "", CleanResult{}, err
	}

	cleaned := Clean(rawText, CleanOptions{
		RemoveAds:            cfg.AutoCleanAds,
		StripHI:              cfg.StripHI,
		NormalizeUTF8:        cfg.NormalizeUTF8,
		CustomBlockedPhrases: cfg.CustomBlockedPhrases,
	})
	finalText := rawText
	if cfg.AutoCleanAds || cfg.StripHI || cfg.NormalizeUTF8 {
		finalText = cleaned.Cleaned
	}

	savedPath := ""
	if strings.TrimSpace(videoPath) != "" {
		ext := filepath.Ext(videoPath)
		stem := strings.TrimSuffix(videoPath, ext)
		lang := strings.ToLower(strings.TrimSpace(cand.Language))
		if lang == "" {
			lang = "en"
		}
		suffix := "." + lang
		if cand.Forced {
			suffix += ".forced"
		}
		savedPath = stem + suffix + ".srt"
		if err := os.WriteFile(savedPath, []byte(finalText), 0o644); err != nil {
			return "", cleaned, err
		}
	}
	return savedPath, cleaned, nil
}

func extractSRTBytes(data []byte) (string, error) {
	// Detect ZIP archive (SubDL returns .zip archives)
	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return "", err
		}
		for _, f := range zr.File {
			low := strings.ToLower(f.Name)
			if strings.HasSuffix(low, ".srt") || strings.HasSuffix(low, ".vtt") {
				rc, err := f.Open()
				if err != nil {
					continue
				}
				b, _ := io.ReadAll(io.LimitReader(rc, 4*1024*1024))
				_ = rc.Close()
				return string(b), nil
			}
		}
		return "", fmt.Errorf("zip archive contained no .srt or .vtt file")
	}
	return string(data), nil
}

// BatchCleanRoots cleans existing .srt sidecars across root folders and optionally prunes unwanted language sidecars.
func BatchCleanRoots(cfg Settings, roots []string) BatchCleanReport {
	return BatchCleanRootsWithProgress(cfg, roots, nil)
}

func BatchCleanRootsWithProgress(cfg Settings, roots []string, onProgress func(done, total int, detail string)) BatchCleanReport {
	rep := BatchCleanReport{}
	wanted := map[string]bool{}
	for _, l := range cfg.Languages {
		wanted[strings.ToLower(strings.TrimSpace(l))] = true
	}

	// Pre-collect .srt files so we can report accurate done/total and live ETA.
	var files []string
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(strings.ToLower(d.Name()), ".srt") {
				files = append(files, p)
			}
			return nil
		})
	}
	total := len(files)
	if onProgress != nil {
		onProgress(0, total, "")
	}

	for i, p := range files {
		name := filepath.Base(p)
		low := strings.ToLower(name)
		rep.FilesScanned++
		if cfg.PruneExtraSidecars && len(wanted) > 0 {
			if lang := detectSidecarLang(low); lang != "" && !wanted[lang] {
				if os.Remove(p) == nil {
					rep.FilesPruned++
					if onProgress != nil {
						onProgress(i+1, total, name)
					}
					continue
				}
			}
		}
		raw, err := os.ReadFile(p)
		if err == nil {
			res := Clean(string(raw), CleanOptions{
				RemoveAds:            cfg.AutoCleanAds,
				StripHI:              cfg.StripHI,
				NormalizeUTF8:        cfg.NormalizeUTF8,
				CustomBlockedPhrases: cfg.CustomBlockedPhrases,
			})
			if res.RemovedCues > 0 {
				if os.WriteFile(p, []byte(res.Cleaned), 0o644) == nil {
					rep.FilesCleaned++
					rep.CuesRemoved += res.RemovedCues
				}
			}
		}
		if onProgress != nil {
			onProgress(i+1, total, name)
		}
	}
	return rep
}

func detectSidecarLang(lowerName string) string {
	base := strings.TrimSuffix(lowerName, ".srt")
	base = strings.TrimSuffix(base, ".forced")
	base = strings.TrimSuffix(base, ".hi")
	base = strings.TrimSuffix(base, ".sdh")
	parts := strings.Split(base, ".")
	if len(parts) < 2 {
		return ""
	}
	cand := parts[len(parts)-1]
	if len(cand) == 2 || len(cand) == 3 {
		for _, r := range cand {
			if r < 'a' || r > 'z' {
				return ""
			}
		}
		return cand
	}
	return ""
}
