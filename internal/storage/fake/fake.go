// Package fake provides a mock storage implementation for testing.
package fake

import (
	"context"
	"local-rag-mcp/internal/storage"
	"sync"
)

var _ storage.Engine = (*FakeEngine)(nil)

type FakeEngine struct {
	mu     sync.Mutex
	chunks map[string]*storage.ChunkRecord
}

func NewFakeEngine() *FakeEngine {
	return &FakeEngine{
		chunks: make(map[string]*storage.ChunkRecord),
	}
}

func (f *FakeEngine) EnsureCollection(ctx context.Context, name string) error { return nil }
func (f *FakeEngine) Search(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error) {
	return nil, storage.ErrChunkNotFound
}
func (f *FakeEngine) GetChunk(ctx context.Context, id string) (*storage.ChunkRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	chunk, ok := f.chunks[id]
	if !ok {
		return nil, storage.ErrChunkNotFound
	}
	return chunk, nil
}
func (f *FakeEngine) Insert(ctx context.Context, record *storage.ChunkRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chunks[record.ChunkID] = record
	return nil
}
func (f *FakeEngine) DeleteFile(ctx context.Context, path string) error { return nil }
func (f *FakeEngine) Close() error                                      { return nil }
