package embedder

import (
	"context"
	"fmt"
)

// MockEmbedder implements the Embedder interface for testing purposes.
type MockEmbedder struct {
	Dimensions int
}

func NewMock(dimensions int) Embedder {
	return &MockEmbedder{
		Dimensions: dimensions,
	}
}

func (m *MockEmbedder) EmbedText(ctx context.Context, texts []string) ([][]float32, error) {
	embeddings := make([][]float32, len(texts))
	for i := range texts {
		embedding := make([]float32, m.Dimensions)
		// Fill with some deterministic-ish values based on text length/content for variety if needed, 
		// but here just zeros or a constant is fine for benchmark logic testing.
		// For accuracy tests, we might want something better, but this is a MOCK.
		embeddings[i] = embedding
	}
	return embeddings, nil
}

func (m *MockEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	embedding, err := m.EmbedText(ctx, []string{query})
	if err != nil {
		return nil, err
	}
	if len(embedding) == 0 {
		return nil, fmt.Errorf("no embeddings returned")
	}
	return embedding[0], nil
}

func (m *MockEmbedder) Close() error {
	return nil
}
