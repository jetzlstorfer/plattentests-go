package store

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/jetzlstorfer/plattentests-go/cmd/crawler"
	"github.com/jetzlstorfer/plattentests-go/internal/snapshot"
)

func testSnapshot(t *testing.T) snapshot.Snapshot {
	t.Helper()
	value, err := snapshot.New([]crawler.Record{{
		Band:       "Artist",
		Recordname: "Album",
		Link:       "https://www.plattentests.de/rezi.php?show=123",
	}}, time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("snapshot.New() error = %v", err)
	}
	return value
}

func TestPublishSnapshotAdvancesRevision(t *testing.T) {
	ctx := context.Background()
	blobs := NewMemoryBlobStore()

	first, err := PublishSnapshot(ctx, blobs, testSnapshot(t))
	if err != nil {
		t.Fatalf("first publish: %v", err)
	}
	second, err := PublishSnapshot(ctx, blobs, testSnapshot(t))
	if err != nil {
		t.Fatalf("second publish: %v", err)
	}
	if first.Revision != 1 || second.Revision != 2 {
		t.Fatalf("published revisions = (%d, %d), want (1, 2)", first.Revision, second.Revision)
	}
	if first.DataPath == second.DataPath {
		t.Fatal("each published snapshot must have a unique immutable data path")
	}
}

func TestPublishSnapshotConcurrentWritersStayMonotonic(t *testing.T) {
	const writers = 16
	ctx := context.Background()
	blobs := NewMemoryBlobStore()
	value := testSnapshot(t)
	start := make(chan struct{})
	errors := make(chan error, writers)
	var wg sync.WaitGroup
	wg.Add(writers)
	for range writers {
		go func() {
			defer wg.Done()
			<-start
			_, err := PublishSnapshot(ctx, blobs, value)
			errors <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatalf("concurrent publish failed: %v", err)
		}
	}

	data, _, err := blobs.Read(ctx, currentPointerPath)
	if err != nil {
		t.Fatalf("read current pointer: %v", err)
	}
	var pointer snapshot.CurrentPointer
	if err := json.Unmarshal(data, &pointer); err != nil {
		t.Fatalf("decode pointer: %v", err)
	}
	if pointer.Revision != writers {
		t.Fatalf("current revision = %d, want %d", pointer.Revision, writers)
	}
	snapshotData, _, err := blobs.Read(ctx, pointer.DataPath)
	if err != nil {
		t.Fatalf("read current snapshot: %v", err)
	}
	var current snapshot.Snapshot
	if err := json.Unmarshal(snapshotData, &current); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if current.Revision != pointer.Revision {
		t.Fatalf("snapshot revision = %d, pointer revision = %d", current.Revision, pointer.Revision)
	}
}

func TestPublishSnapshotRejectsEmptySnapshot(t *testing.T) {
	_, err := PublishSnapshot(context.Background(), NewMemoryBlobStore(), snapshot.Snapshot{
		SchemaVersion: snapshot.SchemaVersion,
		WeekID:        "2026-W50",
		GeneratedAt:   time.Now().UTC(),
	})
	if err == nil {
		t.Fatal("expected invalid empty snapshot to be rejected")
	}
}
