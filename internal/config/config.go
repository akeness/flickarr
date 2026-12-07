package config

import (
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Port              string
	DataDir           string
	DBPath            string
	FlickLedgerURL    string
	TMDBApiKey        string
	DisableAutoDetect bool
	DisableSelfUpdate bool
	DisableAuth       bool
	Version           string
}

func Load(version string) Config {
	port := envOr("FLICKARR_PORT", envOr("PORT", "8686"))
	dataDir := envOr("FLICKARR_DATA_DIR", "./data")
	_ = os.MkdirAll(dataDir, 0o755)
	flURL := strings.TrimRight(envOr("FLICKARR_FLICKLEDGER_URL", "https://flickledger.com"), "/")
	tmdbKey := strings.TrimSpace(os.Getenv("FLICKARR_TMDB_API_KEY"))
	if tmdbKey == "" {
		tmdbKey = strings.TrimSpace(os.Getenv("TMDB_API_KEY"))
	}
	return Config{
		Port:              port,
		DataDir:           dataDir,
		DBPath:            filepath.Join(dataDir, "flickarr.db"),
		FlickLedgerURL:    flURL,
		TMDBApiKey:        tmdbKey,
		DisableAutoDetect: envBool("FLICKARR_DISABLE_AUTODETECT"),
		DisableSelfUpdate: envBool("FLICKARR_DISABLE_SELFUPDATE"),
		DisableAuth:       envBool("FLICKARR_DISABLE_AUTH"),
		Version:           version,
	}
}

func envBool(k string) bool {
	v := strings.TrimSpace(os.Getenv(k))
	return strings.EqualFold(v, "true") || v == "1"
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
