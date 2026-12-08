package playlist

import (
	"fmt"
	"strings"
	"time"

	"github.com/jetzlstorfer/plattentests-go/internal/snapshot"
)

// Target selects which Spotify playlist a run updates.
type Target string

// Supported playlist targets.
const (
	TargetTest Target = "test"
	TargetProd Target = "prod"
)

// ParseTarget normalizes value and returns it if it names a supported target.
func ParseTarget(value string) (Target, error) {
	target := Target(strings.ToLower(strings.TrimSpace(value)))
	if target != TargetTest && target != TargetProd {
		return "", fmt.Errorf("target must be test or prod")
	}
	return target, nil
}

// Status is the lifecycle state of a playlist run.
type Status string

// Playlist run states.
const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

// Request is the queue message that asks the worker to process a run.
type Request struct {
	RunID  string `json:"runId"`
	Target Target `json:"target"`
}

// Summary reports Spotify matching results for a finished run.
type Summary struct {
	TotalTracks             int      `json:"totalTracks"`
	FoundTracks             int      `json:"foundTracks"`
	SearchSuccessRate       float64  `json:"searchSuccessRate"`
	NotFound                []string `json:"notFound"`
	ComparedToProd          bool     `json:"comparedToProd"`
	NewTracksComparedToProd int      `json:"newTracksComparedToProd"`
	AlreadyInProdTracks     int      `json:"alreadyInProdTracks"`
}

// Run is the persisted state of a playlist run.
type Run struct {
	RunID         string            `json:"runId"`
	Target        Target            `json:"target"`
	Status        Status            `json:"status"`
	QueuedAt      time.Time         `json:"queuedAt"`
	EnqueuedAt    *time.Time        `json:"enqueuedAt,omitempty"`
	StartedAt     *time.Time        `json:"startedAt,omitempty"`
	FinishedAt    *time.Time        `json:"finishedAt,omitempty"`
	Summary       *Summary          `json:"summary,omitempty"`
	PlaylistID    string            `json:"playlistId,omitempty"`
	PlaylistURL   string            `json:"playlistUrl,omitempty"`
	FriendlyError string            `json:"friendlyError,omitempty"`
	Records       []snapshot.Record `json:"records,omitempty"`
}

// Idempotency maps a client idempotency key to the run it created.
type Idempotency struct {
	RunID  string `json:"runId"`
	Target Target `json:"target"`
}
