package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/akeness/flickarr/internal/api"
	"github.com/akeness/flickarr/internal/config"
	"github.com/akeness/flickarr/internal/db"
	"github.com/akeness/flickarr/internal/events"
	"github.com/akeness/flickarr/internal/metadata"
)

var Version = "0.1.0-dev"

func main() {
	cfg := config.Load(Version)
	store, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("[FlickArr] failed to open SQLite DB %s: %v", cfg.DBPath, err)
	}
	defer store.Close()

	meta := metadata.NewClient(cfg.FlickLedgerURL, cfg.TMDBApiKey)
	bus := events.NewBus()
	srv := api.NewServer(cfg, store, meta, bus)

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("[FlickArr %s] listening on http://0.0.0.0:%s (DB: %s, FlickLedger: %s)", cfg.Version, cfg.Port, cfg.DBPath, cfg.FlickLedgerURL)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[FlickArr] server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("[FlickArr] shutting down gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
