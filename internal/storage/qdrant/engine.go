// Package qdrant provides Qdrant vector database storage.
package qdrant

import (
	"context"
	"local-rag-mcp/internal/storage"
)

var _ storage.Engine = (*QdrantEngine)(nil)

type QdrantEngine struct{}

func NewQdrantEngine(host string, port int) (*QdrantEngine, error) {
	return nil, nil
}

func (q *QdrantEngine) EnsureCollection(ctx context.Context, name string) error { return nil }
func (q *QdrantEngine) Search(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error) {
	return nil, storage.ErrChunkNotFound
}
func (q *QdrantEngine) GetChunk(ctx context.Context, id string) (*storage.ChunkRecord, error) {
	return nil, storage.ErrChunkNotFound
}
func (q *QdrantEngine) Insert(ctx context.Context, record *storage.ChunkRecord) error { return nil }
func (q *QdrantEngine) DeleteFile(ctx context.Context, path string) error             { return nil }
func (q *QdrantEngine) Close() error                                                  { return nil }
