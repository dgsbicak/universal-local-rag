package embedder

import (
	"context"
	"math"
	"testing"
)

func TestEmbedder_Integration(t *testing.T) {
	modelDir := "/home/dogus/.cache/universal-local-rag/models/bge-small-en-v1.5"
	
	e, err := New(modelDir, 4)
	if err != nil {
		t.Fatalf("failed to create embedder: %v", err)
	}
	defer e.Close()

	ctx := context.Background()

	t.Run("EmbedText", func(t *testing.T) {
		texts := []string{"Hello world", "This is a test sentence."}
		embeddings, err := e.EmbedText(ctx, texts)
		if err != nil {
			t.Fatalf("EmbedText failed: %v", err)
		}

		if len(embeddings) != len(texts) {
			t.Errorf("expected %d embeddings, got %d", len(texts), len(embeddings))
		}

		for _, emb := range embeddings {
			if len(emb) != 384 {
				t.Errorf("expected dimension 384, got %d", len(emb))
			}
			
			// Check L2 normalization
			var norm float64
			for _, val := range emb {
				norm += float64(val * val)
			}
			if math.Abs(math.Sqrt(norm)-1.0) > 1e-5 {
				t.Errorf("vector is not L2 normalized, norm = %f", math.Sqrt(norm))
			}
		}
	})

	t.Run("EmbedQuery", func(t *testing.T) {
		query := "What is RAG?"
		embedding, err := e.EmbedQuery(ctx, query)
		if err != nil {
			t.Fatalf("EmbedQuery failed: %v", err)
		}

		if len(embedding) != 384 {
			t.Errorf("expected dimension 384, got %d", len(embedding))
		}

		// Check L2 normalization
		var norm float64
		for _, val := range embedding {
			norm += float64(val * val)
		}
		if math.Abs(math.Sqrt(norm)-1.0) > 1e-5 {
			t.Errorf("vector is not L2 normalized, norm = %f", math.Sqrt(norm))
		}
	})
}
