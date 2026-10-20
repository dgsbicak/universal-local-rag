package tokenizer

import (
	"fmt"
	"testing"

	"local-rag-mcp/internal/config"
)

func TestTokenizerIntegration(t *testing.T) {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	// Use the explicit vocab path from config if available, otherwise fallback to a default
	vocabPath := cfg.TokenizerVocabPath
	if vocabPath == "" {
		vocabPath = "models/ultrabert/vocab.txt"
	}

	tokenizer, err := NewFromVocabFile(
		vocabPath,
		cfg.MaxSeqLen,
		cfg.PadToken,
		cfg.UnkToken,
		cfg.ModelType,
	)
	if err != nil {
		t.Fatalf("failed to create tokenizer with path %q: %v", vocabPath, err)
	}

	text := "Hello world"
	ids, mask, typeIDs := tokenizer.Encode(text, true)

	if len(ids) == 0 {
		t.Fatal("expected non-empty IDs")
	}

	fmt.Printf("Integration Test - Text: %s\nIDs: %v\nMask: %v\nTypeIDs: %v\n", text, ids, mask, typeIDs)
}
