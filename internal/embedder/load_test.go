package embedder

import (
	"context"
	"fmt"
	"math"
	"testing"

	"local-rag-mcp/internal/config"
)

func TestEmbedderInitialization(t *testing.T) {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}
	if cfg.ModelPath == "" {
		t.Skip("MODEL_PATH is not configured; skipping ONNX integration test")
	}

	e, err := New(cfg)
	if err != nil {
		t.Fatalf("failed to create embedder: %v", err)
	}
	defer e.Close()

	ctx := context.Background()
	texts := []string{"Hello world", "Testing the embedding model"}
	embeddings, err := e.EmbedText(ctx, texts)
	if err != nil {
		t.Fatalf("failed to embed text: %v", err)
	}

	if len(embeddings) != len(texts) {
		t.Errorf("expected %d embeddings, got %d", len(texts), len(embeddings))
	}

	for i, emb := range embeddings {
		if len(emb) != cfg.ModelDimensions {
			t.Errorf("expected embedding dimension %d, got %d", cfg.ModelDimensions, len(emb))
		}
		assertUnitNorm(t, fmt.Sprintf("document embedding %d", i), emb)
	}

	queryEmbedding, err := e.EmbedQuery(ctx, "What does this model retrieve?")
	if err != nil {
		t.Fatalf("failed to embed query: %v", err)
	}
	if len(queryEmbedding) != cfg.ModelDimensions {
		t.Errorf("expected query embedding dimension %d, got %d", cfg.ModelDimensions, len(queryEmbedding))
	}
	assertUnitNorm(t, "query embedding", queryEmbedding)
}

func assertUnitNorm(t *testing.T, label string, embedding []float32) {
	t.Helper()
	var squaredNorm float64
	for _, value := range embedding {
		squaredNorm += float64(value * value)
	}
	if norm := math.Sqrt(squaredNorm); math.Abs(norm-1) > 1e-5 {
		t.Errorf("%s norm = %f, want 1", label, norm)
	}
}
