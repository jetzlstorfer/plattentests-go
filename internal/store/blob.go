package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Errors returned by BlobStore implementations.
var (
	ErrNotFound           = errors.New("blob not found")
	ErrPreconditionFailed = errors.New("blob write precondition failed")
)

// WriteCondition makes a blob write conditional on an ETag or absence.
type WriteCondition struct {
	ETag        string
	IfNotExists bool
}

// BlobStore reads and conditionally writes named blobs with ETags.
type BlobStore interface {
	Read(ctx context.Context, name string) ([]byte, string, error)
	Write(ctx context.Context, name string, data []byte, condition WriteCondition) (string, error)
}

// MemoryBlobStore is an in-memory BlobStore for tests and local runs.
type MemoryBlobStore struct {
	mu      sync.RWMutex
	blobs   map[string]memoryBlob
	version uint64
}

type memoryBlob struct {
	data []byte
	etag string
}

// NewMemoryBlobStore returns an empty MemoryBlobStore.
func NewMemoryBlobStore() *MemoryBlobStore {
	return &MemoryBlobStore{blobs: make(map[string]memoryBlob)}
}

func (s *MemoryBlobStore) Read(ctx context.Context, name string) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.blobs[name]
	if !ok {
		return nil, "", ErrNotFound
	}
	return append([]byte(nil), entry.data...), entry.etag, nil
}

func (s *MemoryBlobStore) Write(ctx context.Context, name string, data []byte, condition WriteCondition) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, exists := s.blobs[name]
	if condition.IfNotExists && exists {
		return "", ErrPreconditionFailed
	}
	if condition.ETag != "" && (!exists || current.etag != condition.ETag) {
		return "", ErrPreconditionFailed
	}
	s.version++
	etag := fmt.Sprintf("\"%d\"", s.version)
	s.blobs[name] = memoryBlob{data: append([]byte(nil), data...), etag: etag}
	return etag, nil
}
