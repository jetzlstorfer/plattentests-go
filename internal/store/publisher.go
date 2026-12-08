package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jetzlstorfer/plattentests-go/internal/snapshot"
)

const currentPointerPath = "snapshots/current.json"
const maxPublishAttempts = 64

// PublishSnapshot writes value as a new immutable revision, then moves the
// current pointer to it with an ETag compare-and-swap.
func PublishSnapshot(ctx context.Context, blobs BlobStore, value snapshot.Snapshot) (snapshot.CurrentPointer, error) {
	if err := value.Validate(); err != nil {
		return snapshot.CurrentPointer{}, fmt.Errorf("validate snapshot: %w", err)
	}
	if blobs == nil {
		return snapshot.CurrentPointer{}, fmt.Errorf("blob store is required")
	}

	for attempt := 0; attempt < maxPublishAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return snapshot.CurrentPointer{}, err
		}
		currentRevision, pointerETag, pointerExists, err := readCurrentPointer(ctx, blobs)
		if err != nil {
			return snapshot.CurrentPointer{}, err
		}

		next := value
		next.Revision = currentRevision + 1
		if err := next.Validate(); err != nil {
			return snapshot.CurrentPointer{}, fmt.Errorf("validate revisioned snapshot: %w", err)
		}
		data, err := json.Marshal(next)
		if err != nil {
			return snapshot.CurrentPointer{}, fmt.Errorf("marshal snapshot: %w", err)
		}
		nonce := make([]byte, 12)
		if _, err := rand.Read(nonce); err != nil {
			return snapshot.CurrentPointer{}, fmt.Errorf("create snapshot path: %w", err)
		}
		dataPath := fmt.Sprintf("snapshots/weeks/%s/%d-%s.json", next.WeekID, next.Revision, hex.EncodeToString(nonce))
		dataETag, err := blobs.Write(ctx, dataPath, data, WriteCondition{IfNotExists: true})
		if err != nil {
			if errors.Is(err, ErrPreconditionFailed) {
				continue
			}
			return snapshot.CurrentPointer{}, fmt.Errorf("write snapshot data: %w", err)
		}

		pointer := snapshot.CurrentPointer{
			SchemaVersion:   snapshot.SchemaVersion,
			Revision:        next.Revision,
			WeekID:          next.WeekID,
			GeneratedAt:     next.GeneratedAt,
			SourceCrawledAt: next.SourceCrawledAt,
			ETagOfData:      dataETag,
			DataPath:        dataPath,
			RecordCount:     len(next.Records),
		}
		if err := pointer.Validate(); err != nil {
			return snapshot.CurrentPointer{}, fmt.Errorf("validate current pointer: %w", err)
		}
		pointerData, err := json.Marshal(pointer)
		if err != nil {
			return snapshot.CurrentPointer{}, fmt.Errorf("marshal current pointer: %w", err)
		}
		condition := WriteCondition{IfNotExists: true}
		if pointerExists {
			condition = WriteCondition{ETag: pointerETag}
		}
		if _, err := blobs.Write(ctx, currentPointerPath, pointerData, condition); err != nil {
			if errors.Is(err, ErrPreconditionFailed) {
				continue
			}
			return snapshot.CurrentPointer{}, fmt.Errorf("publish current pointer: %w", err)
		}
		return pointer, nil
	}
	return snapshot.CurrentPointer{}, fmt.Errorf("publish snapshot: exceeded %d concurrent-write retries", maxPublishAttempts)
}

func readCurrentPointer(ctx context.Context, blobs BlobStore) (int64, string, bool, error) {
	data, etag, err := blobs.Read(ctx, currentPointerPath)
	if errors.Is(err, ErrNotFound) {
		return 0, "", false, nil
	}
	if err != nil {
		return 0, "", false, fmt.Errorf("read current pointer: %w", err)
	}
	var pointer snapshot.CurrentPointer
	if err := json.Unmarshal(data, &pointer); err != nil {
		return 0, "", false, fmt.Errorf("decode current pointer: %w", err)
	}
	if err := pointer.Validate(); err != nil {
		return 0, "", false, fmt.Errorf("validate current pointer: %w", err)
	}
	return pointer.Revision, etag, true, nil
}

// LoadCurrentSnapshot reads and validates the snapshot named by the current pointer.
func LoadCurrentSnapshot(ctx context.Context, blobs BlobStore) (snapshot.Snapshot, snapshot.CurrentPointer, error) {
	pointerData, _, err := blobs.Read(ctx, currentPointerPath)
	if err != nil {
		return snapshot.Snapshot{}, snapshot.CurrentPointer{}, fmt.Errorf("read current pointer: %w", err)
	}
	var pointer snapshot.CurrentPointer
	if err := json.Unmarshal(pointerData, &pointer); err != nil {
		return snapshot.Snapshot{}, snapshot.CurrentPointer{}, fmt.Errorf("decode current pointer: %w", err)
	}
	if err := pointer.Validate(); err != nil {
		return snapshot.Snapshot{}, snapshot.CurrentPointer{}, fmt.Errorf("validate current pointer: %w", err)
	}
	data, etag, err := blobs.Read(ctx, pointer.DataPath)
	if err != nil {
		return snapshot.Snapshot{}, snapshot.CurrentPointer{}, fmt.Errorf("read current snapshot data: %w", err)
	}
	if etag != pointer.ETagOfData {
		return snapshot.Snapshot{}, snapshot.CurrentPointer{}, fmt.Errorf("current snapshot data ETag does not match pointer")
	}
	var value snapshot.Snapshot
	if err := json.Unmarshal(data, &value); err != nil {
		return snapshot.Snapshot{}, snapshot.CurrentPointer{}, fmt.Errorf("decode current snapshot: %w", err)
	}
	if err := value.Validate(); err != nil {
		return snapshot.Snapshot{}, snapshot.CurrentPointer{}, fmt.Errorf("validate current snapshot: %w", err)
	}
	if value.Revision != pointer.Revision || value.WeekID != pointer.WeekID || len(value.Records) != pointer.RecordCount {
		return snapshot.Snapshot{}, snapshot.CurrentPointer{}, fmt.Errorf("current snapshot does not match pointer metadata")
	}
	return value, pointer, nil
}
