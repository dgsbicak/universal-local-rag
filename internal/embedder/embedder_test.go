package embedder

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"

	"local-rag-mcp/internal/config"
)

func getModelPath(modelName string) string {
	base := os.Getenv("MODEL_CACHE_DIR")
	if base == "" {
		return "" 
	}
	return filepath.Join(base, modelName)
}

func TestEmbedder_Integration(t *testing.T) {
	modelDir := "bge-small-en-v1.5"
	path := getModelPath(modelDir)
	if path == "" || !fileExists(path) {
		t.Skipf("Skipping TestEmbedder_Integration: model directory not found at %s (set MODEL_CACHE_DIR)", path)
	}

	cfg := &config.Config{
		ModelPath:       path,
		ModelType:       "bge",
		MaxBatchSize:    4,
		ModelDimensions: 384,
		MaxSeqLen:       512,
	}

	e, err := New(cfg)
	if err != nil {
		t.Fatalf("failed to create embedder: %v", err)
	}
	defer e.Close()

	ctx := context.Background()
	expectedDim := cfg.ModelDimensions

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
			if len(emb) != expectedDim {
				t.Errorf("expected dimension %d, got %d", expectedDim, len(emb))
			}
			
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

		if len(embedding) != expectedDim {
			t.Errorf("expected dimension %d, got %d", expectedDim, len(embedding))
		}

		var norm float64
		for _, val := range embedding {
			norm += float64(val * val)
		}
		if math.Abs(math.Sqrt(norm)-1.0) > 1e-5 {
			t.Errorf("vector is not L2 normalized, norm = %f", math.Sqrt(norm))
		}
	})
}

func TestEmbedder_UltraBERT(t *testing.T) {
	modelDir := "ultrabert"
	path := getModelPath(modelDir)
	if path == "" || !fileExists(path) {
		t.Skipf("Skipping TestEmbedder_UltraBERT: model directory not found at %s (set MODEL_CACHE_DIR)", path)
	}

	cfg := &config.Config{
		ModelPath:       path,
		ModelType:       "ultrabert",
		MaxBatchSize:    4,
		ModelDimensions: 768,
		MaxSeqLen:       512,
		PadToken:        "<|endoftext|>",
		UnkToken:        "<|endoftext|>",
	}

	e, err := New(cfg)
	if err != nil {
		t.Fatalf("failed to create ultrabert embedder: %v", err)
	}
	defer e.Close()

	ctx := context.Background()
	expectedDim := cfg.ModelDimensions

	t.Run("EmbedText_UltraBERT", func(t *testing.T) {
		texts := []string{"Hello world", "This is a test sentence."}
		embeddings, err := e.EmbedText(ctx, texts)
		if err != nil {
			t.Fatalf("EmbedText failed: %v", err)
		}

		if len(embeddings) != len(texts) {
			t.Errorf("expected %d embeddings, got %d", len(texts), len(embeddings))
		}

		for _, emb := range embeddings {
			if len(emb) != expectedDim {
				t.Errorf("expected dimension %d, got %d", expectedDim, len(emb))
			}

			var norm float64
			for _, val := range emb {
				norm += float64(val * val)
			}
			if math.Abs(math.Sqrt(norm)-1.0) > 1e-5 {
				t.Errorf("vector is not L2 normalized, norm = %f", math.Sqrt(norm))
			}
		}
	})

	t.Run("EmbedQuery_UltraBERT", func(t *testing.T) {
		query := "What is RAG?"
		embedding, err := e.EmbedQuery(ctx, query)
		if err != nil {
			t.Fatalf("EmbedQuery failed: %v", err)
		}

		if len(embedding) != expectedDim {
			t.Errorf("expected dimension %d, got %d", expectedDim, len(embedding))
		}

		var norm float64
		for _, val := range embedding {
			norm += float64(val * val)
		}
		if math.Abs(math.Sqrt(norm)-1.0) > 1e-5 {
			t.Errorf("vector is not L2 normalized, norm = %f", math.Sqrt(norm))
		}
	})
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
