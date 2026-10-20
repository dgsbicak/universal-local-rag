// Package storage provides data storage and retrieval.
package storage

import (
	"context"
	"errors"
)

// SearchResult represents a search result with score and metadata.
type SearchResult struct {
	Filepath string  `json:"filepath"` // relative to index root, "/\" separators
	ChunkID  int     `json:"chunk_id"` // per-file chunk index, 0-based
	Snippet  string  `json:"snippet"`  // first 200 characters of Content
	Score    float32 `json:"score"`    // cosine similarity from Qdrant
}

// ChunkRecord holds chunk data for storage.
type ChunkRecord struct {
	Filepath   string    // relative to index root, "/\" separators
	SourceRoot string    // owning source directory; empty for manually stored notes
	ChunkID    int       // per-file chunk index, 0-based
	Content    string    // raw chunk text (un-truncated)
	Vector     []float32 // exactly 384 dims
}

// ErrChunkNotFound is returned when a chunk is not found.
var ErrChunkNotFound = errors.New("chunk not found")

// Engine interface for storage operations.
type Engine interface {
	// EnsureCollection creates the collection if it does not exist.
	EnsureCollection(ctx context.Context) error
	// Search runs a dense-vector top-k search and returns ranked results.
	Search(ctx context.Context, vector []float32, limit int) ([]SearchResult, error)
	// GetChunk returns the exact stored content for (filepath, chunkID).
	// It must return ErrChunkNotFound when no such chunk is indexed.
	GetChunk(ctx context.Context, filepath string, chunkID int) (string, error)
	// Insert upserts a batch of chunks. Point IDs are deterministic
	// functions of (Filepath, ChunkID), so re-inserting the same pair is idempotent.
	Insert(ctx context.Context, records []ChunkRecord) error
	// ReplaceFile atomically replaces all records for a filepath.
	ReplaceFile(ctx context.Context, filepath, sourceRoot string, records []ChunkRecord) error
	// ListFilesUnderRoot returns indexed filepaths owned by sourceRoot.
	ListFilesUnderRoot(ctx context.Context, sourceRoot string) ([]string, error)
	// DeleteFile removes every chunk stored under `filepath` (no-op if none).
	DeleteFile(ctx context.Context, filepath string) error
	// DeleteCollection wipes the entire collection and its index.
	DeleteCollection(ctx context.Context) error
	// Close closes the storage engine connection.
	Close() error
}
