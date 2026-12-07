package migrate

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/akeness/flickarr/internal/db"
)

type Request struct {
	Kind           string `json:"kind"` // radarr | sonarr
	URL            string `json:"url"`
	APIKey         string `json:"apiKey"`
	QualityProfile string `json:"qualityProfile"`
	ImportRoots    bool   `json:"importRoots"`
	DryRun         bool   `json:"dryRun"`
}

type Summary struct {
	Kind           string   `json:"kind"`
	AppVersion     string   `json:"appVersion,omitempty"`
	TotalFound     int      `json:"totalFound"`
	Imported       int      `json:"imported"`
	AvailableCount int      `json:"availableCount"`
	WantedCount    int      `json:"wantedCount"`
	AnimeCount     int      `json:"animeCount"`
	RootsFound     int      `json:"rootsFound"`
	RootsImported  int      `json:"rootsImported"`
	SampleTitles   []string `json:"sampleTitles"`
	DryRun         bool     `json:"dryRun"`
}

func RunArrMigration(store *db.Store, req Request) (Summary, error) {
	return RunArrMigrationWithProgress(store, req, nil)
}

func RunArrMigrationWithProgress(store *db.Store, req Request, onProgress func(stage string, done, total int, detail string)) (Summary, error) {
	report := func(stage string, done, total int, detail string) {
		if onProgress != nil {
			onProgress(stage, done, total, detail)
		}
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind != "radarr" && kind != "sonarr" {
		return Summary{}, fmt.Errorf("kind must be radarr or sonarr")
	}
	base := strings.TrimRight(strings.TrimSpace(req.URL), "/")
	if base == "" {
		return Summary{}, fmt.Errorf("url is required")
	}
	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" && (strings.HasPrefix(base, "http://127.0.0.1:") || strings.HasPrefix(base, "http://localhost:")) {
		// Strictly server-side local key lookup (never returned to the browser)
		hcInit := &http.Client{Timeout: 4 * time.Second}
		if resp, err := hcInit.Get(base + "/initialize.json"); err == nil {
			defer resp.Body.Close()
			var initDoc struct {
				APIKey string `json:"apiKey"`
			}
			if json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&initDoc) == nil {
				apiKey = strings.TrimSpace(initDoc.APIKey)
			}
		}
	}
	if apiKey == "" {
		return Summary{}, fmt.Errorf("apiKey is required (paste from %s → Settings → General)", kind)
	}
	if req.QualityProfile == "" {
		req.QualityProfile = "balanced-1080p"
	}

	hc := &http.Client{Timeout: 20 * time.Second}
	get := func(path string, target any) error {
		r, err := http.NewRequest("GET", base+path, nil)
		if err != nil {
			return err
		}
		r.Header.Set("X-Api-Key", apiKey)
		r.Header.Set("Accept", "application/json")
		resp, err := hc.Do(r)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return fmt.Errorf("%s rejected API key (HTTP %d)", kind, resp.StatusCode)
		}
		if resp.StatusCode >= 400 {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return fmt.Errorf("%s returned HTTP %d: %s", kind, resp.StatusCode, strings.TrimSpace(string(body)))
		}
		return json.NewDecoder(resp.Body).Decode(target)
	}

	sum := Summary{Kind: kind, DryRun: req.DryRun, SampleTitles: []string{}}

	// Read app status
	report("Connecting to "+strings.Title(kind), 0, 0, base)
	var sysStatus struct {
		Version string `json:"version"`
		AppName string `json:"appName"`
	}
	if err := get("/api/v3/system/status", &sysStatus); err != nil {
		return sum, err
	}
	sum.AppVersion = sysStatus.Version

	// Optional root folder import
	var roots []struct {
		Path string `json:"path"`
	}
	if err := get("/api/v3/rootfolder", &roots); err == nil {
		sum.RootsFound = len(roots)
		if req.ImportRoots && !req.DryRun {
			mt := "movie"
			if kind == "sonarr" {
				mt = "tv"
			}
			for _, rf := range roots {
				if strings.TrimSpace(rf.Path) == "" {
					continue
				}
				if _, err := store.AddRootFolder(db.RootFolder{MediaType: mt, Path: rf.Path, Hardlink: true}); err == nil {
					sum.RootsImported++
				}
			}
		}
	}

	if kind == "radarr" {
		var movies []struct {
			Title          string   `json:"title"`
			Year           int      `json:"year"`
			TMDBID         int      `json:"tmdbId"`
			IMDbID         string   `json:"imdbId"`
			Overview       string   `json:"overview"`
			Genres         []string `json:"genres"`
			Monitored      bool     `json:"monitored"`
			HasFile        bool     `json:"hasFile"`
			RootFolderPath string   `json:"rootFolderPath"`
			SizeOnDisk     int64    `json:"sizeOnDisk"`
			Images         []struct {
				CoverType string `json:"coverType"`
				RemoteURL string `json:"remoteUrl"`
			} `json:"images"`
			MovieFile *struct {
				Path    string `json:"path"`
				Size    int64  `json:"size"`
				Quality struct {
					Quality struct {
						Name string `json:"name"`
					} `json:"quality"`
				} `json:"quality"`
			} `json:"movieFile"`
			Ratings struct {
				IMDb struct {
					Value float64 `json:"value"`
				} `json:"imdb"`
				TMDB struct {
					Value float64 `json:"value"`
				} `json:"tmdb"`
			} `json:"ratings"`
		}
		report("Fetching movies from Radarr", 0, 0, base)
		if err := get("/api/v3/movie", &movies); err != nil {
			return sum, err
		}
		sum.TotalFound = len(movies)
		toImport := make([]db.LibraryItem, 0, len(movies))
		for _, m := range movies {
			if m.TMDBID <= 0 || m.Title == "" {
				continue
			}
			if len(sum.SampleTitles) < 8 {
				sum.SampleTitles = append(sum.SampleTitles, fmt.Sprintf("%s (%d)", m.Title, m.Year))
			}
			status := "wanted"
			filePath, fileQual := "", ""
			fileSize := m.SizeOnDisk
			if m.HasFile {
				status = "available"
				sum.AvailableCount++
				if m.MovieFile != nil {
					filePath = m.MovieFile.Path
					fileQual = m.MovieFile.Quality.Quality.Name
					if m.MovieFile.Size > 0 {
						fileSize = m.MovieFile.Size
					}
				}
			} else {
				sum.WantedCount++
			}
			poster := ""
			for _, img := range m.Images {
				if img.CoverType == "poster" && img.RemoteURL != "" {
					poster = img.RemoteURL
					break
				}
			}
			rating := m.Ratings.IMDb.Value
			if rating == 0 {
				rating = m.Ratings.TMDB.Value
			}
			shelf := store.MatchShelf("movie", nil, "", m.Genres)
			if !req.DryRun {
				toImport = append(toImport, db.LibraryItem{
					MediaType:      "movie",
					TMDBID:         m.TMDBID,
					IMDbID:         m.IMDbID,
					Title:          m.Title,
					Year:           m.Year,
					PosterURL:      poster,
					Overview:       m.Overview,
					Rating:         rating,
					Status:         status,
					Monitored:      m.Monitored,
					QualityProfile: req.QualityProfile,
					ShelfSlug:      shelf.Slug,
					Genres:         strings.Join(m.Genres, ", "),
					RootFolder:     m.RootFolderPath,
					FilePath:       filePath,
					FileQuality:    fileQual,
					FileSizeBytes:  fileSize,
				})
			}
		}
		if !req.DryRun && len(toImport) > 0 {
			n, err := store.BulkUpsertLibraryItems(toImport, func(done, total int, cur string) {
				report("Importing Radarr movies", done, total, cur)
			})
			sum.Imported = n
			if err != nil {
				return sum, err
			}
		}
	} else {
		var series []struct {
			Title          string   `json:"title"`
			Year           int      `json:"year"`
			TVDBID         int      `json:"tvdbId"`
			TMDBID         int      `json:"tmdbId"`
			IMDbID         string   `json:"imdbId"`
			Overview       string   `json:"overview"`
			SeriesType     string   `json:"seriesType"` // standard | anime | daily
			Genres         []string `json:"genres"`
			Monitored      bool     `json:"monitored"`
			RootFolderPath string   `json:"rootFolderPath"`
			Path           string   `json:"path"`
			Images         []struct {
				CoverType string `json:"coverType"`
				RemoteURL string `json:"remoteUrl"`
			} `json:"images"`
			Ratings struct {
				Value float64 `json:"value"`
			} `json:"ratings"`
			Statistics struct {
				EpisodeFileCount int   `json:"episodeFileCount"`
				SizeOnDisk       int64 `json:"sizeOnDisk"`
			} `json:"statistics"`
		}
		report("Fetching series from Sonarr", 0, 0, base)
		if err := get("/api/v3/series", &series); err != nil {
			return sum, err
		}
		sum.TotalFound = len(series)
		toImport := make([]db.LibraryItem, 0, len(series))
		for _, s := range series {
			id := s.TMDBID
			if id <= 0 {
				id = s.TVDBID
			}
			if id <= 0 || s.Title == "" {
				continue
			}
			if len(sum.SampleTitles) < 8 {
				sum.SampleTitles = append(sum.SampleTitles, fmt.Sprintf("%s (%d)", s.Title, s.Year))
			}
			status := "wanted"
			if s.Statistics.EpisodeFileCount > 0 {
				status = "available"
				sum.AvailableCount++
			} else {
				sum.WantedCount++
			}
			poster := ""
			for _, img := range s.Images {
				if img.CoverType == "poster" && img.RemoteURL != "" {
					poster = img.RemoteURL
					break
				}
			}
			isAnime := strings.EqualFold(s.SeriesType, "anime")
			shelfSlug := ""
			prof := req.QualityProfile
			if isAnime {
				sum.AnimeCount++
				shelfSlug = "anime"
				prof = "anime-dual-audio"
			} else {
				shelfSlug = store.MatchShelf("tv", nil, "", s.Genres).Slug
			}
			if !req.DryRun {
				toImport = append(toImport, db.LibraryItem{
					MediaType:      "tv",
					TMDBID:         id,
					IMDbID:         s.IMDbID,
					Title:          s.Title,
					Year:           s.Year,
					PosterURL:      poster,
					Overview:       s.Overview,
					Rating:         s.Ratings.Value,
					Status:         status,
					Monitored:      s.Monitored,
					QualityProfile: prof,
					ShelfSlug:      shelfSlug,
					Genres:         strings.Join(s.Genres, ", "),
					RootFolder:     s.RootFolderPath,
					FilePath:       s.Path,
					FileSizeBytes:  s.Statistics.SizeOnDisk,
				})
			}
		}
		if !req.DryRun && len(toImport) > 0 {
			n, err := store.BulkUpsertLibraryItems(toImport, func(done, total int, cur string) {
				report("Importing Sonarr series", done, total, cur)
			})
			sum.Imported = n
			if err != nil {
				return sum, err
			}
		}
	}

	return sum, nil
}
