package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jetzlstorfer/plattentests-go/internal/playlist"
	"github.com/jetzlstorfer/plattentests-go/internal/store"
)

type fakeQueue struct {
	messages [][]byte
	err      error
}

func (q *fakeQueue) Send(_ context.Context, body []byte) error {
	if q.err != nil {
		return q.err
	}
	q.messages = append(q.messages, append([]byte(nil), body...))
	return nil
}

func (*fakeQueue) Receive(context.Context, time.Duration) (*store.QueueMessage, error) {
	return nil, nil
}

func (*fakeQueue) Delete(context.Context, store.QueueMessage) error {
	return nil
}

func TestCreatePlaylistRunRequiresAllowlistedPrincipal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	queue := &fakeQueue{}
	engine := newAPI("https://pwa.example.test", "owner@example.test", store.NewMemoryBlobStore(), store.NewMemoryBlobStore(), queue)

	tests := []struct {
		name       string
		principal  string
		wantStatus int
	}{
		{name: "unauthenticated", wantStatus: http.StatusUnauthorized},
		{name: "not allow-listed", principal: "other@example.test", wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/playlist-runs", bytes.NewBufferString(`{"target":"prod"}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", "case-"+test.name)
			if test.principal != "" {
				request.Header.Set("X-MS-CLIENT-PRINCIPAL-NAME", test.principal)
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
		})
	}
	if len(queue.messages) != 0 {
		t.Fatalf("queued %d messages for rejected requests", len(queue.messages))
	}
}

func TestCreatePlaylistRunAllowsPrincipalObjectID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const objectID = "0f6c5a8e-1111-4222-8333-944455556666"
	queue := &fakeQueue{}
	engine := newAPI("https://pwa.example.test", strings.ToUpper(objectID), store.NewMemoryBlobStore(), store.NewMemoryBlobStore(), queue)

	tests := []struct {
		name       string
		objectID   string
		wantStatus int
	}{
		{name: "allow-listed object ID", objectID: objectID, wantStatus: http.StatusAccepted},
		{name: "other object ID", objectID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/playlist-runs", bytes.NewBufferString(`{"target":"test"}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", "case-"+test.name)
			request.Header.Set("X-MS-CLIENT-PRINCIPAL-ID", test.objectID)
			request.Header.Set("X-MS-CLIENT-PRINCIPAL-NAME", "Display Name")
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
		})
	}
	if len(queue.messages) != 1 {
		t.Fatalf("queued %d messages, want 1 for the allow-listed object ID", len(queue.messages))
	}
}

func TestCreatePlaylistRunIsIdempotent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	runs := store.NewMemoryBlobStore()
	queue := &fakeQueue{}
	engine := newAPI("https://pwa.example.test", "owner@example.test", store.NewMemoryBlobStore(), runs, queue)

	first := postPlaylistRun(engine, "owner@example.test", "stable-key")
	second := postPlaylistRun(engine, "owner@example.test", "stable-key")
	if first.Code != http.StatusAccepted || second.Code != http.StatusAccepted {
		t.Fatalf("statuses = (%d, %d), want 202 for both", first.Code, second.Code)
	}
	var firstBody, secondBody struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &firstBody); err != nil {
		t.Fatalf("decode first response: %v", err)
	}
	if err := json.Unmarshal(second.Body.Bytes(), &secondBody); err != nil {
		t.Fatalf("decode second response: %v", err)
	}
	if firstBody.RunID == "" || firstBody.RunID != secondBody.RunID {
		t.Fatalf("run IDs = (%q, %q), want same non-empty id", firstBody.RunID, secondBody.RunID)
	}
	if len(queue.messages) != 1 {
		t.Fatalf("queue sends = %d, want 1", len(queue.messages))
	}
	var queued playlist.Request
	if err := json.Unmarshal(queue.messages[0], &queued); err != nil {
		t.Fatalf("decode queue message: %v", err)
	}
	if queued.RunID != firstBody.RunID || queued.Target != playlist.TargetProd {
		t.Fatalf("queued request = %+v, want run %q, target prod", queued, firstBody.RunID)
	}
	stored, _, err := runs.Read(context.Background(), playlist.RunPath(firstBody.RunID))
	if err != nil {
		t.Fatalf("read stored run: %v", err)
	}
	var run playlist.Run
	if err := json.Unmarshal(stored, &run); err != nil {
		t.Fatalf("decode stored run: %v", err)
	}
	if run.Status != playlist.StatusQueued || run.Target != playlist.TargetProd {
		t.Fatalf("stored run = %+v, want queued prod run", run)
	}
}

func TestCreatePlaylistRunRejectsIdempotencyKeyForDifferentTarget(t *testing.T) {
	gin.SetMode(gin.TestMode)
	queue := &fakeQueue{}
	engine := newAPI("https://pwa.example.test", "owner@example.test", store.NewMemoryBlobStore(), store.NewMemoryBlobStore(), queue)
	first := postPlaylistRun(engine, "owner@example.test", "same-key")
	second := postPlaylistRunTarget(engine, "owner@example.test", "same-key", "test")
	if first.Code != http.StatusAccepted || second.Code != http.StatusConflict {
		t.Fatalf("statuses = (%d, %d), want (202, 409)", first.Code, second.Code)
	}
	if len(queue.messages) != 1 {
		t.Fatalf("queue sends = %d, want 1", len(queue.messages))
	}
}

