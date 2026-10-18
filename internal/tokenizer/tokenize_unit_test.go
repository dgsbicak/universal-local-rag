package tokenizer_test

import (
	"local-rag-mcp/internal/tokenizer"
	"testing"
)

func TestNewFromVocabFile_Basic(t *testing.T) {
	tokenizer, err := tokenizer.NewFromVocabFile("testfixtures/mini-vocab.txt", 512, "[PAD]", "[UNK]")
	if err != nil {
		t.Fatalf("Failed to create tokenizer: %v", err)
	}

	maxLen := tokenizer.GetMaxSeqLen()
	if maxLen != 512 {
		t.Errorf("Expected MaxSeqLen=512, got %d", maxLen)
	}
}
