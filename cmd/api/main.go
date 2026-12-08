package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jetzlstorfer/plattentests-go/internal/observability"
	"github.com/jetzlstorfer/plattentests-go/internal/store"
	"github.com/kelseyhightower/envconfig"
)

type configuration struct {
	StorageAccount    string `envconfig:"AZ_ACCOUNT" required:"true"`
	SnapshotContainer string `envconfig:"SNAPSHOT_CONTAINER" required:"true"`
	RunsContainer     string `envconfig:"RUNS_CONTAINER" required:"true"`
	PlaylistQueue     string `envconfig:"PLAYLIST_QUEUE" required:"true"`
	AllowedUsers      string `envconfig:"PLAYLIST_ALLOWED_USERS" required:"true"`
	PWAOrigin         string `envconfig:"PWA_ORIGIN" required:"true"`
	Port              string `envconfig:"PORT" default:"8080"`
}

func main() {
	observability.ConfigureLogging("plattentests-api")
	if err := run(); err != nil {
		slog.Error("API startup failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	var config configuration
	if err := envconfig.Process("", &config); err != nil {
		return fmt.Errorf("load API configuration: %w", err)
	}
	snapshots, err := store.NewAzureBlobStore(config.StorageAccount, config.SnapshotContainer)
	if err != nil {
		return fmt.Errorf("create snapshot store: %w", err)
	}
	runs, err := store.NewAzureBlobStore(config.StorageAccount, config.RunsContainer)
	if err != nil {
		return fmt.Errorf("create run store: %w", err)
	}
	queue, err := store.NewAzureQueue(config.StorageAccount, config.PlaylistQueue)
	if err != nil {
		return fmt.Errorf("create playlist queue: %w", err)
	}
	engine := newAPI(config.PWAOrigin, config.AllowedUsers, snapshots, runs, queue)
	server := &http.Server{
		Addr:              ":" + strings.TrimPrefix(config.Port, ":"),
		Handler:           engine,
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("starting API server", "address", server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("serve API: %w", err)
	}
	return nil
}

func newAPI(origin, allowedUsers string, snapshots, runs store.BlobStore, queue store.MessageQueue) *gin.Engine {
	engine := gin.New()
	_ = engine.SetTrustedProxies(nil)
	engine.Use(gin.Recovery(), corsMiddleware(origin), noStoreMiddleware())
	engine.GET("/healthz", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	api := &apiServer{
		snapshots:   snapshots,
		runs:        runs,
		queue:       queue,
		allowed:     parseAllowedUsers(allowedUsers),
		rateLimiter: newSearchRateLimiter(),
	}
	engine.GET("/api/snapshots/current", api.getCurrentSnapshot)
	engine.GET("/api/snapshots/data", api.getSnapshotData)
	engine.GET("/api/playlist-runs/latest", api.getLatestPlaylistRun)
	engine.GET("/api/playlist-runs/:runId", api.getPlaylistRun)
	engine.GET("/api/search", api.search)
	engine.POST("/api/playlist-runs", api.createPlaylistRun)
	return engine
}
