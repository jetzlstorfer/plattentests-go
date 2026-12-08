package playlist

import (
	"fmt"
	"strings"
	"time"

	"github.com/jetzlstorfer/plattentests-go/internal/snapshot"
)

type Target string

const (
	TargetTest Target = "test"
	TargetProd Target = "prod"
)

func ParseTarget(value string) (Target, error) {
	target := Target(strings.ToLower(strings.TrimSpace(value)))
	if target != TargetTest && target != TargetProd {
		return "", fmt.Errorf("target must be test or prod")
	}
	return target, nil
}

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

type Request struct {
	RunID  string `json:"runId"`
	Target Target `json:"target"`
}

type Summary struct {
	TotalTracks             int      `json:"totalTracks"`
	FoundTracks             int      `json:"foundTracks"`
	SearchSuccessRate       float64  `json:"searchSuccessRate"`
	NotFound                []string `json:"notFound"`
	ComparedToProd          bool     `json:"comparedToProd"`
	NewTracksComparedToProd int      `json:"newTracksComparedToProd"`
	AlreadyInProdTracks     int      `json:"alreadyInProdTracks"`
}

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

type Idempotency struct {
	RunID  string `json:"runId"`
	Target Target `json:"target"`
}
