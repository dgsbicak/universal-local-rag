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

// We assume the test is run from the project root (standard for `go test ./...`)
vocabPath := "models/ultrabert/vocab.txt"
if cfg.ModelType == "ultrabert" && cfg.ModelPath != "" {
vocabPath = fmt.Sprintf("%s/vocab.txt", cfg.ModelPath)
}

tokenizer, err := NewFromVocabFile(
vocabPath,
cfg.MaxSeqLen,
cfg.PadToken,
cfg.UnkToken,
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
