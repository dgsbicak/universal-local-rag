// Package embedder provides text embedding functionality.
package embedder

import (
	"context"
)

// Embedding is a vector representation of text.
type Embedding struct {
	Vector []float32
}

// Embedder converts text to embeddings.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([]Embedding, error)
	Dimension() int
}
