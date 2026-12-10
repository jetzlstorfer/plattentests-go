package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jetzlstorfer/plattentests-go/cmd/crawler"
	"github.com/jetzlstorfer/plattentests-go/internal/playlist"
	"github.com/jetzlstorfer/plattentests-go/internal/store"
)

type apiServer struct {
	snapshots   store.BlobStore
	runs        store.BlobStore
	queue       store.MessageQueue
	allowed     map[string]struct{}
	rateLimiter *searchRateLimiter
}

type searchRateLimiter struct {
	mu       sync.Mutex
	requests map[string][]time.Time
}

func newSearchRateLimiter() *searchRateLimiter {
	return &searchRateLimiter{requests: make(map[string][]time.Time)}
}

func (l *searchRateLimiter) allow(key string, now time.Time) bool {
	const maxRequests = 30
	const window = time.Minute
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-window)
	active := l.requests[key][:0]
	for _, requestAt := range l.requests[key] {
		if requestAt.After(cutoff) {
			active = append(active, requestAt)
		}
	}
	if len(active) >= maxRequests {
		l.requests[key] = active
		return false
	}
	l.requests[key] = append(active, now)
	if len(l.requests) > 2048 {
		for ip, timestamps := range l.requests {
			if len(timestamps) == 0 || !timestamps[len(timestamps)-1].After(cutoff) {
				delete(l.requests, ip)
			}
		}
	}
	return true
}

func parseAllowedUsers(value string) map[string]struct{} {
	allowed := make(map[string]struct{})
	for _, identity := range strings.Split(value, ",") {
		identity = strings.ToLower(strings.TrimSpace(identity))
		if identity != "" {
			allowed[identity] = struct{}{}
		}
	}
	return allowed
}

func (a *apiServer) getCurrentSnapshot(c *gin.Context) {
	data, etag, err := a.snapshots.Read(c.Request.Context(), "snapshots/current.json")
	if err != nil {
		writeBlobError(c, err)
		return
	}
	c.Header("ETag", etag)
	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", data)
}

func (a *apiServer) getSnapshotData(c *gin.Context) {
	name := c.Query("path")
	if !strings.HasPrefix(name, "snapshots/weeks/") || strings.Contains(name, "..") || strings.Contains(name, "\\") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid snapshot path"})
		return
	}
	data, etag, err := a.snapshots.Read(c.Request.Context(), name)
	if err != nil {
		writeBlobError(c, err)
		return
	}
	c.Header("ETag", etag)
	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", data)
}

func (a *apiServer) getPlaylistRun(c *gin.Context) {
	runID := c.Param("runId")
	if !playlist.ValidRunID(runID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid run identifier"})
		return
	}
	data, _, err := a.runs.Read(c.Request.Context(), playlist.RunPath(runID))
	if err != nil {
		writeBlobError(c, err)
		return
	}
	var result playlist.Run
	if err := json.Unmarshal(data, &result); err != nil {
		slog.ErrorContext(c.Request.Context(), "stored playlist run is invalid", "run_id", runID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "playlist run is unavailable"})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (a *apiServer) getLatestPlaylistRun(c *gin.Context) {
	target, err := playlist.ParseTarget(c.Query("target"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	data, _, err := a.runs.Read(c.Request.Context(), playlist.LatestRunPath(target))
	if err != nil {
		writeBlobError(c, err)
		return
	}
	var pointer playlist.LatestRun
	if err := json.Unmarshal(data, &pointer); err != nil || !playlist.ValidRunID(pointer.RunID) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "latest playlist run is unavailable"})
		return
	}
	runData, _, err := a.runs.Read(c.Request.Context(), playlist.RunPath(pointer.RunID))
	if err != nil {
		writeBlobError(c, err)
		return
	}
	var run playlist.Run
	if err := json.Unmarshal(runData, &run); err != nil || run.RunID != pointer.RunID || run.Target != target {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "latest playlist run is unavailable"})
		return
	}
	c.JSON(http.StatusOK, run)
}

func (a *apiServer) search(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	if len(query) > 120 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "query is too long"})
		return
	}
	if !a.rateLimiter.allow(clientIP(c), time.Now()) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "search rate limit exceeded"})
		return
	}
	records, err := crawler.Search(c.Request.Context(), query)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "archive search failed", "error", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "archive search is unavailable"})
		return
	}
	if records == nil {
		records = []crawler.Record{}
	}
	c.JSON(http.StatusOK, records)
}

