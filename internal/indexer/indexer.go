// Package indexer handles document indexing.
package indexer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"local-rag-mcp/internal/chunker"
	"local-rag-mcp/internal/embedder"
	"local-rag-mcp/internal/storage"
)

// Indexer interface for indexing files.
type Indexer interface {
	// IndexFile indexes a single file.
	IndexFile(ctx context.Context, path string) error
}

// indexer implements the Indexer interface.
type indexer struct {
	embedder  embedder.Embedder
	storage   storage.Engine
	chunker   *chunker.Chunker
}

// New creates a new indexer instance.
func New(e embedder.Embedder, s storage.Engine, c *chunker.Chunker) Indexer {
	return &indexer{
		embedder: e,
		storage:  s,
		chunker:  c,
	}
}

func (idx *indexer) IndexFile(ctx context.Context, path string) error {
	// 1. Clean path
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("failed to get absolute path: %w", err)
	}

	// 2. Read file
	content, err := os.ReadFile(absPath)
	if err != nil {
		return fmt.Errorf("failed to read file: %w", err)
	}

	// 3. Delete existing chunks for this file to ensure idempotency
	if err := idx.storage.DeleteFile(ctx, absPath); err != nil {
		return fmt.Errorf("failed to delete old chunks: %w", err)
	}

	// 4. Chunk the text
	chunks := idx.chunker.SplitText(string(content))
	if len(chunks) == 0 {
		return nil
	}

	// 5. Embed and prepare records
	var records []storage.ChunkRecord
	var chunkTexts []string

	for i, chunk := range chunks {
		chunkTexts = append(chunkTexts, chunk.Text)
		records = append(records, storage.ChunkRecord{
			Filepath: absPath,
			ChunkID:  i,
			Content:  chunk.Text,
		})
	}

	// Batch embedding to be efficient
	embeddings, err := idx.embedder.EmbedText(ctx, chunkTexts)
	if err != nil {
		return fmt.Errorf("failed to embed chunks: %w", err)
	}

	if len(embeddings) != len(records) {
		return fmt.Errorf("mismatch between embeddings (%d) and chunks (%d)", len(embeddings), len(records))
	}

	for i := range records {
		records[i].Vector = embeddings[i]
	}

	// 6. Insert into storage
	if err := idx.storage.Insert(ctx, records); err != nil {
		return fmt.Errorf("failed to insert chunks: %w", err)
	}

	return nil
}