func TestCreatePlaylistRunRetriesQueueDeliveryWithSameKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	runs := store.NewMemoryBlobStore()
	queue := &fakeQueue{err: errors.New("queue unavailable")}
	engine := newAPI("https://pwa.example.test", "owner@example.test", store.NewMemoryBlobStore(), runs, queue)
	first := postPlaylistRun(engine, "owner@example.test", "retry-key")
	if first.Code != http.StatusServiceUnavailable {
		t.Fatalf("first status = %d, want 503", first.Code)
	}

	queue.err = nil
	second := postPlaylistRun(engine, "owner@example.test", "retry-key")
	third := postPlaylistRun(engine, "owner@example.test", "retry-key")
	if second.Code != http.StatusAccepted || third.Code != http.StatusAccepted {
		t.Fatalf("retry statuses = (%d, %d), want 202 for both", second.Code, third.Code)
	}
	if len(queue.messages) != 1 {
		t.Fatalf("queue sends = %d, want 1 successful delivery", len(queue.messages))
	}
}

func TestGetLatestPlaylistRunReturnsRunForTarget(t *testing.T) {
	gin.SetMode(gin.TestMode)
	runs := store.NewMemoryBlobStore()
	run := playlist.Run{
		RunID:    "0123456789abcdef0123456789abcdef",
		Target:   playlist.TargetTest,
		Status:   playlist.StatusSucceeded,
		QueuedAt: time.Now().UTC(),
	}
	runData, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	pointer, err := json.Marshal(map[string]string{"runId": run.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runs.Write(context.Background(), playlist.RunPath(run.RunID), runData, store.WriteCondition{}); err != nil {
		t.Fatal(err)
	}
	if _, err := runs.Write(context.Background(), "runs/latest-test.json", pointer, store.WriteCondition{}); err != nil {
		t.Fatal(err)
	}
	engine := newAPI("https://pwa.example.test", "", store.NewMemoryBlobStore(), runs, &fakeQueue{})
	request := httptest.NewRequest(http.MethodGet, "/api/playlist-runs/latest?target=test", nil)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	var result playlist.Run
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.RunID != run.RunID || result.Target != run.Target {
		t.Fatalf("run = %+v, want run %q target %q", result, run.RunID, run.Target)
	}
}

func TestCreatePlaylistRunRejectsInvalidTarget(t *testing.T) {
	gin.SetMode(gin.TestMode)
	queue := &fakeQueue{}
	engine := newAPI("https://pwa.example.test", "owner@example.test", store.NewMemoryBlobStore(), store.NewMemoryBlobStore(), queue)
	request := httptest.NewRequest(http.MethodPost, "/api/playlist-runs", bytes.NewBufferString(`{"target":"admin"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "invalid-target")
	request.Header.Set("X-MS-CLIENT-PRINCIPAL-NAME", "owner@example.test")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.Code)
	}
	if len(queue.messages) != 0 {
		t.Fatalf("queued %d messages for invalid target", len(queue.messages))
	}
}

func TestCORSAllowsOnlyConfiguredOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := newAPI("https://pwa.example.test", "owner@example.test", store.NewMemoryBlobStore(), store.NewMemoryBlobStore(), &fakeQueue{})
	request := httptest.NewRequest(http.MethodOptions, "/api/playlist-runs", nil)
	request.Header.Set("Origin", "https://pwa.example.test")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || response.Header().Get("Access-Control-Allow-Origin") != "https://pwa.example.test" {
		t.Fatalf("preflight = %d, allow-origin %q", response.Code, response.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestCORSAllowsEachConfiguredOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := newAPI("https://a.example.test, https://b.example.test/", "owner@example.test", store.NewMemoryBlobStore(), store.NewMemoryBlobStore(), &fakeQueue{})
	for origin, want := range map[string]int{
		"https://a.example.test":    http.StatusNoContent,
		"https://b.example.test":    http.StatusNoContent,
		"https://evil.example.test": http.StatusForbidden,
	} {
		request := httptest.NewRequest(http.MethodOptions, "/api/playlist-runs", nil)
		request.Header.Set("Origin", origin)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		allowOrigin := response.Header().Get("Access-Control-Allow-Origin")
		if response.Code != want || (want == http.StatusNoContent) != (allowOrigin == origin) {
			t.Fatalf("%s preflight = %d, allow-origin %q", origin, response.Code, allowOrigin)
		}
	}
}

func postPlaylistRun(engine http.Handler, principal, idempotencyKey string) *httptest.ResponseRecorder {
	return postPlaylistRunTarget(engine, principal, idempotencyKey, "prod")
}

func postPlaylistRunTarget(engine http.Handler, principal, idempotencyKey, target string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"target": target})
	request := httptest.NewRequest(http.MethodPost, "/api/playlist-runs", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	request.Header.Set("X-MS-CLIENT-PRINCIPAL-NAME", principal)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	return response
}
