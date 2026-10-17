package fake

import (
	"context"
	"fmt"
	"sync"

	"local-rag-mcp/internal/storage"
)

type FakeEngine struct {
	mu      sync.RWMutex
	chunks  map[string]storage.ChunkRecord // key: filepath:chunkID
	files   map[string]bool                // set of filepaths
	isReady bool
}

func NewFakeEngine() *FakeEngine {
	return &FakeEngine{
		chunks:  make(map[string]storage.ChunkRecord),
		files:   make(map[string]bool),
		isReady: true,
	}
}

func (f *FakeEngine) EnsureCollection(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.isReady = true
	return nil
}

func (f *FakeEngine) Search(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	// Fake search: return everything in order (no real vector similarity)
	var results []storage.SearchResult
	count := 0
	for key, chunk := range f.chunks {
		if count >= limit {
			break
		}
		snippet := chunk.Content
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}

		// We don't have actual score, so we return 1.0
		results = append(results, storage.SearchResult{
			Filepath: chunk.Filepath,
			ChunkID:  chunk.ChunkID,
			Snippet:  snippet,
			Score:    1.0,
		})
		count++
		_ = key
	}
	return results, nil
}

func (f *FakeEngine) GetChunk(ctx context.Context, filepath string, chunkID int) (string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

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

	for _, r := range records {
		key := fmt.Sprintf("%s:%d", r.Filepath, r.ChunkID)
		f.chunks[key] = r
		f.files[r.Filepath] = true
	}
	return nil
}

func (f *FakeEngine) DeleteFile(ctx context.Context, filepath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	for key, chunk := range f.chunks {
		if chunk.Filepath == filepath {
			delete(f.chunks, key)
		}
	}
	delete(f.files, filepath)
	return nil
}

func (f *FakeEngine) Close() error {
	return nil
}
