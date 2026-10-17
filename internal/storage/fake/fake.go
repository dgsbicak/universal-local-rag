// Package fake provides a mock storage implementation for testing.
package fake

import (
	"context"
	"fmt"
	"local-rag-mcp/internal/storage"
	"sync"
)

var _ storage.Engine = (*FakeEngine)(nil)

type FakeEngine struct {
	mu     sync.Mutex
	chunks map[string]storage.ChunkRecord
}

func NewFakeEngine() *FakeEngine {
	return &FakeEngine{
		chunks: make(map[string]storage.ChunkRecord),
	}
}

func (f *FakeEngine) EnsureCollection(ctx context.Context) error { return nil }

func (f *FakeEngine) Search(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error) {
	return nil, storage.ErrChunkNotFound
}

func (f *FakeEngine) GetChunk(ctx context.Context, filepath string, chunkID int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := fmt.Sprintf("%s:%d", filepath, chunkID)
	chunk, ok := f.chunks[key]
	if !ok {
		return "", storage.ErrChunkNotFound
	}
	return chunk.Content, nil
}

func (f *FakeEngine) Insert(ctx context.Context, records []storage.ChunkRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, record := range records {
		key := fmt.Sprintf("%s:%d", record.Filepath, record.ChunkID)
		f.chunks[key] = record
	}
	return nil
}

func (f *FakeEngine) DeleteFile(ctx context.Context, filepath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key := range f.chunks {
		// Check if the key starts with filepath + ":"
		prefix := filepath + ":"
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			delete(f.chunks, key)
		}
	}
	return nil
}

func (f *FakeEngine) Close() error { return nil }
