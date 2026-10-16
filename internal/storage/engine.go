// Package storage provides data storage and retrieval.
package storage

import (
	"context"
	"errors"
)

// SearchResult represents a search result with score and metadata.
type SearchResult struct {
	ChunkID  string
	Score    float64
	Metadata map[string]interface{}
}

// ChunkRecord holds chunk data for storage.
type ChunkRecord struct {
	ChunkID  string
	Text     string
	Vector   []float32
	Filepath string
	Offset   int
	Length   int
	Metadata map[string]string
}

// ErrChunkNotFound is returned when a chunk is not found.
var ErrChunkNotFound = errors.New("chunk not found")

// Engine interface for storage operations.
type Engine interface {
	EnsureCollection(ctx context.Context, collectionName string) error
	Search(ctx context.Context, queryVector []float32, limit int) ([]SearchResult, error)
	GetChunk(ctx context.Context, chunkID string) (*ChunkRecord, error)
	Insert(ctx context.Context, record *ChunkRecord) error
	DeleteFile(ctx context.Context, filepath string) error
	Close() error
}
