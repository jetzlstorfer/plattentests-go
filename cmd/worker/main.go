package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jetzlstorfer/plattentests-go/cmd/crawler"
	"github.com/jetzlstorfer/plattentests-go/cmd/creator"
	"github.com/jetzlstorfer/plattentests-go/internal/auth"
	"github.com/jetzlstorfer/plattentests-go/internal/observability"
	"github.com/jetzlstorfer/plattentests-go/internal/playlist"
	"github.com/jetzlstorfer/plattentests-go/internal/snapshot"
	"github.com/jetzlstorfer/plattentests-go/internal/store"
	"github.com/kelseyhightower/envconfig"
)

type configuration struct {
	Task              string `envconfig:"WORKER_TASK" required:"true"`
	StorageAccount    string `envconfig:"AZ_ACCOUNT" required:"true"`
	SnapshotContainer string `envconfig:"SNAPSHOT_CONTAINER"`
	RunsContainer     string `envconfig:"RUNS_CONTAINER"`
	PlaylistQueue     string `envconfig:"PLAYLIST_QUEUE"`
	PlaylistID        string `envconfig:"PLAYLIST_ID"`
	ProdPlaylistID    string `envconfig:"PLAYLIST_ID_PROD"`
}

func main() {
	observability.ConfigureLogging("plattentests-worker")
	if err := run(); err != nil {
		slog.Error("worker task failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	var config configuration
	if err := envconfig.Process("", &config); err != nil {
		return fmt.Errorf("load worker configuration: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(config.Task)) {
	case "ingest":
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return runIngest(ctx, config)
	case "playlist":
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		return runPlaylist(ctx, config)
	default:
		return fmt.Errorf("unsupported WORKER_TASK %q", config.Task)
	}
}

func runIngest(ctx context.Context, config configuration) error {
	if config.SnapshotContainer == "" {
		return fmt.Errorf("SNAPSHOT_CONTAINER is required for ingest")
	}
	blobs, err := store.NewAzureBlobStore(config.StorageAccount, config.SnapshotContainer)
	if err != nil {
		return fmt.Errorf("create snapshot store: %w", err)
	}

	slog.InfoContext(ctx, "starting weekly highlights ingest")
	records, err := crawler.GetRecordsOfTheWeekSafeContext(ctx)
	if err != nil {
		return fmt.Errorf("crawl weekly highlights: %w", err)
	}
	value, err := snapshot.New(records, time.Now())
	if err != nil {
		return fmt.Errorf("build snapshot: %w", err)
	}
	pointer, err := store.PublishSnapshot(ctx, blobs, value)
	if err != nil {
		return fmt.Errorf("publish snapshot: %w", err)
	}
	slog.InfoContext(ctx, "weekly highlights ingest completed",
		"revision", pointer.Revision,
		"week_id", pointer.WeekID,
		"record_count", pointer.RecordCount,
		"data_path", pointer.DataPath,
	)
	return nil
}

func runPlaylist(ctx context.Context, config configuration) error {
	if config.SnapshotContainer == "" || config.RunsContainer == "" || config.PlaylistQueue == "" {
		return fmt.Errorf("SNAPSHOT_CONTAINER, RUNS_CONTAINER, and PLAYLIST_QUEUE are required for playlist runs")
	}
	queue, err := store.NewAzureQueue(config.StorageAccount, config.PlaylistQueue)
	if err != nil {
		return fmt.Errorf("create playlist queue: %w", err)
	}
	message, err := queue.Receive(ctx, 30*time.Minute)
	if err != nil {
		return err
	}
	if message == nil {
		slog.InfoContext(ctx, "no playlist messages available")
		return nil
	}
	var request playlist.Request
	if err := json.Unmarshal(message.Body, &request); err != nil {
		if deleteErr := queue.Delete(ctx, *message); deleteErr != nil {
			return fmt.Errorf("discard invalid queue message: %w", deleteErr)
		}
		return fmt.Errorf("decode playlist queue message: %w", err)
	}
	target, err := playlist.ParseTarget(string(request.Target))
	if err != nil || !playlist.ValidRunID(request.RunID) {
		if deleteErr := queue.Delete(ctx, *message); deleteErr != nil {
			return fmt.Errorf("discard invalid playlist request: %w", deleteErr)
		}
		return fmt.Errorf("invalid playlist queue request")
	}

	runs, err := store.NewAzureBlobStore(config.StorageAccount, config.RunsContainer)
	if err != nil {
		return fmt.Errorf("create run store: %w", err)
	}
	runData, runETag, err := runs.Read(ctx, playlist.RunPath(request.RunID))
	if errors.Is(err, store.ErrNotFound) {
		if deleteErr := queue.Delete(ctx, *message); deleteErr != nil {
			return fmt.Errorf("discard orphan playlist message: %w", deleteErr)
		}
		return fmt.Errorf("playlist run %s does not exist", request.RunID)
	}
	if err != nil {
		return fmt.Errorf("read playlist run: %w", err)
	}
	var run playlist.Run
	if err := json.Unmarshal(runData, &run); err != nil {
		return fmt.Errorf("decode playlist run: %w", err)
	}
	if run.Target != target {
		return fmt.Errorf("playlist run target does not match queue message")
	}
	if run.Status == playlist.StatusSucceeded || run.Status == playlist.StatusFailed {
		return completeQueueMessage(ctx, queue, runs, *message, run)
	}
	if run.Status == playlist.StatusRunning {
		if run.StartedAt != nil && time.Since(*run.StartedAt) < 20*time.Minute {
			return queue.Delete(ctx, *message)
		}
		return finishPlaylistFailure(ctx, queue, runs, *message, run, "The run stopped before its result could be confirmed. Check Spotify before retrying.")
	}

	playlistID := strings.TrimSpace(config.PlaylistID)
	if target == playlist.TargetProd {
		playlistID = strings.TrimSpace(config.ProdPlaylistID)
	}
	if playlistID == "" {
		return finishPlaylistFailure(ctx, queue, runs, *message, run, "The configured playlist is unavailable.")
	}

	startedAt := time.Now().UTC()
	run.Status = playlist.StatusRunning
	run.StartedAt = &startedAt
	if err := saveRunWithCondition(ctx, runs, run, store.WriteCondition{ETag: runETag}); err != nil {
		if errors.Is(err, store.ErrPreconditionFailed) {
			latestData, _, readErr := runs.Read(ctx, playlist.RunPath(request.RunID))
			if readErr != nil {
				return fmt.Errorf("read playlist run after claim race: %w", readErr)
			}
			var latest playlist.Run
			if unmarshalErr := json.Unmarshal(latestData, &latest); unmarshalErr != nil {
				return fmt.Errorf("decode playlist run after claim race: %w", unmarshalErr)
			}
			if latest.Status == playlist.StatusRunning || latest.Status == playlist.StatusSucceeded || latest.Status == playlist.StatusFailed {
				return queue.Delete(ctx, *message)
			}
		}
		return fmt.Errorf("mark playlist run as started: %w", err)
	}

	if err := runIngest(ctx, config); err != nil {
		slog.ErrorContext(ctx, "refresh highlights before playlist run failed", "run_id", run.RunID, "error", err)
		return finishPlaylistFailure(ctx, queue, runs, *message, run, "Could not refresh the latest highlights before creating the playlist.")
	}
	snapshots, err := store.NewAzureBlobStore(config.StorageAccount, config.SnapshotContainer)
	if err != nil {
		return finishPlaylistFailure(ctx, queue, runs, *message, run, "Could not load the latest highlights.")
	}
	value, _, err := store.LoadCurrentSnapshot(ctx, snapshots)
	if err != nil {
		slog.ErrorContext(ctx, "could not load current highlights for playlist", "run_id", run.RunID, "error", err)
		return finishPlaylistFailure(ctx, queue, runs, *message, run, "Could not load the latest highlights.")
	}

	slog.InfoContext(ctx, "starting playlist run", "run_id", run.RunID, "target", run.Target, "revision", value.Revision)
	result, err := creator.CreatePlaylistWithRecords(ctx, playlistID, value.ToCrawlerRecords())
	if err != nil {
		slog.ErrorContext(ctx, "playlist run failed", "run_id", run.RunID, "error", err)
		return finishPlaylistFailure(ctx, queue, runs, *message, run, playlistFailureMessage(err))
	}
	recordSnapshot, err := snapshot.New(result.Records, time.Now())
	if err != nil {
		return fmt.Errorf("convert playlist results: %w", err)
	}
	finishedAt := time.Now().UTC()
	run.Status = playlist.StatusSucceeded
	run.FinishedAt = &finishedAt
	run.PlaylistID = result.PlaylistID
	run.PlaylistURL = "https://open.spotify.com/playlist/" + result.PlaylistID
	run.Summary = &playlist.Summary{
		TotalTracks:             result.TotalTracks,
		FoundTracks:             result.FoundTracks,
		SearchSuccessRate:       result.SearchSuccessRate,
		NotFound:                result.NotFound,
		ComparedToProd:          result.ComparedToProd,
		NewTracksComparedToProd: result.NewTracksComparedToProd,
		AlreadyInProdTracks:     result.AlreadyInProdTracks,
	}
	run.Records = recordSnapshot.Records
	return completeQueueMessage(ctx, queue, runs, *message, run)
}

func playlistFailureMessage(err error) string {
	if errors.Is(err, auth.ErrSpotifyReauthorizationRequired) {
		return "Spotify authorization expired or was revoked. The administrator must reconnect Spotify before retrying."
	}
	return "Playlist creation failed. Please try again later."
}

func finishPlaylistFailure(ctx context.Context, queue store.MessageQueue, runs store.BlobStore, message store.QueueMessage, run playlist.Run, messageText string) error {
	finishedAt := time.Now().UTC()
	run.Status = playlist.StatusFailed
	run.FinishedAt = &finishedAt
	run.FriendlyError = messageText
	return completeQueueMessage(ctx, queue, runs, message, run)
}

func completeQueueMessage(ctx context.Context, queue store.MessageQueue, runs store.BlobStore, message store.QueueMessage, run playlist.Run) error {
	if err := saveRun(ctx, runs, run); err != nil {
		return fmt.Errorf("save completed playlist run: %w", err)
	}
	latest, err := json.Marshal(playlist.LatestRun{RunID: run.RunID})
	if err != nil {
		return fmt.Errorf("encode latest playlist run: %w", err)
	}
	if _, err := runs.Write(ctx, playlist.LatestRunPath(run.Target), latest, store.WriteCondition{}); err != nil {
		return fmt.Errorf("publish latest playlist run: %w", err)
	}
	if err := queue.Delete(ctx, message); err != nil {
		return fmt.Errorf("acknowledge playlist queue message: %w", err)
	}
	return nil
}

func saveRun(ctx context.Context, runs store.BlobStore, run playlist.Run) error {
	return saveRunWithCondition(ctx, runs, run, store.WriteCondition{})
}

func saveRunWithCondition(ctx context.Context, runs store.BlobStore, run playlist.Run, condition store.WriteCondition) error {
	data, err := json.Marshal(run)
	if err != nil {
		return fmt.Errorf("encode playlist run: %w", err)
	}
	if _, err := runs.Write(ctx, playlist.RunPath(run.RunID), data, condition); err != nil {
		return err
	}
	return nil
}
