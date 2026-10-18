package embedder

import (
"context"
"fmt"
"local-rag-mcp/internal/config"
"testing"
)

func TestEmbedderInitialization(t *testing.T) {
cfg, err := config.LoadFromEnv()
if err != nil {
t.Fatalf("failed to load config: %v", err)
}
fmt.Printf("DEBUG: Loaded ModelPath: %q\n", cfg.ModelPath)
if cfg.ModelPath == "" {
t.Fatalf("MODEL_PATH is empty")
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

for _, emb := range embeddings {
if len(emb) != cfg.ModelDimensions {
t.Errorf("expected embedding dimension %d, got %d", cfg.ModelDimensions, len(emb))
}
}
}
