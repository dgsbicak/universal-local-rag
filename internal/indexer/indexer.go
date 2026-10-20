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

// Indexer indexes files beneath an explicitly selected source root.
type Indexer interface {
	IndexFile(ctx context.Context, path, sourceRoot string) error
}

type indexer struct {
	embedder     embedder.Embedder
	storage      storage.Engine
	chunker      *chunker.Chunker
	maxBatchSize int
}

func New(e embedder.Embedder, s storage.Engine, c *chunker.Chunker, maxBatchSize int) Indexer {
	if maxBatchSize <= 0 {
		maxBatchSize = 1
	}
	return &indexer{embedder: e, storage: s, chunker: c, maxBatchSize: maxBatchSize}
}

func (idx *indexer) IndexFile(ctx context.Context, path, sourceRoot string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("failed to get absolute path: %w", err)
	}
	content, err := os.ReadFile(absPath)
	if err != nil {
		return fmt.Errorf("failed to read file: %w", err)
	}
	absRoot, err := filepath.Abs(sourceRoot)
	if err != nil {
		return fmt.Errorf("failed to get source root absolute path: %w", err)
	}

	chunks := idx.chunker.SplitText(string(content))
	records := make([]storage.ChunkRecord, len(chunks))
	for start := 0; start < len(chunks); start += idx.maxBatchSize {
		end := min(start+idx.maxBatchSize, len(chunks))
		texts := make([]string, end-start)
		for i := start; i < end; i++ {
			texts[i-start] = chunks[i].Text
		}
		embeddings, err := idx.embedder.EmbedText(ctx, texts)
		if err != nil {
			return fmt.Errorf("failed to embed chunks %d-%d: %w", start, end-1, err)
		}
		if len(embeddings) != len(texts) {
			return fmt.Errorf("mismatch between embeddings (%d) and chunks (%d)", len(embeddings), len(texts))
		}
		for i := start; i < end; i++ {
			records[i] = storage.ChunkRecord{
				Filepath: absPath, SourceRoot: absRoot, ChunkID: i,
				Content: chunks[i].Text, Vector: embeddings[i-start],
			}
		}
	}
	if err := idx.storage.ReplaceFile(ctx, absPath, absRoot, records); err != nil {
		return fmt.Errorf("failed to replace indexed chunks: %w", err)
	}
	return nil
}