// authorizePrincipal matches the Easy Auth object ID or principal name against
// the allow-list and returns the stable identity used for idempotency.
func (a *apiServer) authorizePrincipal(c *gin.Context) (string, int) {
	id := strings.ToLower(strings.TrimSpace(c.GetHeader("X-MS-CLIENT-PRINCIPAL-ID")))
	name := strings.ToLower(strings.TrimSpace(c.GetHeader("X-MS-CLIENT-PRINCIPAL-NAME")))
	if id == "" && name == "" {
		return "", http.StatusUnauthorized
	}
	_, idAllowed := a.allowed[id]
	_, nameAllowed := a.allowed[name]
	if (id == "" || !idAllowed) && (name == "" || !nameAllowed) {
		slog.Warn("playlist request from principal outside allow-list", "principal_id", id)
		return "", http.StatusForbidden
	}
	if id != "" {
		return id, http.StatusOK
	}
	return name, http.StatusOK
}

func (a *apiServer) createPlaylistRun(c *gin.Context) {
	principal, status := a.authorizePrincipal(c)
	switch status {
	case http.StatusUnauthorized:
		c.JSON(http.StatusUnauthorized, gin.H{"error": "sign in to create a playlist"})
		return
	case http.StatusForbidden:
		c.JSON(http.StatusForbidden, gin.H{"error": "your account is not allowed to create playlists"})
		return
	}
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempotencyKey == "" || len(idempotencyKey) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "a valid Idempotency-Key header is required"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var input struct {
		Target string `json:"target"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "request body must contain a target"})
		return
	}
	target, err := playlist.ParseTarget(input.Target)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx := c.Request.Context()
	idempotencyPath := idempotencyBlobPath(principal, idempotencyKey)
	if stored, _, readErr := a.runs.Read(ctx, idempotencyPath); readErr == nil {
		var mapping playlist.Idempotency
		if err := json.Unmarshal(stored, &mapping); err != nil || !playlist.ValidRunID(mapping.RunID) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "playlist request could not be recovered"})
			return
		}
		if mapping.Target != target {
			c.JSON(http.StatusConflict, gin.H{"error": "Idempotency-Key was already used for a different playlist target"})
			return
		}
		if err := enqueueQueuedRun(ctx, a.runs, a.queue, mapping.RunID, target); err != nil {
			slog.ErrorContext(ctx, "could not retry playlist queue delivery", "run_id", mapping.RunID, "error", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "playlist service is temporarily unavailable"})
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"runId": mapping.RunID})
		return
	} else if !errors.Is(readErr, store.ErrNotFound) {
		slog.ErrorContext(ctx, "could not read playlist idempotency record", "error", readErr)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "playlist service is temporarily unavailable"})
		return
	}

	runID, err := newRunID()
	if err != nil {
		slog.ErrorContext(ctx, "could not create playlist run id", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "playlist request could not be created"})
		return
	}
	run := playlist.Run{
		RunID:    runID,
		Target:   target,
		Status:   playlist.StatusQueued,
		QueuedAt: time.Now().UTC(),
	}
	runData, err := json.Marshal(run)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "playlist request could not be created"})
		return
	}
	if _, err := a.runs.Write(ctx, playlist.RunPath(runID), runData, store.WriteCondition{IfNotExists: true}); err != nil {
		slog.ErrorContext(ctx, "could not save queued playlist run", "run_id", runID, "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "playlist service is temporarily unavailable"})
		return
	}
	mapping, err := json.Marshal(playlist.Idempotency{RunID: runID, Target: target})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "playlist request could not be created"})
		return
	}
	if _, err := a.runs.Write(ctx, idempotencyPath, mapping, store.WriteCondition{IfNotExists: true}); err != nil {
		if errors.Is(err, store.ErrPreconditionFailed) {
			if stored, _, readErr := a.runs.Read(ctx, idempotencyPath); readErr == nil {
				var existing playlist.Idempotency
				if json.Unmarshal(stored, &existing) == nil && playlist.ValidRunID(existing.RunID) && existing.Target == target {
					if enqueueErr := enqueueQueuedRun(ctx, a.runs, a.queue, existing.RunID, target); enqueueErr != nil {
						slog.ErrorContext(ctx, "could not recover playlist queue delivery", "run_id", existing.RunID, "error", enqueueErr)
						c.JSON(http.StatusServiceUnavailable, gin.H{"error": "playlist service is temporarily unavailable"})
						return
					}
					c.JSON(http.StatusAccepted, gin.H{"runId": existing.RunID})
					return
				}
			}
		}
		slog.ErrorContext(ctx, "could not save playlist idempotency record", "run_id", runID, "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "playlist service is temporarily unavailable"})
		return
	}
	if err := enqueueQueuedRun(ctx, a.runs, a.queue, runID, target); err != nil {
		slog.ErrorContext(ctx, "could not enqueue playlist run", "run_id", runID, "error", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "playlist service is temporarily unavailable"})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"runId": runID})
}

func enqueueQueuedRun(ctx context.Context, runs store.BlobStore, queue store.MessageQueue, runID string, target playlist.Target) error {
	data, etag, err := runs.Read(ctx, playlist.RunPath(runID))
	if err != nil {
		return fmt.Errorf("read existing run: %w", err)
	}
	var run playlist.Run
	if err := json.Unmarshal(data, &run); err != nil {
		return fmt.Errorf("decode existing run: %w", err)
	}
	if run.Target != target {
		return fmt.Errorf("existing run target does not match idempotency record")
	}
	if run.Status != playlist.StatusQueued || run.EnqueuedAt != nil {
		return nil
	}
	message, err := json.Marshal(playlist.Request{RunID: runID, Target: target})
	if err != nil {
		return fmt.Errorf("encode queue message: %w", err)
	}
	if err := queue.Send(ctx, message); err != nil {
		return fmt.Errorf("enqueue existing run: %w", err)
	}
	enqueuedAt := time.Now().UTC()
	run.EnqueuedAt = &enqueuedAt
	updated, err := json.Marshal(run)
	if err != nil {
		return fmt.Errorf("encode enqueued run: %w", err)
	}
	if _, err := runs.Write(ctx, playlist.RunPath(runID), updated, store.WriteCondition{ETag: etag}); err != nil {
		if errors.Is(err, store.ErrPreconditionFailed) {
			latestData, _, readErr := runs.Read(ctx, playlist.RunPath(runID))
			if readErr == nil {
				var latest playlist.Run
				if json.Unmarshal(latestData, &latest) == nil &&
					(latest.EnqueuedAt != nil || latest.Status == playlist.StatusRunning || latest.Status == playlist.StatusSucceeded || latest.Status == playlist.StatusFailed) {
					return nil
				}
			}
		}
		return fmt.Errorf("save queue delivery state: %w", err)
	}
	return nil
}

func writeBlobError(c *gin.Context, err error) {
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "requested data was not found"})
		return
	}
	slog.ErrorContext(c.Request.Context(), "storage read failed", "error", err)
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": "requested data is temporarily unavailable"})
}

// corsMiddleware allows the comma-separated exact origins in origins.
func corsMiddleware(origins string) gin.HandlerFunc {
	allowed := make(map[string]struct{})
	for _, origin := range strings.Split(origins, ",") {
		if origin = strings.TrimRight(strings.TrimSpace(origin), "/"); origin != "" {
			allowed[origin] = struct{}{}
		}
	}
	return func(c *gin.Context) {
		requestOrigin := c.GetHeader("Origin")
		_, originAllowed := allowed[requestOrigin]
		if requestOrigin != "" && originAllowed {
			c.Header("Access-Control-Allow-Origin", requestOrigin)
			c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, If-None-Match")
			c.Header("Access-Control-Expose-Headers", "ETag")
			c.Header("Vary", "Origin")
		}
		if c.Request.Method == http.MethodOptions {
			if !originAllowed {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func noStoreMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

func clientIP(c *gin.Context) string {
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err == nil {
		return host
	}
	return c.Request.RemoteAddr
}

func idempotencyBlobPath(principal, key string) string {
	digest := sha256.Sum256([]byte(principal + "\x00" + key))
	return "runs/idempotency/" + hex.EncodeToString(digest[:]) + ".json"
}

func newRunID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", fmt.Errorf("generate run id: %w", err)
	}
	return hex.EncodeToString(bytes[:]), nil
}
